package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// ParseKey decodes a 32-byte key provided as hex (64 chars) or base64.
func ParseKey(s string) ([]byte, error) {
	if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("key must be 32 bytes encoded as hex or base64")
}

// GenerateKey returns cryptographically random n bytes.
func GenerateKey(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return nil, err
	}
	return b, nil
}

// encryptRaw encrypts plaintext with AES-256-GCM, returning nonce||ciphertext.
func encryptRaw(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// decryptRaw reverses encryptRaw.
func decryptRaw(key, raw []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, nil)
}

// Encrypt encrypts plaintext with AES-256-GCM and returns a base64 string
// containing nonce||ciphertext.
func Encrypt(key, plaintext []byte) (string, error) {
	raw, err := encryptRaw(key, plaintext)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

// Decrypt reverses Encrypt.
func Decrypt(key []byte, encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	return decryptRaw(key, raw)
}

// Argon2 parameters for passphrase-derived keys (backup files).
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

// argonSem bounds how many passphrase derivations run at once. Each Argon2id
// call allocates argonMemory (64 MiB), so without this an authenticated client
// could exhaust memory by firing concurrent import/export requests.
var argonSem = make(chan struct{}, 2)

// DeriveKey derives a 32-byte key from a passphrase and salt with Argon2id.
func DeriveKey(passphrase string, salt []byte) []byte {
	argonSem <- struct{}{}
	defer func() { <-argonSem }()
	return argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
}

// EncryptWithPassphrase encrypts data under a passphrase. The result is a
// base64 string of salt||nonce||ciphertext, safe to store in a backup file.
func EncryptWithPassphrase(passphrase string, plaintext []byte) (string, error) {
	salt, err := GenerateKey(argonSaltLen)
	if err != nil {
		return "", err
	}
	key := DeriveKey(passphrase, salt)
	blob, err := encryptRaw(key, plaintext)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(append(salt, blob...)), nil
}

// DecryptWithPassphrase reverses EncryptWithPassphrase.
func DecryptWithPassphrase(passphrase, encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(raw) < argonSaltLen+12 {
		return nil, errors.New("encrypted payload is too short")
	}
	salt, blob := raw[:argonSaltLen], raw[argonSaltLen:]
	key := DeriveKey(passphrase, salt)
	return decryptRaw(key, blob)
}

// HashPassword returns a bcrypt hash of the given password.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword compares a bcrypt hash with a plaintext password.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// WrapKey encrypts a data-encryption key with a key-encryption key.
func WrapKey(kek, dek []byte) (string, error) {
	if len(dek) != 32 {
		return "", fmt.Errorf("data key must be 32 bytes, got %d", len(dek))
	}
	return Encrypt(kek, dek)
}

// UnwrapKey decrypts a data-encryption key with a key-encryption key.
func UnwrapKey(kek []byte, wrapped string) ([]byte, error) {
	dek, err := Decrypt(kek, wrapped)
	if err != nil {
		return nil, err
	}
	if len(dek) != 32 {
		return nil, fmt.Errorf("unwrapped key has invalid length %d", len(dek))
	}
	return dek, nil
}
