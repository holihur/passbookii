package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Stable, language-neutral error codes returned to clients. The frontend maps
// them to localized messages, so the API never hard-codes user-facing text.
const (
	CodeInvalidRequest = "invalid_request"
	CodeUnauthorized   = "unauthorized"
	CodeRateLimited    = "rate_limited"
	CodeInternalError  = "internal_error"

	CodeInvalidCredentials = "invalid_credentials"
	CodeEmailTaken         = "email_taken"
	CodePasswordTooLong    = "password_too_long"
	CodeUserNotFound       = "user_not_found"
	CodeInvalidSession     = "invalid_session"

	CodeInvalidCode          = "invalid_code"
	CodeCodeRequired         = "code_required"
	CodeMFAAlreadyEnabled    = "mfa_already_enabled"
	CodeMFANotEnabled        = "mfa_not_enabled"
	CodeTOTPSetupNotStarted  = "totp_setup_not_started"
	CodePasswordIncorrect    = "password_incorrect"
	CodeEnrollSessionExpired = "enroll_session_expired"
	CodeAuthSessionExpired   = "auth_session_expired"

	CodeInvalidID       = "invalid_id"
	CodeItemNotFound    = "item_not_found"
	CodeRequestTooLarge = "request_too_large"

	CodeContentRequired    = "content_required"
	CodeEmptyContent       = "empty_content"
	CodePassphraseRequired = "passphrase_required"
	CodePassphraseTooShort = "passphrase_too_short"
	CodeDecryptFailed      = "decrypt_failed"
	CodeUnrecognizedJSON   = "unrecognized_json"
	CodeItemsMissing       = "items_missing"
	CodeInvalidCSV         = "invalid_csv"
)

// abort writes a structured error carrying only a machine-readable code.
func abort(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"error": code})
}

// bindJSON decodes the request body, translating decoder failures into codes.
// Oversized bodies (from the MaxBody middleware) become request_too_large.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
			abort(c, http.StatusRequestEntityTooLarge, CodeRequestTooLarge)
			return false
		}
		abort(c, http.StatusBadRequest, CodeInvalidRequest)
		return false
	}
	return true
}
