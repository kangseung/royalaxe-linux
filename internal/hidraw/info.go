package hidraw

import "errors"

var ErrUnsupported = errors.New("ROYALAXE Linux builds currently support Linux amd64 and arm64 only")

// DeviceInfo describes one Linux hidraw node.
type DeviceInfo struct {
	Node             string `json:"node"`
	Name             string `json:"name"`
	VendorID         uint16 `json:"vendorId"`
	ProductID        uint16 `json:"productId"`
	HIDID            string `json:"hidId,omitempty"`
	Phys             string `json:"phys,omitempty"`
	SysfsID          string `json:"sysfsId,omitempty"`
	DescriptorBytes  int    `json:"descriptorBytes"`
	DescriptorParsed bool   `json:"descriptorParsed"`
	VendorCollection bool   `json:"vendorCollection"`
	UsagePage        uint16 `json:"usagePage,omitempty"`
	Usage            uint16 `json:"usage,omitempty"`
	FeatureReportLen int    `json:"featureReportLength,omitempty"`
	Writable         bool   `json:"writable"`
	AccessError      string `json:"accessError,omitempty"`
}
