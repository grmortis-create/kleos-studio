// Package web embeds the built React UI (web/dist) into the Go binary.
package web

import "embed"

// Dist holds the production build of the UI. Build it with `npm run build`
// in this folder (the setup/build scripts do it for you).
//
//go:embed all:dist
var Dist embed.FS
