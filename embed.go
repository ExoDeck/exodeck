package main

import (
	"embed"
)

//go:embed frontend
var FrontendFS embed.FS

//go:embed all:docs
var DocsFS embed.FS
