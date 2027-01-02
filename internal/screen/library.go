// Package screen decodes the XL98 screen preset library and implements the
// screen-write protocol that was verified on the official Windows HUB.
//
// The library file itself is vendor data. This package only parses a file
// supplied by the user; it does not contain or redistribute any preset.
package screen

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

const (
	// PresetFileName is the name the official Windows HUB uses for its
	// XL98 preset-screen library.
	PresetFileName = "PresetScrWork.scr"

	libraryMagic uint32 = 0x66668888
	// MaxLibraryBytes bounds dashboard imports and file reads. The official
	// XL98 PresetScrWork.scr is about 1.7 MiB.
	MaxLibraryBytes  = 32 << 20
	maxNameBytes     = 1024
	maxFramesPerAnim = 200
	maxDimension     = 512
)

// Frame is one screen frame. Pixels is width*height*3 row-major RGB bytes, the
// order used for thumbnails and by the .scr file. The official HUB sends the
// same pixels in column-major order (top to bottom for each column); ScreenBlock
// performs that transform. The .scr stores four bytes per pixel (R,G,B,0); the
// unused fourth byte is dropped.
type Frame struct {
	Pixels []byte
	wire   []byte // lazily built column-major RGB used by the upload wire format
}

// Animation is one entry in PresetScrWork.scr.
type Animation struct {
	Index        int
	Name         string
	Width        int
	Height       int
	FrameCount   int
	FrameDelayMS int
	Frames       []Frame
	// Preview is a small convenience for the dashboard/JSON API: all frames
	// concatenated as RGB24 bytes, base64-encoded. It is filled lazily by
	// PreviewBase64.
	Preview string `json:"-"`
}

// Library is a decoded PresetScrWork.scr.
type Library struct {
	Animations []Animation
}

// ParseLibrary decodes the binary PresetScrWork.scr format used by the
// Windows HUB v1.0.5 for XL98. Each entry is:
//
//	uint32 magic (0x66668888), uint32 opaque, uint16 width, uint16 height,
//	uint32 frameCount, uint32 frameDelayMS, uint32 nameBytes,
//	UTF-16LE name (including a terminating NUL),
//	frameCount * width * height * 4 bytes of RGBX pixels.
//
// The official XL98 file is 65x7, 100 ms, and has 967 frames across 56
// animations. Those are facts about the supplied file, not embedded assets.
func ParseLibrary(data []byte) (*Library, error) {
	if len(data) == 0 {
		return nil, errors.New("screen library is empty")
	}
	lib := &Library{}
	offset := 0
	for offset < len(data) {
		if len(data)-offset < 24 {
			return nil, fmt.Errorf("screen library truncated at offset %d", offset)
		}
		if got := binary.LittleEndian.Uint32(data[offset:]); got != libraryMagic {
			return nil, fmt.Errorf("screen library: bad magic 0x%08X at offset %d", got, offset)
		}
		width := int(binary.LittleEndian.Uint16(data[offset+8:]))
		height := int(binary.LittleEndian.Uint16(data[offset+10:]))
		frameCount := int(binary.LittleEndian.Uint32(data[offset+12:]))
		frameDelay := int(binary.LittleEndian.Uint32(data[offset+16:]))
		nameBytes := int(binary.LittleEndian.Uint32(data[offset+20:]))
		if width <= 0 || height <= 0 || width > maxDimension || height > maxDimension {
			return nil, fmt.Errorf("screen library entry %d: invalid size %dx%d", len(lib.Animations), width, height)
		}
		if frameCount <= 0 || frameCount > maxFramesPerAnim {
			return nil, fmt.Errorf("screen library entry %d: invalid frame count %d", len(lib.Animations), frameCount)
		}
		if frameDelay <= 0 || frameDelay > 255 {
			return nil, fmt.Errorf("screen library entry %d: frame delay %d is outside 1..255", len(lib.Animations), frameDelay)
		}
		if nameBytes < 2 || nameBytes > maxNameBytes || nameBytes%2 != 0 {
			return nil, fmt.Errorf("screen library entry %d: invalid UTF-16 name length %d", len(lib.Animations), nameBytes)
		}
		nameStart := offset + 24
		if nameStart+nameBytes > len(data) {
			return nil, fmt.Errorf("screen library entry %d: name extends past end of file", len(lib.Animations))
		}
		name, err := decodeName(data[nameStart : nameStart+nameBytes])
		if err != nil {
			return nil, fmt.Errorf("screen library entry %d: %w", len(lib.Animations), err)
		}
		frameBytes := width * height * 4
		if frameBytes/4 != width*height {
			return nil, fmt.Errorf("screen library entry %d: frame size overflows", len(lib.Animations))
		}
		dataBytes := frameBytes * frameCount
		if dataBytes/frameCount != frameBytes || dataBytes < 0 {
			return nil, fmt.Errorf("screen library entry %d: pixel data size overflows", len(lib.Animations))
		}
		frameStart := nameStart + nameBytes
		if dataBytes > len(data)-frameStart {
			return nil, fmt.Errorf("screen library entry %d (%q): pixel data extends past end of file", len(lib.Animations), name)
		}
		frames := make([]Frame, frameCount)
		for i := 0; i < frameCount; i++ {
			raw := data[frameStart+i*frameBytes : frameStart+(i+1)*frameBytes]
			pixels := make([]byte, width*height*3)
			for p := 0; p < width*height; p++ {
				copy(pixels[p*3:p*3+3], raw[p*4:p*4+3])
			}
			frames[i] = Frame{Pixels: pixels}
		}
		lib.Animations = append(lib.Animations, Animation{
			Index:        len(lib.Animations),
			Name:         name,
			Width:        width,
			Height:       height,
			FrameCount:   frameCount,
			FrameDelayMS: frameDelay,
			Frames:       frames,
		})
		offset = frameStart + dataBytes
	}
	if len(lib.Animations) == 0 {
		return nil, errors.New("screen library contains no animations")
	}
	return lib, nil
}

func decodeName(raw []byte) (string, error) {
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		v := binary.LittleEndian.Uint16(raw[i:])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	if len(u) == 0 {
		return "", errors.New("empty animation name")
	}
	name := strings.TrimSpace(string(utf16.Decode(u)))
	if name == "" || !utf8ValidString(name) {
		return "", errors.New("animation name is not valid UTF-16")
	}
	return name, nil
}

func utf8ValidString(s string) bool {
	for _, r := range s {
		if r == '\uFFFD' {
			return false
		}
	}
	return true
}

// Find resolves either a zero-based index or an exact animation name. Names
// are unique in the official file; ambiguity is reported, not guessed.
func (l *Library) Find(query string) (int, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return -1, errors.New("animation name or index is required")
	}
	// A numeric query is an index first, then optionally a name if an
	// animation is really called that.
	var n int
	if _, err := fmt.Sscanf(query, "%d", &n); err == nil && fmt.Sprint(n) == query {
		if n >= 0 && n < len(l.Animations) {
			return n, nil
		}
	}
	var matches []int
	for i := range l.Animations {
		if l.Animations[i].Name == query {
			matches = append(matches, i)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return -1, fmt.Errorf("animation name %q is not unique", query)
	}
	return -1, fmt.Errorf("no animation named %q", query)
}

// PreviewBase64 returns all RGB24 frames concatenated and base64-encoded.
func (a *Animation) PreviewBase64() string {
	n := a.Width * a.Height * 3
	all := make([]byte, 0, len(a.Frames)*n)
	for i := range a.Frames {
		all = append(all, a.Frames[i].Pixels...)
	}
	return base64.StdEncoding.EncodeToString(all)
}

// wireFrame returns the column-major RGB bytes the official Windows HUB sends
// for frameIndex. The file and thumbnails are row-major; the HUB's two 0x29
// captures (BK and CubeyStare) prove the wire order is column-major: for each
// x from 0..width-1, each y from 0..height-1.
func (a *Animation) wireFrame(frameIndex int) []byte {
	f := &a.Frames[frameIndex]
	if f.wire != nil {
		return f.wire
	}
	out := make([]byte, 0, len(f.Pixels))
	for x := 0; x < a.Width; x++ {
		for y := 0; y < a.Height; y++ {
			off := (y*a.Width + x) * 3
			out = append(out, f.Pixels[off:off+3]...)
		}
	}
	f.wire = out
	return out
}

// DefaultLibraryPath is the per-user location used by `royalaxe screen
// import` and the dashboard's default. It follows the platform's config dir
// (on Linux normally ~/.config/royalaxe/screen/PresetScrWork.scr).
func DefaultLibraryPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "royalaxe", "screen", PresetFileName), nil
}

// LoadLibrary reads and parses a library without keeping the source path in
// the data model.
func LoadLibrary(path string) (*Library, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxLibraryBytes {
		return nil, fmt.Errorf("screen library is %d bytes; limit is %d", info.Size(), MaxLibraryBytes)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLibrary(data)
}

// ImportLibrary validates a user-supplied PresetScrWork.scr and atomically
// writes it to destination (or DefaultLibraryPath when destination is empty).
// It never bundles or downloads vendor data.
func ImportLibrary(source, destination string) (string, *Library, error) {
	if source == "" {
		return "", nil, errors.New("source library path is required")
	}
	if destination == "" {
		var err error
		destination, err = DefaultLibraryPath()
		if err != nil {
			return "", nil, err
		}
	}
	absDest, err := filepath.Abs(destination)
	if err != nil {
		return "", nil, err
	}
	absSource, err := filepath.Abs(source)
	if err != nil {
		return "", nil, err
	}
	if filepath.Clean(absSource) == filepath.Clean(absDest) {
		lib, err := LoadLibrary(absDest)
		if err != nil {
			return "", nil, err
		}
		return absDest, lib, nil
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", nil, err
	}
	if info.Size() > MaxLibraryBytes {
		return "", nil, fmt.Errorf("screen library is %d bytes; limit is %d", info.Size(), MaxLibraryBytes)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", nil, err
	}
	lib, err := ParseLibrary(data)
	if err != nil {
		return "", nil, err
	}

	dir := filepath.Dir(absDest)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	tmp, err := os.CreateTemp(dir, ".presets-*.tmp")
	if err != nil {
		return "", nil, err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		return "", nil, err
	}
	if err := os.Rename(tmpName, absDest); err != nil {
		return "", nil, err
	}
	cleanup = false
	return absDest, lib, nil
}

// WriteLibraryFile validates and atomically writes bytes supplied directly
// by the dashboard import endpoint.
func WriteLibraryFile(data []byte, destination string) (string, *Library, error) {
	if destination == "" {
		var err error
		destination, err = DefaultLibraryPath()
		if err != nil {
			return "", nil, err
		}
	}
	lib, err := ParseLibrary(data)
	if err != nil {
		return "", nil, err
	}
	absDest, err := filepath.Abs(destination)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absDest), 0o700); err != nil {
		return "", nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(absDest), ".presets-*.tmp")
	if err != nil {
		return "", nil, err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		return "", nil, err
	}
	if err := os.Rename(tmpName, absDest); err != nil {
		return "", nil, err
	}
	cleanup = false
	return absDest, lib, nil
}
