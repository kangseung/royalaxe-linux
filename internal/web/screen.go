package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/control"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/screen"
)

// screenLibraryPath returns the configured or per-user PresetScrWork.scr
// path. The dashboard never accepts a path from a browser request.
func (h *Handler) screenLibraryPath() (string, error) {
	if h.screenLibrary != "" {
		return filepath.Abs(h.screenLibrary)
	}
	return screen.DefaultLibraryPath()
}

type screenAnimationView struct {
	Index        int    `json:"index"`
	Name         string `json:"name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FrameCount   int    `json:"frameCount"`
	FrameDelayMS int    `json:"frameDelayMs"`
	FramesBase64 string `json:"framesBase64"`
}

// screenLibraryInfo exposes the user-supplied preset library for the
// dashboard. Frames are returned as row-major RGB24 concatenated and
// base64-encoded; the upload code contains the separate column-major wire
// ordering used by the official HUB.
func (h *Handler) screenLibraryInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	path, err := h.screenLibraryPath()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"available": false, "writeEnabled": h.allowWrites,
			"error": "无法确定素材库目录：" + err.Error(),
		})
		return
	}
	lib, err := screen.LoadLibrary(path)
	if err != nil {
		msg := "未找到素材库文件。请先导入官方 Windows HUB 的 PresetScrWork.scr。"
		if !errors.Is(err, os.ErrNotExist) {
			msg = "素材库文件无效：" + err.Error()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"available": false, "libraryPath": path, "writeEnabled": h.allowWrites, "error": msg,
		})
		return
	}
	animations := make([]screenAnimationView, 0, len(lib.Animations))
	for i := range lib.Animations {
		a := &lib.Animations[i]
		animations = append(animations, screenAnimationView{
			Index: a.Index, Name: a.Name, Width: a.Width, Height: a.Height,
			FrameCount: a.FrameCount, FrameDelayMS: a.FrameDelayMS,
			FramesBase64: a.PreviewBase64(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "libraryPath": path, "animationCount": len(animations),
		"animations": animations, "writeEnabled": h.allowWrites,
		"validatedScreenVersion": screen.ValidatedScreenVersion,
	})
}

// screenImport receives a user-supplied PresetScrWork.scr from the dashboard.
// It is not a keyboard write and does not require allow-writes, but it is a
// same-origin binary POST with a non-simple confirmation header. The body is
// fully validated as a library before the destination is atomically replaced.
func (h *Handler) screenImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		writeError(w, http.StatusForbidden, "cross-origin imports are not allowed")
		return
	}
	if r.Header.Get("X-Royalaxe-Import") != "confirm" {
		writeError(w, http.StatusForbidden, "missing import confirmation header")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/octet-stream") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/octet-stream")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, screen.MaxLibraryBytes+1)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "PresetScrWork.scr is larger than the import limit")
			return
		}
		writeError(w, http.StatusBadRequest, "could not read the uploaded library")
		return
	}
	if len(data) > screen.MaxLibraryBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "PresetScrWork.scr is larger than the import limit")
		return
	}
	path, err := h.screenLibraryPath()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	written, lib, err := screen.WriteLibraryFile(data, path)
	if err != nil {
		writeError(w, http.StatusBadRequest, "不是可用的 PresetScrWork.scr："+err.Error())
		return
	}
	total := 0
	for i := range lib.Animations {
		total += lib.Animations[i].FrameCount
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "libraryPath": written, "animationCount": len(lib.Animations), "frameCount": total,
	})
}

func (h *Handler) screenApply(w http.ResponseWriter, r *http.Request) {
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
		Node  string `json:"node"`
		Index *int   `json:"index"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Index == nil {
		writeError(w, http.StatusBadRequest, "body must be {\"node\":\"...\",\"index\":0..N}")
		return
	}
	if req.Node == "" || len(req.Node) > 2048 || strings.ContainsRune(req.Node, 0) {
		writeError(w, http.StatusBadRequest, "invalid node")
		return
	}
	libraryPath, err := h.screenLibraryPath()
	if err != nil {
		writeError(w, http.StatusConflict, "screen library path unavailable: "+err.Error())
		return
	}
	lib, err := screen.LoadLibrary(libraryPath)
	if err != nil {
		writeError(w, http.StatusConflict, "screen library unavailable; import PresetScrWork.scr first: "+err.Error())
		return
	}
	if *req.Index < 0 || *req.Index >= len(lib.Animations) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("screen preset index %d is outside 0..%d", *req.Index, len(lib.Animations)-1))
		return
	}
	anim := &lib.Animations[*req.Index]
	if _, err := screen.ReadyRequest(anim); err != nil {
		writeError(w, http.StatusConflict, "refusing screen write: "+err.Error())
		return
	}
	hit, status, msg := findDeviceViewForRequest(req.Node)
	if status != 0 {
		writeError(w, status, msg)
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
		writeError(w, http.StatusConflict, "refusing screen write: preflight reads failed")
		return
	}
	version, err := screen.RequireValidatedDevice(dev, before)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	result, err := screen.UploadAnimation(dev, anim, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	after := probe.ReadSnapshot(dev)
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot": after, "upload": result, "screenVersion": version,
		"animationMode": screen.IsAnimationMode(after),
	})
}

func (h *Handler) screenAnimation(w http.ResponseWriter, r *http.Request) {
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
		Node string `json:"node"`
		On   *bool  `json:"on"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.On == nil {
		writeError(w, http.StatusBadRequest, "body must be {\"node\":\"...\",\"on\":true|false}")
		return
	}
	if req.Node == "" || len(req.Node) > 2048 || strings.ContainsRune(req.Node, 0) {
		writeError(w, http.StatusBadRequest, "invalid node")
		return
	}
	hit, status, msg := findDeviceViewForRequest(req.Node)
	if status != 0 {
		writeError(w, status, msg)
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
		writeError(w, http.StatusConflict, "refusing screen write: preflight reads failed")
		return
	}
	if _, err := screen.RequireValidatedDevice(dev, before); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	already := screen.IsAnimationMode(before)
	if !*req.On {
		already = screen.IsClockMode(before)
	}
	if !already {
		if *req.On {
			err = screen.SetAnimationMode(dev, true)
		} else {
			err = screen.SetClockMode(dev, time.Now())
		}
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		time.Sleep(screen.PostModeSilence)
	}
	after := probe.ReadSnapshot(dev)
	after.Path, after.DeviceName = hit.Node, hit.Name
	control.AddCapabilities(&after)
	ok := screen.IsAnimationMode(after)
	if !*req.On {
		ok = screen.IsClockMode(after)
	}
	if !ok {
		writeError(w, http.StatusBadGateway, "screen mode readback did not match the requested state")
		return
	}
	writeJSON(w, http.StatusOK, after)
}

// findDeviceViewForRequest looks up a current device node without accepting a
// caller-invented path. The returned HTTP status is zero on success.
func findDeviceViewForRequest(node string) (*DeviceView, int, string) {
	views, err := listDeviceViews()
	if err != nil {
		return nil, http.StatusInternalServerError, err.Error()
	}
	for i := range views {
		if views[i].Node == node {
			return &views[i], 0, ""
		}
	}
	return nil, http.StatusNotFound, "device is not a current ROYALAXE configuration interface"
}
