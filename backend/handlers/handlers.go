package handlers

import (
	"gorm.io/gorm"

	"passbookii/config"
)

// Handler carries shared dependencies for all HTTP handlers.
type Handler struct {
	DB        *gorm.DB
	Cfg       *config.Config
	MasterKey []byte
}

func New(db *gorm.DB, cfg *config.Config, masterKey []byte) *Handler {
	return &Handler{DB: db, Cfg: cfg, MasterKey: masterKey}
}
