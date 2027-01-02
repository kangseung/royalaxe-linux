# v1.2.0 交付审计（含 Windows HUB 对照修正与屏幕效果只读）

审计日期：2027-01-02。项目：<https://github.com/kangseung/royalaxe-linux>。

## 结论

本轮目标是以合法、可维护的方式推进 ROYALAXE 官方 macOS/Windows 客户端的
Linux 替代方案。已经交付一个**范围明确、只用公开协议事实重写、在 XL98
真机上验证过读写**的 Linux 客户端，并记录了无法验证的边界。

这不是官方客户端的完整功能替代品：当前完成的是设备识别、只读状态、键位表
读取，以及两种灯的亮度和速度、常亮/呼吸模式的窄范围颜色写入。没有把
`v1.0.0` 当作改键、宏、屏幕或刷机功能的完成声明。

## 已交付

- `royalaxe-linux-amd64.tar.gz` / `royalaxe-linux-arm64.tar.gz`：Linux 单文件、
  静态链接、无 CGO 的构建。
- `royalaxe-windows-probe-amd64.exe`：用同一协议代码连接真机做验证的 Windows
  探针；不是项目的正式 Linux 目标。
- `royalaxe` CLI：`devices`、`probe`、`keymap`、`set-brightness`、
  `set-speed`、`set-solid`、`set-breath`、`set-side-solid`、
  `set-side-breath`、`serve`、`version`。
- 只读本地仪表盘（默认 `serve`）及 opt-in 写入（`serve --allow-experimental-writes`）。
- 公开的协议、静态分析、干净室说明、硬件验证和脱敏证据。

## 已验证的能力（XL98，USB `0x3151:0x4015`，型号 ID 932，固件 0x0113）

| 能力 | 实机证据 |
| --- | --- |
| 8 个 GET、型号/配置档/电池/回报率/选项/灯光解码 | HARDWARE_VALIDATION；5 次连续结果一致 |
| `GET_OLEDEFFECT 0xAB` 屏幕效果只读（USER=66） | `xl98-oled-effect-read-2027-01-02.json` |
| `GET_KEYMATRIX 0x89` 8 页 512 字节 | `docs/evidence/xl98-keymap-2027-01-02.json`，与官方默认矩阵一致 |
| 主灯、侧灯亮度 4→3→4 | 两份 brightness 证据 JSON；静默 3 秒后回读并恢复 |
| 主灯、侧灯亮度 0（Windows HUB“关闭”档）→恢复 4 | `xl98-brightness-zero-write-2027-01-02.json` |
| 主灯速度 2→3→2；侧灯速度常亮 0→3→0、呼吸 2→3 | 两份 speed 证据 JSON |
| 主灯 AlwaysOn `#0000FF`、option 7，并恢复繁星点点 | `xl98-always-on-write-2027-01-02.json` |
| 主灯 Breath `#0000FF`，并恢复繁星点点 | `xl98-breath-write-2027-01-02.json` |
| 侧灯 AlwaysOn `#0000FF`，并恢复 `#FAFFFA` | `xl98-side-always-on-write-2027-01-02.json` |
| 侧灯 Breath `#0000FF`（固定速度 2），并恢复常亮 | `xl98-side-breath-write-2027-01-02.json` |

所有写入均经过 `GET_INFOR` + `GET_REV` 前置检查，只针对该型号/固件，写入后
完全静默 3 秒，再做稀疏 `GET_REV` 确认和回读；失败不自动重试。写入默认关闭，
需要 CLI `-confirm`，Web 需要 `--allow-experimental-writes`、同源和确认请求头。
每次实验后，真机都恢复到写入前的状态。

2027-01-02 的 [WINDOWS_PARITY_REVIEW.md](WINDOWS_PARITY_REVIEW.md) 记录了与官方
Windows HUB v1.0.5 灯光页的对照：XL98 模式中文名、亮度 0–4 的五档、速度
“快→慢”方向，以及 option 7/8 的“单色/全彩”呈现已按 Windows 对齐。

## 明确未验证 / 未实现

- Linux 主机上的物理连接：真机验证是通过 Windows 探针完成的；两端共用
  `protocol.Session`、`probe.ReadSnapshot` 和 `control` 写入路径，Linux
  amd64/arm64 已经交叉编译和测试，但没有在 Linux 主机实际插过 XL98。
- E75、2.4G 接收器、蓝牙 GATT、其他固件的完整验证。
- 主灯/侧灯的其他灯效模式、dazzle 变体、完整 RGB 矩阵、其他配置档。
- 没有验证更多模式/速度组合。
- 键位表写入、宏、屏幕素材上传/编辑、改键、OTA/固件刷写。

## 复现

```bash
go test -count=1 ./...
go vet ./...
make linux-amd64 VERSION=1.0.0
make linux-arm64 VERSION=1.0.0
```

`docs/HARDWARE_VALIDATION.md` 记录了实机过程、帧、静默策略和固件怪癖；
`docs/evidence/` 是不含设备路径或序列号的脱敏证据。

## 尚未做到的部分

完整功能对等需要验证更多原厂模式、写入语义、故障恢复和 Linux 主机真机测试。
这些应当作为 v1.x 之后的独立里程碑，不应在无证据时加入默认写入路径。
