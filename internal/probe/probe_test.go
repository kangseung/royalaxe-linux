package probe

import (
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
	wantOrder := []byte{0x8f, 0x80, 0x85, 0x83, 0x84, 0x86, 0x87, 0x88}
	if string(fk.order) != string(wantOrder) {
		t.Fatalf("query order = %x, want %x", fk.order, wantOrder)
	}
	// GET_REPORT and GET_KBOPTION take the current profile; the two light
	// getters do not take a profile in byte 1.
	wantProfiles := []byte{0, 0, 0, 0, 1, 1, 0, 0}
	for i, frame := range fk.requests {
		if frame[1] != wantProfiles[i] {
			t.Errorf("request %d (0x%02x) profile byte = %d, want %d", i, frame[0], frame[1], wantProfiles[i])
		}
	}
}

type failingKeyboard struct{}

func (failingKeyboard) SendFeature([]byte) error { return nil }
func (failingKeyboard) GetFeature() ([]byte, error) {
	return make([]byte, protocol.FeatureSize), nil
}
