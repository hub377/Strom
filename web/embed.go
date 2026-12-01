// Package web embeds the static web UI.
package web

import "embed"

// Static holds the files of web/static (index.html, app.css, app.js, ...).
//
//go:embed static
var Static embed.FS
