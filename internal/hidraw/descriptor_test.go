package hidraw

import "testing"

func TestTopLevelUsagesVendorConfig(t *testing.T) {
	// Usage Page (Vendor 0xffff), Usage (2), Collection (Application),
	// End Collection. Then a keyboard application collection follows.
	desc := []byte{
		0x06, 0xff, 0xff, 0x09, 0x02, 0xa1, 0x01, 0xc0,
		0x05, 0x01, 0x09, 0x06, 0xa1, 0x01, 0xc0,
	}
	usages := TopLevelUsages(desc)
	if len(usages) != 2 {
		t.Fatalf("got %d top-level usages: %#v", len(usages), usages)
	}
	if usages[0] != (Usage{Page: 0xffff, ID: 2}) {
		t.Fatalf("first collection is %#v", usages[0])
	}
	if !IsVendorConfig(usages) {
		t.Fatal("vendor configuration collection was not recognized")
	}
	if usages[1] != (Usage{Page: 1, ID: 6}) {
		t.Fatalf("keyboard collection is %#v", usages[1])
	}
}

func TestTopLevelUsagesExtendedUsage(t *testing.T) {
	// Local Usage (4-byte extended): usage page 0xff55, usage 0x0202.
	desc := []byte{0x0b, 0x02, 0x02, 0x55, 0xff, 0xa1, 0x01, 0xc0}
	usages := TopLevelUsages(desc)
	if len(usages) != 1 || usages[0] != (Usage{Page: 0xff55, ID: 0x0202}) {
		t.Fatalf("got %#v", usages)
	}
}

func TestTruncatedDescriptorDoesNotPanic(t *testing.T) {
	_ = TopLevelUsages([]byte{0x06, 0xff})
	_ = TopLevelUsages([]byte{0xa1})
	_ = TopLevelUsages(nil)
}
