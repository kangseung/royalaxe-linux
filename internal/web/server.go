// Package web serves the embedded dashboard and its local JSON API. Reads and
// library import/preview are always available; validated light and screen
// writers are opt-in and guarded per request.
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

	"github.com/kangseung/royalaxe-linux/internal/control"
	"github.com/kangseung/royalaxe-linux/internal/devices"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/keymap"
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
	version       string
	mux           *http.ServeMux
	probeMu       sync.Mutex
	allowWrites   bool
	screenLibrary string
	requestQuit   func()
}

type Options struct {
	// AllowWrites enables the individually validated light and screen write
	// routes; reads and device probes never send a SET command.
	AllowWrites bool
	// ScreenLibrary optionally overrides the per-user PresetScrWork.scr path
	// used by the screen library and apply endpoints. The file remains user
	// supplied and is never embedded or downloaded by the server.
	ScreenLibrary string
	// Quit, when set by the desktop launcher, stops the local HTTP server.
	// Without it the quit endpoint is unavailable instead of pretending to
	// close something the handler does not own.
	Quit func()
}

func New(version string) http.Handler { return NewWithOptions(version, Options{}) }

func NewWithOptions(version string, opts Options) http.Handler {
	h := &Handler{version: version, mux: http.NewServeMux(), allowWrites: opts.AllowWrites, screenLibrary: opts.ScreenLibrary, requestQuit: opts.Quit}
	sub, _ := fs.Sub(assets, "assets")
	h.mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(sub))))
	h.mux.HandleFunc("/", h.index)
	h.mux.HandleFunc("/api/info", h.info)
	h.mux.HandleFunc("/api/devices", h.listDevices)
	h.mux.HandleFunc("/api/snapshot", h.snapshot)
	h.mux.HandleFunc("/api/keymap", h.keymapReport)
	h.mux.HandleFunc("/api/light/brightness", h.setBrightness)
	h.mux.HandleFunc("/api/light/speed", h.setSpeed)
	h.mux.HandleFunc("/api/light/solid", h.setSolid)
	h.mux.HandleFunc("/api/light/breath", h.setBreath)
	h.mux.HandleFunc("/api/light/side-solid", h.setSideSolid)
	h.mux.HandleFunc("/api/light/side-breath", h.setSideBreath)
	h.mux.HandleFunc("/api/screen/library", h.screenLibraryInfo)
	h.mux.HandleFunc("/api/screen/import", h.screenImport)
	h.mux.HandleFunc("/api/screen/apply", h.screenApply)
	h.mux.HandleFunc("/api/screen/animation", h.screenAnimation)
	h.mux.HandleFunc("/api/quit", h.quitServer)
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
		"name":               "ROYALAXE Linux",
		"version":            h.version,
		"mode":               mode(h.allowWrites),
		"writeEnabled":       h.allowWrites,
		"screenWriteEnabled": h.allowWrites,
		"protocol":           protocolName(h.allowWrites),
	})
}

func mode(writes bool) string {
	if writes {
		return "read-and-validated-write"
	}
	return "read-only"
}

func protocolName(writes bool) string {
	if writes {
		return "feature-report/get+validated-light-and-screen-writes"
	}
	return "feature-report/get-only"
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
		// configuration collection (0xffff/2) is probed.
		candidate := known && info.DescriptorParsed && info.VendorCollection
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
		"readOnly":     !h.allowWrites,
		"writeEnabled": h.allowWrites,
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
	control.AddCapabilities(&snap)
	writeJSON(w, http.StatusOK, snap)
}

func (h *Handler) keymapReport(w http.ResponseWriter, r *http.Request) {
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
		if views[i].Node == node {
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
	snap := probe.ReadSnapshot(dev)
	profile, modelID := 0, 0
	if snap.Profile != nil {
		profile = *snap.Profile
	}
	if snap.ModelID != nil {
		modelID = *snap.ModelID
	}
	var firmware uint16
	if snap.Firmware != nil {
		firmware = *snap.Firmware
	}
	matrix, err := keymap.ReadMatrix(dev, profile)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, keymap.BuildReport(matrix, profile, modelID, firmware))
}

// setBrightness accepts one validated main- or side-light brightness field
// and refuses all other shapes.
func (h *Handler) setBrightness(w http.ResponseWriter, r *http.Request) {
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
		Brightness *int   `json:"brightness"`
		Target     string `json:"target"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Brightness == nil {
		writeError(w, http.StatusBadRequest, "body must be {\"node\":\"...\",\"brightness\":0..4}")
		return
	}
	if req.Node == "" || len(req.Node) > 2048 || strings.ContainsRune(req.Node, 0) {
		writeError(w, http.StatusBadRequest, "invalid node")
		return
	}
	if *req.Brightness < 0 || *req.Brightness > 4 {
		writeError(w, http.StatusBadRequest, "brightness must be between 0 and 4")
		return
	}
	if req.Target == "" {
		req.Target = "main"
	}
	if req.Target != "main" && req.Target != "side" {
		writeError(w, http.StatusBadRequest, "target must be main or side")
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
	var after probe.Snapshot
	if req.Target == "main" {
		if !control.MainBrightnessSupported(before) {
			writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 main-light brightness is validated")
			return
		}
		after, err = control.SetMainBrightness(dev, &before, *req.Brightness)
	} else {
		if !control.SideBrightnessSupported(before) {
			writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 side-light brightness is validated")
			return
		}
		after, err = control.SetSideBrightness(dev, &before, *req.Brightness)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}

// setSpeed is the only other mutating endpoint: main-light speed on the
// validated XL98 firmware. It keeps all other fields from the pre-write state.
func (h *Handler) setSpeed(w http.ResponseWriter, r *http.Request) {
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
		Node   string `json:"node"`
		Speed  *int   `json:"speed"`
		Target string `json:"target"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Speed == nil {
		writeError(w, http.StatusBadRequest, "body must be {\"node\":\"...\",\"speed\":0..4}")
		return
	}
	if req.Node == "" || len(req.Node) > 2048 || strings.ContainsRune(req.Node, 0) {
		writeError(w, http.StatusBadRequest, "invalid node")
		return
	}
	if *req.Speed < 0 || *req.Speed > 4 {
		writeError(w, http.StatusBadRequest, "speed must be between 0 and 4")
		return
	}
	if req.Target == "" {
		req.Target = "main"
	}
	if req.Target != "main" && req.Target != "side" {
		writeError(w, http.StatusBadRequest, "target must be main or side")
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
	var after probe.Snapshot
	if req.Target == "main" {
		if !control.MainSpeedSupported(before) {
			writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 main-light speed is validated")
			return
		}
		after, err = control.SetMainSpeed(dev, &before, *req.Speed)
	} else {
		if !control.SideSpeedSupported(before) {
			writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 side-light speed is validated")
			return
		}
		after, err = control.SetSideSpeed(dev, &before, *req.Speed)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) setSolid(w http.ResponseWriter, r *http.Request) {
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
	if req.Brightness != nil && (*req.Brightness < 0 || *req.Brightness > 4) {
		writeError(w, http.StatusBadRequest, "brightness must be between 0 and 4")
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
	if !control.MainAlwaysOnSupported(before) {
		writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 main-light AlwaysOn is validated")
		return
	}
	brightness := before.MainLight.Brightness
	if req.Brightness != nil {
		brightness = *req.Brightness
	}
	after, err := control.SetMainAlwaysOn(dev, &before, req.Color, brightness)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}

func (h *Handler) setBreath(w http.ResponseWriter, r *http.Request) {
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
		Speed      *int   `json:"speed"`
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
	if req.Brightness != nil && (*req.Brightness < 0 || *req.Brightness > 4) {
		writeError(w, http.StatusBadRequest, "brightness must be between 0 and 4")
		return
	}
	if req.Speed != nil && (*req.Speed < 0 || *req.Speed > 4) {
		writeError(w, http.StatusBadRequest, "speed must be between 0 and 4")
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
	if !control.MainBreathSupported(before) {
		writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 main-light Breath is validated")
		return
	}
	if req.Speed != nil && before.MainLight.Mode != 2 {
		writeError(w, http.StatusConflict, "speed can only be set while already in Breath; omit speed to switch, then use /api/light/speed")
		return
	}
	brightness := before.MainLight.Brightness
	if req.Brightness != nil {
		brightness = *req.Brightness
	}
	speed := before.MainLight.Speed
	if req.Speed != nil {
		speed = *req.Speed
	}
	after, err := control.SetMainBreath(dev, &before, req.Color, brightness, speed)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}

// IsNotFound helps tests and callers distinguish a lost device from a HID
// read failure without interpreting an error string.
func IsNotFound(err error) bool { return errors.Is(err, errNotFound) }

var errNotFound = errors.New("device not found")

func (h *Handler) setSideSolid(w http.ResponseWriter, r *http.Request) {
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
	if req.Brightness != nil && (*req.Brightness < 0 || *req.Brightness > 4) {
		writeError(w, http.StatusBadRequest, "brightness must be between 0 and 4")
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
	if !control.SideAlwaysOnSupported(before) {
		writeError(w, http.StatusConflict, "refusing to write: only XL98 firmware 0x0113 side-light AlwaysOn is validated")
		return
	}
	brightness := before.SideLight.Brightness
	if req.Brightness != nil {
		brightness = *req.Brightness
	}
	after, err := control.SetSideAlwaysOn(dev, &before, req.Color, brightness)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, after)
}
