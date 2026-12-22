// Package site embeds the website sources for the static site generator.
package site

import "embed"

// Files contains the templates and the static files copied to the site root.
//
//go:embed templates static
var Files embed.FS
