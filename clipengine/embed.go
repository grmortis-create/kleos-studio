// Package clipsrc embeds the source of the built-in clip engine (Python) in
// the Kleos program. internal/clipengine writes it to the data folder and
// runs it; every Kleos release therefore also delivers the engine.
package clipsrc

import (
	"embed"
	"io/fs"
)

//go:embed all:app VERSION requirements.lock
var files embed.FS

// FS returns the engine source: app/, VERSION and requirements.lock.
func FS() fs.FS { return files }
