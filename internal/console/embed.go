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
// time (ADR-006). /api/, /auth/ and /healthz are more specific patterns, so they win.
const Path = "/"

// Handler serves the embedded console build. gate wraps the shell, the one branch
// that needs a session: files in the build, and missing ones under assets/, don't.
func Handler(gate func(http.Handler) http.Handler) http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded above, so this is a build error, not a runtime one
	}
	return handler(sub, gate)
}

// handler serves fsys. A path that is not a file falls back to index.html, so
// a direct load of a console route reaches the router (ADR-017). Hashed files
// under assets/ never change, and the shell is never cached or framed.
func handler(fsys fs.FS, gate func(http.Handler) http.Handler) http.Handler {
	files := http.FileServerFS(fsys)
	shell := gate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isFile(fsys, "index.html") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		http.ServeFileFS(w, r, fsys, "index.html")
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		switch {
		case name != "" && isFile(fsys, name):
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
		case strings.HasPrefix(name, "assets/"):
			http.NotFound(w, r) // a stale or mistyped asset, which the shell can't stand in for
		default:
			shell.ServeHTTP(w, r)
		}
	})
}

func isFile(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}
