package control

import (
	"testing"

	"github.com/kangseung/royalaxe-linux/internal/probe"
)

func TestMainBrightnessFrameMatchesOfficialLayoutAndBIT8(t *testing.T) {
	light := probe.LightState{Mode: 6, Speed: 2, Brightness: 4, Option: 8, RGB: "#B4B4B4"}
	frame, err := MainBrightnessFrame(&light, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x07, 0x06, 0x02, 0x03, 0x08, 0xb4, 0xb4, 0xb4, 0xc9}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("frame[%d] = %#x, want %#x (frame header %x)", i, frame[i], want[i], frame[:9])
		}
	}
	for i := 9; i < len(frame); i++ {
		if frame[i] != 0 {
			t.Fatalf("frame[%d] should be zero, got %#x", i, frame[i])
		}
	}
}

func TestMainBrightnessFrameRejectsUnsafeInput(t *testing.T) {
	light := probe.LightState{Mode: 6, Speed: 2, Option: 8, RGB: "#B4B4B4"}
	for _, brightness := range []int{-1, 5} {
		if _, err := MainBrightnessFrame(&light, brightness); err == nil {
			t.Errorf("brightness %d was accepted", brightness)
		}
	}
	for _, brightness := range []int{0, 1, 4} {
		if _, err := MainBrightnessFrame(&light, brightness); err != nil {
			t.Fatalf("valid brightness %d rejected: %v", brightness, err)
		}
	}
}

func TestSideBrightnessFrameKeepsRawSpeed(t *testing.T) {
	light := probe.LightState{Mode: 1, Speed: 0, Brightness: 4, Option: 8, RGB: "#FAFFFA"}
	frame, err := SideBrightnessFrame(&light, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x08, 0x01, 0x00, 0x03, 0x08, 0xfa, 0xff, 0xfa, 0x00}
	// Compute the BIT8 checksum over bytes 0..7.
	var sum int
	for _, b := range want[:8] {
		sum += int(b)
	}
	want[8] = byte(255 - (sum & 0xff))
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("frame[%d] = %#x, want %#x (frame header %x)", i, frame[i], want[i], frame[:9])
		}
	}
}

func TestCapabilityGateNeedsValidatedModelAndFirmware(t *testing.T) {
	id, fw := 932, uint16(0x0113)
	light := &probe.LightState{}
	if !MainBrightnessSupported(probe.Snapshot{ModelID: &id, Firmware: &fw, MainLight: light}) {
		t.Fatal("validated combination was rejected")
	}
	other := 931
	if MainBrightnessSupported(probe.Snapshot{ModelID: &other, Firmware: &fw, MainLight: light}) {
		t.Fatal("unvalidated model was accepted")
	}
	if MainBrightnessSupported(probe.Snapshot{ModelID: &id, Firmware: &fw}) {
		t.Fatal("missing light state was accepted")
	}
}

func TestMainSpeedFrameChangesOnlySpeedByte(t *testing.T) {
	light := probe.LightState{Mode: 6, Speed: 2, Brightness: 4, Option: 8, RGB: "#B4B4B4"}
	frame, err := MainSpeedFrame(&light, 3)
	if err != nil {
		t.Fatal(err)
	}
	// mode 6, raw speed = 4-3 = 1, brightness 4, option 8, RGB unchanged
	want := [9]byte{0x07, 0x06, 0x01, 0x04, 0x08, 0xb4, 0xb4, 0xb4, 0xc9}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("frame[%d] = %#x, want %#x (frame header %x)", i, frame[i], want[i], frame[:9])
		}
	}
	for _, bad := range []int{-1, 5} {
		if _, err := MainSpeedFrame(&light, bad); err == nil {
			t.Errorf("speed %d was accepted", bad)
		}
	}
}

func TestMainAlwaysOnFrameAndRestoreFrame(t *testing.T) {
	light := probe.LightState{Mode: 6, Speed: 2, Brightness: 4, Option: 8, RGB: "#B4B4B4"}
	frame, err := MainAlwaysOnFrame("#0000FF", 4)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x07, 0x01, 0x00, 0x04, 0x07, 0x00, 0x00, 0xff, 0xed}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("always-on frame[%d] = %#x, want %#x (header %x)", i, frame[i], want[i], frame[:9])
		}
	}
	restore, err := MainStateFrame(&light)
	if err != nil {
		t.Fatal(err)
	}
	if restore[9] != 0 || restore[2] != 0x02 || restore[1] != 0x06 || restore[4] != 0x08 {
		t.Fatalf("restore frame does not reproduce the original state: %x", restore[:10])
	}
}

func TestMainBreathFrame(t *testing.T) {
	frame, err := MainBreathFrame("#0000FF", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x07, 0x02, 0x02, 0x04, 0x07, 0x00, 0x00, 0xff, 0xea}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("breath frame[%d] = %#x, want %#x (header %x)", i, frame[i], want[i], frame[:9])
		}
	}
	for _, bad := range []int{-1, 5} {
		if _, err := MainBreathFrame("#0000FF", 4, bad); err == nil {
			t.Errorf("speed %d was accepted", bad)
		}
	}
}

func TestSideAlwaysOnFrame(t *testing.T) {
	frame, err := SideAlwaysOnFrame("#0000FF", 4)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x08, 0x01, 0x00, 0x04, 0x07, 0x00, 0x00, 0xff, 0xec}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("side AlwaysOn frame[%d] = %#x, want %#x (header %x)", i, frame[i], want[i], frame[:9])
		}
	}
}

func TestSideBreathFrame(t *testing.T) {
	frame, err := SideBreathFrame("#0000FF", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x08, 0x02, 0x02, 0x04, 0x07, 0x00, 0x00, 0xff, 0xe9}
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("side breath frame[%d] = %#x, want %#x (header %x)", i, frame[i], want[i], frame[:9])
		}
	}
}

func TestSideSpeedFrameOnlyChangesRawSpeed(t *testing.T) {
	light := probe.LightState{Mode: 1, Speed: 0, Brightness: 4, Option: 8, RGB: "#FAFFFA"}
	frame, err := SideSpeedFrame(&light, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [9]byte{0x08, 0x01, 0x03, 0x04, 0x08, 0xfa, 0xff, 0xfa}
	var sum int
	for _, b := range want[:8] {
		sum += int(b)
	}
	want[8] = byte(255 - (sum & 0xff))
	for i := range want {
		if frame[i] != want[i] {
			t.Fatalf("side speed frame[%d] = %#x, want %#x (header %x)", i, frame[i], want[i], frame[:9])
		}
	}
	if _, err := SideSpeedFrame(&light, 5); err == nil {
		t.Error("speed 5 was accepted")
	}
}
