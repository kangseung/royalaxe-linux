package protocol

import (
	"testing"
	"time"
)

func TestSessionRetries(t *testing.T) {
	ft := &scriptedTransport{responses: [][]byte{
		featureWithPayload(CmdGetRevision, 0x10, 0x04),
		featureWithPayload(CmdGetRevision, 0x10, 0x04),
	}}
	s := &Session{Transport: ft, Timeout: time.Second, RetryInterval: time.Nanosecond}
	got, err := s.Query(NewRequest(CmdGetRevision, 0))
	if err != nil {
		t.Fatal(err)
	}
	if got[1] != 0x10 || got[2] != 0x04 {
		t.Fatalf("unexpected response: %x", got[:3])
	}
}
