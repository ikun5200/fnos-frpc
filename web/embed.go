package web

import "embed"

// FS holds the embedded panel assets.
//
//go:embed index.html app.css app.js favicon.svg manifest.webmanifest
var FS embed.FS
