# 实机验证记录

## 2027-01-02 — ROYALAXE XL98，USB，固件 0x0113

这是本项目第一次读取到真实键盘的 Feature Report 应答。此前所有协议测试都使用
模拟 transport。

### 设备

| 项目 | 值 |
| --- | --- |
| 型号 | ROYALAXE XL98 |
| 连接 | USB 有线（Windows 的 HID 设备路径显示为 `MI_02` 厂商 collection） |
| USB VID:PID | `0x3151:0x4015` |
| HID Collection | Usage Page `0xffff`, Usage `2` |
| Feature Report 长度 | 65 字节（report ID 0 + 64 字节 payload） |
| `GET_INFOR` 型号 ID | `932`（`xl98` / `yc500_xl98_soc`） |
| `GET_REV` | `0x0113`（275） |
| 读取日期 | 2027-01-02，Asia/Shanghai |

读取使用仓库的可选 Windows 只读探针；未打开蓝牙，未发送任何 SET / RESET / OTA 命令。

### 第一次读取

| 查询 | 原始 payload（省略尾部零） | 解码 |
| --- | --- | --- |
| `GET_INFOR 0x8f` | `8f a4 03 00 00 00 00 70` | 型号 ID 932 → XL98 |
| `GET_REV 0x80` | `80 13 01 00 00 00 00 7f` | 固件 `0x0113` |
| `GET_PROFILE 0x85` | `85 00 00 00 00 00 00 7a` | 当前配置档 0 |
| `GET_BATTERY 0x83` | `83 00 01 00 00 00 00 7c` | 电量字节 0，状态字节 1；状态语义尚未确认 |
| `GET_REPORT 0x84` | `84 00 02 00 00 00 00 7b` | 500 Hz |
| `GET_KBOPTION 0x86` | `86 00 00 00 00 00 00 79` | 全部开关字节为 0 |
| `GET_LEDPARAM 0x87` | `87 06 02 04 08 b4 b4 b4` | 模式 6“繁星点点”，speed 2，亮度 4，option 8，RGB #B4B4B4 |
| `GET_SLEDPARAM 0x88` | `88 01 00 04 08 fa ff fa` | 模式 1“常亮”，raw speed 0，亮度 4，option 8，RGB #FAFFFA |
| `GET_OLEDEFFECT 0xAB`（可选） | `ab 42 02 04 00 00 00 54` | mode 66 `USER`，rawSpeed 2，value 4，option 0，RGB `#000054` |

Byte 7 是驱动/客户端添加的 BIT7 校验和，尾部的零是未使用字节。上表声称的语义只适用于
实际读到的数值；例如当前 option=8 的具体 UI 含义（是否“炫彩”）、电量状态字节 1
究竟表示“充电中”还是“已充满”，还需要与官方界面或更多状态对照，不能仅凭这一次读数断言。

侧灯的 `resp[2]` 不是一个与主灯相同的反向编码：官方 `getSLEDParam` 直接把该字节作为
speed 返回，而主灯 getter 返回 `4 - resp[2]`。真机原始值是 `02`（主灯，解码 speed=2）
和 `00`（侧灯，解码 speed=0），本仓库的解析器已按这个方法分开处理。

`GET_OLEDEFFECT 0xAB` 是后来追加的可选只读屏幕效果查询：它返回的是当前**屏幕效果
类型**（实机为 mode 66 `USER`，即使用用户素材），**不是素材帧本身**。`probe` 的
`oledEffect` 字段回显这些解码值；该 GET 未在 XL98 上发起任何写入。屏幕素材的
读写/上传仍未验证，见 [SCREEN_EFFECT.md](SCREEN_EFFECT.md)。

### 可重复性

- 连续调用 5 次 `probe --json`，每次 8 个查询，全部返回回显正确的 64 字节应答，`errors=0`；
- 去掉采集时间后，5 次的全部解码字段和原始 64 字节应答完全相同；
- 命令间隔约 0.8 秒，未进行任何写入。

### 第一次受控写入：主灯亮度 4→3→4

只读测试通过后，在同一个 XL98 / 固件 0x0113 上做了一次有边界的可逆实验：

1. 写入前快照：主灯原始应答 `87 06 02 04 08 b4 b4 b4 ...`，亮度 4；
2. 发送 `07 06 02 03 08 b4 b4 b4 c9` + 零填充（64 字节），这是官方
   `HnG2.setLightSetting` 对当前“繁星点点”模式只改亮度的布局，使用 **BIT8** 校验和
   （校验字节在 byte 8，与 GET 的 byte 7 不同）；
3. **3 秒内不发送任何命令**；之后用 250 ms 的稀疏间隔查询 `GET_REV`，收到正确回声；
4. `GET_LEDPARAM` 回读 `87 06 02 03 08 b4 b4 b4 ...`，亮度 3，其他字段不变；
5. 再等待后发送原始亮度帧 `07 06 02 04 08 b4 b4 b4 c8 ...`，静默 3 秒并回读；
6. 恢复后除采集时间和路径外，**整份快照与写入前相同**；`errors=[]`，无掉线、
   无超时，不需要断电。

随后用正式的 `royalaxe set-brightness -value 3 -confirm` 和 opt-in Web API 又做了
一次相同的 4→3→4，均成功。原始快照/写入日志保存在仓库外的本地分析目录；脱敏的
写入摘要固定为 [docs/evidence/xl98-brightness-write-2027-01-02.json](evidence/xl98-brightness-write-2027-01-02.json)。

这证明了“一个模式的一次亮度写入”在**该设备/固件**上可按这个静默策略回读和恢复。
它没有证明其他模式、其他字段、其他固件版本、批量写入或中断写入同样安全；因此
v1.4.0 的无参数桌面界面只开放这道验证矩阵里的项目，且每次仍需界面确认；旧式
`serve` 仍默认只读（`--allow-experimental-writes`），单独 CLI 写命令仍需 `-confirm`。

### 第二次受控写入：侧灯亮度 4→3→4

在同一个 XL98 / 固件 0x0113 上，使用 `SET_SLEDPARAM 0x08`、相同的 BIT8 校验和与
3 秒静默流程，对当前“常亮”侧灯执行了：

- 写入前：`GET_SLEDPARAM` 的原始应答为 `88 01 00 04 08 fa ff fa ...`，亮度 4；
- 发送 `08 01 00 03 08 fa ff fa f8` + 零填充，静默 3 秒，稀疏 `GET_REV` 确认可达；
- 回读 `GET_SLEDPARAM`：`88 01 00 03 08 fa ff fa ...`，亮度 3，模式/速度/option/RGB
  与主灯都保持不变，`errors=[]`；
- 再发送原亮度 4 的帧（`08 01 00 04 08 fa ff fa f7 ...`），静默、回读后设备状态与
  写入前一致（排除采集时间、路径和本地派生的 `writeCapabilities` 元数据）。

之后正式 CLI 的 `-target side` 和 opt-in Web API 的 `target:"side"` 各完成了一次相同
循环，均成功。脱敏证据见
[docs/evidence/xl98-side-brightness-write-2027-01-02.json](evidence/xl98-side-brightness-write-2027-01-02.json)。
侧灯的 speed 字节是原始值，**不能像主灯那样做 `4 - speed`**；实现已分开处理。
除此之外，侧灯的模式、速度、RGB 以及主灯的其他字段仍未写入验证。

### 第三次受控写入：主灯速度 2→3→2

仍在 XL98 / 固件 0x0113、当前“繁星点点”模式下，仅把主灯速度从 2 改为 3 再恢复：

- 写入前 `GET_LEDPARAM`：`87 06 02 04 08 b4 b4 b4 ...`，byte 2 是 `4 - 2 = 02`；
- 发送 `07 06 01 04 08 b4 b4 b4 c9` + 零填充（BIT8 校验），静默 3 秒后稀疏确认；
- 回读 `87 06 01 04 08 b4 b4 b4 ...`，速度 3；模式仍为 6，亮度 4、option 8、
  RGB `#B4B4B4` 和侧灯均未变化，`errors=[]`；
- 发送原速度帧 `07 06 02 04 08 b4 b4 b4 c8 ...` 后静默并回读；除采集时间、路径和
  本地能力元数据外，整份状态与写入前相等。

正式 `royalaxe set-speed -value 3 -confirm` 和 opt-in Web API `/api/light/speed` 也各完成
一次 2→3→2。脱敏证据见
[docs/evidence/xl98-speed-write-2027-01-02.json](evidence/xl98-speed-write-2027-01-02.json)。
此项只验证了当前模式下的 speed 字节和静默策略，未验证模式切换、其他模式或 RGB。

### 第四次受控写入：主灯 AlwaysOn 蓝色，再恢复原模式

在同一 XL98 / 固件 0x0113 上，用官方 `LightAlwaysOn` 布局做了模式与颜色实验：

- 写入前主灯：mode 6（繁星点点）、speed 2、brightness 4、option 8、RGB `#B4B4B4`；
- 发送 `07 01 00 04 07 00 00 ff ed` + 零填充（mode 1、raw speed 0、亮度 4、
  option 7、RGB `#0000FF`），静默 3 秒后稀疏 `GET_REV` 确认可达；
- 回读 `87 01 02 04 07 00 00 ff ...`：mode 1（常亮）、option 7、RGB `#0000FF`、
  亮度 4，`errors=[]`。固件在本次读取中保留了 speed 原始字节 2；AlwaysOn 不使用
  speed，因此不把它当成本次写入必须改动的字段；
- 发送原始“繁星点点”完整状态帧 `07 06 02 04 08 b4 b4 b4 c8 ...`，静默并回读；除采集
  时间与路径外，整份状态与写入前一致。随后正式 CLI 和 opt-in Web API 的
  `/api/light/solid` 也各完成一次常亮写入并恢复。

脱敏证据见 [docs/evidence/xl98-always-on-write-2027-01-02.json](evidence/xl98-always-on-write-2027-01-02.json)。
这验证的是一种明确模式（`AlwaysOn` + 非 dazzle + 指定 RGB）和恢复路径；不是整个
灯效模式/颜色选择矩阵。

### 第五次受控写入：主灯 Breath 蓝色与速度遗留行为

同一 XL98 / 固件 0x0113 上又验证了官方 `LightBreath` 非 dazzle 分支：

- 写入前是 mode 6（繁星点点）、speed 2、亮度 4、option 8、RGB `#B4B4B4`；
- 发送 `07 02 02 04 07 00 00 ff ea`（mode 2、raw speed `4-2=2`、亮度 4、option 7、
  RGB `#0000FF`），静默 3 秒、稀疏确认后回读为 mode 2、speed 2、option 7、
  `#0000FF`、亮度 4；
- 然后发送原始“繁星点点”帧恢复 mode 6 / speed 2 / option 8 / `#B4B4B4`，并与写入前状态
  比较相等。
- **跨模式 speed 固件行为**：后续在一次呼吸 speed 3 会话并恢复繁星点点后，另一条仍写入
  raw speed 2 的 Breath transition 回读出了 speed 3。也就是说，固件在切换进入
  Breath 时可能沿用上次呼吸会话的速度。因此实现了保守边界：跨模式时只验证
  mode/option/RGB/亮度，不接受显式 speed；进入呼吸模式后，`set-speed` 在该模式内
  从 3 改为 2 已成功（再恢复繁星点点）。

脱敏证据见 [docs/evidence/xl98-breath-write-2027-01-02.json](evidence/xl98-breath-write-2027-01-02.json)。
未验证其他模式、dazzle 变体或整个模式/颜色矩阵。

### 第六次受控写入：侧灯 AlwaysOn 颜色

最后在侧灯上验证了同一个非 dazzle 颜色分支：

- 写入前侧灯：mode 1（常亮）、speed 0、亮度 4、option 8、RGB `#FAFFFA`；
- 发送 `08 01 00 04 07 00 00 ff ec` + 零填充（`SET_SLEDPARAM 0x08`、mode 1、raw speed 0、
  亮度 4、option 7、RGB `#0000FF`），静默 3 秒后稀疏确认；
- 回读 `GET_SLEDPARAM`：mode 1、speed 0、亮度 4、option 7、`#0000FF`，`errors=[]`；
- 发送原侧灯状态帧 `08 01 00 04 08 fa ff fa f7 ...`，静默回读后除采集时间与路径外
  整份状态与写入前相等。

正式 `royalaxe set-side-solid` 和 opt-in Web API `/api/light/side-solid` 各完成一次颜色
写入并恢复（Web 还验证过 `brightness:3`）。脱敏证据见
[docs/evidence/xl98-side-always-on-write-2027-01-02.json](evidence/xl98-side-always-on-write-2027-01-02.json)。
侧灯速度字段仍为 0；没有验证侧灯其他模式或速度。

### 第七次受控写入：侧灯 Breath 蓝色（固定 speed 2）

继续验证了侧灯的 `LightBreath` 非 dazzle 分支：

- 写入前侧灯：mode 1（常亮）、speed 0、亮度 4、option 8、RGB `#FAFFFA`；
- 发送 `08 02 02 04 07 00 00 ff e9` + 零填充（`SET_SLEDPARAM 0x08`、mode 2、
  raw speed 2、亮度 4、option 7、RGB `#0000FF`），静默 3 秒后稀疏确认；
- 回读 `GET_SLEDPARAM`：mode 2（呼吸）、speed 2、option 7、`#0000FF`、亮度 4，
  `errors=[]`；
- 发送原侧灯状态帧 `08 01 00 04 08 fa ff fa f7 ...`，回读后状态与写入前一致。

正式 `royalaxe set-side-breath` 和 opt-in Web API `/api/light/side-breath` 也各完成
一次并恢复。脱敏证据见
[docs/evidence/xl98-side-breath-write-2027-01-02.json](evidence/xl98-side-breath-write-2027-01-02.json)。
该次侧灯 Breath 只验证了固定 speed 2；随后单独验证了侧灯速度字段（见下一节）。

### 第八次受控写入：侧灯速度字段

侧灯 speed 是原始字节，和主灯的 `4 - speed` 不同。验证了两条路径：

- 常亮 mode 1：从 speed 0 发送 `08 01 03 04 08 fa ff fa f4` + 零填充（SET_SLEDPARAM，
  只把 byte 2 设为 3），回读 speed 3；再用 `08 01 00 04 08 fa ff fa f7` 恢复到 0，
  模式、亮度、option 和 RGB `#FAFFFA` 不变，整份状态与写入前一致；
- 呼吸 mode 2：先通过 `set-side-breath` 进入 speed 2 的蓝色呼吸（option 7、`#0000FF`），
  再发送 `08 02 03 04 07 00 00 ff e8`，回读 speed 3；随后用原始侧灯快照恢复常亮
  option 8 / `#FAFFFA` / speed 0。

正式 CLI 的 `set-speed -target side` 与 opt-in Web API 的
`/api/light/speed {target:"side"}` 都验证过。脱敏证据见
[docs/evidence/xl98-side-speed-write-2027-01-02.json](evidence/xl98-side-speed-write-2027-01-02.json)。

### 第九次受控写入：Windows“关闭”亮度档（0）

Windows HUB 的亮度滑块把 0 标为“关闭”。按同一帧布局把 byte 3 设为 0：

- 主灯：从 mode 6 / speed 2 / 亮度 4 / option 8 / `#B4B4B4` 发送
  `07 06 02 00 08 b4 b4 b4 cc` + 零填充，回读亮度 0；再发原亮度 4 帧恢复，
  `errors=[]`，状态与写入前一致；
- 侧灯：从 mode 1 / speed 0 / 亮度 4 / option 8 / `#FAFFFA` 发送
  `08 01 00 00 08 fa ff fa fb` + 零填充，回读亮度 0；随后恢复亮度 4，状态一致。

脱敏证据见
[docs/evidence/xl98-brightness-zero-write-2027-01-02.json](evidence/xl98-brightness-zero-write-2027-01-02.json)。
与 Windows HUB 的全部对照结论见
[docs/WINDOWS_PARITY_REVIEW.md](WINDOWS_PARITY_REVIEW.md)。

### 只读键位表：8 页 512 字节

在同一次连接中还验证了 `GET_KEYMATRIX 0x89` 的只读路径：

- 请求 byte 1 是当前配置档（0），byte 2 是 page 0–7；
- 每个页面恰好返回 64 字节，和普通 GET 不同，**回应不回显命令码**；
- 每页前先发 `GET_REV` 并读取其 0x80 标记，只有新读到的 64 字节不再等于该标记时才收下，
  以防止把上一页或标记当成当前页；
- 8 页正好 512 字节，按每 4 字节一个槽位得到 128 个槽位。当前 profile 0 的矩阵与
  官方前端 `defaultMatrix_yc500_xl98_soc` 的 512 字节完全相同；
- 读取结束后 `probe` 仍为 `errors=[]`，亮度保持 4，没有改变任何设置。

脱敏证据固定在 [docs/evidence/xl98-keymap-2027-01-02.json](evidence/xl98-keymap-2027-01-02.json)，
并通过 `royalaxe keymap --json` 与 `/api/keymap` 的实机结果一致。这里的“与默认一致”
只说明当前这一台、这个配置档没有改键；不能证明其他配置档、其他固件或键位表写入。

### 修复的接入问题

第一次连接时 Windows 仍把 7 个接口都列为候选。原因是 Windows
`HidP_GetCaps` 的成功返回值是 `HIDP_STATUS_SUCCESS (0x00110000)`，不是 0；修复后：

- 只有 Usage Page `0xffff` / Usage 2 的 `MI_02` collection 会进入候选；
- 键盘、消费者控制、系统控制等其他 collection 被排除，`devices` 中不再显示为候选。

原始应答的脱敏固定样本在
`internal/probe/testdata/xl98-usb-0x0113.json`，由
`TestReadSnapshotRealXL98Capture` 重放；它不包含设备路径、实例 ID 或序列号。

### 屏幕素材库：官方抓包与实机上传（2027-01-03）

在同一个 XL98 / USB / 固件 0x0113 / screen 0x0107 上完成：

- 用本机正在运行的官方 Windows HUB v1.0.5 打开“屏幕”页，在进程内只读记录
  `HidD_SetFeature` / `HidD_GetFeature` 的缓冲区；不修改官方程序文件。
- 在“预设动画”的 BK 三点菜单点“应用”：捕获 4 次 A9 就绪轮询（前三次回声
  `A9 00...`，第 4 次 `A9 01...`）和 **4 帧 × 25 = 100 个** `0x29` 块。
- 在 CubeyStare 点“应用”：捕获 4 次 A9 与 **27 帧 × 25 = 675 个** `0x29` 块。
- 官方抓包与 `internal/screen` 从用户提供的 `PresetScrWork.scr` 生成的 64 字节
  payload 逐字节相同；两个流各自的 SHA-256 记录在
  [docs/evidence/xl98-screen-upload-2027-01-03.json](evidence/xl98-screen-upload-2027-01-03.json)。
- 抓包发现官方界面的行主序缩略图在通过 `0x29` 上传时被按**列主序**发送；以两次
  独立预设（BK、CubeyStare）的 967 帧像素比对确认，不能靠行主序猜。
- 切“动画显示”关：捕获 `2B 40 04 04 00 B4 B4 B4 70 ...`，30 ms 后
  `28 ... D7 07 EB 01 03 00 1E 0E 00 ...`（本机时间 2027-01-03 00:30:14），
  再切回开捕获 `2B 42 04 04 00 B4 B4 B4 6E ...`。之后通过 `GET_OLEDEFFECT`
  回读 mode 64，再回读 mode 66。
- 以同一套 Go 代码的 Windows HID 构建运行正式 `royalaxe screen apply -name BK -confirm`：
  `screenVersion=0x0107`，`upload={frames:4, blocks:100, bytes:5460, readyPolls:4}`，
  `animationMode=true`，随后 `oledEffect={mode:66,modeName:"USER",value:4,option:0,rgb:"#000054"}`，
  `errors=[]`。网页 `/api/screen/apply` 也实机返回了同样的 `readyPolls=4 / blocks=100`。
- `royalaxe screen animation -off -confirm` 与 Web API 实机回读 mode 64；
  再 `-on -confirm` 回读 mode 66。过程没有断开或提权；屏幕写入只在这些显式确认的
  调用里发送，默认 `probe` 和未开启 writes 的网页仍只读。

写入完成后，本机屏幕效果处于 **USER（mode 66），已上传内容为 BK（4 帧）**。
注意这不是“已恢复原画面”：最初打开的 USER 动画内容未知，官方 HUB 也没有给出
内容 ID；开发过程中已用 BK/CubeyStare 覆盖了原来未知的用户动画。灯效没有被这些
写入修改。

**没有做像素回读**：`GET_OLEDEFFECT` 只返回效果类型，A9 只返回就绪，协议里没有
已验证的读回当前动画帧的路径。因此上述验证能证明握手、数据块发送、静默和模式
回读，以及抓包字节级一致；不能证明 65×7 像素在实体屏幕上逐点显示正确。自定义画板、
文字、橡皮擦、加减帧、“我的作品”等 Windows 编辑器仍未复现。

### 尚未验证

- E75；USB 有线 E75 的 `0x1ca6:0x4e01` 仍只是 Windows KB.ini 的候选；
- 2.4G 接收器、蓝牙；
- `GET_KBOPTION` 的非零位、其他固件版本、其他配置档；
- 已列出的亮度/速度/模式颜色之外的灯效模式/RGB 写入、键位表写入、改键、宏、
  磁轴/摇杆、自定义屏幕画板、“我的作品”等屏幕编辑内容、固件升级；
- Linux 主机上的实际运行：本次响应是通过 Windows 后端读取的，两端共用同一个协议
  `Session` 和 `ReadSnapshot`，但没有在 Linux 主机上物理连接过设备。
