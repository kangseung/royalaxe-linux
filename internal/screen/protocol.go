package screen

import (
	"fmt"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

// Screen command bytes, recovered from the official Windows HUB v1.0.5.
// The first two commands are the newer XL98 24-bit screen protocol. The
// 0x2B / 0x28 pair is what the HUB's "动画显示" switch uses: 0x2B selects
// the user animation (0x42) or the clock (0x40), and 0x28 supplies local time.
const (
	CmdGetScreenData    byte = 0xA9 // GET_SCREEN_24BITDATA (readiness poll)
	CmdSetScreenData    byte = 0x29 // SET_SCREEN_24BITDATA (56-byte blocks)
	CmdSetOLEDEffect    byte = 0x2B // SET_OLEDEFFECT
	CmdSetOLEDClock     byte = 0x28 // SET_OLEDCLOCK
	CmdGetScreenVersion byte = 0xAD // GET_SCREENVERSION
)

const (
	// ValidatedModelID / Firmware describe the XL98 USB pair on which the
	// official HUB capture and the Linux implementation were checked.
	ValidatedModelID       = 932
	ValidatedFirmware      = 0x0113
	ValidatedScreenVersion = 0x0107

	validatedWidth     = 65
	validatedHeight    = 7
	validatedDelay     = 100
	validatedMaxFrames = 100

	screenPayloadBytes = validatedWidth * validatedHeight * 3 // 1365
	blockBytes         = 56
	blockCount         = (screenPayloadBytes + blockBytes - 1) / blockBytes // 25
)

const (
	// AnimationModeON is what the official switch sends for 动画显示开. It is
	// not the same value as the older YC500 enum: the screen-mode value is 0x42
	// (USER), while 0x40 is LedClock.
	AnimationModeON  byte = 0x42
	AnimationModeOFF byte = 0x40
)

// UploadOptions controls only delays and poll limits. Zero-valued fields are
// replaced by DefaultUploadOptions.
type UploadOptions struct {
	ReadyAttempts int
	ReadyInterval time.Duration
	BeforeFrames  time.Duration
	BetweenBlocks time.Duration
	AfterUpload   time.Duration
}

// DefaultUploadOptions mirrors the timing observed in the official HUB:
// 125 ms between readiness polls, 110 ms after a successful poll, and 10 ms
// between the 56-byte blocks. AfterUpload is a conservative extra quiet
// period before the caller sends further GETs; it is not an official value.
var DefaultUploadOptions = UploadOptions{
	ReadyAttempts: 20,
	ReadyInterval: 125 * time.Millisecond,
	BeforeFrames:  110 * time.Millisecond,
	BetweenBlocks: 10 * time.Millisecond,
	AfterUpload:   3 * time.Second,
}

// PostModeSilence is the quiet period used by the CLI/API after the screen
// mode switch before a state read. The mode frame itself is tiny, but using a
// conservative wait keeps it aligned with the other validated writers.
const PostModeSilence = 3 * time.Second

func (o UploadOptions) withDefaults() UploadOptions {
	if o.ReadyAttempts == 0 {
		o.ReadyAttempts = DefaultUploadOptions.ReadyAttempts
	}
	if o.ReadyInterval == 0 {
		o.ReadyInterval = DefaultUploadOptions.ReadyInterval
	}
	if o.BeforeFrames == 0 {
		o.BeforeFrames = DefaultUploadOptions.BeforeFrames
	}
	if o.BetweenBlocks == 0 {
		o.BetweenBlocks = DefaultUploadOptions.BetweenBlocks
	}
	if o.AfterUpload == 0 {
		o.AfterUpload = DefaultUploadOptions.AfterUpload
	}
	return o
}

// UploadResult describes what an upload actually sent. It is deliberately
// wire-level: the device has no proven pixel readback for this protocol.
type UploadResult struct {
	Frames     int `json:"frames"`
	Blocks     int `json:"blocks"`
	Bytes      int `json:"bytes"`
	ReadyPolls int `json:"readyPolls"`
}

// DeviceSupported is the model/firmware gate for screen uploads. Callers
// should also call RequireValidatedDevice, which reads the screen version.
func DeviceSupported(s probe.Snapshot) bool {
	return s.ModelID != nil && *s.ModelID == ValidatedModelID &&
		s.Firmware != nil && *s.Firmware == ValidatedFirmware &&
		s.OLEDEffect != nil
}

// ReadVersion performs the read-only GET_SCREENVERSION 0xAD query. The value
// is little-endian at response bytes 1..2. On the tested XL98 it is 0x0107.
func ReadVersion(t protocol.Transport) (uint16, error) {
	s := protocol.NewSession(t)
	resp, err := s.Query(protocol.NewRequest(CmdGetScreenVersion, 0))
	if err != nil {
		return 0, fmt.Errorf("GET_SCREENVERSION 0xAD: %w", err)
	}
	if resp[0] != CmdGetScreenVersion {
		return 0, fmt.Errorf("GET_SCREENVERSION: response starts with 0x%02X", resp[0])
	}
	v, ok := protocol.Uint16LE(resp[:], 1)
	if !ok {
		return 0, fmt.Errorf("GET_SCREENVERSION: short response")
	}
	return v, nil
}

// RequireValidatedDevice re-reads the screen version and rejects every
// configuration except the XL98 / firmware 0x0113 / screen 0x0107 combination
// that was exercised. The returned version is useful for diagnostics.
func RequireValidatedDevice(t protocol.Transport, snap probe.Snapshot) (uint16, error) {
	if !DeviceSupported(snap) {
		return 0, fmt.Errorf("screen writes are validated only for XL98 / firmware 0x0113 with a readable OLED effect")
	}
	version, err := ReadVersion(t)
	if err != nil {
		return 0, fmt.Errorf("refusing screen write: cannot read screen version: %w", err)
	}
	if version != ValidatedScreenVersion {
		return 0, fmt.Errorf("refusing screen write: screen version is 0x%04X, validated version is 0x%04X", version, ValidatedScreenVersion)
	}
	return version, nil
}

// IsAnimationMode reports whether the last GET_OLEDEFFECT snapshot says the
// screen is in the user-animation mode (mode 66).
func IsAnimationMode(s probe.Snapshot) bool {
	return s.OLEDEffect != nil && s.OLEDEffect.Mode == 66
}

// IsClockMode reports the other state of the official "动画显示" switch:
// mode 64 (LedClock) with the local time payload sent by SetClockMode.
func IsClockMode(s probe.Snapshot) bool {
	return s.OLEDEffect != nil && s.OLEDEffect.Mode == 64
}

func validateAnimation(anim *Animation) error {
	if anim == nil {
		return fmt.Errorf("nil animation")
	}
	if anim.Width != validatedWidth || anim.Height != validatedHeight {
		return fmt.Errorf("animation is %dx%d; the validated XL98 screen is %dx%d", anim.Width, anim.Height, validatedWidth, validatedHeight)
	}
	if anim.FrameCount < 1 || anim.FrameCount > validatedMaxFrames || len(anim.Frames) != anim.FrameCount {
		return fmt.Errorf("animation has %d frames; the validated range is 1..%d", anim.FrameCount, validatedMaxFrames)
	}
	if anim.FrameDelayMS < 1 || anim.FrameDelayMS > 255 {
		return fmt.Errorf("frame delay %d is outside 1..255 ms", anim.FrameDelayMS)
	}
	need := validatedWidth * validatedHeight * 3
	for i := range anim.Frames {
		if len(anim.Frames[i].Pixels) != need {
			return fmt.Errorf("frame %d has %d RGB bytes; expected %d", i, len(anim.Frames[i].Pixels), need)
		}
	}
	return nil
}

// ReadyRequest builds the 64-byte GET_SCREEN_24BITDATA 0xA9 readiness query.
// Its shape was recovered from the official HUB and confirmed in a capture:
//
//	A9 00 <frameCount> <delay> <lengthLo> <lengthHi> 00 <checksum> 00 00 41 07 ...
//
// Bytes 10 and 11 are the low bytes of the 65x7 rectangle.
func ReadyRequest(anim *Animation) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if err := validateAnimation(anim); err != nil {
		return frame, err
	}
	length := anim.Width * anim.Height * 3
	frame[0] = CmdGetScreenData
	frame[1] = 0
	frame[2] = byte(anim.FrameCount)
	frame[3] = byte(anim.FrameDelayMS)
	frame[4] = byte(length)
	frame[5] = byte(length >> 8)
	frame[10] = byte(anim.Width)
	frame[11] = byte(anim.Height)
	protocol.Finalize(&frame, protocol.ChecksumBit7)
	return frame, nil
}

// ScreenBlock builds one SET_SCREEN_24BITDATA 0x29 block for frameIndex and
// zero-based blockIndex. The frame bytes are sent in column-major order (the
// file/thumbnail representation is row-major). A frame has 25 blocks: 24 of
// 56 bytes and a final block of 21 bytes. Captured official BK traffic
// matches this layout byte-for-byte:
//
//	29 <frame> <frameCount> <delay> <block> 00 <len> <checksum> <56 data bytes>
//
// The last block has only the remaining data bytes; the rest stays zero.
func ScreenBlock(anim *Animation, frameIndex, blockIndex int) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if err := validateAnimation(anim); err != nil {
		return frame, err
	}
	if frameIndex < 0 || frameIndex >= anim.FrameCount {
		return frame, fmt.Errorf("frame index %d outside 0..%d", frameIndex, anim.FrameCount-1)
	}
	if blockIndex < 0 || blockIndex >= blockCount {
		return frame, fmt.Errorf("block index %d outside 0..%d", blockIndex, blockCount-1)
	}
	data := anim.wireFrame(frameIndex)
	offset := blockIndex * blockBytes
	n := len(data) - offset
	if n > blockBytes {
		n = blockBytes
	}
	if n <= 0 {
		return frame, fmt.Errorf("frame %d block %d has no data", frameIndex, blockIndex)
	}
	frame[0] = CmdSetScreenData
	frame[1] = byte(frameIndex)
	frame[2] = byte(anim.FrameCount)
	frame[3] = byte(anim.FrameDelayMS)
	frame[4] = byte(blockIndex)
	frame[5] = 0
	frame[6] = byte(n)
	copy(frame[8:], data[offset:offset+n])
	protocol.Finalize(&frame, protocol.ChecksumBit7)
	return frame, nil
}

// isReadyResponse accepts the normal response A9 01 ... and, defensively,
// the report-ID-prefixed form 00 A9 01 ... (the HID transport normally strips
// the leading report ID before this point).
func isReadyResponse(resp []byte) bool {
	if len(resp) >= 2 && resp[0] == CmdGetScreenData && resp[1] == 1 {
		return true
	}
	return len(resp) >= 3 && resp[0] == 0 && resp[1] == CmdGetScreenData && resp[2] == 1
}

// UploadAnimation sends one validated preset to a supported XL98. It first
// polls GET_SCREEN_24BITDATA until the HUB-style acknowledgement (A9 01),
// then sends every frame block in order without probing or retrying a block.
// It never sends the mode switch itself: callers can use SetAnimationMode to
// turn the clock-screen mode back into the user-animation mode.
func UploadAnimation(t protocol.Transport, anim *Animation, opts *UploadOptions) (UploadResult, error) {
	var result UploadResult
	if err := validateAnimation(anim); err != nil {
		return result, err
	}
	o := DefaultUploadOptions
	if opts != nil {
		o = opts.withDefaults()
	}
	if o.ReadyAttempts < 1 || o.ReadyAttempts > 1000 {
		return result, fmt.Errorf("ReadyAttempts must be within 1..1000")
	}
	ready, err := ReadyRequest(anim)
	if err != nil {
		return result, err
	}
	send := protocol.NewSession(t)
	// The official AccessData helper waits 125 ms after the SET_FEATURE of an
	// A9 poll before reading the changed status. Without that gap, a readback
	// immediately after SendFeature just returns the echoed request (status
	// byte 0) and rapid re-sends can restart the device's processing window.
	send.Settle = o.ReadyInterval
	send.Timeout = 800 * time.Millisecond
	send.RetryInterval = 5 * time.Millisecond
	readySeen := false
	var lastResp []byte
	for attempt := 0; attempt < o.ReadyAttempts; attempt++ {
		if o.ReadyInterval > 0 {
			time.Sleep(o.ReadyInterval)
		}
		resp, err := send.Query(ready)
		result.ReadyPolls++
		if err != nil {
			return result, fmt.Errorf("screen readiness poll %d: %w", attempt+1, err)
		}
		lastResp = append(lastResp[:0], resp[:]...)
		if isReadyResponse(resp[:]) {
			readySeen = true
			break
		}
	}
	if !readySeen {
		return result, fmt.Errorf("screen did not become ready after %d A9 polls (last response: % X)", o.ReadyAttempts, lastResp[:min(len(lastResp), 16)])
	}
	if o.BeforeFrames > 0 {
		time.Sleep(o.BeforeFrames)
	}
	for fi := 0; fi < anim.FrameCount; fi++ {
		for bi := 0; bi < blockCount; bi++ {
			block, err := ScreenBlock(anim, fi, bi)
			if err != nil {
				return result, err
			}
			if err := t.SendFeature(block[:]); err != nil {
				return result, fmt.Errorf("send screen frame %d block %d: %w", fi, bi, err)
			}
			result.Blocks++
			if o.BetweenBlocks > 0 {
				time.Sleep(o.BetweenBlocks)
			}
		}
		result.Frames++
		result.Bytes += len(anim.Frames[fi].Pixels)
	}
	if o.AfterUpload > 0 {
		time.Sleep(o.AfterUpload)
	}
	return result, nil
}

// AnimationModeFrame builds the 9-byte payload for the official
// "动画显示" switch: 2B <0x42 user animation | 0x40 clock> 04 04 00 B4 B4 B4 <BIT8 checksum>.
// The checksum sits at byte 8, so this command uses BIT8 rather than the
// BIT7 checksum used by screen data frames.
func AnimationModeFrame(on bool) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	mode := AnimationModeOFF
	if on {
		mode = AnimationModeON
	}
	frame[0] = CmdSetOLEDEffect
	frame[1] = mode
	frame[2] = 4
	frame[3] = 4
	frame[4] = 0
	frame[5], frame[6], frame[7] = 0xB4, 0xB4, 0xB4
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// ClockTimeFrame builds the SET_OLEDCLOCK 0x28 payload observed after the
// official HUB switches its animation switch off. Bytes 8..14 are year
// big-endian, month, day, hour, minute and second; byte 15 is zero. The
// capture's 07 EB 01 03 00 1E 0E 00 is 2027-01-03 00:30:14. There is no
// weekday field in the wire format.
func ClockTimeFrame(t time.Time) [protocol.ReportSize]byte {
	var frame [protocol.ReportSize]byte
	frame[0] = CmdSetOLEDClock
	frame[8] = byte(t.Year() >> 8)
	frame[9] = byte(t.Year())
	frame[10] = byte(t.Month())
	frame[11] = byte(t.Day())
	frame[12] = byte(t.Hour())
	frame[13] = byte(t.Minute())
	frame[14] = byte(t.Second())
	protocol.Finalize(&frame, protocol.ChecksumBit7)
	return frame
}

// SetAnimationMode sends only the official mode-switch frame. It does not
// upload or clear animation data. On=true shows the previously stored user
// animation; on=false switches to the clock screen.
func SetAnimationMode(t protocol.Transport, on bool) error {
	frame, err := AnimationModeFrame(on)
	if err != nil {
		return err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return fmt.Errorf("send screen mode switch: %w", err)
	}
	return nil
}

// SetClockMode reproduces the OFF branch of the official animation switch:
// switch to LedClock (0x40), wait 30 ms, then send the local time (0x28).
// The caller passes now so the timestamp can be tested deterministically.
func SetClockMode(t protocol.Transport, now time.Time) error {
	frame, err := AnimationModeFrame(false)
	if err != nil {
		return err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return fmt.Errorf("send clock-mode switch: %w", err)
	}
	time.Sleep(30 * time.Millisecond)
	clock := ClockTimeFrame(now)
	if err := t.SendFeature(clock[:]); err != nil {
		return fmt.Errorf("send clock time: %w", err)
	}
	return nil
}
