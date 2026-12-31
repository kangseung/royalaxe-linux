//go:build linux && (amd64 || arm64)

package hidraw

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	iocRead      = 2
	iocWrite     = 1
	iocNrShift   = 0
	iocTypeShift = 8
	iocSizeShift = 16
	iocDirShift  = 30
)

func hidIOC(dir, nr, size uintptr) uintptr {
	return dir<<iocDirShift | 'H'<<iocTypeShift | nr<<iocNrShift | size<<iocSizeShift
}

func featureIoctl(write bool, size int) uintptr {
	nr := uintptr(0x06) // HIDIOCSFEATURE(len)
	if !write {
		nr = 0x07 // HIDIOCGFEATURE(len)
	}
	return hidIOC(iocRead|iocWrite, nr, uintptr(size))
}

type Device struct {
	file *os.File
	path string
}

// Open opens the hidraw node read-write. The official configuration
// interface is a feature-report interface; normal key input remains handled
// by the kernel HID driver.
func Open(path string) (*Device, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("open %s: permission denied; install contrib/99-royalaxe.rules and replug the device: %w", path, err)
		}
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Device{file: f, path: path}, nil
}

func (d *Device) Close() error {
	return d.file.Close()
}

func ioctl(fd uintptr, req uintptr, buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, errors.New("empty ioctl buffer")
	}
	rv, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return 0, errno
	}
	return int(rv), nil
}

// SendFeature sends report ID 0 plus a 64-byte command payload.
func (d *Device) SendFeature(payload []byte) error {
	if len(payload) != 64 {
		return fmt.Errorf("feature payload is %d bytes; expected 64", len(payload))
	}
	buf := make([]byte, 65)
	buf[0] = 0
	copy(buf[1:], payload)
	if _, err := ioctl(d.file.Fd(), featureIoctl(true, len(buf)), buf); err != nil {
		return fmt.Errorf("HIDIOCSFEATURE: %w", err)
	}
	return nil
}

func (d *Device) GetFeature() ([]byte, error) {
	buf := make([]byte, 65)
	buf[0] = 0 // report ID 0
	n, err := ioctl(d.file.Fd(), featureIoctl(false, len(buf)), buf)
	if err != nil {
		return nil, fmt.Errorf("HIDIOCGFEATURE: %w", err)
	}
	if n < 0 {
		n = 0
	}
	if n > len(buf) {
		n = len(buf)
	}
	return append([]byte(nil), buf[:n]...), nil
}

// Enumerate returns every hidraw node with its USB/HID identity and the
// top-level usage of its report descriptor.
func Enumerate() ([]DeviceInfo, error) {
	dirs, err := filepath.Glob("/sys/class/hidraw/hidraw*")
	if err != nil {
		return nil, err
	}
	var result []DeviceInfo
	for _, dir := range dirs {
		base := filepath.Base(dir)
		node := filepath.Join("/dev", base)
		info := DeviceInfo{Node: node, SysfsID: base}
		uevent, _ := os.ReadFile(filepath.Join(dir, "device", "uevent"))
		for _, line := range strings.Split(string(uevent), "\n") {
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			switch k {
			case "HID_NAME":
				info.Name = v
			case "HID_ID":
				info.HIDID = v
				parts := strings.Split(v, ":")
				if len(parts) == 3 {
					if n, e := strconv.ParseUint(parts[1], 16, 32); e == nil {
						info.VendorID = uint16(n)
					}
					if n, e := strconv.ParseUint(parts[2], 16, 32); e == nil {
						info.ProductID = uint16(n)
					}
				}
			case "HID_PHYS":
				info.Phys = v
			}
		}
		if desc, e := os.ReadFile(filepath.Join(dir, "device", "report_descriptor")); e == nil {
			info.DescriptorBytes = len(desc)
			usages := TopLevelUsages(desc)
			info.DescriptorParsed = len(usages) > 0
			info.VendorCollection = IsVendorConfig(usages)
			for _, usage := range usages {
				info.UsagePage, info.Usage = usage.Page, usage.ID
				if usage.Page == 0xffff && usage.ID == 2 {
					break
				}
			}
		}
		if f, e := os.OpenFile(node, os.O_RDWR|syscall.O_CLOEXEC, 0); e == nil {
			info.Writable = true
			_ = f.Close()
		} else {
			info.AccessError = e.Error()
		}
		result = append(result, info)
	}
	return result, nil
}
