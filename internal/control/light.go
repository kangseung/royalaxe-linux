// Package control contains the first deliberately narrow,
// hardware-validated write operations. It is separate from probe so the read
// path cannot accidentally gain a SET command.
package control

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

const (
	cmdSetLEDParam  byte = 0x07
	cmdSetSLEDParam byte = 0x08

	// The exact model/firmware pair for which main-light brightness was
	// written, read back and restored in the 2027-01-02 hardware test.
	validatedModelID = 932
	validatedFW      = 0x0113

	MainBrightnessCapability = "mainLight.brightness"
	SideBrightnessCapability = "sideLight.brightness"
	MainSpeedCapability      = "mainLight.speed"
	MainAlwaysOnCapability   = "mainLight.alwaysOn"
	MainBreathCapability     = "mainLight.breath"
	SideAlwaysOnCapability   = "sideLight.alwaysOn"
	SideBreathCapability     = "sideLight.breath"
	SideSpeedCapability      = "sideLight.speed"
)

func validatedDevice(s probe.Snapshot) bool {
	return s.ModelID != nil && *s.ModelID == validatedModelID &&
		s.Firmware != nil && *s.Firmware == validatedFW
}

// MainBrightnessSupported is a conservative gate. The official HnG2 setter
// covers more modes and models, but only this XL98 firmware was actually
// written to in the lab.
func MainBrightnessSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.MainLight != nil
}

func SideBrightnessSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.SideLight != nil
}

func MainSpeedSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.MainLight != nil
}

func MainAlwaysOnSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.MainLight != nil
}

func MainBreathSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.MainLight != nil
}

func SideAlwaysOnSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.SideLight != nil
}

func SideBreathSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.SideLight != nil
}

func SideSpeedSupported(s probe.Snapshot) bool {
	return validatedDevice(s) && s.SideLight != nil
}

func AddCapabilities(s *probe.Snapshot) {
	var capabilities []string
	if MainBrightnessSupported(*s) {
		capabilities = append(capabilities, MainBrightnessCapability)
	}
	if SideBrightnessSupported(*s) {
		capabilities = append(capabilities, SideBrightnessCapability)
	}
	if MainSpeedSupported(*s) {
		capabilities = append(capabilities, MainSpeedCapability)
	}
	if MainAlwaysOnSupported(*s) {
		capabilities = append(capabilities, MainAlwaysOnCapability)
	}
	if MainBreathSupported(*s) {
		capabilities = append(capabilities, MainBreathCapability)
	}
	if SideAlwaysOnSupported(*s) {
		capabilities = append(capabilities, SideAlwaysOnCapability)
	}
	if SideBreathSupported(*s) {
		capabilities = append(capabilities, SideBreathCapability)
	}
	if SideSpeedSupported(*s) {
		capabilities = append(capabilities, SideSpeedCapability)
	}
	s.WriteCapabilities = capabilities
}

// MainBrightnessFrame builds the same frame as HnG2.setLightSetting for an
// existing main-light state while preserving mode, speed, option and RGB.
// The official setter uses checksum type BIT8, unlike the GET commands.
func MainBrightnessFrame(light *probe.LightState, brightness int) ([protocol.ReportSize]byte, error) {
	return brightnessFrame(cmdSetLEDParam, light, brightness, true)
}

// SideBrightnessFrame uses SET_SLEDPARAM (0x08). Its speed byte is stored raw
// rather than as the main light's MAXSPEED-speed form; the XL98 capture and
// official getSLEDParam agree on that difference.
func SideBrightnessFrame(light *probe.LightState, brightness int) ([protocol.ReportSize]byte, error) {
	return brightnessFrame(cmdSetSLEDParam, light, brightness, false)
}

func brightnessFrame(command byte, light *probe.LightState, brightness int, invertSpeed bool) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if light == nil || brightness < 1 || brightness > 4 {
		return frame, fmt.Errorf("brightness must be between 1 and 4")
	}
	if light.Speed < 0 || light.Speed > 4 {
		return frame, fmt.Errorf("speed %d is outside 0..4", light.Speed)
	}
	rgb := strings.TrimPrefix(strings.ToUpper(light.RGB), "#")
	b, err := hex.DecodeString(rgb)
	if err != nil || len(b) != 3 {
		return frame, fmt.Errorf("invalid RGB %q", light.RGB)
	}
	frame[0] = command
	frame[1] = byte(light.Mode)
	frame[2] = byte(light.Speed)
	if invertSpeed {
		frame[2] = byte(4 - light.Speed) // official main setter stores MAXSPEED - speed
	}
	frame[3] = byte(brightness)
	frame[4] = byte(light.Option)
	frame[5], frame[6], frame[7] = b[0], b[1], b[2]
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// MainSpeedFrame changes only the main-light speed field. The official
// getLightSetting result is MAXSPEED - raw[2], so the frame stores 4 - speed.
// It preserves the current mode, brightness, option and RGB.
func MainSpeedFrame(light *probe.LightState, speed int) ([protocol.ReportSize]byte, error) {
	if light == nil || speed < 0 || speed > 4 {
		return [protocol.ReportSize]byte{}, fmt.Errorf("speed must be between 0 and 4")
	}
	frame, err := MainBrightnessFrame(light, light.Brightness)
	if err != nil {
		return frame, err
	}
	frame[2] = byte(4 - speed)
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

func parseRGB(color string) ([3]byte, error) {
	var rgb [3]byte
	text := strings.TrimPrefix(strings.ToUpper(color), "#")
	b, err := hex.DecodeString(text)
	if err != nil || len(b) != 3 {
		return rgb, fmt.Errorf("invalid RGB %q (want RRGGBB)", color)
	}
	copy(rgb[:], b)
	return rgb, nil
}

func normalizedRGB(color string) (string, error) {
	rgb, err := parseRGB(color)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2]), nil
}

// MainAlwaysOnFrame builds the official "LightAlwaysOn" variant of
// HnG2.setLightSetting: mode 1, a non-dazzle option (7), chosen RGB, current
// brightness, and a zero raw speed field (the mode does not use speed).
func MainAlwaysOnFrame(color string, brightness int) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if brightness < 1 || brightness > 4 {
		return frame, fmt.Errorf("brightness must be between 1 and 4")
	}
	rgb, err := parseRGB(color)
	if err != nil {
		return frame, err
	}
	frame[0], frame[1], frame[2], frame[3], frame[4] = cmdSetLEDParam, 1, 0, byte(brightness), 7
	frame[5], frame[6], frame[7] = rgb[0], rgb[1], rgb[2]
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// MainStateFrame rebuilds the official main-light setter payload from a
// complete LightState. It is used only by the reversible hardware lab to
// restore a captured original state after a mode experiment.
func MainStateFrame(light *probe.LightState) ([protocol.ReportSize]byte, error) {
	return brightnessFrame(cmdSetLEDParam, light, light.Brightness, true)
}

// MainBreathFrame builds the official non-dazzle LightBreath (mode 2)
// variant: current brightness, selected speed and RGB, option 7.
func MainBreathFrame(color string, brightness, speed int) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if brightness < 1 || brightness > 4 {
		return frame, fmt.Errorf("brightness must be between 1 and 4")
	}
	if speed < 0 || speed > 4 {
		return frame, fmt.Errorf("speed must be between 0 and 4")
	}
	rgb, err := parseRGB(color)
	if err != nil {
		return frame, err
	}
	frame[0], frame[1], frame[2], frame[3], frame[4] = cmdSetLEDParam, 2, byte(4-speed), byte(brightness), 7
	frame[5], frame[6], frame[7] = rgb[0], rgb[1], rgb[2]
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// SideAlwaysOnFrame builds the official side-light non-dazzle AlwaysOn form:
// SET_SLEDPARAM, mode 1, raw speed 0, chosen brightness, option 7 and RGB.
func SideAlwaysOnFrame(color string, brightness int) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if brightness < 1 || brightness > 4 {
		return frame, fmt.Errorf("brightness must be between 1 and 4")
	}
	rgb, err := parseRGB(color)
	if err != nil {
		return frame, err
	}
	frame[0], frame[1], frame[2], frame[3], frame[4] = cmdSetSLEDParam, 1, 0, byte(brightness), 7
	frame[5], frame[6], frame[7] = rgb[0], rgb[1], rgb[2]
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// SideStateFrame rebuilds the side-light setter payload from a complete state.
// It is used only by the reversible hardware lab to restore the captured state.
func SideStateFrame(light *probe.LightState) ([protocol.ReportSize]byte, error) {
	return brightnessFrame(cmdSetSLEDParam, light, light.Brightness, false)
}

// SideBreathFrame builds the official side-light non-dazzle LightBreath form:
// SET_SLEDPARAM, mode 2, raw speed, chosen brightness, option 7 and RGB.
func SideBreathFrame(color string, brightness, speed int) ([protocol.ReportSize]byte, error) {
	var frame [protocol.ReportSize]byte
	if brightness < 1 || brightness > 4 {
		return frame, fmt.Errorf("brightness must be between 1 and 4")
	}
	if speed < 0 || speed > 4 {
		return frame, fmt.Errorf("speed must be between 0 and 4")
	}
	rgb, err := parseRGB(color)
	if err != nil {
		return frame, err
	}
	frame[0], frame[1], frame[2], frame[3], frame[4] = cmdSetSLEDParam, 2, byte(speed), byte(brightness), 7
	frame[5], frame[6], frame[7] = rgb[0], rgb[1], rgb[2]
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}

// SideSpeedFrame changes only the side-light speed field. Unlike the main
// light, the side-light speed field is stored raw.
func SideSpeedFrame(light *probe.LightState, speed int) ([protocol.ReportSize]byte, error) {
	if light == nil || speed < 0 || speed > 4 {
		return [protocol.ReportSize]byte{}, fmt.Errorf("speed must be between 0 and 4")
	}
	frame, err := brightnessFrame(cmdSetSLEDParam, light, light.Brightness, false)
	if err != nil {
		return frame, err
	}
	frame[2] = byte(speed)
	protocol.Finalize(&frame, protocol.ChecksumBit8)
	return frame, nil
}
