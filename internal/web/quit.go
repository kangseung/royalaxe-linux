package web

import (
	"net/http"
	"strings"
)

// quitServer lets a desktop-launched dashboard stop its own local HTTP
// server. It is deliberately a same-origin, non-simple-header POST so another
// website cannot silently shut the app down. The callback belongs to the
// launcher, which owns the server lifecycle.
func (h *Handler) quitServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		writeError(w, http.StatusForbidden, "cross-origin quit requests are not allowed")
		return
	}
	if h.requestQuit == nil {
		writeError(w, http.StatusNotImplemented, "this server was not started through the desktop launcher")
		return
	}
	if r.Header.Get("X-Royalaxe-Quit") != "confirm" {
		writeError(w, http.StatusForbidden, "missing quit confirmation header")
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json when supplied")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "本地控制台正在关闭；可以关闭此页面。"})
	h.requestQuit()
}
