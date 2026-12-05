package handlers

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"image/png"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"gorm.io/gorm"

	"passbookii/crypto"
	"passbookii/middleware"
	"passbookii/models"
)

const (
	issuer            = "Passbookii"
	recoveryCodeCount = 10
	recoveryAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// matchTOTPCounter returns the time-step that produced the given code, checking
// the current step and one step either side for clock skew. Comparison is
// constant-time to avoid leaking the expected code through timing.
func matchTOTPCounter(secret, code string, at time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return 0, false
	}
	key, err := resolveTOTPKey(secret)
	if err != nil {
		return 0, false
	}
	period := key.Period()
	if period == 0 {
		period = 30
	}
	periodSecs := int64(period)
	base := at.Unix() / periodSecs

	for delta := int64(-1); delta <= 1; delta++ {
		counter := base + delta
		expected, err := totp.GenerateCodeCustom(key.Secret(), time.Unix(counter*periodSecs, 0), totp.ValidateOpts{
			Period:    uint(period),
			Skew:      0,
			Digits:    key.Digits(),
			Algorithm: key.Algorithm(),
		})
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return counter, true
		}
	}
	return 0, false
}

// validateTOTP checks a code against a secret without consuming it. Used for
// in-session actions (enabling MFA, regenerating recovery codes) where the
// caller is already authenticated.
func validateTOTP(secret, code string) bool {
	_, ok := matchTOTPCounter(secret, code, time.Now().UTC())
	return ok
}

// checkAndConsumeTOTP validates a code and rejects replay of an already-used
// time-step. On success the consumed step is recorded on the user row.
func (h *Handler) checkAndConsumeTOTP(user *models.User, secret, code string) bool {
	counter, ok := matchTOTPCounter(secret, code, time.Now().UTC())
	if !ok || counter <= user.TOTPLastUsed {
		return false
	}
	if err := h.DB.Model(&models.User{}).Where("id = ?", user.ID).Update("totp_last_used", counter).Error; err != nil {
		return false
	}
	user.TOTPLastUsed = counter
	return true
}

// newRecoveryCode returns a human-friendly code like "K7F2M-9QX3P".
func newRecoveryCode() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, b := range buf {
		if i == 5 {
			sb.WriteByte('-')
		}
		sb.WriteByte(recoveryAlphabet[int(b)%len(recoveryAlphabet)])
	}
	return sb.String(), nil
}

func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}

// MFAStatus reports whether TOTP is enabled for the current user.
func (h *Handler) MFAStatus(c *gin.Context) {
	var user models.User
	if err := h.DB.Select("id", "totp_enabled").First(&user, c.GetUint("userID")).Error; err != nil {
		abort(c, http.StatusNotFound, CodeUserNotFound)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": user.TOTPEnabled})
}

// totpSetupResult is returned while enrolling an authenticator app.
type totpSetupResult struct {
	Secret     string `json:"secret"`
	OtpauthURL string `json:"otpauth_url"`
	QRCode     string `json:"qr_code"`
}

// generateTOTPSetup creates (or replaces) a pending TOTP secret for a user.
func (h *Handler) generateTOTPSetup(userID uint) (*totpSetupResult, error) {
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		return nil, errUserNotFound
	}
	if user.TOTPEnabled {
		return nil, errMFAAlreadyEnabled
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: user.Email,
	})
	if err != nil {
		return nil, err
	}
	encrypted, err := crypto.Encrypt(h.MasterKey, []byte(key.Secret()))
	if err != nil {
		return nil, err
	}
	if err := h.DB.Model(&user).Update("totp_secret", encrypted).Error; err != nil {
		return nil, err
	}

	img, err := key.Image(240, 240)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &totpSetupResult{
		Secret:     key.Secret(),
		OtpauthURL: key.URL(),
		QRCode:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// enableTOTP verifies a code against the pending secret and activates MFA,
// returning the one-time recovery codes.
func (h *Handler) enableTOTP(userID uint, code string) ([]string, error) {
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		return nil, errUserNotFound
	}
	// Refuse when MFA is already active: this also stops a still-valid enrolment
	// token from being replayed after the account finished enrolling.
	if user.TOTPEnabled {
		return nil, errMFAAlreadyEnabled
	}
	if user.TOTPSecret == "" {
		return nil, errNoPendingSecret
	}
	secret, err := crypto.Decrypt(h.MasterKey, user.TOTPSecret)
	if err != nil {
		return nil, err
	}
	if !validateTOTP(string(secret), code) {
		return nil, errBadCode
	}
	codes, err := h.issueRecoveryCodes(userID)
	if err != nil {
		return nil, err
	}
	if err := h.DB.Model(&user).Update("totp_enabled", true).Error; err != nil {
		return nil, err
	}
	return codes, nil
}

// MFASetup generates (or regenerates) a pending TOTP secret and returns the
// otpauth URL plus a QR-code data URL. MFA is not active until MFAEnable.
func (h *Handler) MFASetup(c *gin.Context) {
	res, err := h.generateTOTPSetup(c.GetUint("userID"))
	if err != nil {
		writeMFAError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

type mfaCodeRequest struct {
	Code string `json:"code" binding:"required"`
}

// MFAEnable verifies a code against the pending secret, activates MFA, and
// returns a fresh set of one-time recovery codes.
func (h *Handler) MFAEnable(c *gin.Context) {
	var req mfaCodeRequest
	if !bindJSON(c, &req) {
		return
	}
	codes, err := h.enableTOTP(c.GetUint("userID"), req.Code)
	if err != nil {
		writeMFAError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": true, "recovery_codes": codes})
}

// Sentinel errors shared by the enrolment flow.
var (
	errUserNotFound      = errors.New("user not found")
	errMFAAlreadyEnabled = errors.New("mfa already enabled")
	errNoPendingSecret   = errors.New("totp setup has not been started")
	errBadCode           = errors.New("invalid code")
)

func writeMFAError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errUserNotFound):
		abort(c, http.StatusNotFound, CodeUserNotFound)
	case errors.Is(err, errMFAAlreadyEnabled):
		abort(c, http.StatusConflict, CodeMFAAlreadyEnabled)
	case errors.Is(err, errNoPendingSecret):
		abort(c, http.StatusBadRequest, CodeTOTPSetupNotStarted)
	case errors.Is(err, errBadCode):
		abort(c, http.StatusUnauthorized, CodeInvalidCode)
	default:
		abort(c, http.StatusInternalServerError, CodeInternalError)
	}
}

type enrollRequest struct {
	EnrollToken string `json:"enroll_token" binding:"required"`
	Code        string `json:"code"`
}

// EnrollSetup starts mandatory TOTP enrolment using the short-lived token that
// Login returns when MFA is required but not yet configured.
func (h *Handler) EnrollSetup(c *gin.Context) {
	var req enrollRequest
	if !bindJSON(c, &req) {
		return
	}
	claims, err := middleware.ParseEnrollToken(h.Cfg.JWTSecret, req.EnrollToken)
	if err != nil {
		abort(c, http.StatusUnauthorized, CodeEnrollSessionExpired)
		return
	}
	res, err := h.generateTOTPSetup(claims.UserID)
	if err != nil {
		writeMFAError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// EnrollConfirm completes mandatory enrolment and logs the user in.
func (h *Handler) EnrollConfirm(c *gin.Context) {
	var req enrollRequest
	if !bindJSON(c, &req) {
		return
	}
	claims, err := middleware.ParseEnrollToken(h.Cfg.JWTSecret, req.EnrollToken)
	if err != nil {
		abort(c, http.StatusUnauthorized, CodeEnrollSessionExpired)
		return
	}
	if strings.TrimSpace(req.Code) == "" {
		abort(c, http.StatusBadRequest, CodeCodeRequired)
		return
	}
	codes, err := h.enableTOTP(claims.UserID, req.Code)
	if err != nil {
		writeMFAError(c, err)
		return
	}

	var user models.User
	if err := h.DB.First(&user, claims.UserID).Error; err != nil {
		abort(c, http.StatusNotFound, CodeUserNotFound)
		return
	}
	token, err := middleware.GenerateToken(h.Cfg.JWTSecret, user.ID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user, "recovery_codes": codes})
}

type disableMFARequest struct {
	Password string `json:"password" binding:"required"`
}

// MFADisable turns MFA off after confirming the account password.
func (h *Handler) MFADisable(c *gin.Context) {
	var req disableMFARequest
	if !bindJSON(c, &req) {
		return
	}

	userID := c.GetUint("userID")
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		abort(c, http.StatusNotFound, CodeUserNotFound)
		return
	}
	if !crypto.CheckPassword(user.PasswordHash, req.Password) {
		abort(c, http.StatusUnauthorized, CodePasswordIncorrect)
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Updates(map[string]interface{}{
			"totp_enabled": false,
			"totp_secret":  "",
		}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&models.RecoveryCode{}).Error
	})
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": false})
}

// MFARegenerateRecoveryCodes issues a new batch of recovery codes after
// verifying a current TOTP code.
func (h *Handler) MFARegenerateRecoveryCodes(c *gin.Context) {
	var req mfaCodeRequest
	if !bindJSON(c, &req) {
		return
	}

	userID := c.GetUint("userID")
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		abort(c, http.StatusNotFound, CodeUserNotFound)
		return
	}
	if !user.TOTPEnabled {
		abort(c, http.StatusBadRequest, CodeMFANotEnabled)
		return
	}
	secret, err := crypto.Decrypt(h.MasterKey, user.TOTPSecret)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	if !validateTOTP(string(secret), req.Code) {
		abort(c, http.StatusUnauthorized, CodeInvalidCode)
		return
	}

	codes, err := h.issueRecoveryCodes(userID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"recovery_codes": codes})
}

// issueRecoveryCodes replaces all existing codes with a fresh batch and returns
// the plaintext values exactly once.
func (h *Handler) issueRecoveryCodes(userID uint) ([]string, error) {
	plain := make([]string, 0, recoveryCodeCount)
	records := make([]models.RecoveryCode, 0, recoveryCodeCount)
	for i := 0; i < recoveryCodeCount; i++ {
		code, err := newRecoveryCode()
		if err != nil {
			return nil, err
		}
		hash, err := crypto.HashPassword(normalizeRecoveryCode(code))
		if err != nil {
			return nil, err
		}
		plain = append(plain, code)
		records = append(records, models.RecoveryCode{UserID: userID, CodeHash: hash})
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&models.RecoveryCode{}).Error; err != nil {
			return err
		}
		return tx.Create(&records).Error
	})
	if err != nil {
		return nil, err
	}
	return plain, nil
}

type mfaVerifyRequest struct {
	MFAToken string `json:"mfa_token" binding:"required"`
	Code     string `json:"code" binding:"required"`
}

// MFAVerify completes login by checking a TOTP or recovery code against the
// short-lived token issued by Login.
func (h *Handler) MFAVerify(c *gin.Context) {
	var req mfaVerifyRequest
	if !bindJSON(c, &req) {
		return
	}

	claims, err := middleware.ParseMFAToken(h.Cfg.JWTSecret, req.MFAToken)
	if err != nil {
		abort(c, http.StatusUnauthorized, CodeAuthSessionExpired)
		return
	}

	var user models.User
	if err := h.DB.First(&user, claims.UserID).Error; err != nil {
		abort(c, http.StatusUnauthorized, CodeInvalidSession)
		return
	}
	if !user.TOTPEnabled {
		abort(c, http.StatusBadRequest, CodeMFANotEnabled)
		return
	}

	secret, err := crypto.Decrypt(h.MasterKey, user.TOTPSecret)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	valid := h.checkAndConsumeTOTP(&user, string(secret), req.Code)
	usedRecovery := false
	if !valid {
		valid, usedRecovery = h.consumeRecoveryCode(user.ID, req.Code)
	}
	if !valid {
		abort(c, http.StatusUnauthorized, CodeInvalidCode)
		return
	}

	token, err := middleware.GenerateToken(h.Cfg.JWTSecret, user.ID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":              token,
		"user":               user,
		"used_recovery_code": usedRecovery,
	})
}

// consumeRecoveryCode checks the supplied recovery code and, if valid, marks it
// as used. It returns whether a matching unused code was found.
func (h *Handler) consumeRecoveryCode(userID uint, code string) (bool, bool) {
	normalized := normalizeRecoveryCode(code)
	if normalized == "" {
		return false, false
	}
	var codes []models.RecoveryCode
	if err := h.DB.Where("user_id = ? AND used = ?", userID, false).Find(&codes).Error; err != nil {
		return false, false
	}
	for _, rc := range codes {
		if crypto.CheckPassword(rc.CodeHash, normalized) {
			if err := h.DB.Model(&rc).Update("used", true).Error; err != nil {
				return false, false
			}
			return true, true
		}
	}
	return false, false
}
