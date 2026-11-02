// Package console serves the built console from the registry binary
// (ADR-015). Vite writes to dist/, which is embedded at build time. Without a
// console build the folder holds only .gitkeep and the handler answers 404,
// so the Go checks run without Node.
package console

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Path is where the registry serves the console: the root, fixed at build
// time (ADR-006). /api and /healthz are registered first, so they win.
const Path = "/"

// Handler serves the embedded console build.
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded above, so this is a build error, not a runtime one
	}
	return handler(sub)
}

// handler serves fsys. A path that is not a file falls back to index.html, so
// a direct load of a console route reaches the router (ADR-017). Hashed files
// under assets/ never change, and the shell is never cached.
func handler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		switch {
		case name != "" && isFile(fsys, name):
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
		case isFile(fsys, "index.html"):
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, fsys, "index.html")
		default:
			http.NotFound(w, r)
		}
	})
}

func isFile(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}
