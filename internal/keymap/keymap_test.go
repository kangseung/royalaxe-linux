package keymap

import (
	"bytes"
	"testing"

	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

func TestBuildReportDefaultMatrix(t *testing.T) {
	report := BuildReport(xl98Default, 0, 932, 0x0113)
	if !report.DefaultAvailable || report.MatchesXL98Default == nil || !*report.MatchesXL98Default || report.ChangedCount != 0 {
		t.Fatalf("default report: %#v", report)
	}
	if len(report.Entries) != 128 || report.Entries[0].Hex != "00002900" {
		t.Fatalf("entries: %#v", report.Entries[:2])
	}
}

func TestBuildReportChangedEntry(t *testing.T) {
	changed := append([]byte(nil), xl98Default...)
	copy(changed[0:4], []byte{0x01, 0x00, 0x04, 0x00})
	report := BuildReport(changed, 1, 932, 0x0113)
	if report.MatchesXL98Default == nil || *report.MatchesXL98Default || report.ChangedCount != 1 ||
		len(report.ChangedIndices) != 1 || report.ChangedIndices[0] != 0 {
		t.Fatalf("changed report: %#v", report)
	}
	if report.Entries[0].Hex != "01000400" || report.Entries[0].DefaultHex != "00002900" || !report.Entries[0].Changed {
		t.Fatalf("changed entry: %#v", report.Entries[0])
	}
}

type fakeMatrixKeyboard struct {
	matrix   []byte
	response []byte
}

func reply(payload []byte) []byte {
	raw := make([]byte, protocol.FeatureSize)
	copy(raw[1:], payload)
	return raw
}

func (f *fakeMatrixKeyboard) SendFeature(payload []byte) error {
	switch payload[0] {
	case protocol.CmdGetRevision:
		f.response = make([]byte, protocol.ReportSize)
		f.response[0] = protocol.CmdGetRevision
		f.response[1], f.response[2] = 0x13, 0x01
	case CommandGetKeyMatrix:
		start := int(payload[2]) * PageBytes
		f.response = append([]byte(nil), f.matrix[start:start+PageBytes]...)
	}
	return nil
}

func (f *fakeMatrixKeyboard) GetFeature() ([]byte, error) { return reply(f.response), nil }

func TestReadMatrixEightPages(t *testing.T) {
	f := &fakeMatrixKeyboard{matrix: append([]byte(nil), xl98Default...)}
	got, err := ReadMatrix(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, xl98Default) {
		t.Fatalf("matrix mismatch: got %x", got[:16])
	}
}
