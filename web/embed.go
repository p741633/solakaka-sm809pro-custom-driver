// Package web embeds the SM809 Pro user interface.
package web

import "embed"

// Files contains the embedded static UI. It is served only by the local,
// token-protected HTTP server.
//
//go:embed index.html app.js style.css keys.js icon.png assets/sm809pro.jpg assets/sm809pro.png
var Files embed.FS
