// Package web contains the built web app.
package web

import (
	"embed"
	"io/fs"
)

// Without a build, dist only contains .gitkeep, so that the server still compiles.
//
//go:embed all:dist
var files embed.FS

// Files returns the built web app. It has no index.html if the app was not built.
func Files() fs.FS {
	dist, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // the name is valid
	}
	return dist
}
