package devices

import "testing"

func TestRoyalaxeModelIDs(t *testing.T) {
	cases := []struct {
		id   int
		want string
	}{
		{1784, "E75"},
		{932, "XL98"},
		{686, "Y98"},
	}
	for _, tc := range cases {
		got, ok := Lookup(tc.id)
		if !ok || got.DisplayName != tc.want {
			t.Errorf("Lookup(%d) = %#v, %v; want %s", tc.id, got, ok, tc.want)
		}
	}
	if _, ok := Lookup(65535); ok {
		t.Fatal("unknown model ID unexpectedly resolved")
	}
	if !IsKnownOD(0x3151, 0x4015) || !IsKnownOD(0x1ca6, 0x4e01) {
		t.Fatal("known wired/wireless identities were not recognized")
	}
	if IsKnownOD(0x1234, 0x5678) {
		t.Fatal("unrelated VID/PID was recognized")
	}
}
