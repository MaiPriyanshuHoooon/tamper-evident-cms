package api

// The built web pages, and the headers on every answer of a server that people open in a browser.

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// policy lets the pages load and call nothing but this server and the signing
// program on the officer's own computer (ADR-017).
const policy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"font-src 'self' data:; connect-src 'self' http://127.0.0.1:47615; object-src 'none'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Pages serves endpoints under /api/ and the web pages of the folder web elsewhere, with the
// security headers on every answer. It does not wrap the ResponseWriter, so a
// route that needs longer time limits (uploads, F5.7) can set its own with
// http.ResponseController.
func Pages(endpoints http.Handler, web *os.Root) http.Handler {
	pages := webPages{web}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			endpoints.ServeHTTP(w, r)
			return
		}
		pages.ServeHTTP(w, r)
	})
}

// webPages serves the folder of the built pages. os.Root keeps every path, and
// every link inside the folder, from leaving it.
type webPages struct{ root *os.Root }

func (p webPages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	// The build puts a hash of the content in the name of every file of assets/.
	asset := name == "assets" || strings.HasPrefix(name, "assets/")
	if p.serve(w, r, name, asset) {
		return
	}
	// The address of a page has no file ending. A file that is missing gets no
	// page: the browser would take the page for the file.
	if !asset && !strings.Contains(path.Base(name), ".") && p.serve(w, r, "index.html", false) {
		return
	}
	http.NotFound(w, r)
}

// serve sends the file name, and reports false if there is no such file.
func (p webPages) serve(w http.ResponseWriter, r *http.Request, name string, asset bool) bool {
	if fi, err := p.root.Stat(name); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := p.root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	cache := "no-cache" // ask again each time, so that a new release is seen
	if asset {
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, name, fi.ModTime(), f)
	return true
}
