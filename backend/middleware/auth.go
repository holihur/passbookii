package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Scopes distinguish full-access tokens from the short-lived token issued
// between the password step and the MFA step of login.
const (
	ScopeAccess = "access"
	ScopeMFA    = "mfa"
	// ScopeEnroll is issued when mandatory MFA is on and the user has not yet
	// enrolled. It only allows TOTP enrolment, never the vault.
	ScopeEnroll = "enroll"
)

// Claims is the JWT payload for an authenticated session.
type Claims struct {
	UserID uint   `json:"uid"`
	Scope  string `json:"scope"`
	jwt.RegisteredClaims
}

func sign(secret string, claims Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// GenerateToken issues a full-access JWT valid for 7 days.
func GenerateToken(secret string, userID uint) (string, error) {
	return GenerateAccessToken(secret, userID, 7*24*time.Hour)
}

// GenerateAccessToken issues a full-access JWT with a custom lifetime.
func GenerateAccessToken(secret string, userID uint, ttl time.Duration) (string, error) {
	return sign(secret, Claims{
		UserID: userID,
		Scope:  ScopeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})
}

// GenerateMFAToken issues a short-lived token that is only valid for the MFA
// verification step.
func GenerateMFAToken(secret string, userID uint) (string, error) {
	return signScoped(secret, userID, ScopeMFA, 5*time.Minute)
}

// GenerateEnrollToken issues a short-lived token that only allows setting up
// TOTP. Used when MFA is mandatory and the user has not enrolled yet.
func GenerateEnrollToken(secret string, userID uint) (string, error) {
	return signScoped(secret, userID, ScopeEnroll, 15*time.Minute)
}

func signScoped(secret string, userID uint, scope string, ttl time.Duration) (string, error) {
	return sign(secret, Claims{
		UserID: userID,
		Scope:  scope,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})
}

func parse(secret, tokenStr string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// Auth returns middleware that requires a valid full-access Bearer token and
// stores the user id on the gin context under "userID".
func Auth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		claims, err := parse(secret, strings.TrimPrefix(header, "Bearer "))
		if err != nil || claims.Scope != ScopeAccess {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		c.Set("userID", claims.UserID)
		c.Next()
	}
}

// ParseMFAToken validates a token produced by GenerateMFAToken.
func ParseMFAToken(secret, tokenStr string) (*Claims, error) {
	claims, err := parse(secret, tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Scope != ScopeMFA {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

// ParseAccessToken validates a full-access token.
func ParseAccessToken(secret, tokenStr string) (*Claims, error) {
	return parseScoped(secret, tokenStr, ScopeAccess)
}

// ParseEnrollToken validates an enrolment token.
func ParseEnrollToken(secret, tokenStr string) (*Claims, error) {
	return parseScoped(secret, tokenStr, ScopeEnroll)
}

func parseScoped(secret, tokenStr, scope string) (*Claims, error) {
	claims, err := parse(secret, tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Scope != scope {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}
