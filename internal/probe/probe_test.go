package probe

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

type fakeKeyboard struct {
	replies  map[byte][]byte
	order    []byte
	requests [][protocol.ReportSize]byte
}

func (f *fakeKeyboard) SendFeature(payload []byte) error {
	f.order = append(f.order, payload[0])
	var frame [protocol.ReportSize]byte
	copy(frame[:], payload)
	f.requests = append(f.requests, frame)
	return nil
}

func (f *fakeKeyboard) GetFeature() ([]byte, error) {
	cmd := f.order[len(f.order)-1]
	reply := make([]byte, protocol.ReportSize)
	reply[0] = cmd
	copy(reply[1:], f.replies[cmd])
	raw := make([]byte, protocol.FeatureSize)
	copy(raw[1:], reply)
	return raw, nil
}

func TestReadSnapshot(t *testing.T) {
	fk := &fakeKeyboard{replies: map[byte][]byte{
		protocol.CmdGetInfo:      {0xf8, 0x06}, // 1784 = E75
		protocol.CmdGetRevision:  {0x1f, 0x04}, // 0x041f
		protocol.CmdGetProfile:   {1},
		protocol.CmdGetBattery:   {87, 1},
		protocol.CmdGetReport:    {0, 1},          // 1000 Hz
		protocol.CmdGetKBOption:  {0, 0x49, 1, 2}, // Win lock + swap WASD + power-saving
		protocol.CmdGetLEDParam:  {4, 1, 3, 0x14, 0xff, 0x80, 0x00},
		protocol.CmdGetSLEDParam: {1, 4, 2, 0x07, 0x00, 0x80, 0xff},
	}}
	s := ReadSnapshot(fk)
	if s.ModelID == nil || *s.ModelID != 1784 || s.Model != "E75" {
		t.Fatalf("model not identified: %#v", s)
	}
	if s.Firmware == nil || *s.Firmware != 0x041f || s.FirmwareHex != "0x041F" {
		t.Fatalf("firmware: %#v", s.Firmware)
	}
	if s.Profile == nil || *s.Profile != 1 || s.ReportRate == nil || *s.ReportRate != 1000 {
		t.Fatalf("profile/rate: %#v %#v", s.Profile, s.ReportRate)
	}
	if s.Battery == nil || s.Battery.Percent != 87 || s.Battery.Charging != 1 {
		t.Fatalf("battery: %#v", s.Battery)
	}
	if s.Options == nil || !s.Options.LockWindows || !s.Options.SwapWASD || s.Options.LightOff || !s.Options.FnLayout || s.Options.PowerSaving != 2 {
		t.Fatalf("options: %#v", s.Options)
	}
	if s.MainLight == nil || s.MainLight.ModeName != "波浪" || s.MainLight.Speed != 3 || s.MainLight.RGB != "#FF8000" {
		t.Fatalf("main light: %#v", s.MainLight)
	}
	if s.SideLight == nil || s.SideLight.RGB != "#0080FF" || s.SideLight.Brightness != 2 {
		t.Fatalf("side light: %#v", s.SideLight)
	}
	if len(s.Errors) != 0 || !s.ReadOnly {
		t.Fatalf("unexpected errors/readOnly: %#v", s)
	}
	wantOrder := []byte{0x8f, 0x80, 0x85, 0x83, 0x84, 0x86, 0x87, 0x88, 0xab}
	if string(fk.order) != string(wantOrder) {
		t.Fatalf("query order = %x, want %x", fk.order, wantOrder)
	}
	// GET_REPORT and GET_KBOPTION take the current profile; the two light
	// getters do not take a profile in byte 1.
	wantProfiles := []byte{0, 0, 0, 0, 1, 1, 0, 0, 0}
	for i, frame := range fk.requests {
		if frame[1] != wantProfiles[i] {
			t.Errorf("request %d (0x%02x) profile byte = %d, want %d", i, frame[0], frame[1], wantProfiles[i])
		}
	}
}

// TestReadSnapshotRealXL98Capture replays the unmodified feature-report
// replies captured from a real XL98 over USB on 2027-01-02 (firmware 0x0113).
// The fixture contains no device path, serial number or user data.
func TestReadSnapshotRealXL98Capture(t *testing.T) {
	body, err := os.ReadFile("testdata/xl98-usb-0x0113.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		RawResponses map[string]string `json:"rawResponses"`
	}
	if err := json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	replies := make(map[byte][]byte, len(fixture.RawResponses))
	for _, text := range fixture.RawResponses {
		raw, err := hex.DecodeString(text)
		if err != nil {
			t.Fatalf("fixture hex: %v", err)
		}
		if len(raw) != protocol.ReportSize {
			t.Fatalf("fixture reply has %d bytes, want 64", len(raw))
		}
		replies[raw[0]] = append([]byte(nil), raw[1:]...)
	}
	s := ReadSnapshot(&fakeKeyboard{replies: replies})
	if s.ModelID == nil || *s.ModelID != 932 || s.Model != "XL98" || s.Internal != "yc500_xl98_soc" {
		t.Fatalf("model: %#v", s)
	}
	if s.Firmware == nil || *s.Firmware != 0x0113 || s.FirmwareHex != "0x0113" {
		t.Fatalf("firmware: %#v", s.Firmware)
	}
	if s.Battery == nil || s.Battery.Percent != 0 || s.Battery.Charging != 1 {
		t.Fatalf("battery: %#v", s.Battery)
	}
	if s.Profile == nil || *s.Profile != 0 {
		t.Fatalf("profile: %#v", s.Profile)
	}
	if s.ReportRate == nil || *s.ReportRate != 500 {
		t.Fatalf("report rate: %#v", s.ReportRate)
	}
	if s.Options == nil || *s.Options != (KeyboardOptions{}) {
		t.Fatalf("keyboard options: %#v", s.Options)
	}
	if s.MainLight == nil || *s.MainLight != (LightState{
		Mode: 6, ModeName: "繁星点点", Speed: 2, Brightness: 4, Option: 8, RGB: "#B4B4B4",
	}) {
		t.Fatalf("main light: %#v", s.MainLight)
	}
	if s.SideLight == nil || *s.SideLight != (LightState{
		Mode: 1, ModeName: "常亮", Speed: 0, Brightness: 4, Option: 8, RGB: "#FAFFFA",
	}) {
		t.Fatalf("side light: %#v", s.SideLight)
	}
	if s.OLEDEffect == nil || *s.OLEDEffect != (OLEDEffect{
		Mode: 66, ModeName: "USER", RawSpeed: 2, Value: 4, Option: 0, RGB: "#000054",
	}) {
		t.Fatalf("OLED effect: %#v", s.OLEDEffect)
	}
	if len(s.Errors) != 0 || !s.ReadOnly {
		t.Fatalf("errors/read-only: %#v", s)
	}
}

func TestWindowsXL98ModeNames(t *testing.T) {
	for mode, want := range map[int]string{
		3: "光谱循环", 6: "繁星点点", 10: "正弦波", 15: "峰回路转",
		18: "流星", 22: "音乐律动",
	} {
		if got := lightModeNameForModel(932, mode); got != want {
			t.Errorf("XL98 mode %d = %q, want %q", mode, got, want)
		}
	}
	if got := lightModeNameForModel(932, 13); got != "模式 13" {
		t.Errorf("unknown XL98 mode = %q", got)
	}
	if got := lightModeNameForModel(1784, 4); got != "波浪" {
		t.Errorf("generic fallback changed: %q", got)
	}
}

type failingKeyboard struct{}

func (failingKeyboard) SendFeature([]byte) error { return nil }
func (failingKeyboard) GetFeature() ([]byte, error) {
	return make([]byte, protocol.FeatureSize), nil
}
