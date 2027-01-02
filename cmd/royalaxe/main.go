package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/control"
	"github.com/kangseung/royalaxe-linux/internal/devices"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/keymap"
	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/web"
)

var version = "1.4.0"

func main() {
	var err error
	if len(os.Args) < 2 {
		err = runDesktop(nil)
	} else {
		args := os.Args[2:]
		switch os.Args[1] {
		case "ui", "desktop":
			err = runDesktop(args)
		case "devices":
			err = runDevices(args)
		case "probe":
			err = runProbe(args)
		case "set-brightness":
			err = runSetBrightness(args)
		case "set-speed":
			err = runSetSpeed(args)
		case "set-solid":
			err = runSetSolid(args)
		case "set-breath":
			err = runSetBreath(args)
		case "set-side-solid":
			err = runSetSideSolid(args)
		case "set-side-breath":
			err = runSetSideBreath(args)
		case "keymap":
			err = runKeymap(args)
		case "screen":
			err = runScreen(args)
		case "serve":
			err = runServe(args)
		case "version", "--version", "-V":
			fmt.Printf("royalaxe-linux %s\n", version)
		case "help", "--help", "-h":
			usage()
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
			usage()
			os.Exit(2)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "royalaxe:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `ROYALAXE Linux %s — 本地桌面控制台

直接使用（不需要子命令）:
  royalaxe                         启动本地控制台并自动打开浏览器
                                   （XL98 已验证的灯光与屏幕写入默认可用）
  royalaxe ui [--read-only] [--no-open] [--addr 127.0.0.1:8787] [--screen-library path]
                                   同无参数启动；--read-only 只读，--no-open 不打开浏览器
  royalaxe version | help

高级 CLI（脚本与诊断用；日常控制不需要）:
  royalaxe devices [-json] [--all-hid]      List ROYALAXE configuration interfaces
  royalaxe probe [-device hidrawN] [-json] Read firmware, battery and settings
  royalaxe set-brightness -value 0..4 -confirm [-target main|side] [-device id] [-json]
                                               One validated light-brightness write
  royalaxe set-speed -value 0..4 -confirm [-target main|side] [-device id] [-json]
                                               One validated light speed write
  royalaxe set-solid -color RRGGBB -confirm [-brightness 0..4] [-json]
                                               Validated main-light AlwaysOn color write
  royalaxe set-breath -color RRGGBB -confirm [-brightness 0..4] [-speed 0..4] [-json]
                                               Validated main-light Breath color write
  royalaxe set-side-solid -color RRGGBB -confirm [-brightness 0..4] [-json]
                                               Validated side-light AlwaysOn color write
  royalaxe set-side-breath -color RRGGBB -confirm [-brightness 0..4] [-json]
                                               Validated side-light Breath (speed 2) color write
  royalaxe keymap [-device id] [-json]       Read the 512-byte XL98 keymap
  royalaxe screen library [-library path] [-json]
                                               List presets from a user-supplied PresetScrWork.scr
  royalaxe screen import -from PresetScrWork.scr [-dest path]
                                               Validate and import the official Windows HUB library
  royalaxe screen version [-device id] [-json] Read GET_SCREENVERSION 0xAD (XL98: 0x0107)
  royalaxe screen apply (-name BK | -index N) -confirm [-library path] [-device id] [-json]
                                               Upload one validated XL98 screen animation
  royalaxe screen animation (-on | -off) -confirm [-device id] [-json]
                                               Switch between stored animation (USER) and clock mode
  royalaxe serve [--allow-experimental-writes] [-addr host:port] [-no-open] [-json]
                                               旧式仪表盘入口；默认只读，写入需显式开启

无参数/桌面入口默认启用已验证写入，但每次写入仍需界面确认，并只对 XL98 /
firmware 0x0113 (screen 0x0107) 生效。probe 永远不发送 SET。
`, version)
}

type deviceJSON struct {
	hidraw.DeviceInfo
	Known     bool     `json:"knownRoyalaxe"`
	Candidate bool     `json:"candidate"`
	Hints     []string `json:"modelHints,omitempty"`
}

func deviceInventory(includeAll bool) ([]deviceJSON, error) {
	all, err := hidraw.Enumerate()
	if err != nil {
		return nil, err
	}
	out := make([]deviceJSON, 0, len(all))
	for _, info := range all {
		known := devices.IsKnownOD(info.VendorID, info.ProductID)
		// Only the vendor configuration collection is allowed to receive
		// feature reports. After fixing Windows HIDP_GetCaps, the real XL98
		// reports Usage Page 0xffff / Usage 2 on MI_02; its keyboard and
		// consumer-control collections must never be selected by fallback.
		candidate := known && info.DescriptorParsed && info.VendorCollection
		if !candidate && !includeAll {
			continue
		}
		hints := devices.HintForPID(info.ProductID)
		if info.VendorID == devices.E75WiredVendor && info.ProductID == devices.E75WiredPID {
			hints = []string{"E75（有线，实验性）"}
		}
		out = append(out, deviceJSON{DeviceInfo: info, Known: known, Candidate: candidate, Hints: hints})
	}
	return out, nil
}

func candidateDevices() ([]deviceJSON, error) {
	return deviceInventory(false)
}

func runDevices(args []string) error {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "emit JSON")
	allHID := fs.Bool("all-hid", false, "show every HID interface, including non-ROYALAXE/unknown ones")
	if err := fs.Parse(args); err != nil {
		return err
	}
	items, err := deviceInventory(*allHID)
	if err != nil {
		if errors.Is(err, hidraw.ErrUnsupported) {
			return fmt.Errorf("%w (this build is %s/%s)", err, runtime.GOOS, runtime.GOARCH)
		}
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(items)
	}
	if len(items) == 0 {
		if *allHID {
			fmt.Println("未发现任何 HID 接口。")
			return nil
		}
		fmt.Println("未发现 ROYALAXE 配置接口。")
		fmt.Println("可运行 devices --all-hid 查看系统实际枚举到的 HID 接口；它不会发送查询。")
		fmt.Println("请用 USB 数据线连接键盘，或插入 2.4G 接收器；关闭官方客户端后重试。")
		if runtime.GOOS == "linux" {
			fmt.Println("若设备存在但提示 Permission denied，请安装 contrib/99-royalaxe.rules 并重新插拔。")
		} else if runtime.GOOS == "windows" {
			fmt.Println("Windows 只读探针仅用于实机取证；不需要安装 udev 规则。")
		}
		return nil
	}
	for _, it := range items {
		fmt.Printf("%s  %s  vid=%04x pid=%04x\n", it.Node, it.Name, it.VendorID, it.ProductID)
		if it.Candidate {
			fmt.Printf("  候选型号: %s\n", strings.Join(it.Hints, ", "))
		} else if !it.Known {
			fmt.Println("  非 ROYALAXE 已知 VID/PID：只作识别线索，不会对它发送 probe。")
		} else {
			fmt.Println("  已知 VID/PID，但这不是 vendor 配置 collection：不会对它发送 probe。")
		}
		fmt.Printf("  usage=%04x/%04x  descriptor parsed=%v  vendor collection=%v  writable=%v\n",
			it.UsagePage, it.Usage, it.DescriptorParsed, it.VendorCollection, it.Writable)
		if it.AccessError != "" {
			fmt.Printf("  access: %s\n", it.AccessError)
		}
	}
	return nil
}

func runProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	device := fs.String("device", "", "hidraw node name, for example hidraw0")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	items, err := candidateDevices()
	if err != nil {
		if errors.Is(err, hidraw.ErrUnsupported) {
			return fmt.Errorf("%w (this build is %s/%s)", err, runtime.GOOS, runtime.GOARCH)
		}
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		name := filepath.Base(items[i].Node)
		if *device == "" || *device == name || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		if *device != "" {
			return fmt.Errorf("no supported ROYALAXE configuration interface named %q", *device)
		}
		if runtime.GOOS == "linux" {
			return errors.New("未发现 ROYALAXE 配置接口；请检查 USB/2.4G 连接、udev 权限并关闭官方客户端")
		}
		return errors.New("未发现 ROYALAXE 配置接口；请检查 USB/2.4G 连接并关闭官方客户端")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	snap := probe.ReadSnapshot(dev)
	snap.Path = chosen.Node
	snap.DeviceName = chosen.Name
	control.AddCapabilities(&snap)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(snap)
	}
	printSnapshot(snap)
	return nil
}

func runKeymap(args []string) error {
	fs := flag.NewFlagSet("keymap", flag.ContinueOnError)
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the decoded matrix report as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		name := filepath.Base(items[i].Node)
		if *device == "" || *device == name || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	snap := probe.ReadSnapshot(dev)
	if len(snap.Errors) != 0 {
		return fmt.Errorf("keymap preflight reads failed: %v", snap.Errors)
	}
	profile := 0
	if snap.Profile != nil {
		profile = *snap.Profile
	}
	matrix, err := keymap.ReadMatrix(dev, profile)
	if err != nil {
		return err
	}
	modelID := 0
	if snap.ModelID != nil {
		modelID = *snap.ModelID
	}
	var firmware uint16
	if snap.Firmware != nil {
		firmware = *snap.Firmware
	}
	report := keymap.BuildReport(matrix, profile, modelID, firmware)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	fmt.Printf("键位表: profile=%d, %d 字节, %d 个 4 字节槽位\n", report.Profile, len(matrix), len(report.Entries))
	if report.DefaultAvailable && report.MatchesXL98Default != nil {
		if *report.MatchesXL98Default {
			fmt.Println("与已内嵌的 XL98 固件 0x0113 出厂默认矩阵一致。")
		} else {
			fmt.Printf("与出厂默认矩阵有 %d 个槽位不同: %v\n", report.ChangedCount, report.ChangedIndices)
		}
	} else {
		fmt.Println("此型号/固件没有内嵌的默认矩阵；仅输出原始 512 字节。")
	}
	return nil
}

func runSetBrightness(args []string) error {
	fs := flag.NewFlagSet("set-brightness", flag.ContinueOnError)
	value := fs.Int("value", -1, "main/side-light brightness, 0 through 4 (0 is Windows 关闭)")
	target := fs.String("target", "main", "light to adjust: main or side")
	confirm := fs.Bool("confirm", false, "confirm this single brightness write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sends one brightness SET; rerun with -confirm only after reading the safety notes")
	}
	if *target != "main" && *target != "side" {
		return errors.New("-target must be main or side")
	}
	if *value < 0 || *value > 4 {
		return errors.New("-value must be between 0 and 4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	var old int
	var after probe.Snapshot
	if *target == "main" {
		if !control.MainBrightnessSupported(before) {
			return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 main-light brightness is validated")
		}
		old = before.MainLight.Brightness
		after, err = control.SetMainBrightness(dev, &before, *value)
	} else {
		if !control.SideBrightnessSupported(before) {
			return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 side-light brightness is validated")
		}
		old = before.SideLight.Brightness
		after, err = control.SetSideBrightness(dev, &before, *value)
	}
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	label := "主灯"
	if *target == "side" {
		label = "侧灯"
	}
	fmt.Printf("%s亮度已更新: %d -> %d（已等待、回读验证通过）\n", label, old, *value)
	return nil
}

func printSnapshot(s probe.Snapshot) {
	fmt.Printf("设备: %s (%s)\n", s.Path, s.DeviceName)
	if s.ModelID != nil {
		fmt.Printf("型号 ID: %d  =>  %s\n", *s.ModelID, valueOr(s.Model, "未收录（PID 只能给候选提示）"))
	}
	if s.FirmwareHex != "" {
		fmt.Printf("固件: %s\n", s.FirmwareHex)
	}
	if s.Battery != nil {
		fmt.Printf("电量: %d%%  (充电状态字节 %d)\n", s.Battery.Percent, s.Battery.Charging)
	}
	if s.Profile != nil {
		fmt.Printf("配置: %d（Windows UI 编号，原始值 %d）\n", *s.Profile+1, *s.Profile)
	}
	if s.ReportRate != nil {
		fmt.Printf("回报率: %d Hz\n", *s.ReportRate)
	}
	if s.MainLight != nil {
		fmt.Printf("主灯: %s, 速度 %d, 亮度 %d, 选项 0x%02x, RGB %s\n", s.MainLight.ModeName, s.MainLight.Speed, s.MainLight.Brightness, s.MainLight.Option, s.MainLight.RGB)
	}
	if s.SideLight != nil {
		fmt.Printf("侧灯: %s, 速度 %d, 亮度 %d, 选项 0x%02x, RGB %s\n", s.SideLight.ModeName, s.SideLight.Speed, s.SideLight.Brightness, s.SideLight.Option, s.SideLight.RGB)
	}
	if s.Options != nil {
		fmt.Printf("键盘选项: 锁 Win=%v 系统模式=%d WASD 互换=%v 关灯=%v 关侧灯=%v Fn 布局=%v 省电=%d\n",
			s.Options.LockWindows, s.Options.SystemMode, s.Options.SwapWASD, s.Options.LightOff,
			s.Options.SideLightOff, s.Options.FnLayout, s.Options.PowerSaving)
	}
	if len(s.Errors) > 0 {
		fmt.Println("部分只读查询未返回预期应答:")
		for _, e := range s.Errors {
			fmt.Println("  -", e)
		}
	}
	if len(s.WriteCapabilities) > 0 {
		fmt.Printf("写入能力: %s（实验性，仅限已验证的型号/固件）\n", strings.Join(s.WriteCapabilities, ", "))
	}
	fmt.Println("模式: 只读（未发送任何 SET 命令）")
}

func runSetSolid(args []string) error {
	fs := flag.NewFlagSet("set-solid", flag.ContinueOnError)
	color := fs.String("color", "", "RGB hex color, for example 0000FF")
	brightness := fs.Int("brightness", -1, "brightness 0..4; -1 keeps the current brightness")
	confirm := fs.Bool("confirm", false, "confirm this single main-light mode/color write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sets the main light to AlwaysOn; rerun with -confirm only after reading the safety notes")
	}
	if *color == "" {
		return errors.New("-color is required (RRGGBB)")
	}
	if *brightness < -1 || *brightness > 4 {
		return errors.New("-brightness must be -1 (keep current) or 0..4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	if !control.MainAlwaysOnSupported(before) {
		return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 main-light AlwaysOn is validated")
	}
	brightnessValue := before.MainLight.Brightness
	if *brightness != -1 {
		brightnessValue = *brightness
	}
	after, err := control.SetMainAlwaysOn(dev, &before, *color, brightnessValue)
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	fmt.Printf("主灯已设为常亮: RGB %s, 亮度 %d（已等待、回读验证通过）\n", after.MainLight.RGB, after.MainLight.Brightness)
	return nil
}

func runSetBreath(args []string) error {
	fs := flag.NewFlagSet("set-breath", flag.ContinueOnError)
	color := fs.String("color", "", "RGB hex color, for example 0000FF")
	brightness := fs.Int("brightness", -1, "brightness 0..4; -1 keeps the current brightness")
	speed := fs.Int("speed", -1, "speed 0..4; -1 keeps the current speed")
	confirm := fs.Bool("confirm", false, "confirm this single main-light Breath mode/color write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sets the main light to Breath; rerun with -confirm only after reading the safety notes")
	}
	if *color == "" {
		return errors.New("-color is required (RRGGBB)")
	}
	if *brightness < -1 || *brightness > 4 {
		return errors.New("-brightness must be -1 (keep current) or 0..4")
	}
	if *speed < -1 || *speed > 4 {
		return errors.New("-speed must be -1 (keep current) or 0..4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	if !control.MainBreathSupported(before) {
		return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 main-light Breath is validated")
	}
	if *speed != -1 && before.MainLight.Mode != 2 {
		return errors.New("speed can only be set while already in Breath; omit -speed to switch, then use set-speed")
	}
	brightnessValue := before.MainLight.Brightness
	if *brightness != -1 {
		brightnessValue = *brightness
	}
	speedValue := before.MainLight.Speed
	if *speed != -1 {
		speedValue = *speed
	}
	after, err := control.SetMainBreath(dev, &before, *color, brightnessValue, speedValue)
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	fmt.Printf("主灯已设为呼吸: RGB %s, 亮度 %d, 速度 %d（已等待、回读验证通过）\n", after.MainLight.RGB, after.MainLight.Brightness, after.MainLight.Speed)
	return nil
}

func runSetSpeed(args []string) error {
	fs := flag.NewFlagSet("set-speed", flag.ContinueOnError)
	value := fs.Int("value", -1, "main/side-light speed, 0 through 4")
	target := fs.String("target", "main", "light to adjust: main or side")
	confirm := fs.Bool("confirm", false, "confirm this single light speed write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sends one light speed SET; rerun with -confirm only after reading the safety notes")
	}
	if *target != "main" && *target != "side" {
		return errors.New("-target must be main or side")
	}
	if *value < 0 || *value > 4 {
		return errors.New("-value must be between 0 and 4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	var old int
	var after probe.Snapshot
	if *target == "main" {
		if !control.MainSpeedSupported(before) {
			return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 main-light speed is validated")
		}
		old = before.MainLight.Speed
		after, err = control.SetMainSpeed(dev, &before, *value)
	} else {
		if !control.SideSpeedSupported(before) {
			return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 side-light speed is validated")
		}
		old = before.SideLight.Speed
		after, err = control.SetSideSpeed(dev, &before, *value)
	}
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	label := "主灯"
	if *target == "side" {
		label = "侧灯"
	}
	fmt.Printf("%s速度已更新: %d -> %d（已等待、回读验证通过）\n", label, old, *value)
	return nil
}

func valueOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "loopback listen address")
	noOpen := fs.Bool("no-open", false, "do not open the dashboard in a browser")
	asJSON := fs.Bool("json", false, "print a JSON startup record")
	allowWrites := fs.Bool("allow-experimental-writes", false, "enable validated light and screen writes on XL98 firmware 0x0113")
	screenLibrary := fs.String("screen-library", "", "path to user-supplied PresetScrWork.scr (default: per-user config path)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return startDashboard(dashboardOptions{
		addr: *addr, allowWrites: *allowWrites, noOpen: *noOpen,
		asJSON: *asJSON, screenLibrary: *screenLibrary,
	})
}

// runDesktop is the zero-subcommand experience: running the executable (or
// double-clicking it) opens the full local dashboard and its validated light
// and screen controls. The older short-lived CLI commands remain available
// for scripts; the default window is not a command line tool.
func runDesktop(args []string) error {
	fs := flag.NewFlagSet("royalaxe", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "loopback listen address; a busy default port falls back to a free one")
	noOpen := fs.Bool("no-open", false, "do not open the dashboard in a browser")
	readOnly := fs.Bool("read-only", false, "open the dashboard without write controls")
	asJSON := fs.Bool("json", false, "print a JSON startup record")
	screenLibrary := fs.String("screen-library", "", "path to user-supplied PresetScrWork.scr (default: per-user config path)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return startDashboard(dashboardOptions{
		addr: *addr, allowWrites: !*readOnly, noOpen: *noOpen,
		asJSON: *asJSON, screenLibrary: *screenLibrary, fallbackPort: true,
	})
}

type dashboardOptions struct {
	addr          string
	allowWrites   bool
	noOpen        bool
	asJSON        bool
	screenLibrary string
	fallbackPort  bool
}

func startDashboard(opts dashboardOptions) error {
	host, port, err := net.SplitHostPort(opts.addr)
	if err != nil {
		return fmt.Errorf("invalid -addr: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return errors.New("the dashboard only listens on a loopback IP such as 127.0.0.1")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("invalid port %q", port)
	}
	ln, err := net.Listen("tcp", opts.addr)
	if err != nil && opts.fallbackPort {
		ln, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
	}
	if err != nil {
		return fmt.Errorf("listen %s: %w", opts.addr, err)
	}
	defer ln.Close()
	url := "http://" + ln.Addr().String() + "/"
	if opts.asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"url": url, "version": version, "readOnly": !opts.allowWrites, "writeEnabled": opts.allowWrites, "screenLibrary": valueOr(opts.screenLibrary, "per-user default")})
	} else {
		if opts.allowWrites {
			fmt.Printf("ROYALAXE Linux %s 控制台（已验证的灯光与屏幕写入已启用）: %s\n", version, url)
		} else {
			fmt.Printf("ROYALAXE Linux %s 只读控制台: %s\n", version, url)
		}
		fmt.Println("在网页顶栏点“退出客户端”或按 Ctrl+C 可关闭本地服务。")
	}
	var server *http.Server
	var shutdownOnce sync.Once
	requestQuit := func() {
		shutdownOnce.Do(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = server.Shutdown(ctx)
			}()
		})
	}
	handler := web.NewWithOptions(version, web.Options{AllowWrites: opts.allowWrites, ScreenLibrary: opts.screenLibrary, Quit: requestQuit})
	server = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ln) }()
	if !opts.noOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintln(os.Stderr, "royalaxe: 无法自动打开浏览器:", err)
			fmt.Printf("请手动打开 %s\n", url)
		}
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "linux":
		return exec.Command("xdg-open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return fmt.Errorf("unsupported operating system %s", runtime.GOOS)
	}
}

func runSetSideSolid(args []string) error {
	fs := flag.NewFlagSet("set-side-solid", flag.ContinueOnError)
	color := fs.String("color", "", "RGB hex color, for example 0000FF")
	brightness := fs.Int("brightness", -1, "brightness 0..4; -1 keeps the current brightness")
	confirm := fs.Bool("confirm", false, "confirm this single side-light color write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sets the side light to AlwaysOn with the chosen color; rerun with -confirm only after reading the safety notes")
	}
	if *color == "" {
		return errors.New("-color is required (RRGGBB)")
	}
	if *brightness < -1 || *brightness > 4 {
		return errors.New("-brightness must be -1 (keep current) or 0..4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	if !control.SideAlwaysOnSupported(before) {
		return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 side-light AlwaysOn is validated")
	}
	brightnessValue := before.SideLight.Brightness
	if *brightness != -1 {
		brightnessValue = *brightness
	}
	after, err := control.SetSideAlwaysOn(dev, &before, *color, brightnessValue)
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	fmt.Printf("侧灯已设为常亮: RGB %s, 亮度 %d（已等待、回读验证通过）\n", after.SideLight.RGB, after.SideLight.Brightness)
	return nil
}

func runSetSideBreath(args []string) error {
	fs := flag.NewFlagSet("set-side-breath", flag.ContinueOnError)
	color := fs.String("color", "", "RGB hex color, for example 0000FF")
	brightness := fs.Int("brightness", -1, "brightness 0..4; -1 keeps the current brightness")
	confirm := fs.Bool("confirm", false, "confirm this single side-light Breath color write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit the post-write snapshot as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this sets the side light to Breath with a fixed validated speed 2; rerun with -confirm only after reading the safety notes")
	}
	if *color == "" {
		return errors.New("-color is required (RRGGBB)")
	}
	if *brightness < -1 || *brightness > 4 {
		return errors.New("-brightness must be -1 (keep current) or 0..4")
	}
	items, err := candidateDevices()
	if err != nil {
		return err
	}
	var chosen *deviceJSON
	for i := range items {
		if *device == "" || *device == filepath.Base(items[i].Node) || *device == items[i].Node {
			chosen = &items[i]
			break
		}
	}
	if chosen == nil {
		return errors.New("no supported ROYALAXE vendor configuration interface found")
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	before := probe.ReadSnapshot(dev)
	before.Path, before.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&before)
	if len(before.Errors) != 0 {
		return fmt.Errorf("refusing to write: preflight reads failed: %v", before.Errors)
	}
	if !control.SideBreathSupported(before) {
		return fmt.Errorf("refusing to write: only XL98 firmware 0x0113 side-light Breath is validated")
	}
	brightnessValue := before.SideLight.Brightness
	if *brightness != -1 {
		brightnessValue = *brightness
	}
	after, err := control.SetSideBreath(dev, &before, *color, brightnessValue, 2)
	if err != nil {
		return err
	}
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	fmt.Printf("侧灯已设为呼吸: RGB %s, 亮度 %d, 速度 %d（已等待、回读验证通过）\n", after.SideLight.RGB, after.SideLight.Brightness, after.SideLight.Speed)
	return nil
}
