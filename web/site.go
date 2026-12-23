// Package web is the site, built by `bun run build` into dist.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Site is the built site. Before a build it only has robots.txt.
var Site, _ = fs.Sub(dist, "dist")
