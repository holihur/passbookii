package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"passbookii/crypto"
	"passbookii/middleware"
	"passbookii/models"
)

type registerRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Name     string `json:"name"`
	Password string `json:"password" binding:"required,min=8"`
}

// Register creates a new user with a wrapped per-user data key.
func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if !bindJSON(c, &req) {
		return
	}
	// bcrypt silently truncates beyond 72 bytes; reject rather than let two
	// different long passwords collide.
	if len([]byte(req.Password)) > 72 {
		abort(c, http.StatusBadRequest, CodePasswordTooLong)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	var existing models.User
	err := h.DB.Where("email = ?", email).First(&existing).Error
	if err == nil {
		abort(c, http.StatusConflict, CodeEmailTaken)
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	hash, err := crypto.HashPassword(req.Password)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	dek, err := crypto.GenerateKey(32)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	wrapped, err := crypto.WrapKey(h.MasterKey, dek)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	user := models.User{
		Email:        email,
		Name:         strings.TrimSpace(req.Name),
		PasswordHash: hash,
		WrappedDEK:   wrapped,
	}
	if err := h.DB.Create(&user).Error; err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}

	// Mandatory MFA: a brand-new account gets an enrolment token, not a session.
	if h.Cfg.RequireMFA {
		enrollToken, err := middleware.GenerateEnrollToken(h.Cfg.JWTSecret, user.ID)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"mfa_enrollment_required": true, "enroll_token": enrollToken})
		return
	}

	token, err := middleware.GenerateToken(h.Cfg.JWTSecret, user.ID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"token": token, "user": user})
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// Login verifies credentials and returns a JWT.
func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if !bindJSON(c, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		abort(c, http.StatusUnauthorized, CodeInvalidCredentials)
		return
	}
	if !crypto.CheckPassword(user.PasswordHash, req.Password) {
		abort(c, http.StatusUnauthorized, CodeInvalidCredentials)
		return
	}

	// If MFA is enabled, hand back a short-lived token instead of a session.
	if user.TOTPEnabled {
		mfaToken, err := middleware.GenerateMFAToken(h.Cfg.JWTSecret, user.ID)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"mfa_required": true, "mfa_token": mfaToken})
		return
	}

	// MFA is mandatory: a user who has not enrolled gets an enrolment token
	// (which only allows TOTP setup) instead of a session.
	if h.Cfg.RequireMFA {
		enrollToken, err := middleware.GenerateEnrollToken(h.Cfg.JWTSecret, user.ID)
		if err != nil {
			abort(c, http.StatusInternalServerError, CodeInternalError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"mfa_enrollment_required": true, "enroll_token": enrollToken})
		return
	}

	token, err := middleware.GenerateToken(h.Cfg.JWTSecret, user.ID)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

// Me returns the currently authenticated user.
func (h *Handler) Me(c *gin.Context) {
	userID := c.GetUint("userID")
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		abort(c, http.StatusNotFound, CodeUserNotFound)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

// CreateAPIToken issues a long-lived access token for CLI / MCP clients. It
// requires an already-authenticated session, so MFA is still enforced.
func (h *Handler) CreateAPIToken(c *gin.Context) {
	const ttl = 90 * 24 * time.Hour
	token, err := middleware.GenerateAccessToken(h.Cfg.JWTSecret, c.GetUint("userID"), ttl)
	if err != nil {
		abort(c, http.StatusInternalServerError, CodeInternalError)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"expires_at": time.Now().Add(ttl).UTC().Format(time.RFC3339),
	})
}
