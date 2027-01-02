// Package probe reads harmless diagnostic registers from a supported keyboard.
// It deliberately contains no SET commands.
package probe

import (
	"encoding/hex"
	"fmt"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/devices"
	"github.com/kangseung/royalaxe-linux/internal/protocol"
)

type BatteryReading struct {
	Percent  int `json:"percent"`
	Charging int `json:"chargingStatus"`
}

type KeyboardOptions struct {
	LockWindows  bool `json:"lockWindows"`
	SystemMode   int  `json:"systemMode"`
	SwapWASD     bool `json:"swapWASD"`
	LightOff     bool `json:"lightOff"`
	SideLightOff bool `json:"sideLightOff"`
	KeyboardMode bool `json:"keyboardMode"`
	LockKeyboard bool `json:"lockKeyboard"`
	FnLayout     bool `json:"fnLayout"`
	PowerSaving  int  `json:"powerSaving"`
}

type LightState struct {
	Mode       int    `json:"mode"`
	ModeName   string `json:"modeName"`
	Speed      int    `json:"speed"`
	Brightness int    `json:"brightness"`
	Option     int    `json:"option"`
	RGB        string `json:"rgb"`
}

// OLEDEffect is the optional GET_OLEDEFFECT 0xAB snapshot. The field meanings
// follow the official YC500ROYALAXECommon.getOledEffect decoder; its type names
// are retained verbatim in ModeName.
type OLEDEffect struct {
	Mode     int    `json:"mode"`
	ModeName string `json:"modeName"`
	RawSpeed int    `json:"rawSpeed"`
	Value    int    `json:"value"`
	Option   int    `json:"option"`
	RGB      string `json:"rgb"`
}

type Snapshot struct {
	Path        string            `json:"path"`
	DeviceName  string            `json:"deviceName,omitempty"`
	ModelID     *int              `json:"modelId,omitempty"`
	Model       string            `json:"model,omitempty"`
	Internal    string            `json:"internalModel,omitempty"`
	Firmware    *uint16           `json:"firmware,omitempty"`
	FirmwareHex string            `json:"firmwareHex,omitempty"`
	Battery     *BatteryReading   `json:"battery,omitempty"`
	Profile     *int              `json:"profile,omitempty"`
	ReportRate  *int              `json:"reportRateHz,omitempty"`
	Options     *KeyboardOptions  `json:"keyboardOptions,omitempty"`
	MainLight   *LightState       `json:"mainLight,omitempty"`
	SideLight   *LightState       `json:"sideLight,omitempty"`
	OLEDEffect  *OLEDEffect       `json:"oledEffect,omitempty"`
	Raw         map[string]string `json:"rawResponses"`
	Errors      []string          `json:"errors,omitempty"`
	CapturedAt  string            `json:"capturedAt"`
	ReadOnly    bool              `json:"readOnly"`
	// WriteCapabilities is filled by control.AddCapabilities after a read;
	// probe itself never performs a write.
	WriteCapabilities []string `json:"writeCapabilities,omitempty"`
}

var lightModeNames = map[int]string{
	0:  "关闭",
	1:  "常亮",
	2:  "呼吸",
	3:  "霓虹",
	4:  "波浪",
	5:  "涟漪",
	6:  "雨滴",
	7:  "蛇形",
	8:  "按键触发",
	9:  "汇聚",
	10: "正弦波",
	11: "万花筒",
	12: "线波",
	13: "自定义灯图",
	14: "激光",
	15: "环形波",
	16: "炫彩",
	17: "下雨",
	18: "流星",
	19: "按键熄灭",
	20: "音乐律动 3",
	21: "屏幕取色",
	22: "音乐律动 2",
	23: "列车",
	24: "烟花",
	66: "用户颜色",
}

// windowsXL98LightModeNames are the 19 names shown by the official Windows
// ROYALAXE HUB for XL98 (Dev/kb/XL98/KB.ini LedOpt* comments and
// Text/sc/ven.xml). The numeric mode byte is the first LedOpt field, not the
// ledN label index: for example 15 is 峰回路转 and 22 is 音乐律动.
var windowsXL98LightModeNames = map[int]string{
	0:  "关闭",
	1:  "常亮",
	2:  "呼吸",
	3:  "光谱循环",
	4:  "随波逐流",
	5:  "碧波荡漾",
	6:  "繁星点点",
	7:  "川流不息",
	8:  "如影随形",
	9:  "重峦叠嶂",
	10: "正弦波",
	11: "彩泉涌动",
	12: "百花争艳",
	14: "一石二鸟",
	15: "峰回路转",
	16: "多彩纵横",
	17: "漫天飞雪",
	18: "流星",
	19: "踏雪无痕",
	22: "音乐律动",
}

func LightModeName(mode int) string {
	if name, ok := lightModeNames[mode]; ok {
		return name
	}
	return fmt.Sprintf("未知模式 (0x%02x)", mode)
}

func lightModeNameForModel(modelID, mode int) string {
	if modelID == 932 {
		if name, ok := windowsXL98LightModeNames[mode]; ok {
			return name
		}
		return fmt.Sprintf("模式 %d", mode)
	}
	return LightModeName(mode)
}

// ReadSnapshot runs only GET queries. Callers must ensure the transport is a
// supported keyboard's feature-report interface.
func ReadSnapshot(t protocol.Transport) Snapshot {
	start := time.Now()
	s := protocol.NewSession(t)
	snap := Snapshot{
		Raw:        make(map[string]string),
		CapturedAt: start.UTC().Format(time.RFC3339),
		ReadOnly:   true,
	}

	query := func(label string, command, profile byte, args ...byte) ([]byte, bool) {
		resp, err := s.Query(protocol.NewRequest(command, profile, args...))
		if err != nil {
			snap.Errors = append(snap.Errors, fmt.Sprintf("%s: %v", label, err))
			return nil, false
		}
		snap.Raw[label] = hex.EncodeToString(resp[:])
		return resp[:], true
	}

	if info, ok := query("GET_INFOR", protocol.CmdGetInfo, 0); ok {
		if id, valid := protocol.Uint16LE(info, 1); valid {
			modelID := int(id)
			snap.ModelID = &modelID
			if model, found := devices.Lookup(modelID); found {
				snap.Model = model.DisplayName
				snap.Internal = model.Internal
			}
		}
	}

	if rev, ok := query("GET_REV", protocol.CmdGetRevision, 0); ok {
		if version, valid := protocol.Uint16LE(rev, 1); valid {
			snap.Firmware = &version
			snap.FirmwareHex = fmt.Sprintf("0x%04X", version)
		}
	}

	var profile int
	if resp, ok := query("GET_PROFILE", protocol.CmdGetProfile, 0); ok {
		profile = int(resp[1])
		snap.Profile = &profile
	}

	if resp, ok := query("GET_BATTERY", protocol.CmdGetBattery, 0); ok {
		snap.Battery = &BatteryReading{Percent: int(resp[1]), Charging: int(resp[2])}
	}

	if resp, ok := query("GET_REPORT", protocol.CmdGetReport, byte(profile)); ok {
		var hz int
		switch resp[2] {
		case 1:
			hz = 1000
		case 2:
			hz = 500
		case 4:
			hz = 250
		case 8:
			hz = 125
		}
		if hz != 0 {
			snap.ReportRate = &hz
		}
	}

	if resp, ok := query("GET_KBOPTION", protocol.CmdGetKBOption, byte(profile)); ok {
		opts := &KeyboardOptions{
			LockWindows:  resp[2]&0x01 != 0,
			SystemMode:   int((resp[2] >> 1) & 0x03),
			SwapWASD:     resp[2]&0x08 != 0,
			LightOff:     resp[2]&0x10 != 0,
			SideLightOff: resp[2]&0x20 != 0,
			KeyboardMode: resp[2]&0x40 != 0,
			LockKeyboard: resp[2]&0x80 != 0,
			FnLayout:     resp[3]&0x01 != 0,
			PowerSaving:  int(resp[4]),
		}
		snap.Options = opts
	}

	// For LEDPARAM/SLEDPARAM byte 1 is not a profile selector in the
	// official front end; its getter leaves it zero. (The SET side uses
	// byte 1 for the new light mode.)
	if resp, ok := query("GET_LEDPARAM", protocol.CmdGetLEDParam, 0); ok {
		modelID := 0
		if snap.ModelID != nil {
			modelID = *snap.ModelID
		}
		snap.MainLight = parseLight(resp, true, modelID)
	}
	if resp, ok := query("GET_SLEDPARAM", protocol.CmdGetSLEDParam, 0); ok {
		// The official main-light getter returns MAXSPEED - raw[2]; the
		// side-light getter returns raw[2] directly. Verified against the
		// HnG2 getSLEDParam code and the XL98 USB capture.
		modelID := 0
		if snap.ModelID != nil {
			modelID = *snap.ModelID
		}
		snap.SideLight = parseLight(resp, false, modelID)
	}

	// Optional screen-effect state, verified on XL98. It is deliberately kept
	// out of the config-write path and does not turn a failed optional query
	// into a general probe failure.
	if resp, err := s.Query(protocol.NewRequest(protocol.CmdGetOLEDEffect, 0)); err == nil {
		snap.Raw["GET_OLEDEFFECT"] = hex.EncodeToString(resp[:])
		snap.OLEDEffect = parseOLEDEffect(resp[:])
	}
	return snap
}

func parseLight(resp []byte, invertSpeed bool, modelID int) *LightState {
	if len(resp) < 8 {
		return nil
	}
	speed := int(resp[2])
	if invertSpeed {
		speed = 4 - speed
	}
	return &LightState{
		Mode:       int(resp[1]),
		ModeName:   lightModeNameForModel(modelID, int(resp[1])),
		Speed:      speed,
		Brightness: int(resp[3]),
		Option:     int(resp[4]),
		RGB:        fmt.Sprintf("#%02X%02X%02X", resp[5], resp[6], resp[7]),
	}
}

var oledEffectNames = map[int]string{
	1: "LightAlwaysOn", 2: "LightBreath", 3: "LightNeon", 4: "LightWave",
	7: "LightSnake", 11: "LightKaleidoscope", 17: "LightRainDown", 18: "LightMeteor",
	20: "LightMusicFollow3", 21: "LightScreenColor", 22: "LightMusicFollow2",
	64: "LedClock", 65: "LedCpu", 66: "USER", 67: "WRITEWORD",
}

func parseOLEDEffect(resp []byte) *OLEDEffect {
	if len(resp) < 8 {
		return nil
	}
	mode := int(resp[1])
	name := fmt.Sprintf("UNKNOWN(0x%02x)", mode)
	if known, ok := oledEffectNames[mode]; ok {
		name = known
	}
	return &OLEDEffect{
		Mode:     mode,
		ModeName: name,
		RawSpeed: int(resp[2]),
		Value:    int(resp[3]),
		Option:   int(resp[4]),
		RGB:      fmt.Sprintf("#%02X%02X%02X", resp[5], resp[6], resp[7]),
	}
}
