package screen

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func testAnimation(name string, width, height, frames, delay int) *Animation {
	a := &Animation{Name: name, Width: width, Height: height, FrameCount: frames, FrameDelayMS: delay}
	for f := 0; f < frames; f++ {
		pix := make([]byte, width*height*3)
		for p := 0; p < width*height; p++ {
			pix[p*3] = byte((p + f*7) & 0xff)
			pix[p*3+1] = byte((p*3 + f*11) & 0xff)
			pix[p*3+2] = byte((p*5 + f*13) & 0xff)
		}
		a.Frames = append(a.Frames, Frame{Pixels: pix})
	}
	return a
}

// buildLibraryBytes encodes animations in the PresetScrWork.scr layout. The
// fourth pixel byte deliberately differs from zero so tests prove it is
// dropped rather than sent as RGB.
func buildLibraryBytes(t *testing.T, animations ...*Animation) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, a := range animations {
		u := utf16.Encode([]rune(a.Name))
		nameBytes := (len(u) + 1) * 2
		var hdr [24]byte
		binary.LittleEndian.PutUint32(hdr[0:], libraryMagic)
		binary.LittleEndian.PutUint32(hdr[4:], uint32(0x5ccd06))
		binary.LittleEndian.PutUint16(hdr[8:], uint16(a.Width))
		binary.LittleEndian.PutUint16(hdr[10:], uint16(a.Height))
		binary.LittleEndian.PutUint32(hdr[12:], uint32(a.FrameCount))
		binary.LittleEndian.PutUint32(hdr[16:], uint32(a.FrameDelayMS))
		binary.LittleEndian.PutUint32(hdr[20:], uint32(nameBytes))
		out.Write(hdr[:])
		for _, v := range u {
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], v)
			out.Write(b[:])
		}
		out.Write([]byte{0, 0})
		for _, f := range a.Frames {
			for p := 0; p < a.Width*a.Height; p++ {
				out.Write(f.Pixels[p*3 : p*3+3])
				out.WriteByte(0xee)
			}
		}
	}
	return out.Bytes()
}

func TestParseLibraryRoundTrip(t *testing.T) {
	a := testAnimation("BK", 65, 7, 4, 100)
	b := testAnimation("御斧", 65, 7, 2, 80)
	lib, err := ParseLibrary(buildLibraryBytes(t, a, b))
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Animations) != 2 {
		t.Fatalf("animations = %d", len(lib.Animations))
	}
	if got := lib.Animations[0]; got.Name != "BK" || got.Index != 0 || got.FrameCount != 4 || got.FrameDelayMS != 100 {
		t.Fatalf("animation 0 = %#v", got)
	}
	if got := lib.Animations[1]; got.Name != "御斧" || got.Index != 1 {
		t.Fatalf("animation 1 = %#v", got)
	}
	if !bytes.Equal(lib.Animations[0].Frames[2].Pixels, a.Frames[2].Pixels) {
		t.Fatal("RGB frame data changed while dropping the fourth byte")
	}
	if len(lib.Animations[0].Frames[0].Pixels) != 65*7*3 {
		t.Fatal("wrong RGB24 length")
	}
	if b64 := lib.Animations[0].PreviewBase64(); b64 == "" {
		t.Fatal("empty preview")
	}
}

func TestParseLibraryRejectsCorruptFiles(t *testing.T) {
	good := buildLibraryBytes(t, testAnimation("BK", 65, 7, 4, 100))
	cases := map[string][]byte{
		"empty":        nil,
		"short header": good[:20],
		"bad magic": func() []byte {
			b := append([]byte(nil), good...)
			b[0] ^= 0xff
			return b
		}(),
		"truncated pixels": good[:len(good)-1],
	}
	for name, data := range cases {
		if _, err := ParseLibrary(data); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestFindByNameAndIndex(t *testing.T) {
	lib, err := ParseLibrary(buildLibraryBytes(t, testAnimation("BK", 65, 7, 1, 100), testAnimation("Laser", 65, 7, 1, 100)))
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{"BK": 0, "Laser": 1, "1": 1} {
		if got, err := lib.Find(query); err != nil || got != want {
			t.Errorf("Find(%q) = %d, %v; want %d", query, got, err, want)
		}
	}
	if _, err := lib.Find("Nope"); err == nil || !strings.Contains(err.Error(), "no animation") {
		t.Errorf("unknown Find error = %v", err)
	}
}

func TestWriteAndImportLibraryFile(t *testing.T) {
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "from-official-hub.scr")
	data := buildLibraryBytes(t, testAnimation("BK", 65, 7, 1, 100))
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "nested", "PresetScrWork.scr")
	gotPath, lib, err := ImportLibrary(src, dest)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != dest || len(lib.Animations) != 1 {
		t.Fatalf("ImportLibrary = %q, %d animations", gotPath, len(lib.Animations))
	}
	written, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(written, data) {
		t.Fatal("import did not preserve the validated bytes")
	}
	// Invalid data must not replace a previously-imported valid file.
	invalid := append([]byte(nil), data...)
	invalid[0] = 0
	if _, _, err := WriteLibraryFile(invalid, dest); err == nil {
		t.Fatal("invalid library overwrote accepted file")
	}
	if again, err := os.ReadFile(dest); err != nil || !bytes.Equal(again, data) {
		t.Fatal("invalid import changed the destination")
	}
}

func TestDefaultLibraryPathHasOfficialFilename(t *testing.T) {
	p, err := DefaultLibraryPath()
	if err != nil {
		t.Skip(err)
	}
	if filepath.Base(p) != PresetFileName || !strings.Contains(p, "royalaxe") {
		t.Fatalf("default path = %q", p)
	}
}

// TestOfficialPresetLibraryWhenSupplied runs only when a developer points at
// a real copy of the vendor's PresetScrWork.scr. The asset stays outside the
// repository; the counts below are facts recorded from the XL98 v1.0.5 file.
func TestOfficialPresetLibraryWhenSupplied(t *testing.T) {
	path := os.Getenv("ROYALAXE_SCREEN_LIBRARY")
	if path == "" {
		t.Skip("set ROYALAXE_SCREEN_LIBRARY to a user-supplied PresetScrWork.scr")
	}
	lib, err := LoadLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Animations) != 56 {
		t.Fatalf("animations = %d, want 56", len(lib.Animations))
	}
	total := 0
	for _, a := range lib.Animations {
		total += a.FrameCount
		if a.Width != 65 || a.Height != 7 || a.FrameDelayMS != 100 {
			t.Fatalf("unexpected geometry for %q: %dx%d @ %dms", a.Name, a.Width, a.Height, a.FrameDelayMS)
		}
		if a.FrameCount < 1 || a.FrameCount > 100 {
			t.Fatalf("unexpected frame count for %q: %d", a.Name, a.FrameCount)
		}
	}
	if total != 967 {
		t.Fatalf("total frames = %d, want 967", total)
	}
}
