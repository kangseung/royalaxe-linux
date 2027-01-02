//go:build windows

package hidraw

import (
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

// The primary release target is Linux. This Windows backend exists so the
// same read-only probe can be used on the development machine when a keyboard
// is attached, without running the vendor application. It uses only the
// documented HID/SetupAPI user-mode interfaces.

var (
	setupapiDLL = syscall.NewLazyDLL("setupapi.dll")
	hidDLL      = syscall.NewLazyDLL("hid.dll")

	procSetupDiGetClassDevsW             = setupapiDLL.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = setupapiDLL.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = setupapiDLL.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = setupapiDLL.NewProc("SetupDiDestroyDeviceInfoList")
	procHidDGetAttributes                = hidDLL.NewProc("HidD_GetAttributes")
	procHidDGetProductString             = hidDLL.NewProc("HidD_GetProductString")
	procHidDGetPreparsedData             = hidDLL.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData            = hidDLL.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps                      = hidDLL.NewProc("HidP_GetCaps")
	procHidDGetFeature                   = hidDLL.NewProc("HidD_GetFeature")
	procHidDSetFeature                   = hidDLL.NewProc("HidD_SetFeature")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var hidInterfaceGUID = winGUID{
	Data1: 0x4d1e55b2,
	Data2: 0xf16f,
	Data3: 0x11cf,
	Data4: [8]byte{0x88, 0xcb, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30},
}

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGUID winGUID
	flags              uint32
	reserved           uintptr
}

type hidAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

var pathIDs = regexp.MustCompile(`(?i)vid_([0-9a-f]{4})&pid_([0-9a-f]{4})`)

type Device struct {
	handle syscall.Handle
	path   string
}

func winError(op string, err error) error {
	if err == nil || err == syscall.Errno(0) {
		return fmt.Errorf("%s failed", op)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func Open(path string) (*Device, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("invalid HID path: %w", err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Device{handle: h, path: path}, nil
}

func (d *Device) Close() error {
	if d.handle == 0 || d.handle == syscall.InvalidHandle {
		return nil
	}
	err := syscall.CloseHandle(d.handle)
	d.handle = syscall.InvalidHandle
	return err
}

// SendFeature passes report ID 0 followed by the 64-byte payload. Windows
// HID feature buffers use the same report-ID-first convention as hidraw.
func (d *Device) SendFeature(payload []byte) error {
	if len(payload) != 64 {
		return fmt.Errorf("feature payload is %d bytes; expected 64", len(payload))
	}
	buf := make([]byte, 65)
	buf[0] = 0
	copy(buf[1:], payload)
	r1, _, e := procHidDSetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(buf)
	if r1 == 0 {
		return winError("HidD_SetFeature", e)
	}
	return nil
}

func (d *Device) GetFeature() ([]byte, error) {
	buf := make([]byte, 65)
	buf[0] = 0
	r1, _, e := procHidDGetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(buf)
	if r1 == 0 {
		return nil, winError("HidD_GetFeature", e)
	}
	return buf, nil
}

func detailPath(deviceSet uintptr, did *spDeviceInterfaceData) (string, error) {
	size := 2048
	// cbSize is 8 on 64-bit Windows and 6 on 32-bit Windows.
	detailSize := uint32(6)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		detailSize = 8
	}
	for attempt := 0; attempt < 2; attempt++ {
		buf := make([]byte, size)
		*(*uint32)(unsafe.Pointer(&buf[0])) = detailSize
		var required uint32
		r1, _, e := procSetupDiGetDeviceInterfaceDetailW.Call(
			deviceSet,
			uintptr(unsafe.Pointer(did)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&required)),
			0,
		)
		if r1 != 0 {
			// DevicePath starts at offset 4 in both 32- and 64-bit layouts
			// (the structure's alignment only changes its total size).
			words := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), (len(buf)-4)/2)
			path := syscall.UTF16ToString(words)
			runtime.KeepAlive(buf)
			return path, nil
		}
		if attempt == 0 && int(required) > len(buf) {
			size = int(required)
			continue
		}
		return "", e
	}
	return "", fmt.Errorf("HID interface detail unavailable")
}

func inspectHID(path string, index int) DeviceInfo {
	info := DeviceInfo{Node: path, SysfsID: fmt.Sprintf("win-hid-%d", index)}
	if m := pathIDs.FindStringSubmatch(path); len(m) == 3 {
		if n, err := strconv.ParseUint(m[1], 16, 16); err == nil {
			info.VendorID = uint16(n)
		}
		if n, err := strconv.ParseUint(m[2], 16, 16); err == nil {
			info.ProductID = uint16(n)
		}
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		info.AccessError = err.Error()
		return info
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		info.AccessError = err.Error()
		return info
	}
	defer syscall.CloseHandle(h)
	info.Writable = true

	attrs := hidAttributes{size: uint32(unsafe.Sizeof(hidAttributes{}))}
	if r1, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs))); r1 != 0 {
		info.VendorID = attrs.vendorID
		info.ProductID = attrs.productID
	}

	var name [256]uint16
	if r1, _, _ := procHidDGetProductString.Call(uintptr(h), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)*2)); r1 != 0 {
		info.Name = syscall.UTF16ToString(name[:])
	}

	var preparsed uintptr
	if r1, _, _ := procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&preparsed))); r1 != 0 && preparsed != 0 {
		defer procHidDFreePreparsedData.Call(preparsed)
		// HIDP_CAPS starts with Usage, UsagePage, InputReportByteLength,
		// OutputReportByteLength and FeatureReportByteLength (five uint16s).
		var caps [64]uint16
		status, _, _ := procHidPGetCaps.Call(preparsed, uintptr(unsafe.Pointer(&caps[0])))
		runtime.KeepAlive(caps)
		// HIDP_STATUS_SUCCESS is not zero: it is
		// (0 << 28) | (0x11 << 16) | 0 = 0x00110000.
		if status == 0x00110000 {
			info.DescriptorParsed = true
			info.UsagePage, info.Usage = caps[1], caps[0]
			info.FeatureReportLen = int(caps[4])
			info.VendorCollection = caps[1] == 0xffff && caps[0] == 2
		}
	}
	return info
}

// Enumerate lists present HID interfaces. Cf. the Linux implementation, a
// candidate still needs a known VID/PID and (when available) a vendor usage
// pair; that filtering happens in the command/API layer.
func Enumerate() ([]DeviceInfo, error) {
	const (
		digcfPresent         = 0x00000002
		digcfDeviceInterface = 0x00000010
		errorNoMoreItems     = syscall.Errno(259)
	)
	deviceSet, _, e := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidInterfaceGUID)), 0, 0, digcfPresent|digcfDeviceInterface,
	)
	if deviceSet == ^uintptr(0) || deviceSet == 0 {
		return nil, winError("SetupDiGetClassDevsW", e)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(deviceSet)

	var out []DeviceInfo
	for index := uint32(0); index < 512; index++ {
		did := spDeviceInterfaceData{cbSize: uint32(unsafe.Sizeof(spDeviceInterfaceData{}))}
		r1, _, e := procSetupDiEnumDeviceInterfaces.Call(
			deviceSet, 0, uintptr(unsafe.Pointer(&hidInterfaceGUID)), uintptr(index), uintptr(unsafe.Pointer(&did)),
		)
		if r1 == 0 {
			if e == errorNoMoreItems {
				break
			}
			return out, winError("SetupDiEnumDeviceInterfaces", e)
		}
		path, err := detailPath(deviceSet, &did)
		if err != nil {
			continue
		}
		out = append(out, inspectHID(path, len(out)))
	}
	return out, nil
}
