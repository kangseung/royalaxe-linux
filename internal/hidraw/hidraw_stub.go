//go:build !windows && (!linux || (!amd64 && !arm64))

package hidraw

type Device struct{}

func Enumerate() ([]DeviceInfo, error) { return nil, ErrUnsupported }
func Open(string) (*Device, error)     { return nil, ErrUnsupported }
func (d *Device) Close() error         { return nil }
func (d *Device) SendFeature([]byte) error {
	return ErrUnsupported
}
func (d *Device) GetFeature() ([]byte, error) { return nil, ErrUnsupported }
