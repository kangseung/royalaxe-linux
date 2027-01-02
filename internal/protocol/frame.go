// Package protocol implements the small, read-only subset of the ROYALAXE
// feature-report protocol used by this preview.
package protocol

import "fmt"

const (
	ReportSize  = 64
	FeatureSize = 65 // report ID byte + 64-byte feature report
)

// Command bytes. Values come from the official client's shared keyboard
// classes (YC200Common and its ancestors).
const (
	CmdGetRevision   byte = 0x80
	CmdGetBattery    byte = 0x83
	CmdGetReport     byte = 0x84
	CmdGetProfile    byte = 0x85
	CmdGetKBOption   byte = 0x86
	CmdGetLEDParam   byte = 0x87
	CmdGetSLEDParam  byte = 0x88
	CmdGetInfo       byte = 0x8f
	CmdGetOLEDEffect byte = 0xab
)

type Checksum uint8

const (
	ChecksumBit7 Checksum = 0
	ChecksumBit8 Checksum = 1
	ChecksumNone Checksum = 2
)

// Finalize writes the selected checksum over an already-built frame.
// BIT8 is the mode used by the official lighting setters; byte 7 remains
// part of the RGB payload in that mode.
func Finalize(frame *[ReportSize]byte, mode Checksum) {
	applyChecksum(frame, mode)
}

func applyChecksum(frame *[ReportSize]byte, mode Checksum) {
	switch mode {
	case ChecksumBit7:
		var sum int
		for _, b := range frame[:7] {
			sum += int(b)
		}
		frame[7] = byte(255 - (sum & 0xff))
	case ChecksumBit8:
		var sum int
		for _, b := range frame[:8] {
			sum += int(b)
		}
		frame[8] = byte(255 - (sum & 0xff))
	}
}

// NewRequest creates a 64-byte command frame, places the profile byte and
// optional command arguments, and applies the BIT7 checksum used by all
// GET commands in this package.
func NewRequest(command, profile byte, args ...byte) [ReportSize]byte {
	var frame [ReportSize]byte
	frame[0] = command
	frame[1] = profile
	copy(frame[2:], args)
	applyChecksum(&frame, ChecksumBit7)
	return frame
}

func Uint16LE(b []byte, offset int) (uint16, bool) {
	if offset < 0 || offset+2 > len(b) {
		return 0, false
	}
	return uint16(b[offset]) | uint16(b[offset+1])<<8, true
}

// NormalizeResponse accepts either a raw hidraw buffer (report ID 0 followed
// by 64 data bytes) or a feature payload already stripped of the report ID.
func NormalizeResponse(raw []byte) []byte {
	if len(raw) >= FeatureSize {
		if raw[0] == 0x00 {
			return append([]byte(nil), raw[1:FeatureSize]...)
		}
		return append([]byte(nil), raw[:ReportSize]...)
	}
	if len(raw) > ReportSize {
		return append([]byte(nil), raw[:ReportSize]...)
	}
	return append([]byte(nil), raw...)
}

type ResponseError struct {
	Command byte
	Got     []byte
}

func (e *ResponseError) Error() string {
	if len(e.Got) == 0 {
		return fmt.Sprintf("no response for command 0x%02x", e.Command)
	}
	return fmt.Sprintf("command 0x%02x: response starts with 0x%02x", e.Command, e.Got[0])
}
