package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kangseung/royalaxe-linux/internal/control"
	"github.com/kangseung/royalaxe-linux/internal/hidraw"
	"github.com/kangseung/royalaxe-linux/internal/probe"
	"github.com/kangseung/royalaxe-linux/internal/screen"
)

func runScreen(args []string) error {
	if len(args) == 0 {
		return errors.New("screen needs a subcommand: library, import, version, apply, animation")
	}
	switch args[0] {
	case "library", "list":
		return runScreenLibrary(args[1:])
	case "import":
		return runScreenImport(args[1:])
	case "version":
		return runScreenVersion(args[1:])
	case "apply":
		return runScreenApply(args[1:])
	case "animation":
		return runScreenAnimation(args[1:])
	default:
		return fmt.Errorf("unknown screen subcommand %q", args[0])
	}
}

func screenLibraryOrDefault(path string) (string, error) {
	if path != "" {
		return filepath.Abs(path)
	}
	return screen.DefaultLibraryPath()
}

func screenLibraryLoad(path string) (*screen.Library, string, error) {
	resolved, err := screenLibraryOrDefault(path)
	if err != nil {
		return nil, "", err
	}
	lib, err := screen.LoadLibrary(resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, resolved, fmt.Errorf("screen library not found at %s; import the official Windows HUB file first: royalaxe screen import -from <PresetScrWork.scr>", resolved)
		}
		return nil, resolved, err
	}
	return lib, resolved, nil
}

func screenLibraryView(lib *screen.Library) map[string]any {
	animations := make([]map[string]any, 0, len(lib.Animations))
	for _, a := range lib.Animations {
		animations = append(animations, map[string]any{
			"index":        a.Index,
			"name":         a.Name,
			"width":        a.Width,
			"height":       a.Height,
			"frameCount":   a.FrameCount,
			"frameDelayMs": a.FrameDelayMS,
		})
	}
	return map[string]any{"animations": animations}
}

func runScreenLibrary(args []string) error {
	fs := flag.NewFlagSet("screen library", flag.ContinueOnError)
	library := fs.String("library", "", "path to user-supplied PresetScrWork.scr (default: per-user config path)")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	lib, path, err := screenLibraryLoad(*library)
	if err != nil {
		return err
	}
	if *asJSON {
		view := screenLibraryView(lib)
		view["library"] = path
		view["animationCount"] = len(lib.Animations)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(view)
	}
	fmt.Printf("素材库: %s\n", path)
	fmt.Printf("%d 个预设动画（库文件由用户提供，不随本项目分发）\n", len(lib.Animations))
	for _, a := range lib.Animations {
		fmt.Printf("[%2d] %-22s %2d 帧 · %d×%d · %d ms\n", a.Index, a.Name, a.FrameCount, a.Width, a.Height, a.FrameDelayMS)
	}
	return nil
}

func runScreenImport(args []string) error {
	fs := flag.NewFlagSet("screen import", flag.ContinueOnError)
	from := fs.String("from", "", "official Windows HUB PresetScrWork.scr to import")
	dest := fs.String("dest", "", "destination path (default: per-user config path)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	source := *from
	if source == "" && fs.NArg() > 0 {
		source = fs.Arg(0)
	}
	if source == "" {
		return errors.New("screen import needs -from <PresetScrWork.scr>")
	}
	path, lib, err := screen.ImportLibrary(source, *dest)
	if err != nil {
		return fmt.Errorf("import screen library: %w", err)
	}
	total := 0
	for _, a := range lib.Animations {
		total += a.FrameCount
	}
	fmt.Printf("已导入素材库: %s\n%d 个预设动画，共 %d 帧。\n", path, len(lib.Animations), total)
	fmt.Println("来源文件仍由用户提供；本工具不会下载或打包原厂素材。")
	return nil
}

func runScreenVersion(args []string) error {
	fs := flag.NewFlagSet("screen version", flag.ContinueOnError)
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	chosen, err := chooseCandidate(*device)
	if err != nil {
		return err
	}
	dev, err := hidraw.Open(chosen.Node)
	if err != nil {
		return err
	}
	defer dev.Close()
	v, err := screen.ReadVersion(dev)
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"screenVersion": v, "screenVersionHex": fmt.Sprintf("0x%04X", v),
		})
	}
	fmt.Printf("屏幕版本: 0x%04X (%d)\n", v, v)
	return nil
}

func chooseCandidate(device string) (*deviceJSON, error) {
	items, err := candidateDevices()
	if err != nil {
		return nil, err
	}
	for i := range items {
		if device == "" || device == filepath.Base(items[i].Node) || device == items[i].Node {
			return &items[i], nil
		}
	}
	if device != "" {
		return nil, fmt.Errorf("no supported ROYALAXE configuration interface named %q", device)
	}
	return nil, errors.New("no supported ROYALAXE vendor configuration interface found")
}

func pickScreenAnimation(lib *screen.Library, name string, index int) (*screen.Animation, error) {
	if index >= 0 {
		if name != "" {
			return nil, errors.New("use either -name or -index, not both")
		}
		if index >= len(lib.Animations) {
			return nil, fmt.Errorf("animation index %d is out of range 0..%d", index, len(lib.Animations)-1)
		}
		return &lib.Animations[index], nil
	}
	if name == "" {
		return nil, errors.New("screen apply needs -name <预设名> or -index <编号>; run 'royalaxe screen library' to list them")
	}
	i, err := lib.Find(name)
	if err != nil {
		return nil, err
	}
	return &lib.Animations[i], nil
}

type screenApplyOutput struct {
	ScreenVersion  uint16              `json:"screenVersion"`
	Animation      string              `json:"animation"`
	AnimationIndex int                 `json:"animationIndex"`
	FrameCount     int                 `json:"frameCount"`
	Upload         screen.UploadResult `json:"upload"`
	AnimationMode  bool                `json:"animationMode"`
	Snapshot       probe.Snapshot      `json:"snapshot"`
}

func runScreenApply(args []string) error {
	fs := flag.NewFlagSet("screen apply", flag.ContinueOnError)
	library := fs.String("library", "", "path to user-supplied PresetScrWork.scr (default: per-user config path)")
	name := fs.String("name", "", "exact preset name, e.g. BK")
	index := fs.Int("index", -1, "zero-based preset index from 'royalaxe screen library'")
	confirm := fs.Bool("confirm", false, "confirm this screen-frame write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*confirm {
		return errors.New("refusing to write: this uploads a full screen animation; rerun with -confirm after reading the safety notes")
	}
	lib, libPath, err := screenLibraryLoad(*library)
	if err != nil {
		return err
	}
	anim, err := pickScreenAnimation(lib, *name, *index)
	if err != nil {
		return err
	}
	chosen, err := chooseCandidate(*device)
	if err != nil {
		return err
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
		return fmt.Errorf("refusing screen write: preflight reads failed: %v", before.Errors)
	}
	version, err := screen.RequireValidatedDevice(dev, before)
	if err != nil {
		return err
	}
	// UploadAnimation's validation includes the 65x7 geometry and 1..100
	// frames. Re-run it here before any transfer so unsupported geometry
	// fails without sending even A9.
	if _, err := screen.ReadyRequest(anim); err != nil {
		return fmt.Errorf("refusing screen write: %w", err)
	}
	fmt.Fprintf(os.Stderr, "素材库 %s；将上传 %q（%d 帧，%d×%d，%d ms）。\n", libPath, anim.Name, anim.FrameCount, anim.Width, anim.Height, anim.FrameDelayMS)
	result, err := screen.UploadAnimation(dev, anim, nil)
	if err != nil {
		return err
	}
	after := probe.ReadSnapshot(dev)
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&after)
	output := screenApplyOutput{
		ScreenVersion: version, Animation: anim.Name, AnimationIndex: anim.Index,
		FrameCount: anim.FrameCount, Upload: result, AnimationMode: screen.IsAnimationMode(after), Snapshot: after,
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(output)
	}
	fmt.Printf("已写入屏幕动画 %q：%d 帧，%d 个块，%d 字节；屏幕版本 0x%04X。\n", anim.Name, result.Frames, result.Blocks, result.Bytes, version)
	fmt.Printf("当前屏幕效果: %s（mode %d）。\n", after.OLEDEffect.ModeName, after.OLEDEffect.Mode)
	if !screen.IsAnimationMode(after) {
		fmt.Fprintln(os.Stderr, "提示：当前屏幕不是 USER 动画模式；要显示这段动画，请运行 royalaxe screen animation -on -confirm。")
	} else {
		fmt.Println("素材上传握手与全部帧块发送完成，并已等待设备稳定；协议没有像素回读，无法用设备数据校验每个像素。")
	}
	return nil
}

func runScreenAnimation(args []string) error {
	fs := flag.NewFlagSet("screen animation", flag.ContinueOnError)
	on := fs.Bool("on", false, "show the stored user animation (SET_OLEDEFFECT mode 0x42/USER)")
	off := fs.Bool("off", false, "switch to the clock screen (mode 0x40) and send local time")
	confirm := fs.Bool("confirm", false, "confirm this screen mode write")
	device := fs.String("device", "", "hidraw node name or full device path")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *on == *off {
		return errors.New("screen animation needs exactly one of -on or -off")
	}
	if !*confirm {
		return errors.New("refusing to write: this changes the screen mode; rerun with -confirm")
	}
	chosen, err := chooseCandidate(*device)
	if err != nil {
		return err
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
		return fmt.Errorf("refusing screen write: preflight reads failed: %v", before.Errors)
	}
	if _, err := screen.RequireValidatedDevice(dev, before); err != nil {
		return err
	}
	wantName := "animation"
	if !*on {
		wantName = "clock"
	}
	already := screen.IsAnimationMode(before)
	if !*on {
		already = screen.IsClockMode(before)
	}
	if !already {
		if *on {
			err = screen.SetAnimationMode(dev, true)
		} else {
			err = screen.SetClockMode(dev, time.Now())
		}
		if err != nil {
			return err
		}
		time.Sleep(screen.PostModeSilence)
	}
	after := probe.ReadSnapshot(dev)
	after.Path, after.DeviceName = chosen.Node, chosen.Name
	control.AddCapabilities(&after)
	gotMode := screen.IsAnimationMode(after)
	if !*on {
		gotMode = screen.IsClockMode(after)
	}
	if !gotMode {
		if after.OLEDEffect == nil {
			return fmt.Errorf("screen mode readback missing after requesting %s", wantName)
		}
		return fmt.Errorf("screen mode readback is %s (mode %d), wanted %s", after.OLEDEffect.ModeName, after.OLEDEffect.Mode, wantName)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(after)
	}
	if already {
		fmt.Printf("屏幕已经是 %s 模式（mode %d），未发送写入。\n", after.OLEDEffect.ModeName, after.OLEDEffect.Mode)
	} else if *on {
		fmt.Printf("已切换到动画显示（mode 66 USER）；已回读确认。\n")
	} else {
		fmt.Println("已切换到时钟显示（mode 64 LedClock）并发送本地时间；已回读确认。")
	}
	return nil
}
