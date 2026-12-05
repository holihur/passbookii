package handlers

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// resolveTOTPKey builds an otp.Key from stored material, which may be a full
// otpauth:// URI or a bare Base32 secret.
func resolveTOTPKey(stored string) (*otp.Key, error) {
	s := strings.TrimSpace(stored)
	if s == "" {
		return nil, fmt.Errorf("empty TOTP secret")
	}
	if strings.HasPrefix(strings.ToLower(s), "otpauth://") {
		return otp.NewKeyFromURL(s)
	}
	secret := strings.ToUpper(strings.Join(strings.Fields(s), ""))
	u := fmt.Sprintf("otpauth://totp/Passbookii?secret=%s&issuer=Passbookii", url.QueryEscape(secret))
	return otp.NewKeyFromURL(u)
}

// currentTOTP returns the current code and the seconds until it rolls over.
func currentTOTP(stored string, at time.Time) (code string, remaining int, err error) {
	key, err := resolveTOTPKey(stored)
	if err != nil {
		return "", 0, err
	}
	period := key.Period()
	if period == 0 {
		period = 30
	}
	code, err = totp.GenerateCodeCustom(key.Secret(), at, totp.ValidateOpts{
		Period:    uint(period),
		Skew:      1,
		Digits:    key.Digits(),
		Algorithm: key.Algorithm(),
	})
	if err != nil {
		return "", 0, err
	}
	remaining = int(period) - int(at.Unix()%int64(period))
	return code, remaining, nil
}
