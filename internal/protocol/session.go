package protocol

import (
	"fmt"
	"time"
)

// Transport is the only hardware-facing interface needed by the read-only
// probe. hidraw.Device implements it on Linux; tests use a fake.
type Transport interface {
	SendFeature(payload []byte) error
	GetFeature() ([]byte, error)
}

type Session struct {
	Transport Transport
	// Settle is how long to wait after sending a command before reading the
	// feature report. The official client waits 5 ms for replies.
	Settle time.Duration
	// Timeout bounds retries when a stale or unrelated report is returned.
	Timeout time.Duration
	// RetryInterval is the delay between reads while waiting for an echo.
	RetryInterval time.Duration
}

func NewSession(t Transport) *Session {
	return &Session{
		Transport:     t,
		Settle:        8 * time.Millisecond,
		Timeout:       400 * time.Millisecond,
		RetryInterval: 10 * time.Millisecond,
	}
}

// Query sends one 64-byte feature report and waits for a 64-byte response
// whose first byte echoes the command. Stale feature reports are ignored
// until Timeout.
func (s *Session) Query(request [ReportSize]byte) ([ReportSize]byte, error) {
	var zero [ReportSize]byte
	applyChecksum(&request, ChecksumBit7)
	if err := s.Transport.SendFeature(request[:]); err != nil {
		return zero, fmt.Errorf("send feature report: %w", err)
	}
	if s.Settle > 0 {
		time.Sleep(s.Settle)
	}
	deadline := time.Now().Add(s.Timeout)
	var last []byte
	for {
		raw, err := s.Transport.GetFeature()
		if err != nil {
			return zero, fmt.Errorf("get feature report: %w", err)
		}
		last = NormalizeResponse(raw)
		if len(last) == ReportSize && last[0] == request[0] {
			var out [ReportSize]byte
			copy(out[:], last)
			return out, nil
		}
		if !time.Now().Before(deadline) {
			return zero, &ResponseError{Command: request[0], Got: last}
		}
		if s.RetryInterval > 0 {
			time.Sleep(s.RetryInterval)
		}
	}
}
