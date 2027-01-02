# ROYALAXE Linux

面向 ROYALAXE（御斧）键盘的独立 Linux 客户端项目。当前是 **v1.3.0：经 XL98
真机验证的范围受限 Linux 客户端**：不依赖 Wine 或官方 Electron 外壳，通过 Linux
`hidraw` 直接读取键盘状态、写入已验证的灯效，并把用户自备的官方 Windows HUB
屏幕素材库上传到键盘；本机回环地址提供带动态预览的网页仪表盘。

> [!IMPORTANT]
> 这是社区自制的互操作性项目，与 ROYALAXE / 御斧、荣源没有任何关联。
> 本仓库不包含原厂客户端、图片、字体、固件或反编译源码；请先阅读
> [CLEAN_ROOM_NOTES.md](docs/CLEAN_ROOM_NOTES.md) 和 [NOTICE.md](NOTICE.md)。

交付范围、证据和限制见 [docs/COMPLETION_AUDIT.md](docs/COMPLETION_AUDIT.md)。
Windows HUB 的字段名、亮度/速度方向和模式名称对照见
[docs/WINDOWS_PARITY_REVIEW.md](docs/WINDOWS_PARITY_REVIEW.md)。
屏幕功能的已做与未做边界见 [docs/SCREEN_EFFECT.md](docs/SCREEN_EFFECT.md)。

![ROYALAXE Linux 仪表盘界面示意（模拟数据，非真机读数）](docs/preview.png)

*上图是用模拟数据渲染的界面示意，不代表已连接真实键盘。*

## 当前进度

| 能力 | 状态 |
| --- | --- |
| 发现 ROYALAXE 的 vendor HID 配置接口 | 已实现 |
| 只读：固件、电量、回报率、配置档、键盘选项 | 已实现；**2027-01-02 在 XL98 USB / 固件 0x0113 上 8/8 成功，连续 5 次一致** |
| 只读：主灯、侧灯当前模式 / 速度 / 亮度 / 颜色 | 已实现；同一 XL98 实机读取成功 |
| 只读：`GET_OLEDEFFECT 0xAB` 屏幕效果（当前 USER / 用户素材） | 已实机读取；`GET_SCREENVERSION 0xAD` 在 XL98 上返回 `0x0107` |
| 官方屏幕素材库（用户自备 `PresetScrWork.scr`） | **已实现**：解析 65×7 RGB 帧、56 个预设 / 967 帧、动态缩略预览、CLI/网页导入；不复制或分发原厂素材 |
| 屏幕预设上传（仅 XL98 / 固件 0x0113 / screen 0x0107） | **Linux CLI 与 Web API 已真机上传 BK（4 帧 / 100 块）；与官方 HUB 的 BK、CubeyStare 抓包逐字节一致**；协议没有像素回读 |
| “动画显示”切换（USER ↔ 时钟） | **已实机发送 `SET_OLEDEFFECT 0x2B`，时钟模式另发 `SET_OLEDCLOCK 0x28`；`66 ↔ 64` 已回读确认** |
| 只读：键位表（8 页、512 字节、128 个 4 字节槽位） | 已实现；XL98 USB / 0x0113 真机读取，和出厂默认矩阵一致 |
| 主灯、侧灯亮度写入（仅 XL98 / 固件 0x0113） | **两灯均实机写入并恢复 4→3→4**；默认关闭，需显式开启实验写入 |
| 主灯、侧灯速度写入（仅 XL98 / 固件 0x0113） | **主灯 2→3→2；侧灯常亮 0→3→0 与呼吸 2→3**；默认关闭 |
| 主灯常亮模式 + 颜色（仅 XL98 / 固件 0x0113） | **已实机切到常亮蓝色并恢复繁星点点状态**；默认关闭，需显式开启实验写入 |
| 主灯呼吸模式 + 颜色（仅 XL98 / 固件 0x0113） | **已实机切到呼吸蓝色并恢复繁星点点状态**；速度需在呼吸模式内用 set-speed 单独设置 |
| 侧灯常亮颜色（仅 XL98 / 固件 0x0113） | **已实机切到 `#0000FF` 并恢复原 `#FAFFFA`**；默认关闭 |
| 侧灯呼吸模式 + 颜色（仅 XL98 / 固件 0x0113） | **已实机切到呼吸蓝色并恢复常亮**；仅开放已验证的固定 speed 2 |
| Linux amd64 / arm64 单文件构建 | 已交叉编译，静态链接、无 CGO |
| Windows 开发探针（可选） | 同一 CLI 的 SetupAPI/HID 后端；已用它完成 XL98 的灯光与屏幕真机验证；不是正式发布目标 |
| 本机网页仪表盘与 JSON 导出 | 已实现，用模拟数据在无头浏览器中做过截图验证 |
| 自定义画板、文字、橡皮擦、加减帧、我的作品、其他灯效模式 / RGB、改键、宏、刷新率 | **尚未实现** |
| 蓝牙 GATT / 官方账号 / 云灯效 / OTA | 未实现，不在当前验证范围 |

现已读取到实物 **ROYALAXE XL98** 的 64 字节 Feature Report 应答：USB
`0x3151:0x4015`，型号 ID `932`，固件 `0x0113`。连续五次 `probe` 的 8 个基础 GET
全部成功且解码一致，并额外验证了可选的 `GET_OLEDEFFECT 0xAB`；
详见 [docs/HARDWARE_VALIDATION.md](docs/HARDWARE_VALIDATION.md)。
Linux 主机上的构建已验证，但真机连接仍是在 Windows 开发探针上完成的；E75 和
2.4G 接收器还没有真机结果。**默认仍只读**；只有显式开启写入之后，才会发送已验证的
灯光 SET、屏幕素材块或屏幕模式 SET。屏幕上传已在 XL98 / 固件 0x0113 / screen
0x0107 上用本仓库的 Windows 构建完成，Linux 主机上的实体连接仍待验证。
它不是完整替代品。

## 为什么重写而不是把 Mac 版搬过来

macOS 包是 Electron 应用加一个 x86_64 Mach-O 的 Rust `iot_driver`，渲染层通过
`127.0.0.1:3814` 的 gRPC 让驱动代发 64 字节 HID Feature Report。它没有 Linux
分支；而把 Electron 壳、原生依赖、厂商前端和素材直接打包进 GitHub，既难维护，
也会把厂商的代码与素材一起公开。这个项目只保留可公开的协议事实，传输层和界面
全部重新编写。更完整的静态分析见 [docs/STATIC_ANALYSIS.md](docs/STATIC_ANALYSIS.md)。

## 快速开始

要求：Linux x86_64 或 arm64，内核已启用 `CONFIG_HIDRAW`；需要能读取
`/dev/hidraw*` 的权限。程序只监听 `127.0.0.1`，不访问网络或上传遥测。

```bash
# 在发布页下载对应架构的 royalaxe-linux-<arch>.tar.gz 后：
tar -xzf royalaxe-linux-amd64.tar.gz
cd royalaxe-linux-amd64

# 1. 安装本仓库提供的 udev 规则（只匹配 ROYALAXE 的已知 VID/PID）
sudo install -Dm644 contrib/99-royalaxe.rules /etc/udev/rules.d/99-royalaxe.rules
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw
# 然后重新插拔键盘 / 2.4G 接收器

# 2. 看是否能识别到配置接口
./royalaxe devices
# 没有候选时，可以只看系统枚举（绝不发送查询）：
./royalaxe devices --all-hid

# 3. 只读探测（指定 devices 输出里的 hidraw 名称）
./royalaxe probe --device hidraw2

# 4. 打开本地仪表盘，默认 http://127.0.0.1:8787/
./royalaxe serve
# 不想自动开浏览器：
./royalaxe serve --no-open
# 只有已验证的 XL98 / 固件 0x0113 才可显式开启灯光与屏幕写入：
./royalaxe serve --allow-experimental-writes

# 5. 导入你自己从官方 Windows HUB 取得的 XL98 素材库（不会下载或打包素材）：
./royalaxe screen import -from /path/to/Dev/kb/XL98/PresetScrWork.scr
./royalaxe screen library

# 6. 用 CLI 上传一个已确认的预设；需要 -confirm
./royalaxe screen apply -name BK -confirm
# 屏幕切到时钟后再切回已上传的 USER 动画：
./royalaxe screen animation -off -confirm
./royalaxe screen animation -on -confirm
```

从源码构建和测试：

```bash
go test ./...
go vet ./...
make linux-amd64 VERSION=1.3.0
make linux-arm64 VERSION=1.3.0
```

`make` 生成在 `dist/`（未纳入 Git）。也可以在推送 `v1.3.0` 标签后，由
[.github/workflows/release.yml](.github/workflows/release.yml) 构建 tar.gz 和 SHA-256，
并创建一个 prerelease。

（源码构建产物名带架构后缀，例如 `dist/royalaxe-linux-amd64`；发布 tar.gz 内统一叫
`royalaxe`。上面快速开始使用的是后者。）

### 先在 Windows 上做验证（可选）

如果你暂时没有 Linux 测试机，仓库里的同一个探针也可以在本机 Windows 上编译运行。
默认只读，用来先验证 E75/XL98 的 GET 协议；只有加 `--allow-experimental-writes`
或使用带 `-confirm` 的已验证灯光/屏幕命令才会写入。它不是最终发布目标，不会出现在
Linux 发布 tar.gz 里，也不会打开蓝牙。

```powershell
go build -o .\dist\royalaxe-windows-amd64.exe .\cmd\royalaxe
.\dist\royalaxe-windows-amd64.exe devices --json
.\dist\royalaxe-windows-amd64.exe probe --json
.\dist\royalaxe-windows-amd64.exe serve --no-open
```

Windows 后端使用 `SetupAPI` 枚举 HID 接口，用 `HidD_SetFeature` /
`HidD_GetFeature` 收发同样的 report ID 0 + 64 字节 buffer；不会安装驱动，不需要
管理员权限。用 USB 数据线或 2.4G 接收器接入并关闭 ROYALAXE HUB 后，把 `probe --json`
的输出保存下来即可。完整说明见 [docs/WINDOWS_PROBE.md](docs/WINDOWS_PROBE.md)。

## 已覆盖的硬件家族

从官方 macOS 客户端的 ROYALAXE 设备表恢复了 17 个型号 ID / 32 个
(型号 ID, PID) 组合，包含 E75、XL98、D98、AL98、Y98、L98、L75、Y87、Y68、
A98、F75、K68 等。`GET_INFOR (0x8f)` 的返回 ID 决定实际型号；仅看 PID 不够，
因为多个型号共用 PID。完整表见 [docs/DEVICE_SUPPORT.md](docs/DEVICE_SUPPORT.md)。

目前重点目标是 **E75 和 XL98**：Windows 安装包的 `Dev/kb` 中只带有这两个
键盘的配置。它们走同一个 `YC200Common → YC500Common / YC500ROYALAXECommon`
读取链路。XL98 的 USB 只读链路已在固件 0x0113 上验证；E75 尚未实机验证。

另外，Windows `KB.ini` 中 E75 的 USB 有线 VID/PID 是 `0x1ca6:0x4e01`，这与
macOS 支持表的 `0x3151:0x401x` 不同。这个有线入口暂时列为实验候选，不能保证
能读出数据。蓝牙和不在型号表里的贴牌固件不在当前范围内。

## 默认发送什么，以及已验证的灯光写入

只发送下列 GET 命令：

`GET_INFOR 0x8f`、`GET_REV 0x80`、`GET_PROFILE 0x85`、`GET_BATTERY 0x83`、
`GET_REPORT 0x84`、`GET_KBOPTION 0x86`、`GET_LEDPARAM 0x87`、`GET_SLEDPARAM 0x88`，
以及可选的 `GET_OLEDEFFECT 0xAB`（屏幕效果类型）。

每条命令是 64 字节 Feature Report payload，由内核加上 report ID 0；校验和放在
byte 7，等待 8 ms 后读取 65 字节 Feature Report，只接受首字节回声等于命令码的
应答。`probe` 与仪表盘的读取部分调用同一个只读函数。默认的 `probe` 不会发送 SET；
`serve` 的灯光/屏幕写路由在未传 `--allow-experimental-writes` 时一律拒绝。没有固件
写入、没有设备重置、没有原始写接口。

目前只开放 **XL98、固件 0x0113 的主灯/侧灯亮度、主灯/侧灯速度、主灯常亮/呼吸颜色和侧灯常亮/呼吸颜色**。在只读验证通过后，我用官方
`HnG2.setLightSetting` / `setSLEDParam` 的相同布局各发出一条 BIT8 校验的
`SET_LEDPARAM 0x07` / `SET_SLEDPARAM 0x08`，把亮度 4→3，完全静默 3 秒后回读为 3，
再发送原始值恢复 4，并确认恢复后的设备状态与写入前一致（仅排除采集时间和能力元数据）。
正式 CLI 和 opt-in Web API 也都完成了两种灯的同一循环，没有卡死、掉线或需要断电。
细节和边界见 [docs/HARDWARE_VALIDATION.md](docs/HARDWARE_VALIDATION.md)。

对照官方 Windows HUB v1.0.5 后，亮度范围已与 Windows 的滑块一致：**0–4**，
0 是“关闭”，1–4 是 25%/50%/75%/100%。已实机验证主灯和侧灯亮度 0 的回读
并恢复 4。Windows 的速度滑块标“快”在左、“慢”在右；实机点击“快”后 raw
speed byte 为 0（解码 speed 4），所以速度控件也按 4→0 的“快→慢”顺序显示。
XL98 的模式名已改用 Windows HUB 的中文名（例如 mode 6 = 繁星点点）。
完整对照、证据和仍未一致的部分见
[docs/WINDOWS_PARITY_REVIEW.md](docs/WINDOWS_PARITY_REVIEW.md)。

主灯速度也在同一组合上完成 2→3→2：当前“繁星点点”模式的帧 byte 2 从 `04 - 2 = 02`
变为 `04 - 3 = 01`，静默 3 秒后回读速度 3，再恢复 2；亮度、颜色和侧灯没有变化。
这验证的是主灯速度字节，不是新的灯效模式。

侧灯速度也验证了：在常亮模式下 `0→3→0`，在呼吸模式内 `2→3`，回读确认后恢复原状态。
侧灯的 byte 2 是原始 speed（不做 `4 - speed`），与主灯不同。使用
`./royalaxe set-speed -target side -value 3 -confirm`。

继续测试了官方 `LightAlwaysOn`：发送 mode `1`、option `7`、RGB `#0000FF`、当前亮度 4
的帧 `07 01 00 04 07 00 00 ff ed ...`，静默 3 秒后回读为模式 1 / option 7 / `#0000FF`，
再发送原始“繁星点点”状态帧恢复 mode 6、option 8、`#B4B4B4`，整份状态与写入前相等。
在 AlwaysOn 下固件把 speed 留为 2（该模式不使用 speed）；这属于固件行为，不是未验证字段的断言。

也验证了官方 `LightBreath` 的明确分支：mode 2、option 7、RGB `#0000FF`、亮度 4、
速度 2（帧 `07 02 02 04 07 00 00 ff ea ...`），回读后恢复原“繁星点点”状态。
**模式切换时固件对 speed 的处理不稳定**：后续复现时，同一 transition 请求的 speed 2
可能回读成之前呼吸会话保留的 3。因此切模式只承诺 mode/option/颜色/亮度；进入呼吸后
再用 `set-speed` 单独设置精确速度（实机确认呼吸模式内 3→2 成功）。

侧灯常亮颜色也验证了：当前侧灯 `option 8`（dazzle）/`#FAFFFA` 时，发送
`08 01 00 04 07 00 00 ff ec ...`（`SET_SLEDPARAM`、mode 1、raw speed 0、亮度 4、
option 7、RGB `#0000FF`），静默回读确认后发送原状态帧
`08 01 00 04 08 fa ff fa f7 ...` 恢复，状态与写入前相等。
侧灯 speed 字段保持 0；没有验证侧灯其他模式或速度。

侧灯也验证了 `LightBreath` 的窄分支：从常亮 mode 1 / speed 0 / option 8 / `#FAFFFA`
发送 `08 02 02 04 07 00 00 ff e9 ...`（mode 2、raw speed 2、亮度 4、option 7、
`#0000FF`），回读得到 mode 2、speed 2、option 7、`#0000FF`，再恢复原常亮状态。
侧灯速度字段另用 `set-speed -target side` 验证：常亮 0→3→0、呼吸 2→3。

```bash
# 单次写入：主灯亮度；加 -target side 则是侧灯
./royalaxe set-brightness -value 3 -confirm
./royalaxe set-brightness -target side -value 3 -confirm
# 亮度 0 是 Windows HUB 的“关闭”档（可回读并恢复）
./royalaxe set-brightness -value 0 -confirm
# 主灯速度：0 到 4
./royalaxe set-speed -value 3 -confirm
# 侧灯速度：0 到 4
./royalaxe set-speed -target side -value 3 -confirm
# 主灯切到常亮并设置颜色（亮度默认保持当前值）
./royalaxe set-solid -color 0000FF -confirm
# 主灯切到呼吸并设置颜色（速度另用 set-speed；切换时不指定 -speed）
./royalaxe set-breath -color 0000FF -confirm
# 侧灯切到常亮并设置颜色（亮度默认保持当前值）
./royalaxe set-side-solid -color 0000FF -confirm
# 侧灯切到呼吸并设置颜色（固定已验证 speed 2）
./royalaxe set-side-breath -color 0000FF -confirm

# 或者显式开启网页的写入开关；不加这个参数时始终只读
./royalaxe serve --allow-experimental-writes
```

写入前会再次完整读取并检查 `GET_INFOR` + `GET_REV`；不匹配就拒绝。屏幕写入还检查
`GET_SCREENVERSION` 必须是 `0x0107`。不知道结果时不会自动重试，也不会扩大成批量
写入。其他型号、固件、未验证的灯效模式/RGB、改键、宏、自定义画板/我的作品与刷机
仍然只读或未实现。

## 屏幕素材库与屏幕写入

官方 Windows HUB 的 XL98 预设素材在
`Dev/kb/XL98/PresetScrWork.scr`（约 1.7 MiB）。原厂素材仍受其原有许可约束，
**不随本仓库或发布包分发**。Linux 用户从自己的官方 HUB 安装里导入：

```bash
./royalaxe screen import -from /path/to/Dev/kb/XL98/PresetScrWork.scr
./royalaxe screen library
./royalaxe screen apply -name BK -confirm
```

`screen import` 会先完整解析验证，再原子写入本机默认路径
`$XDG_CONFIG_HOME/royalaxe/screen/PresetScrWork.scr`（未设 XDG 时为
`~/.config/...`；Windows 为 `%APPDATA%\royalaxe\screen\...`）。网页仪表盘里的
“导入 PresetScrWork.scr…” 做同一件事；也可用 `-screen-library <path>` /
`serve -screen-library <path>` 指向自己的文件。

当前解析与上传范围：

- 官方 v1.0.5 文件有 **56 个预设 / 967 帧**，全部为 **65×7、100 ms/帧** 的
  RGBX（第 4 字节丢弃）帧；`screen library` 与仪表盘显示名称、帧数和动态缩略预览。
- 上传前发送 `GET_SCREENVERSION 0xAD`，必须读到 **0x0107**；还要求
  `GET_INFOR` 为 XL98、`GET_REV` 为 0x0113。其它组合拒绝。
- 先用 `GET_SCREEN_24BITDATA 0xA9` 轮询到官方式 `A9 01` 握手，再按帧发送
  `SET_SCREEN_24BITDATA 0x29` 的 25 个块（24×56 + 21 字节）。文件/缩略图是
  行主序，**上传线序是列主序**（逐列自上而下），与官方 HUB 抓包逐字节一致。
- 每帧头带帧数、100 ms 帧延时、块编号和长度，BIT7 校验；首帧前先等 110 ms，
  块间 10 ms，结束后静默 3 秒再读回状态。不自动重试失败的块。
- “动画显示”开关：`-on` 发 `SET_OLEDEFFECT 0x2B`（mode 0x42/USER）；
  `-off` 发 0x2B（mode 0x40/LedClock），30 ms 后发 `SET_OLEDCLOCK 0x28`
  的年（大端）、月、日、时、分、秒。实机回读 66 ↔ 64 成功。

**验证边界**：官方 HUB 的 BK（4 帧/100 块）与 CubeyStare（27 帧/675 块）
抓包逐字节复现；Linux CLI/Web 也在 XL98 上实际上传 BK，`readyPolls=4`、
`blocks=100`，随后回读 `OLEDEFFECT` 仍为 USER。协议没有屏幕像素回读，因此
“成功”指握手、帧块发送、等待与模式回读通过，**不是逐像素回读或屏幕拍照验证**。
Windows HUB 的“自定义”画板、文字/橡皮擦、加/减帧、“我的作品”及素材编辑仍未复现。

## 只读键位表

```bash
./royalaxe keymap --json
```

该命令先读取配置档，然后发送 `GET_KEYMATRIX 0x89` 的 page 0–7。每页 64 字节，并且
**回应不包含命令回显**：程序在每一页前先发送 `GET_REV`，直到读到的 64 字节不再等于
该标记才接受为当前页。8 页共 512 字节，按 4 字节切成 128 个槽位；在已连接的 XL98 /
固件 0x0113 / profile 0 上，结果与官方前端的默认矩阵逐字节一致。该功能是只读的；
键位表写入仍未实现，也没有硬件测试。

仪表盘里有“读取键位表”按钮；它会显示与默认矩阵的差异数量，并可在折叠区域查看全部
128 个槽位。

## 项目结构

```text
cmd/royalaxe/            命令行入口：devices / probe / set-* / keymap / screen / serve
internal/devices/        型号 ID、PID 与显示名的可公开事实表
internal/protocol/       64 字节帧、校验和、Feature Report 会话
internal/hidraw/         Linux hidraw ioctl 与 HID report descriptor 解析
internal/probe/          基础只读查询、屏幕效果解码与应答解码
internal/keymap/         8 页键位表读取、GET_REV 标记与默认矩阵比较
internal/control/        已验证写入：XL98 亮度、速度、主灯/侧灯模式颜色帧
internal/screen/         PresetScrWork.scr 解析、列主序上传帧、USER/时钟模式
internal/web/            嵌入二进制的本地网页仪表盘
contrib/99-royalaxe.rules  hidraw udev 权限规则
docs/                    静态分析、协议、支持列表与安全说明
.github/workflows/       持续集成与标签发布
```

## 实机验证时要收集什么

请把键盘切到 USB 有线或 2.4G，并**关闭官方客户端**。先运行
`./royalaxe devices --json`，再运行
`./royalaxe probe --device hidrawN --json > snapshot.json`。
仪表盘的“下载 JSON”会导出同一份只读快照。

需要重点观察：

- 你的 E75 使用 USB 线时真实枚举是 `0x1ca6:0x4e01` 还是 `0x3151:...`；
- `GET_INFOR` 返回的型号 ID 是否与 `1784 (E75) / 932 或 1954 (XL98)` 匹配；
- 哪些 GET 命令没有回声，或者应答长度/布局不同；
- 灯效原始模式字节与官方界面显示是否一致；
- 对尚未验证的型号/连接方式，先用 `probe`（不发 SET）确认读操作后键盘正常；
  不要直接换成写入命令。

## 许可与安全

- 本项目原创代码与文档采用 [MIT](LICENSE)。
- 第三方公开参考和完整的 MIT 声明在 [NOTICE.md](NOTICE.md)。
- 逆向的合法性、原厂 EULA 的限制与商标使用因地区而异；在公开仓库前请阅读
  [docs/CLEAN_ROOM_NOTES.md](docs/CLEAN_ROOM_NOTES.md)，必要时向厂商取得授权。
- 本地仪表盘没有登录机制，**只应绑定回环地址**；不要把 `serve` 暴露到公网。
  安全模型见 [SECURITY.md](SECURITY.md)。

这不是官方 Linux 客户端，也不承诺固件兼容性。默认只读；每个新增写入都必须有
实机往返证据后再开放。
