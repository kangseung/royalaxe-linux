package web

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func webScreenTestLibrary(name string) []byte {
	const width, height, frameCount, delay = 65, 7, 1, 100
	var out bytes.Buffer
	var hdr [24]byte
	binary.LittleEndian.PutUint32(hdr[0:], 0x66668888)
	binary.LittleEndian.PutUint32(hdr[4:], 0x5ccd06)
	binary.LittleEndian.PutUint16(hdr[8:], width)
	binary.LittleEndian.PutUint16(hdr[10:], height)
	binary.LittleEndian.PutUint32(hdr[12:], frameCount)
	binary.LittleEndian.PutUint32(hdr[16:], delay)
	u := utf16.Encode([]rune(name))
	binary.LittleEndian.PutUint32(hdr[20:], uint32((len(u)+1)*2))
	out.Write(hdr[:])
	for _, v := range u {
		_ = binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write([]byte{0, 0})
	for p := 0; p < width*height; p++ {
		out.Write([]byte{byte(p), byte(p * 3), byte(p * 7), 0})
	}
	return out.Bytes()
}

func TestScreenLibraryReportsMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.scr")
	rr := httptest.NewRecorder()
	NewWithOptions("test", Options{ScreenLibrary: missing}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/screen/library", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["available"] != false || got["error"] == "" {
		t.Fatalf("missing library response = %#v", got)
	}
}

func TestScreenLibraryReturnsRowMajorFrames(t *testing.T) {
	p := filepath.Join(t.TempDir(), "PresetScrWork.scr")
	if err := os.WriteFile(p, webScreenTestLibrary("BK"), 0o600); err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	NewWithOptions("test", Options{ScreenLibrary: p}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/screen/library", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
	var got struct {
		Available      bool `json:"available"`
		WriteEnabled   bool `json:"writeEnabled"`
		AnimationCount int  `json:"animationCount"`
		Animations     []struct {
			Name         string `json:"name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			FrameCount   int    `json:"frameCount"`
			FrameDelayMS int    `json:"frameDelayMs"`
			FramesBase64 string `json:"framesBase64"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Available || got.WriteEnabled || got.AnimationCount != 1 || len(got.Animations) != 1 {
		t.Fatalf("library response = %#v", got)
	}
	a := got.Animations[0]
	if a.Name != "BK" || a.Width != 65 || a.Height != 7 || a.FrameCount != 1 || a.FrameDelayMS != 100 {
		t.Fatalf("animation = %#v", a)
	}
	frames, err := base64.StdEncoding.DecodeString(a.FramesBase64)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 65*7*3 {
		t.Fatalf("decoded frames = %d bytes", len(frames))
	}
	if frames[0] != 0 || frames[1] != 0 || frames[2] != 0 {
		t.Fatalf("first row-major pixel = % X", frames[:3])
	}
	if frames[3] != 1 || frames[4] != 3 || frames[5] != 7 {
		t.Fatalf("second row-major pixel = % X", frames[3:6])
	}
}

func TestScreenImportRequiresHeaderValidatesAndWrites(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "screen", "PresetScrWork.scr")
	valid := webScreenTestLibrary("BK")
	post := func(body []byte, withHeader bool, contentType string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/screen/import", bytes.NewReader(body))
		if withHeader {
			req.Header.Set("X-Royalaxe-Import", "confirm")
		}
		req.Header.Set("Content-Type", contentType)
		NewWithOptions("test", Options{ScreenLibrary: dest}).ServeHTTP(rr, req)
		return rr
	}
	if rr := post(valid, false, "application/octet-stream"); rr.Code != http.StatusForbidden {
		t.Fatalf("missing header status = %d", rr.Code)
	}
	if rr := post(valid, true, "application/json"); rr.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("wrong content type status = %d", rr.Code)
	}
	if rr := post([]byte("not a preset library"), true, "application/octet-stream"); rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d, body=%s", rr.Code, rr.Body.String())
	}
	rr := post(valid, true, "application/octet-stream")
	if rr.Code != http.StatusOK {
		t.Fatalf("import status = %d: %s", rr.Code, rr.Body.String())
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("import did not write destination: %v", err)
	}
	// The read endpoint sees the imported library.
	rr = httptest.NewRecorder()
	NewWithOptions("test", Options{ScreenLibrary: dest}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/screen/library", nil))
	if !strings.Contains(rr.Body.String(), `"available":true`) {
		t.Fatalf("library after import = %s", rr.Body.String())
	}
}

func TestScreenWritersAreDisabledByDefault(t *testing.T) {
	for _, path := range []string{"/api/screen/apply", "/api/screen/animation"} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"node":"x","index":0,"on":true}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Royalaxe-Write", "confirm")
		New("test").ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("%s status = %d, want 403 without allow-writes", path, rr.Code)
		}
	}
}

func TestScreenWritersRequireConfirmationHeader(t *testing.T) {
	for _, path := range []string{"/api/screen/apply", "/api/screen/animation"} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"node":"x","index":0,"on":true}`))
		req.Header.Set("Content-Type", "application/json")
		NewWithOptions("test", Options{AllowWrites: true}).ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("%s status = %d, want 403 without confirmation header", path, rr.Code)
		}
	}
}

func TestScreenApplyRejectsBadIndexBeforeTouchingDevice(t *testing.T) {
	p := filepath.Join(t.TempDir(), "PresetScrWork.scr")
	if err := os.WriteFile(p, webScreenTestLibrary("BK"), 0o600); err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/screen/apply", strings.NewReader(`{"node":"not-a-device","index":99}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Royalaxe-Write", "confirm")
	NewWithOptions("test", Options{AllowWrites: true, ScreenLibrary: p}).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for out-of-range preset index: %s", rr.Code, rr.Body.String())
	}
}
