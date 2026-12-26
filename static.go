package main

import (
	"embed"
	"io/fs"
)

//go:embed assets/*
var embeddedAssets embed.FS

var static, _ = fs.Sub(embeddedAssets, "assets")
