# ROYALAXE Feature Report 只读协议

本文档只记录这个预览版使用的**读取**协议。写入相关的数据和安全风险在末尾简述，
但本仓库不实现写入。所有字节值都是十六进制；长度为 64 的 payload 不含 report ID。

## 1. 传输

macOS 官方路径是：

```text
React UI → 127.0.0.1:3814 gRPC → Rust iot_driver → HIDAPI → Feature Report
```

本客户端跳过 gRPC，在 Linux 上打开 `/sys/class/hidraw/hidrawN` 对应的
`/dev/hidrawN`，用 HID raw ioctl 直接收发同样的 Feature Report：

```text
payload[64] = command, profile, args...
write buffer[65] = 0x00 || payload          // HIDIOCSFEATURE(65)
sleep about 8 ms
read buffer[65] via HIDIOCGFEATURE(65)      // buffer[0] is report ID 0
response[64] = buffer[1..64]
```

程序寻找的接口是美国/苹果驱动表中的 vendor collection：
Usage Page `0xffff`、Usage `2`。当前允许的 VID/PID 见
[DEVICE_SUPPORT.md](DEVICE_SUPPORT.md)；在 Linux 上还要求这个 HID 节点有该 vendor collection。
如果 report descriptor 读不到，程序会保留设备为诊断候选，但不会把它当作已验证接口。

所有 GET 查询使用校验和类型 `BIT7 (0)`：`payload[7] = 255 - (sum(payload[0..6]) & 0xff)`。
官方客户端的 `CheckSumType` 还定义了 `BIT8 (1)` 和 `NONE (2)`；本预览没有发送后两种。

## 2. 只读命令

| 常量 | 命令 | 参数 / 请求 | 应答解码（回声之后） | 置信度 |
| --- | ---: | --- | --- | --- |
| `GET_REV` | `0x80` | byte 1 = 0 | `resp[1..2]` little-endian 固件版本 | 官前端 + 公开参考 |
| `GET_BATTERY` | `0x83` | byte 1 = 0 | `resp[1]` 电量百分比；`resp[2]` 充电状态字节 | 官前端 + Y98/D98 公开实测；状态语义待本机验证 |
| `GET_REPORT` | `0x84` | byte 1 = 当前 profile | `resp[2]`：1=1000 Hz，2=500，4=250，8=125 | 官前端 |
| `GET_PROFILE` | `0x85` | byte 1 = 0 | `resp[1]` 当前配置档 | 官前端 |
| `GET_KBOPTION` | `0x86` | byte 1 = 当前 profile | `resp[2..4]` 见下 | 官前端 |
| `GET_LEDPARAM` | `0x87` | byte 1 = 0 | `resp[1..7]` 见下 | 官前端 |
| `GET_SLEDPARAM` | `0x88` | byte 1 = 0 | 与主灯同样布局；部分型号可能不支持 | 官前端 |
| `GET_INFOR` | `0x8f` | byte 1 = 0 | `resp[1..2]` little-endian 型号 ID | 官前端 + Y98/D98 公开实测 |

`resp[0]` 通常回显命令码。会话层在收到回显前会忽略旧报告并重读，最多等待 400 ms。
同一固件只保留“最后一条应答”，所以任何未通过回声检查的数据都不能当作本次查询结果。

另外 `GET_KEYMATRIX 0x89` 用字节 2 指定 page 0–7，返回 64 字节数据但不回显命令码。
客户端在每一页前发送 `GET_REV` 作为旧应答标记，等到读到不等于标记的 64 字节后才接受。
该路径见 `internal/keymap`；8 页合并为 512 字节（128 个 4 字节槽位），在 XL98 /
固件 0x0113 上已读取并与出厂默认矩阵比较。读取键位表是只读的，写键位表未实现。

`GET_KBOPTION` 的位定义（从官方前端与公开参考一致的部分）：

| 字节 | 位 | 含义 |
| --- | --- | --- |
| `resp[2]` | bit 0 | 锁定 Win 键 |
| `resp[2]` | bits 1–2 | 系统模式 Win/Mac 编码（0/1） |
| `resp[2]` | bit 3 | WASD 与方向键互换 |
| `resp[2]` | bit 4 | 关闭主灯 |
| `resp[2]` | bit 5 | 关闭侧灯 |
| `resp[2]` | bit 6 | 键盘模式 |
| `resp[2]` | bit 7 | 锁定键盘 |
| `resp[3]` | bit 0 | Fn 布局 |
| `resp[4]` | 0–255 | 省电模式 |

`GET_LEDPARAM` / `GET_SLEDPARAM`：

- `resp[1]`：模式字节；
- 主灯 `resp[2]`：保存的值是 `4 - speed`，所以界面显示 `speed = 4 - resp[2]`；
  侧灯 `resp[2]` 则是原始 speed（`speed = resp[2]`），不是反向编码；
- `resp[3]`：亮度 0–4（Windows HUB 滑块把 0 标为“关闭”，1–4 标为 25%/50%/75%/100%）；
- `resp[4]`：选项位；XL98 当前见到的低 4 位 8 对应 Windows“全彩”，7 对应“单色”，
  而高 4 位可能是模式方向/选项（界面同时保留原始 option 值）；
- `resp[5..7]`：RGB。预览显示为 `#RRGGBB`。

注意：这两个读取命令在前端代码里不会把 `currentProfile` 写入 byte 1；byte 1 保持 0。
（SET 侧的 byte 1 则是新灯效模式，不能把它误当成 profile。）`GET_REPORT` 和
`GET_KBOPTION` 才会使用 byte 1 作为 profile 选择。

XL98（型号 932）界面上的模式名称使用官方 Windows HUB v1.0.5 的中文名称
（`Dev/kb/XL98/KB.ini` 中 `LedOpt*` 第一列的模式数值与后面的名字，`Text/sc/ven.xml`）：
1=常亮、2=呼吸、3=光谱循环、4=随波逐流、5=碧波荡漾、6=繁星点点、7=川流不息、8=如影随形、
9=重峦叠嶂、10=正弦波、11=彩泉涌动、12=百花争艳、14=一石二鸟、15=峰回路转、
16=多彩纵横、17=漫天飞雪、18=流星、19=踏雪无痕、22=音乐律动。**`ledN` 的序号不是
mode 数值**（例如 led13 的数值是 15）。其它未验证型号仍保留原来的通用 YC500 解码名，
不能当作 Windows 名称；XL98 的未知值显示为 `模式 N`。模式名取决于型号和固件。

## 3. 型号 ID

`GET_INFOR` 的 16 位返回值是判别型号的关键。PID `0x4011` / `0x4015` 被
E75、XL98、D98、AL98 等多个产品共用，**只看 PID 不能确定型号**。
`internal/devices/models.json` 收录了官方 macOS 前端 ROYALAXE 表中的 17 个
正型号 ID，例如 1784→E75、932/1954→XL98。没有找到的 ID 会显示原始数字。

## 4. 已验证的写入：亮度、速度与模式颜色

官方前端有 `SET_*` 命令，但公开的同系列 Y98/D98 实测报告指出：

- 某些固件在写 Flash 完成后约 1.6 秒内不响应普通查询；期间继续发送查询/写入，
  配置通道可能被卡住，严重时只能断电恢复；
- 多页键位表写入时中途读应答也可能触发该问题。

2027-01-02 在 XL98（USB，固件 0x0113）上验证了两个字段：主灯亮度和侧灯亮度。主灯
使用官方 `HnG2.setLightSetting` 的布局：

```text
byte 0  = 0x07 (SET_LEDPARAM)
byte 1  = 模式（保持当前值）
byte 2  = 4 - speed（保持当前值）
byte 3  = 亮度 0..4（0 是 Windows HUB 的“关闭”档）
byte 4  = option（保持当前值）
byte 5..7 = R,G,B（保持当前值）
byte 8  = BIT8 校验和 = 255 - (sum(byte[0..7]) & 0xff)
```

侧灯使用 `SET_SLEDPARAM 0x08`，其余布局和校验相同，但 **byte 2 保存原始 speed**，
不是主灯那种 `4 - speed`。侧灯的“常亮”当前原始 speed 是 0。

Windows HUB 的亮度滑块为 关闭/25%/50%/75%/100% 五档，对应 0..4。2027-01-02
已在主灯和侧灯上各验证一次 0 写入、回读 0、再恢复 4。

实测把当前“繁星点点”模式从亮度 4 改为 3（帧头 `07 06 02 03 08 b4 b4 b4 c9`），
**完全静默 3 秒**后再用稀疏 `GET_REV` 确认可达，`GET_LEDPARAM` 回读亮度 3；
然后发送原亮度 4 的帧（帧头 `07 06 02 04 08 b4 b4 b4 c8`），再次静默、回读，
恢复后的整份快照与写入前一致。写入不重试，也没有任何批量或多页流程。

对侧灯“常亮”也完成了同样的 4→3→4：发送
`08 01 00 03 08 fa ff fa f8`，回读 `GET_SLEDPARAM` 亮度为 3，再发送
`08 01 00 04 08 fa ff fa f7` 恢复。侧灯亮度变化的回读也确认没有改动主灯或其他字段。

主灯速度也单独验证了 2→3→2。它在主灯帧的 byte 2 使用 `4 - speed`：原帧
`07 06 02 04 08 b4 b4 b4 c8`（speed 2）改成
`07 06 01 04 08 b4 b4 b4 c9`（speed 3），静默后 `GET_LEDPARAM` 回读 speed=3，
再恢复原帧。其余字段和侧灯未变。这个测试只覆盖当前模式下的 speed 字节，不覆盖
模式切换或侧灯速度。

主灯模式/颜色还验证了一个窄分支：官方 `LightAlwaysOn`。对蓝色常亮，发送
`07 01 00 04 07 00 00 ff ed`（byte 1 = mode 1，byte 2 = raw speed 0，byte 4 = option 7，
RGB `#0000FF`），静默后回读 `GET_LEDPARAM` 得到 mode 1、option 7、RGB `#0000FF`；
再发送原“繁星点点”状态帧 `07 06 02 04 08 b4 b4 b4 c8` 并回读恢复。固件本次读取把 speed
原始字节保留为 2（AlwaysOn 不使用它）。这不是整个模式/颜色矩阵的验证；其他模式与
颜色组合仍没有写入证据。

`LightBreath` 的窄分支也验证了：`07 02 02 04 07 00 00 ff ea`（mode 2、raw speed 2、
亮度 4、option 7、RGB `#0000FF`）静默后回读、并恢复原“繁星点点”状态。**固件跨模式切换时
可能不采用帧里的 speed 字节，而沿用上一次 Breath 会话的速度**（实测一次请求 speed 2
回读为旧值 3）。所以 `set-breath` 在跨模式时只验证 mode/option/颜色/亮度；进入 Breath
后再用 `set-speed` 设置精确速度，模式内 3→2 已验证。

侧灯的 `LightAlwaysOn` 非 dazzle 颜色也验证了：当前 option 8 / `#FAFFFA` 时，发送
`08 01 00 04 07 00 00 ff ec`（`SET_SLEDPARAM 0x08`、mode 1、raw speed 0、亮度 4、
option 7、RGB `#0000FF`），回读后发送原状态帧
`08 01 00 04 08 fa ff fa f7` 恢复。侧灯 speed 字段保持 0；没有验证其他侧灯模式。

侧灯 `LightBreath` 的非 dazzle 分支也验证了：`08 02 02 04 07 00 00 ff e9`
（mode 2、raw speed 2、亮度 4、option 7、`#0000FF`），回读为 mode 2 / speed 2 /
option 7 / `#0000FF`，再恢复原常亮状态。该分支的最小验证使用了固定 speed 2。

侧灯速度字段本身也已单独验证（byte 2 为**原始值**，不做主灯的 `4 - speed`）：
常亮 mode 1 下 speed 0→3→0（帧头 `08 01 03 04 08 fa ff fa f4` 后恢复），呼吸 mode 2
下 speed 2→3（帧头 `08 02 03 04 07 00 00 ff e8`），回读确认后恢复原状态。
CLI `set-speed -target side` 与 `/api/light/speed {"target":"side"}` 均可用。

这条写入在实现上被硬门控为 `ModelID == 932 && Firmware == 0x0113`。v1.4.0 的
无参数桌面控制台默认开放已验证写入，但每次写入仍需界面确认和确认请求头；旧式
`serve` 默认只读，需 `--allow-experimental-writes`，单独的 CLI 写命令需 `-confirm`。
其他灯光字段、其他型号/固件、改键、宏和刷机都没有实现；官方前端里虽然能看到
这些代码结构，但不等于已验证。屏幕素材库与模式切换已按第 6、7 节单独验证。

## 5. 证据和限制

- 命令常量和应答解码：从 macOS 官方前端 `YC200Common` / `YC500Common` /
  `YC500ROYALAXECommon` 类读取，得到的一致性检查；
- 帧布局、校验和、Y98/D98 的已知成功读取：与公开 MIT 项目 KeyBoardMAX 的
  `协议文档.md` 交叉核对；
- XL98（USB，固件 0x0113）的八个 GET、主灯和侧灯亮度各 4→3→4 有 2027-01-02 的实机证据；
  主灯速度 2→3→2、侧灯常亮 speed 0→3→0 与呼吸 speed 2→3 也已验证；
  主灯 AlwaysOn 蓝色与恢复原“繁星点点”状态也已验证；
  主灯 Breath 蓝色与恢复原“繁星点点”状态也已验证；
  侧灯 AlwaysOn 蓝色与恢复原 `#FAFFFA` 状态也已验证；
  侧灯 Breath 蓝色与恢复原常亮状态也已验证；
  `GET_KEYMATRIX` 8 页也已回读并与官方默认矩阵一致；
  E75 的有线 PID、读取回声和侧灯语义、充电状态字节、2.4G 和其他固件仍需测试；
- 蓝牙 GATT 传输未实现。

如果真实设备的某个 GET 结果不符合上表，请保存 `probe --json` 的原始十六进制
应答并在 issue 中说明型号与连接方式，不要先尝试写入。

## 6. 屏幕效果与屏幕版本（只读）

`GET_OLEDEFFECT 0xAB` 已在 XL98 上实机读取，`probe` 将它作为可选只读查询加入
`oledEffect` 字段。2027-01-02 的响应 `ab 42 02 04 00 00 00 54 ...` 解为 mode=66
（`USER`，用户素材）、rawSpeed=2、value=4、option=0、RGB `#000054`。它只表示
**屏幕效果类型**，不含动画帧。

`GET_SCREENVERSION 0xAD` 的请求是 `ad 00 00 00 00 00 00 52 ...`（BIT7 校验），
应答 64 字节 payload 的 byte 1..2 小端为屏幕版本。XL98 / 固件 0x0113 上实读
`ad 07 01 ...` → **0x0107**。读取代码在 `internal/screen.ReadVersion`。

## 7. 屏幕素材库与写入（XL98 / 固件 0x0113 / screen 0x0107）

官方 HUB 的 `Dev/kb/XL98/PresetScrWork.scr` 由用户提供。2027-01-03 的解析与抓包
确认：文件 56 个预设、967 帧、65×7、100 ms；每条记录是 24 字节头（magic
`0x66668888`、宽高、帧数、帧延时、名称字节数）、UTF-16LE 名称、RGBX 行主序帧。
仓库不复制原厂文件；完整格式见 [SCREEN_EFFECT.md](SCREEN_EFFECT.md)。

写入顺序（均已在 XL98 实机或官方抓包中核对）：

1. `GET_SCREEN_24BITDATA 0xA9`：64 字节 `A9 00 <帧数> <延时> <长度LE16> 00 <BIT7>
   00 00 41 07 ...`，其中长度=65×7×3=1365；每轮发送前后各等 125 ms，最多 20 轮，
   只接受 `A9 01` 作为就绪应答。整帧数据仅 1365 字节，不含原厂素材。
2. 逐帧发送 25 个 `SET_SCREEN_24BITDATA 0x29` 块：前 24 块各 56 字节，最后 21 字节；
   `29 <帧序号0起> <帧数> <延时> <块号0起> 00 <块长> <BIT7> <数据>`，块间隔 10 ms。
   数据在线上是**列主序**（文件/缩略图是行主序）；每帧开始前等 110 ms。
   官方抓包 BK（4 帧、100 块）与 CubeyStare（27 帧、675 块）和本实现逐字节一致。
3. 动画模式切换用 9 字节 `SET_OLEDEFFECT 0x2B`（**BIT8 校验在 byte 8**）：
   `2B 42 04 04 00 B4 B4 B4 6E` = USER 动画开；`2B 40 ... 70` = LedClock。
   时钟模式在 30 ms 后发 `SET_OLEDCLOCK 0x28`：byte 8 起是本机时间
   `年高 年低 月 日 时 分 秒 00`，byte 7 为 BIT7 校验（0xD7）。

安全门：只有 `GET_INFOR` 型号 932、`GET_REV` 0x0113、`GET_SCREENVERSION`
0x0107 并通过写前完整 GET 才发送。v1.4.0 无参数控制台默认允许这些已验证操作，
但仍要界面确认与确认头；`royalaxe ui --read-only` 或旧式 `serve` 默认禁止写入。
CLI 写命令要求 `-confirm`。没有像素回读证据；当前只凭 A9 握手、块发送、
额外 3 秒静默和 `GET_OLEDEFFECT` 模式回读报告结果。详细限制见
[SCREEN_EFFECT.md](SCREEN_EFFECT.md)。
