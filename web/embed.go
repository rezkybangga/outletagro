package web

import "embed"

//go:embed static
var StaticFS embed.FS

//go:embed templates/index.html
var IndexHTML []byte
