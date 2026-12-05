package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port          string
	DatabaseURL   string
	JWTSecret     string
	EncryptionKey string // 32-byte key, hex or base64 encoded
	CORSOrigin    string
	RequireMFA    bool
}

// Load reads configuration from a .env file (if present) and the environment.
func Load() *Config {
	_ = godotenv.Load()

	cfg := &Config{
		Port:          getenv("PORT", "8080"),
		DatabaseURL:   getenv("DATABASE_URL", "host=127.0.0.1 user=postgres password=postgres dbname=passbookii port=5432 sslmode=disable"),
		JWTSecret:     getenv("JWT_SECRET", ""),
		EncryptionKey: getenv("ENCRYPTION_KEY", ""),
		CORSOrigin:    getenv("CORS_ORIGIN", "http://localhost:5173"),
		// Mandatory TOTP by default: a user without MFA enabled cannot log in.
		RequireMFA: getenv("REQUIRE_MFA", "true") != "false",
	}

	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET is required")
	}
	if len(cfg.JWTSecret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters (use: openssl rand -hex 48)")
	}
	if cfg.EncryptionKey == "" {
		log.Fatal("ENCRYPTION_KEY is required (32-byte hex or base64)")
	}
	return cfg
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
