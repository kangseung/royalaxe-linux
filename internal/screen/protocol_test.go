package screen

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

type fakeTransport struct {
	sent      [][protocol.ReportSize]byte
	responses [][]byte
	getCalls  int
	failOn    int // one-based SendFeature call to fail, or zero
	failures  int
}

func (f *fakeTransport) SendFeature(payload []byte) error {
	call := len(f.sent) + f.failures + 1
	if f.failOn == call {
		f.failures++
		return errors.New("injected HID failure")
	}
	if len(payload) != protocol.ReportSize {
		return errors.New("wrong report length")
	}
	var b [protocol.ReportSize]byte
	copy(b[:], payload)
	f.sent = append(f.sent, b)
	return nil
}

func (f *fakeTransport) GetFeature() ([]byte, error) {
	if f.getCalls >= len(f.responses) {
		return nil, errors.New("no queued HID response")
	}
	resp := f.responses[f.getCalls]
	f.getCalls++
	return append([]byte(nil), resp...), nil
}

func rawFeature(payload [protocol.ReportSize]byte) []byte {
	out := make([]byte, protocol.FeatureSize)
	copy(out[1:], payload[:])
	return out
}

func readyAck() []byte {
	out := make([]byte, protocol.FeatureSize)
	out[1] = CmdGetScreenData
	out[2] = 1
	return out
}

func fastOptions(attempts int) *UploadOptions {
	return &UploadOptions{
		ReadyAttempts: attempts,
		ReadyInterval: time.Nanosecond,
		BeforeFrames:  time.Nanosecond,
		BetweenBlocks: time.Nanosecond,
		AfterUpload:   time.Nanosecond,
	}
}

func TestReadyRequestMatchesOfficialShape(t *testing.T) {
	a := testAnimation("BK", 65, 7, 4, 100)
	got, err := ReadyRequest(a)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xA9, 0, 4, 100, 0x55, 0x05, 0, 0x94, 0, 0, 0x41, 0x07}
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatalf("ready request prefix = % X, want % X", got[:len(want)], want)
	}
	for i := 12; i < len(got); i++ {
		if got[i] != 0 {
			t.Fatalf("ready request byte %d = %#x, want zero", i, got[i])
		}
	}
}

func TestWireFrameIsColumnMajor(t *testing.T) {
	a := testAnimation("order", 65, 7, 1, 100)
	wire := a.wireFrame(0)
	if len(wire) != 65*7*3 {
		t.Fatalf("wire frame length = %d", len(wire))
	}
	pos := 0
	for x := 0; x < a.Width; x++ {
		for y := 0; y < a.Height; y++ {
			src := (y*a.Width + x) * 3
			if !bytes.Equal(wire[pos:pos+3], a.Frames[0].Pixels[src:src+3]) {
				t.Fatalf("wire position %d does not match row-major pixel (%d,%d)", pos, x, y)
			}
			pos += 3
		}
	}
}

func TestScreenBlockLayoutAndCoverage(t *testing.T) {
	a := testAnimation("BK", 65, 7, 4, 100)
	var rebuilt []byte
	for block := 0; block < blockCount; block++ {
		got, err := ScreenBlock(a, 2, block)
		if err != nil {
			t.Fatal(err)
		}
		if got[0] != CmdSetScreenData || got[1] != 2 || got[2] != 4 || got[3] != 100 || int(got[4]) != block || got[5] != 0 {
			t.Fatalf("block %d header = % X", block, got[:8])
		}
		wantLen := 56
		if block == blockCount-1 {
			wantLen = 21
		}
		if int(got[6]) != wantLen {
			t.Fatalf("block %d length = %d, want %d", block, got[6], wantLen)
		}
		if got[7] != byte(255-sumBytes(got[:7])) {
			t.Fatalf("block %d checksum = %#x", block, got[7])
		}
		rebuilt = append(rebuilt, got[8:8+wantLen]...)
	}
	if !bytes.Equal(rebuilt, a.wireFrame(2)) {
		t.Fatal("the 25 blocks do not reconstruct frame 2 in column-major wire order")
	}
	// Header bytes only: the checksum is independent of pixel data. These are
	// the same first eight bytes as the official BK capture's first block.
	first, _ := ScreenBlock(a, 0, 0)
	want := []byte{0x29, 0x00, 0x04, 0x64, 0x00, 0x00, 0x38, 0x36}
	if !bytes.Equal(first[:8], want) {
		t.Fatalf("block 0 prefix = % X, want % X", first[:8], want)
	}
}

func sumBytes(b []byte) int {
	n := 0
	for _, x := range b {
		n += int(x)
	}
	return n
}

func TestUploadPollsUntilReadyThenSendsEveryBlock(t *testing.T) {
	a := testAnimation("BK", 65, 7, 4, 100)
	ready, _ := ReadyRequest(a)
	ft := &fakeTransport{responses: [][]byte{
		rawFeature(ready), // first two polls are echoes with status byte 0
		rawFeature(ready),
		readyAck(),
	}}
	result, err := UploadAnimation(ft, a, fastOptions(20))
	if err != nil {
		t.Fatal(err)
	}
	if result.ReadyPolls != 3 || result.Frames != 4 || result.Blocks != 100 || result.Bytes != 4*65*7*3 {
		t.Fatalf("result = %#v", result)
	}
	if len(ft.sent) != 3+100 {
		t.Fatalf("sent %d packets, want 103", len(ft.sent))
	}
	if ft.getCalls != 3 {
		t.Fatalf("GetFeature calls = %d, want 3 (no reads after SET blocks)", ft.getCalls)
	}
	for i := 0; i < 3; i++ {
		if ft.sent[i][0] != CmdGetScreenData {
			t.Fatalf("packet %d command = %#x, want A9", i, ft.sent[i][0])
		}
	}
	// Verify every 0x29 block on the wire and reconstruct all frames.
	var rebuilt []byte
	for i, packet := range ft.sent[3:] {
		if packet[0] != CmdSetScreenData {
			t.Fatalf("data packet %d command = %#x", i, packet[0])
		}
		frame := i / blockCount
		block := i % blockCount
		if int(packet[1]) != frame || int(packet[4]) != block {
			t.Fatalf("data packet %d: frame/block = %d/%d, want %d/%d", i, packet[1], packet[4], frame, block)
		}
		rebuilt = append(rebuilt, packet[8:8+int(packet[6])]...)
	}
	var want []byte
	for i := range a.Frames {
		want = append(want, a.wireFrame(i)...)
	}
	if !bytes.Equal(rebuilt, want) {
		t.Fatal("wire blocks do not reconstruct all four frames")
	}
}

func TestUploadNeverSendsBlocksWithoutReadyAck(t *testing.T) {
	a := testAnimation("BK", 65, 7, 4, 100)
	ready, _ := ReadyRequest(a)
	ft := &fakeTransport{responses: [][]byte{rawFeature(ready), rawFeature(ready)}}
	_, err := UploadAnimation(ft, a, fastOptions(2))
	if err == nil || !strings.Contains(err.Error(), "did not become ready") {
		t.Fatalf("error = %v", err)
	}
	if len(ft.sent) != 2 || ft.sent[0][0] != CmdGetScreenData || ft.sent[1][0] != CmdGetScreenData {
		t.Fatalf("sent %d packets; only the two A9 polls are allowed", len(ft.sent))
	}
}

func TestUploadDoesNotRetryAFailedBlock(t *testing.T) {
	a := testAnimation("BK", 65, 7, 1, 100)
	ft := &fakeTransport{responses: [][]byte{readyAck()}, failOn: 2}
	_, err := UploadAnimation(ft, a, fastOptions(1))
	if err == nil || !strings.Contains(err.Error(), "send screen frame 0 block 0") {
		t.Fatalf("error = %v", err)
	}
	if ft.failures != 1 || len(ft.sent) != 1 {
		t.Fatalf("failures=%d, sent=%d; readiness packet is the only successful send", ft.failures, len(ft.sent))
	}
}

func TestUploadRejectsUnvalidatedGeometryBeforeSending(t *testing.T) {
	bad := testAnimation("tiny", 15, 7, 1, 100)
	ft := &fakeTransport{}
	if _, err := UploadAnimation(ft, bad, fastOptions(1)); err == nil || !strings.Contains(err.Error(), "validated") {
		t.Fatalf("error = %v", err)
	}
	if len(ft.sent) != 0 {
		t.Fatalf("sent %d packets to the wrong geometry", len(ft.sent))
	}
}

func TestAnimationModeFrames(t *testing.T) {
	on, _ := AnimationModeFrame(true)
	off, _ := AnimationModeFrame(false)
	if got, want := string(on[:9]), string([]byte{0x2B, 0x42, 0x04, 0x04, 0x00, 0xB4, 0xB4, 0xB4, 0x6E}); got != want {
		t.Fatalf("mode on = % X", on[:9])
	}
	if got, want := string(off[:9]), string([]byte{0x2B, 0x40, 0x04, 0x04, 0x00, 0xB4, 0xB4, 0xB4, 0x70}); got != want {
		t.Fatalf("mode off = % X", off[:9])
	}
	for _, frame := range [][protocol.ReportSize]byte{on, off} {
		if frame[8] != byte(255-sumBytes(frame[:8])) {
			t.Fatalf("BIT8 checksum wrong: % X", frame[:9])
		}
	}
}

func TestClockTimeFrameMatchesCaptureLayout(t *testing.T) {
	now := time.Date(2027, 1, 3, 0, 30, 14, 0, time.UTC)
	got := ClockTimeFrame(now)
	// This is the exact timestamp layout the official HUB sent when the
	// animation switch was turned off during the 2027-01-03 capture.
	want := []byte{0x28, 0, 0, 0, 0, 0, 0, 0xD7, 0x07, 0xEB, 0x01, 0x03, 0x00, 0x1E, 0x0E, 0x00}
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatalf("clock frame = % X, want % X", got[:len(want)], want)
	}
}

func TestReadVersionAndDeviceGate(t *testing.T) {
	resp := make([]byte, protocol.FeatureSize)
	resp[1] = CmdGetScreenVersion
	resp[2] = 0x07
	resp[3] = 0x01
	ft := &fakeTransport{responses: [][]byte{resp}}
	v, err := ReadVersion(ft)
	if err != nil || v != ValidatedScreenVersion {
		t.Fatalf("ReadVersion = %#04x, %v", v, err)
	}
	model, fw := ValidatedModelID, uint16(ValidatedFirmware)
	snap := probe.Snapshot{ModelID: &model, Firmware: &fw, OLEDEffect: &probe.OLEDEffect{Mode: 66}}
	if !DeviceSupported(snap) || !IsAnimationMode(snap) {
		t.Fatal("validated XL98 snapshot should support screen writes")
	}
	wrongModel := ValidatedModelID + 1
	snap.ModelID = &wrongModel
	if DeviceSupported(snap) {
		t.Fatal("different model must not pass the screen gate")
	}
}
