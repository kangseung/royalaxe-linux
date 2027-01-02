package control

import (
	"fmt"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

// PostWriteSilence is deliberately much longer than the official front end's
// nominal delay. Public Y98/D98 tests reported that commands sent while a
// lighting write is committing can wedge the configuration channel. The lab
// write to XL98 firmware 0x0113 used this value successfully.
const PostWriteSilence = 3 * time.Second

// WaitReady performs a sparse GET_REV check after the caller has already
// waited PostWriteSilence. It does not send a command before that silence.
func WaitReady(t protocol.Transport) error {
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(2 * time.Second)
		}
		s := protocol.NewSession(t)
		s.Timeout = 2 * time.Second
		s.RetryInterval = 250 * time.Millisecond
		resp, err := s.Query(protocol.NewRequest(protocol.CmdGetRevision, 0))
		if err == nil && resp[0] == protocol.CmdGetRevision {
			return nil
		}
	}
	return fmt.Errorf("keyboard did not answer GET_REV after the write; do not retry writes")
}

// SetMainBrightness performs exactly one validated lighting write, waits
// without sending anything, and reads the state back. It never retries the
// write. The returned snapshot (when a snapshot can be read) is useful for
// showing the actual on-device state after an error.
func SetMainBrightness(t protocol.Transport, before *probe.Snapshot, brightness int) (probe.Snapshot, error) {
	if !MainBrightnessSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("write is not validated for this model/firmware")
	}
	if brightness < 1 || brightness > 4 {
		return probe.Snapshot{}, fmt.Errorf("brightness must be between 1 and 4")
	}
	if before.MainLight.Brightness == brightness {
		after := *before
		AddCapabilities(&after)
		return after, nil
	}
	frame, err := MainBrightnessFrame(before.MainLight, brightness)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send brightness write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.MainLight == nil {
		return after, fmt.Errorf("readback did not contain main-light state")
	}
	if after.MainLight.Brightness != brightness {
		return after, fmt.Errorf("readback brightness is %d, wanted %d", after.MainLight.Brightness, brightness)
	}
	sameOtherFields := *after.MainLight
	sameOtherFields.Brightness = before.MainLight.Brightness
	if sameOtherFields != *before.MainLight {
		// Only brightness was supposed to change. Do not send a second write
		// automatically; report the actual state to the caller.
		return after, fmt.Errorf("readback changed fields other than brightness")
	}
	return after, nil
}

// SetSideBrightness is the side-light equivalent of SetMainBrightness. It is
// a separate function so the command byte and speed encoding stay explicit.
func SetSideBrightness(t protocol.Transport, before *probe.Snapshot, brightness int) (probe.Snapshot, error) {
	if !SideBrightnessSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("side-light write is not validated for this model/firmware")
	}
	if brightness < 1 || brightness > 4 {
		return probe.Snapshot{}, fmt.Errorf("brightness must be between 1 and 4")
	}
	if before.SideLight.Brightness == brightness {
		after := *before
		AddCapabilities(&after)
		return after, nil
	}
	frame, err := SideBrightnessFrame(before.SideLight, brightness)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send side-light brightness write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.SideLight == nil {
		return after, fmt.Errorf("readback did not contain side-light state")
	}
	if after.SideLight.Brightness != brightness {
		return after, fmt.Errorf("readback brightness is %d, wanted %d", after.SideLight.Brightness, brightness)
	}
	sameOtherFields := *after.SideLight
	sameOtherFields.Brightness = before.SideLight.Brightness
	if sameOtherFields != *before.SideLight {
		return after, fmt.Errorf("readback changed fields other than brightness")
	}
	return after, nil
}

// SetMainSpeed changes only the main-light speed field and verifies the
// readback. It has the same quiet period and no-retry rule as the brightness
// operations.
func SetMainSpeed(t protocol.Transport, before *probe.Snapshot, speed int) (probe.Snapshot, error) {
	if !MainSpeedSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("main-light speed write is not validated for this model/firmware")
	}
	if speed < 0 || speed > 4 {
		return probe.Snapshot{}, fmt.Errorf("speed must be between 0 and 4")
	}
	if before.MainLight.Speed == speed {
		after := *before
		AddCapabilities(&after)
		return after, nil
	}
	frame, err := MainSpeedFrame(before.MainLight, speed)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send main-light speed write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.MainLight == nil {
		return after, fmt.Errorf("readback did not contain main-light state")
	}
	if after.MainLight.Speed != speed {
		return after, fmt.Errorf("readback speed is %d, wanted %d", after.MainLight.Speed, speed)
	}
	sameOtherFields := *after.MainLight
	sameOtherFields.Speed = before.MainLight.Speed
	if sameOtherFields != *before.MainLight {
		return after, fmt.Errorf("readback changed fields other than speed")
	}
	return after, nil
}

// SetMainAlwaysOn switches the main light to the official non-dazzle
// "LightAlwaysOn" mode with a chosen RGB color and brightness. It is only a
// lab-validated operation for XL98 firmware 0x0113.
func SetMainAlwaysOn(t protocol.Transport, before *probe.Snapshot, color string, brightness int) (probe.Snapshot, error) {
	if !MainAlwaysOnSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("main-light mode write is not validated for this model/firmware")
	}
	wantRGB, err := normalizedRGB(color)
	if err != nil {
		return probe.Snapshot{}, err
	}
	frame, err := MainAlwaysOnFrame(wantRGB, brightness)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send main-light always-on write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.MainLight == nil {
		return after, fmt.Errorf("readback did not contain main-light state")
	}
	if after.MainLight.Mode != 1 || after.MainLight.Option != 7 ||
		after.MainLight.Brightness != brightness || after.MainLight.RGB != wantRGB {
		return after, fmt.Errorf("readback main-light mode/color did not match the validated AlwaysOn request")
	}
	return after, nil
}

// RestoreMainLight is a hardware-lab helper: it sends the exact frame for a
// previously captured main-light state and verifies readback equality.
func RestoreMainLight(t protocol.Transport, original *probe.LightState) (probe.Snapshot, error) {
	if original == nil {
		return probe.Snapshot{}, fmt.Errorf("no original light state")
	}
	frame, err := MainStateFrame(original)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send main-light restore: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.MainLight == nil || *after.MainLight != *original {
		return after, fmt.Errorf("readback did not match the original main-light state")
	}
	return after, nil
}

// SetMainBreath switches the main light to the official non-dazzle LightBreath
// mode with the chosen RGB, brightness and speed. It is a lab-validated
// operation for XL98 firmware 0x0113.
func SetMainBreath(t protocol.Transport, before *probe.Snapshot, color string, brightness, speed int) (probe.Snapshot, error) {
	if !MainBreathSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("main-light Breath write is not validated for this model/firmware")
	}
	wantRGB, err := normalizedRGB(color)
	if err != nil {
		return probe.Snapshot{}, err
	}
	frame, err := MainBreathFrame(wantRGB, brightness, speed)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send main-light Breath write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.MainLight == nil {
		return after, fmt.Errorf("readback did not contain main-light state")
	}
	if after.MainLight.Mode != 2 || after.MainLight.Option != 7 ||
		after.MainLight.Brightness != brightness || after.MainLight.RGB != wantRGB {
		return after, fmt.Errorf("readback main-light mode/color did not match the validated Breath request")
	}
	// On a Raindrop -> Breath transition the firmware can retain an internal
	// Breath speed from its previous Breath session rather than the speed byte
	// in this frame. Only compare/request speed when already in Breath; the
	// separate main-light speed operation can adjust it after the transition.
	if before.MainLight.Mode == 2 && after.MainLight.Speed != speed {
		return after, fmt.Errorf("readback main-light speed is %d, wanted %d", after.MainLight.Speed, speed)
	}
	return after, nil
}

// SetSideAlwaysOn switches the side light to the official non-dazzle AlwaysOn
// branch with the chosen RGB and current-style brightness. It is validated
// only on XL98 firmware 0x0113.
func SetSideAlwaysOn(t protocol.Transport, before *probe.Snapshot, color string, brightness int) (probe.Snapshot, error) {
	if !SideAlwaysOnSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("side-light AlwaysOn write is not validated for this model/firmware")
	}
	wantRGB, err := normalizedRGB(color)
	if err != nil {
		return probe.Snapshot{}, err
	}
	frame, err := SideAlwaysOnFrame(wantRGB, brightness)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send side-light AlwaysOn write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.SideLight == nil {
		return after, fmt.Errorf("readback did not contain side-light state")
	}
	if after.SideLight.Mode != 1 || after.SideLight.Option != 7 ||
		after.SideLight.Brightness != brightness || after.SideLight.RGB != wantRGB {
		return after, fmt.Errorf("readback side-light mode/color/brightness did not match the validated AlwaysOn request")
	}
	return after, nil
}

// RestoreSideLight is a hardware-lab helper: it sends the exact frame for a
// previously captured side-light state and verifies readback equality.
func RestoreSideLight(t protocol.Transport, original *probe.LightState) (probe.Snapshot, error) {
	if original == nil {
		return probe.Snapshot{}, fmt.Errorf("no original side-light state")
	}
	frame, err := SideStateFrame(original)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send side-light restore: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.SideLight == nil || *after.SideLight != *original {
		return after, fmt.Errorf("readback did not match the original side-light state")
	}
	return after, nil
}

// SetSideBreath switches the side light to the official non-dazzle
// LightBreath branch on XL98 firmware 0x0113.
func SetSideBreath(t protocol.Transport, before *probe.Snapshot, color string, brightness, speed int) (probe.Snapshot, error) {
	if !SideBreathSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("side-light Breath write is not validated for this model/firmware")
	}
	wantRGB, err := normalizedRGB(color)
	if err != nil {
		return probe.Snapshot{}, err
	}
	frame, err := SideBreathFrame(wantRGB, brightness, speed)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send side-light Breath write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.SideLight == nil {
		return after, fmt.Errorf("readback did not contain side-light state")
	}
	if after.SideLight.Mode != 2 || after.SideLight.Option != 7 ||
		after.SideLight.Brightness != brightness || after.SideLight.RGB != wantRGB {
		return after, fmt.Errorf("readback side-light mode/color did not match the validated Breath request")
	}
	if before.SideLight.Mode == 2 && after.SideLight.Speed != speed {
		return after, fmt.Errorf("readback side-light speed is %d, wanted %d", after.SideLight.Speed, speed)
	}
	return after, nil
}

// SetSideSpeed changes only the side-light speed field and verifies readback.
// The quiet period and no-retry rule match the other validated writes.
func SetSideSpeed(t protocol.Transport, before *probe.Snapshot, speed int) (probe.Snapshot, error) {
	if !SideSpeedSupported(*before) {
		return probe.Snapshot{}, fmt.Errorf("side-light speed write is not validated for this model/firmware")
	}
	if speed < 0 || speed > 4 {
		return probe.Snapshot{}, fmt.Errorf("speed must be between 0 and 4")
	}
	if before.SideLight.Speed == speed {
		after := *before
		AddCapabilities(&after)
		return after, nil
	}
	frame, err := SideSpeedFrame(before.SideLight, speed)
	if err != nil {
		return probe.Snapshot{}, err
	}
	if err := t.SendFeature(frame[:]); err != nil {
		return probe.Snapshot{}, fmt.Errorf("send side-light speed write: %w", err)
	}
	time.Sleep(PostWriteSilence)
	if err := WaitReady(t); err != nil {
		return probe.Snapshot{}, err
	}
	after := probe.ReadSnapshot(t)
	AddCapabilities(&after)
	if after.SideLight == nil {
		return after, fmt.Errorf("readback did not contain side-light state")
	}
	if after.SideLight.Speed != speed {
		return after, fmt.Errorf("readback speed is %d, wanted %d", after.SideLight.Speed, speed)
	}
	sameOtherFields := *after.SideLight
	sameOtherFields.Speed = before.SideLight.Speed
	if sameOtherFields != *before.SideLight {
		return after, fmt.Errorf("readback changed side-light fields other than speed")
	}
	return after, nil
}
