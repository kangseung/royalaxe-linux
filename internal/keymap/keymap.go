// Package keymap reads the XL98 keymap pages. The command's replies do not
// echo the request byte, so a GET_REV reply is used as a stale-response marker
// before every page.
package keymap

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

const (
	CommandGetKeyMatrix byte = 0x89
	MatrixBytes              = 512
	Pages                    = 8
	PageBytes                = 64
)

//go:embed xl98_default.hex
var xl98DefaultHex string

var xl98Default = mustDecode(xl98DefaultHex)

func mustDecode(text string) []byte {
	b, err := hex.DecodeString(strings.TrimSpace(text))
	if err != nil || len(b) != MatrixBytes {
		panic("invalid embedded XL98 default keymap")
	}
	return b
}

type Entry struct {
	Index      int    `json:"index"`
	Hex        string `json:"hex"`
	DefaultHex string `json:"defaultHex,omitempty"`
	Changed    bool   `json:"changed,omitempty"`
}

type Report struct {
	Profile            int     `json:"profile"`
	MatrixHex          string  `json:"matrixHex"`
	Entries            []Entry `json:"entries"`
	DefaultAvailable   bool    `json:"defaultAvailable"`
	MatchesXL98Default *bool   `json:"matchesXL98Default,omitempty"`
	ChangedCount       int     `json:"changedCount,omitempty"`
	ChangedIndices     []int   `json:"changedIndices,omitempty"`
}

// BuildReport splits the 512-byte matrix into its 128 four-byte entries and,
// only for the hardware-validated XL98 firmware, compares them with the
// official front end's default matrix.
func BuildReport(matrix []byte, profile, modelID int, firmware uint16) Report {
	report := Report{Profile: profile, MatrixHex: hex.EncodeToString(matrix)}
	if len(matrix) != MatrixBytes {
		return report
	}
	if modelID == 932 && firmware == 0x0113 {
		report.DefaultAvailable = true
		match := bytes.Equal(matrix, xl98Default)
		report.MatchesXL98Default = &match
	}
	for i := 0; i+4 <= len(matrix); i += 4 {
		entry := Entry{Index: i / 4, Hex: hex.EncodeToString(matrix[i : i+4])}
		if report.DefaultAvailable {
			entry.DefaultHex = hex.EncodeToString(xl98Default[i : i+4])
			entry.Changed = !bytes.Equal(matrix[i:i+4], xl98Default[i:i+4])
			if entry.Changed {
				report.ChangedCount++
				report.ChangedIndices = append(report.ChangedIndices, entry.Index)
			}
		}
		report.Entries = append(report.Entries, entry)
	}
	return report
}

// ReadMatrix reads all eight 64-byte pages. The operation is read-only.
func ReadMatrix(t protocol.Transport, profile int) ([]byte, error) {
	s := protocol.NewSession(t)
	s.Timeout = 2 * time.Second
	s.RetryInterval = 50 * time.Millisecond
	matrix := make([]byte, 0, MatrixBytes)
	for page := 0; page < Pages; page++ {
		marker, err := s.Query(protocol.NewRequest(protocol.CmdGetRevision, 0))
		if err != nil {
			return nil, fmt.Errorf("marker before keymap page %d: %w", page, err)
		}
		request := protocol.NewRequest(CommandGetKeyMatrix, byte(profile), byte(page))
		if err := t.SendFeature(request[:]); err != nil {
			return nil, fmt.Errorf("send keymap page %d: %w", page, err)
		}
		time.Sleep(20 * time.Millisecond)
		var pageData []byte
		for attempt := 0; attempt < 20; attempt++ {
			raw, err := t.GetFeature()
			if err != nil {
				return nil, fmt.Errorf("read keymap page %d: %w", page, err)
			}
			norm := protocol.NormalizeResponse(raw)
			if len(norm) == PageBytes && !bytes.Equal(norm, marker[:]) {
				pageData = norm
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if pageData == nil {
			return nil, fmt.Errorf("keymap page %d did not replace the GET_REV marker", page)
		}
		matrix = append(matrix, pageData...)
	}
	return matrix, nil
}
