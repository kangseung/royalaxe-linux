package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInfoReportsReadOnly(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	New("test-version").ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["writeEnabled"] != false || got["mode"] != "read-only" || got["version"] != "test-version" {
		t.Fatalf("unexpected info: %#v", got)
	}
}

func TestWriteEndpointIsDisabledByDefault(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/light/brightness", strings.NewReader(`{"node":"x","brightness":3}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Write", "confirm")
	New("test").ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without allow-writes", rr.Code)
	}
}

func TestWriteEndpointRequiresConfirmationHeader(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/light/brightness", strings.NewReader(`{"node":"x","brightness":3}`))
	req.Header.Set("Content-Type", "application/json")
	NewWithOptions("test", Options{AllowWrites: true}).ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without confirmation header", rr.Code)
	}
}

func TestSpeedEndpointIsDisabledByDefault(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/light/speed", strings.NewReader(`{"node":"x","speed":3}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Write", "confirm")
	New("test").ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without allow-writes", rr.Code)
	}
}

func TestInfoReflectsOptInWrites(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	NewWithOptions("test", Options{AllowWrites: true}).ServeHTTP(rr, req)
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["writeEnabled"] != true || got["mode"] != "read-and-validated-write" {
		t.Fatalf("unexpected info: %#v", got)
	}
}

func TestSnapshotRejectsEmptyNode(t *testing.T) {
	for _, path := range []string{"/api/snapshot", "/api/snapshot?node="} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		New("test").ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", path, rr.Code)
		}
	}
}

func TestEmbeddedDashboardAssets(t *testing.T) {
	for path, want := range map[string]string{
		"/":                 "id=\"quit-client\"",
		"/assets/app.js":    "quitDesktopClient",
		"/assets/style.css": "--accent",
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		New("test").ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), want) {
			t.Errorf("%s: status %d, missing %q", path, rr.Code, want)
		}
	}
}
