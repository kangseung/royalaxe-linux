//go:build windows

package hidraw

import "testing"

// TestWindowsEnumeration runs the SetupAPI/HID path on a real Windows host.
// It intentionally only requires that enumeration completes: a CI or remote
// session may have no HID devices at all. The log is useful during hardware
// validation to confirm that the OS and backend agree.
func TestWindowsEnumeration(t *testing.T) {
	devices, err := Enumerate()
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	t.Logf("found %d HID interfaces", len(devices))
	for i, d := range devices {
		if i >= 8 {
			break
		}
		t.Logf("  node=%q err=%q %04x:%04x usage=%04x/%04x vendor=%v parsed=%v feature=%d writable=%v name=%q",
			d.Node, d.AccessError,
			d.VendorID, d.ProductID, d.UsagePage, d.Usage, d.VendorCollection,
			d.DescriptorParsed, d.FeatureReportLen, d.Writable, d.Name)
	}
}
