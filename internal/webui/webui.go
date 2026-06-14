package webui

import (
	"embed"
	"net/http"
	"path"
	"strings"
)

//go:embed static/*
var staticFiles embed.FS

func NewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, contentType := assetForPath(r.URL.Path)
		if name == "" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", contentType)

		data, err := staticFiles.ReadFile(name)
		if err != nil {
			http.Error(w, "asset not found", http.StatusNotFound)
			return
		}

		_, _ = w.Write(data)
	})
}

func assetForPath(requestPath string) (string, string) {
	normalized := path.Clean("/" + strings.TrimSpace(requestPath))

	switch normalized {
	case "/", "/index.html":
		return "static/index.html", "text/html; charset=utf-8"
	case "/app.js":
		return "static/app.js", "application/javascript; charset=utf-8"
	case "/style.css":
		return "static/style.css", "text/css; charset=utf-8"
	default:
		return "", ""
	}
}
