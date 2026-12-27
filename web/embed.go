package web

import "embed"

//go:embed static/css/* static/js/*
var StaticFS embed.FS

//go:embed templates/index.html
var IndexHTML []byte
