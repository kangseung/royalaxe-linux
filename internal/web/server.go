// Package web serves the embedded read-only dashboard and its local JSON API.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/kangseung/royalaxe-linux/internal/devices"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/probe"
)

//go:embed assets
var assets embed.FS

type DeviceView struct {
	hidraw.DeviceInfo
	Known     bool     `json:"knownRoyalaxe"`
	Candidate bool     `json:"candidate"`
	Hints     []string `json:"modelHints,omitempty"`
}

type Handler struct {
	version string
	mux     *http.ServeMux
	probeMu sync.Mutex
}

func New(version string) http.Handler {
	h := &Handler{version: version, mux: http.NewServeMux()}
	sub, _ := fs.Sub(assets, "assets")
	h.mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(sub))))
	h.mux.HandleFunc("/", h.index)
	h.mux.HandleFunc("/api/info", h.info)
	h.mux.HandleFunc("/api/devices", h.listDevices)
	h.mux.HandleFunc("/api/snapshot", h.snapshot)
	h.mux.HandleFunc("/api/healthz", h.health)
	return noCache(h.mux)
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := assets.ReadFile("assets/index.html")
	if err != nil {
		http.Error(w, "dashboard missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":         "ROYALAXE Linux",
		"version":      h.version,
		"mode":         "read-only",
		"writeEnabled": false,
		"protocol":     "feature-report/get-only",
	})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": h.version})
}

func listDeviceViews() ([]DeviceView, error) {
	all, err := hidraw.Enumerate()
	if err != nil {
		return nil, err
	}
	out := make([]DeviceView, 0, len(all))
	for _, info := range all {
		known := devices.IsKnownOD(info.VendorID, info.ProductID)
		// A known keyboard exposes several HID interfaces. Only the vendor
		// configuration collection (0xffff/2) is probed. If the descriptor
		// could not be read, keep it visible as a diagnostic candidate.
		candidate := known && (!info.DescriptorParsed || info.VendorCollection)
		if !candidate {
			continue
		}
		hints := devices.HintForPID(info.ProductID)
		if info.VendorID == devices.E75WiredVendor && info.ProductID == devices.E75WiredPID {
			hints = []string{"E75（有线，实验性）"}
		}
		out = append(out, DeviceView{DeviceInfo: info, Known: known, Candidate: candidate, Hints: hints})
	}
	return out, nil
}

func (h *Handler) listDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	views, err := listDeviceViews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"devices":      views,
		"readOnly":     true,
		"writeEnabled": false,
	})
}

func (h *Handler) snapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	node := r.URL.Query().Get("node")
	if node == "" || len(node) > 2048 || strings.ContainsRune(node, 0) {
		writeError(w, http.StatusBadRequest, "node must be the device path returned by /api/devices")
		return
	}
	views, err := listDeviceViews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var hit *DeviceView
	for i := range views {
		// The lookup is exact against the freshly enumerated allow-list. The
		// request value is never used as a filesystem path by itself.
		if views[i].Node == node {
			hit = &views[i]
			break
		}
	}
	if hit == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("no supported ROYALAXE configuration interface named %s (devices were rescanned)", node))
		return
	}

	h.probeMu.Lock()
	defer h.probeMu.Unlock()
	dev, err := hidraw.Open(hit.Node)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	defer dev.Close()
	snap := probe.ReadSnapshot(dev)
	snap.Path = hit.Node
	snap.DeviceName = hit.Name
	writeJSON(w, http.StatusOK, snap)
}

// IsNotFound helps tests and callers distinguish a lost device from a HID
// read failure without interpreting an error string.
func IsNotFound(err error) bool { return errors.Is(err, errNotFound) }

var errNotFound = errors.New("device not found")
