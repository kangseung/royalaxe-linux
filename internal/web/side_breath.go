package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/kangseung/royalaxe-linux/internal/control"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/probe"
)

// setSideBreath is the narrow XL98 side-light Breath branch. It uses the
// hardware-validated fixed speed 2 rather than claiming arbitrary speeds.
func (h *Handler) setSideBreath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !h.allowWrites {
		writeError(w, http.StatusForbidden, "writes are disabled; serve --allow-experimental-writes is required")
		return
	}
	if r.Header.Get("X-Royalaxe-Write") != "confirm" {
		writeError(w, http.StatusForbidden, "missing write confirmation header")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		writeError(w, http.StatusForbidden, "cross-origin writes are not allowed")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		Node       string `json:"node"`
		Color      string `json:"color"`
		Brightness *int   `json:"brightness"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Color == "" {
		writeError(w, http.StatusBadRequest, "body must be {\"node\":\"...\",\"color\":\"RRGGBB\"}")
		return
	}
	if req.Node == "" || len(req.Node) > 2048 || strings.ContainsRune(req.Node, 0) {
		writeError(w, http.StatusBadRequest, "invalid node")
		return
	}
	if req.Brightness != nil && (*req.Brightness < 1 || *req.Brightness > 4) {
		writeError(w, http.StatusBadRequest, "brightness must be between 1 and 4")
		return
	}
	views, err := listDeviceViews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var hit *DeviceView
	for i := range views {
		if views[i].Node == req.Node {
			hit = &views[i]
			break
		}
	}
	if hit == nil {
		writeError(w, http.StatusNotFound, "device is not a current ROYALAXE configuration interface")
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
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		writeError(w, http.StatusConflict, "refusing to write: preflight reads failed")
		return
	}
	if !control.SideBreathSupported(before) {
		writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 side-light Breath is validated")
		return
	}
	brightness := before.SideLight.Brightness
	if req.Brightness != nil {
		brightness = *req.Brightness
	}
	after, err := control.SetSideBreath(dev, &before, req.Color, brightness, 2)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}
