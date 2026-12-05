package models

import (
	"time"
)

// User is an account owner. The master password is bcrypt-hashed, and a random
// per-user data-encryption key (DEK) is stored wrapped by the server master key.
type User struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Email        string `gorm:"uniqueIndex;size:255;not null" json:"email"`
	Name         string `gorm:"size:120" json:"name"`
	PasswordHash string `gorm:"not null" json:"-"`
	WrappedDEK   string `gorm:"type:text;not null" json:"-"`

	// TOTPSecret is the base32 TOTP secret, encrypted with the server master
	// key. It is present as soon as setup starts, but only trusted once
	// TOTPEnabled is true.
	TOTPSecret  string `gorm:"type:text" json:"-"`
	TOTPEnabled bool   `gorm:"default:false" json:"totp_enabled"`

	// TOTPLastUsed holds the highest TOTP time-step that has been consumed, so
	// a code cannot be replayed within its validity window.
	TOTPLastUsed int64 `gorm:"default:0" json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Items         []VaultItem    `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	RecoveryCodes []RecoveryCode `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

// VaultItem is a single stored credential. Secret fields are AES-256-GCM
// encrypted with the owning user's DEK.
type VaultItem struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	UserID   uint   `gorm:"index;not null" json:"user_id"`
	Title    string `gorm:"size:255;not null" json:"title"`
	Username string `gorm:"size:255" json:"username"`
	URL      string `gorm:"size:1024" json:"url"`
	Notes    string `gorm:"type:text" json:"notes"`
	Category string `gorm:"size:64;index" json:"category"`
	Favorite bool   `gorm:"default:false" json:"favorite"`
	// CipherPassword is the AES-256-GCM encrypted password (nonce included).
	CipherPassword string `gorm:"type:text;not null" json:"-"`
	// CipherTOTP is the AES-256-GCM encrypted TOTP secret (base32 or an
	// otpauth:// URI) for the same account, nonce included.
	CipherTOTP string `gorm:"type:text" json:"-"`
	// CipherExtra is the AES-256-GCM encrypted JSON object of additional
	// fields (API keys, tokens, SSH passphrases, …), nonce included.
	CipherExtra string    `gorm:"type:text" json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// RecoveryCode is a single-use MFA fallback code. Only a bcrypt hash is stored.
type RecoveryCode struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index;not null" json:"user_id"`
	CodeHash  string    `gorm:"not null" json:"-"`
	Used      bool      `gorm:"default:false" json:"used"`
	CreatedAt time.Time `json:"created_at"`
}
