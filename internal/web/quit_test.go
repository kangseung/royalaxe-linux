package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQuitEndpointRequiresPostOriginAndConfirmation(t *testing.T) {
	called := 0
	handler := NewWithOptions("test", Options{Quit: func() { called++ }})

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/quit", nil))
	if rr.Code != http.StatusMethodNotAllowed || called != 0 {
		t.Fatalf("GET status=%d called=%d", rr.Code, called)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/quit", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || called != 0 {
		t.Fatalf("missing header status=%d called=%d", rr.Code, called)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/quit", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Quit", "confirm")
	req.Header.Set("Origin", "http://evil.invalid")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || called != 0 {
		t.Fatalf("cross-origin status=%d called=%d", rr.Code, called)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/quit", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Quit", "confirm")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || called != 1 {
		t.Fatalf("confirmed status=%d called=%d", rr.Code, called)
	}
}

func TestQuitEndpointIsUnavailableWithoutLauncherCallback(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/quit", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Quit", "confirm")
	rr := httptest.NewRecorder()
	New("test").ServeHTTP(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rr.Code)
	}
}
