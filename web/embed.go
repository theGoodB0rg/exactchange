// Package web holds the dashboard's static assets, compiled into the binary so
// the server ships as a single file with no external web root.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var embedded embed.FS

// FS is the dashboard file tree rooted at the static/ directory, so "index.html"
// is served at "/".
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // embedded path is a compile-time constant; cannot fail
	}
	return sub
}
