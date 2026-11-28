//go:build frontend

package web

import (
	"embed"
	"io/fs"
)

//go:embed dist
var dist embed.FS

var assets, _ = fs.Sub(dist, "dist")
