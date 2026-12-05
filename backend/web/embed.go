package web

import "embed"

// Dist holds the compiled frontend (Vite build output).
//
// The contents are produced by `make build` (frontend build copied into
// backend/web/dist) and embedded into the Go binary so the whole app ships as
// a single executable.
//
//go:embed all:dist
var Dist embed.FS
