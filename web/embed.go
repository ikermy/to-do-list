package web

import "embed"

// Dist embeds the production frontend build. Run `npm run build` in ./web to
// refresh it before building the Go binary for production.
//
//go:embed all:dist
var Dist embed.FS
