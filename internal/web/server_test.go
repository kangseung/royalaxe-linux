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

func TestSnapshotRejectsInvalidNode(t *testing.T) {
	for _, path := range []string{
		"/api/snapshot",
		"/api/snapshot?node=../../etc/passwd",
		"/api/snapshot?node=hidraw0%00",
	} {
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
		"/":                 "ROYALAXE Linux",
		"/assets/app.js":    "requestSeq",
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
