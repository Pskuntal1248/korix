package localapi

import (
	"embed"
	"net/http"
)

//go:embed ui/*
var testingUI embed.FS

// Only the static shell is public to this local origin. Every data and effect
// route still requires bearer authorization. No key, token or run data embeds.
func serveTestingUI(w http.ResponseWriter, r *http.Request) bool {
	paths := map[string]string{"/": "ui/index.html", "/ui/app.js": "ui/app.js", "/ui/style.css": "ui/style.css"}
	path, ok := paths[r.URL.Path]
	if !ok || r.Method != "GET" {
		return false
	}
	raw, err := testingUI.ReadFile(path)
	if err != nil {
		http.Error(w, "UI unavailable", 500)
		return true
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch path {
	case "ui/index.html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case "ui/app.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	_, _ = w.Write(raw)
	return true
}
