package protocol

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewRequestChecksumAndEcho(t *testing.T) {
	frame := NewRequest(CmdGetInfo, 0x12, 0x34, 0x56)
	if frame[0] != 0x8f || frame[1] != 0x12 || frame[2] != 0x34 || frame[3] != 0x56 {
		t.Fatalf("unexpected basic fields: %x", frame[:4])
	}
	var sum int
	for _, b := range frame[:7] {
		sum += int(b)
	}
	if want := byte(255 - (sum & 0xff)); frame[7] != want {
		t.Fatalf("checksum = %#x, want %#x", frame[7], want)
	}
	// All bytes after the checksum stay zero in this request.
	for i := 8; i < len(frame); i++ {
		if frame[i] != 0 {
			t.Fatalf("byte %d unexpectedly modified: %#x", i, frame[i])
		}
	}
}

func TestChecksumBit8(t *testing.T) {
	var frame [ReportSize]byte
	copy(frame[:4], []byte{0x04, 0x02, 0x11, 0x22})
	applyChecksum(&frame, ChecksumBit8)
	var sum int
	for _, b := range frame[:8] {
		sum += int(b)
	}
	if frame[7] != 0 || frame[8] != byte(255-(sum&0xff)) {
		t.Fatalf("bit-8 checksum was not placed at byte 8: %x", frame[:10])
	}
}

func TestNormalizeResponse(t *testing.T) {
	raw := make([]byte, FeatureSize)
	raw[0] = 0
	for i := 1; i < len(raw); i++ {
		raw[i] = byte(i)
	}
	got := NormalizeResponse(raw)
	if len(got) != ReportSize || got[0] != 1 || got[63] != 64 {
		t.Fatalf("unexpected normalized report: %x", got)
	}
	if got := NormalizeResponse(raw[1:]); len(got) != ReportSize || got[0] != 1 {
		t.Fatalf("64-byte payload was changed: %x", got)
	}
}

type scriptedTransport struct {
	sent      []byte
	responses [][]byte
	i         int
}

func (t *scriptedTransport) SendFeature(payload []byte) error {
	t.sent = append([]byte(nil), payload...)
	return nil
}

func (t *scriptedTransport) GetFeature() ([]byte, error) {
	if t.i >= len(t.responses) {
		return nil, errors.New("script exhausted")
	}
	r := t.responses[t.i]
	t.i++
	return append([]byte(nil), r...), nil
}

func featureWithPayload(payload ...byte) []byte {
	r := make([]byte, FeatureSize)
	copy(r[1:], payload)
	return r
}

func TestSessionSkipsStaleResponse(t *testing.T) {
	stale := featureWithPayload(CmdGetRevision, 1, 2)
	valid := featureWithPayload(CmdGetInfo, 0x2c, 0x02)
	ft := &scriptedTransport{responses: [][]byte{stale, valid}}
	s := &Session{Transport: ft, Timeout: time.Second, RetryInterval: time.Nanosecond}
	got, err := s.Query(NewRequest(CmdGetInfo, 0))
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != CmdGetInfo || got[1] != 0x2c || got[2] != 0x02 {
		t.Fatalf("unexpected reply %x", got[:3])
	}
	if ft.sent[0] != CmdGetInfo || ft.sent[7] != 0x70 {
		t.Fatalf("request was not checksummed/sent: %x", ft.sent[:8])
	}
}

func TestSessionRejectsUnexpectedEcho(t *testing.T) {
	ft := &scriptedTransport{responses: [][]byte{featureWithPayload(0x80, 0)}}
	s := &Session{Transport: ft, Timeout: 0, RetryInterval: time.Nanosecond}
	_, err := s.Query(NewRequest(CmdGetBattery, 0))
	var re *ResponseError
	if !errors.As(err, &re) {
		t.Fatalf("want ResponseError, got %v", err)
	}
	if !strings.Contains(err.Error(), "0x83") {
		t.Fatalf("error should name the command: %v", err)
	}
}
