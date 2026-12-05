package main

import (
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"passbookii/config"
	"passbookii/crypto"
	"passbookii/database"
	"passbookii/handlers"
	"passbookii/middleware"
	"passbookii/web"
)

func main() {
	cfg := config.Load()

	masterKey, err := crypto.ParseKey(cfg.EncryptionKey)
	if err != nil {
		log.Fatalf("invalid ENCRYPTION_KEY: %v", err)
	}

	db := database.Connect(cfg.DatabaseURL)
	h := handlers.New(db, cfg, masterKey)

	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(
		gin.Logger(),
		gin.Recovery(),
		cors(cfg.CORSOrigin),
		middleware.SecurityHeaders(),
		middleware.MaxBody(10<<20), // 10 MiB request cap
	)

	// Throttle credential-taking endpoints. SetTrustedProxies(nil) means
	// ClientIP is the real peer address, so X-Forwarded-For cannot spoof it.
	// Each endpoint gets its own bucket so one cannot starve another.
	registerLimit := middleware.RateLimit(10, time.Minute)
	loginLimit := middleware.RateLimit(15, time.Minute)
	mfaLimit := middleware.RateLimit(15, time.Minute)
	enrollLimit := middleware.RateLimit(20, time.Minute)
	importLimit := middleware.RateLimit(20, time.Minute)

	api := r.Group("/api")
	{
		api.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		auth := api.Group("/auth")
		{
			auth.POST("/register", registerLimit, h.Register)
			auth.POST("/login", loginLimit, h.Login)
			auth.POST("/mfa/verify", mfaLimit, h.MFAVerify)
			// Mandatory-TOTP enrolment (no session yet, uses an enrol token).
			auth.POST("/mfa/enroll/setup", enrollLimit, h.EnrollSetup)
			auth.POST("/mfa/enroll/confirm", mfaLimit, h.EnrollConfirm)
			auth.GET("/me", middleware.Auth(cfg.JWTSecret), h.Me)
			auth.POST("/token", middleware.Auth(cfg.JWTSecret), h.CreateAPIToken)

			mfa := auth.Group("/mfa", middleware.Auth(cfg.JWTSecret))
			{
				mfa.GET("/status", h.MFAStatus)
				mfa.POST("/setup", h.MFASetup)
				mfa.POST("/enable", h.MFAEnable)
				mfa.POST("/disable", h.MFADisable)
				mfa.POST("/recovery-codes", h.MFARegenerateRecoveryCodes)
			}
		}

		items := api.Group("/items", middleware.Auth(cfg.JWTSecret))
		{
			items.GET("", h.ListItems)
			items.POST("", h.CreateItem)
			items.PUT("/:id", h.UpdateItem)
			items.DELETE("/:id", h.DeleteItem)
		}

		transfer := api.Group("", middleware.Auth(cfg.JWTSecret))
		{
			transfer.POST("/export", h.Export)
			transfer.POST("/import", importLimit, h.Import)
		}
	}

	serveSPA(r)

	// MCP endpoint (streamable HTTP) authenticated with the same Bearer tokens.
	r.Any("/api/mcp", middleware.Auth(cfg.JWTSecret), gin.WrapH(h.MCPHandler()))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	log.Printf("passbookii listening on :%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// serveSPA serves the embedded Vite build, falling back to index.html so that
// client-side routing works. /api routes are handled before this NoRoute hook.
func serveSPA(r *gin.Engine) {
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("failed to open embedded frontend: %v", err)
	}
	fileServer := http.FileServer(http.FS(dist))
	indexHTML, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		log.Fatalf("embedded index.html missing: %v", err)
	}

	r.NoRoute(func(c *gin.Context) {
		path := strings.TrimPrefix(c.Request.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		info, statErr := fs.Stat(dist, path)
		if statErr == nil && !info.IsDir() && path != "index.html" {
			c.Request.URL.Path = "/" + path
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
	})
}

// cors returns CORS headers for the configured dev origin. In production the
// SPA is served from the same origin, so this only matters for the Vite dev
// server. The origin is echoed only when it matches the configured value.
func cors(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if reqOrigin := c.GetHeader("Origin"); origin != "" && reqOrigin == origin {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
