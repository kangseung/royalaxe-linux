package screen

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestOfficialBKCaptureWhenSupplied(t *testing.T) {
	libPath := os.Getenv("ROYALAXE_SCREEN_LIBRARY")
	pktPath := os.Getenv("ROYALAXE_SCREEN_CAPTURE")
	if libPath == "" || pktPath == "" {
		t.Skip("set ROYALAXE_SCREEN_LIBRARY and ROYALAXE_SCREEN_CAPTURE")
	}
	lib, err := LoadLibrary(libPath)
	if err != nil {
		t.Fatal(err)
	}
	i, err := lib.Find("BK")
	if err != nil {
		t.Fatal(err)
	}
	anim := &lib.Animations[i]
	f, err := os.Open(pktPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var official [][]byte
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		b, err := hex.DecodeString(strings.TrimSpace(sc.Text()))
		if err != nil {
			t.Fatal(err)
		}
		official = append(official, b)
	}
	if len(official) != 104 {
		t.Fatalf("capture packets = %d, want 104", len(official))
	}
	ready, _ := ReadyRequest(anim)
	for j := 0; j < 4; j++ {
		if !bytes.Equal(official[j], ready[:]) {
			t.Fatalf("A9 request %d differs from the captured official request", j)
		}
	}
	for j := 0; j < 100; j++ {
		fi, bi := j/blockCount, j%blockCount
		pkt, _ := ScreenBlock(anim, fi, bi)
		if !bytes.Equal(official[4+j], pkt[:]) {
			for k := 0; k < len(pkt) && k < len(official[4+j]); k++ {
				if official[4+j][k] != pkt[k] {
					t.Fatalf("block %d (frame %d chunk %d) differs at byte %d: official=%02x ours=%02x\nofficial=%x\nours=%x", j, fi, bi, k, official[4+j][k], pkt[k], official[4+j], pkt[:])
				}
			}
			t.Fatalf("block %d (frame %d chunk %d) differs from the official capture", j, fi, bi)
		}
	}
}
