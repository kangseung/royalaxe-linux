# XL98 屏幕素材库与屏幕协议

本文记录 2027-01-02/03 对官方 Windows HUB v1.0.5 屏幕页的抓包与 XL98 真机验证。
当前 Linux 客户端已经能够读取素材库、显示动态缩略预览、上传预设、在 USER 动画
与时钟显示之间切换；仍不是屏幕编辑器。

## 官方 Windows HUB 有什么

官方 Windows HUB v1.0.5 的 XL98 素材库文件是
`Dev/kb/XL98/PresetScrWork.scr`（约 1.7 MiB）。页面包含：

- “动画显示”开关（ON 使用已存用户动画；OFF 切到 LedClock 并下发本机时间）；
- “预设动画 / 自定义 / 我的作品”三组入口；
- 预设卡片的动态缩略图、名称与三点菜单“应用”。

本仓库**不包含或再分发**原厂 `.scr`、缩略图、文字或其它素材。`screen import`
只验证并复制用户自己提供的文件到本机用户目录；网页仪表盘只读取该本地文件。
公开的 MIT 许可证只覆盖本仓库原创代码与文档，不覆盖原厂素材。

## PresetScrWork.scr 格式（已解析）

官方 XL98 v1.0.5 文件的实测结果是 **56 个预设、967 帧**。每条记录：

| 偏移 | 类型 | 含义 |
| ---: | --- | --- |
| 0 | uint32 LE | magic `0x66668888` |
| 4 | uint32 | 不解释（官方每次写入变化） |
| 8 | uint16 LE | 宽度（全部预设 65） |
| 10 | uint16 LE | 高度（全部预设 7） |
| 12 | uint32 LE | 帧数 1..100 |
| 16 | uint32 LE | 帧延时毫秒（全部预设 100） |
| 20 | uint32 LE | UTF-16LE 名称的字节数（含结尾 NUL） |
| 24 | bytes | 名称，UTF-16LE，末尾 `00 00` |
| — | bytes | `帧数 × 宽 × 高 × 4` 字节 RGBX 像素 |

文件中的像素是**行主序**（每行 65 个像素，从上到下共 7 行），每像素
`R,G,B,0`，打印/预览时丢弃第 4 字节。官方 HUB **上传时**发送的 `0x29` 数据
却是**列主序**：先第 0 列自上而下 7 个像素，再第 1 列…… `internal/screen`
在生成上传块时做这个转换；行主序只用于网页缩略图。这个差异是 2027-01-03
用官方 BK（4 帧）与 CubeyStare（27 帧）两次 HUB HID 抓包逐字节比对发现的。

## 读取与版本

- `GET_OLEDEFFECT 0xAB`：只读屏幕当前效果类型；2027-01-02/03 均为 mode 66
  `USER`，rawSpeed 2 或 4（随模式切换变化）、value 4、option 0、RGB `#000054`。
- `GET_SCREENVERSION 0xAD`：payload 前 8 字节为 `AD 00 00 00 00 00 00 52`，
  应答 bytes 1..2 小端为版本；本机返回 **0x0107**。该命令已加入屏幕写入前检查。

## 上传握手与帧块

完整复刻自官方 HUB 抓包；发送的 payload 是 64 字节、report ID 0 由 HID 传输层加。

### 1. 就绪轮询 `GET_SCREEN_24BITDATA 0xA9`

```text
A9 00 <帧数> <帧延时ms> <数据长度lo> <数据长度hi> 00 <BIT7校验> 00 00 41 07 ...
```

65×7 RGB24 的数据长度是 1365（`55 05`），`41 07` 是宽 65、高 7。官方循环在每次
发送前等 125 ms，AccessData 读回前也会再等 125 ms，所以一轮约 250 ms；最多 20
轮。刚送出的报告会被读回为请求回声（第二字节 0）；只有设备应答 `A9 01` 才进入
数据阶段；等 110 ms 后发帧块。Linux 实现复现了这两个等待。

### 2. 数据块 `SET_SCREEN_24BITDATA 0x29`

每帧 25 块：前 24 块 56 字节，最后一块 21 字节，共 1365 字节。每块的 64 字节
payload：

```text
29 <帧序号0起> <帧数> <帧延时ms> <块序号0起> 00 <本块字节数> <BIT7校验> <最多56字节列主序RGB数据>
```

校验和只覆盖 byte 0..6。块间等 10 ms。官方 HUB 不读取 `0x29` 的 GetFeature
应答；Linux 实现也只在 A9 轮询阶段读，不会把 100 个块变成 100 次回读或在失败时
自动重试。发送完所有帧后额外静默 3 秒，再由调用方读取状态（这是本实现的安全
余量，不是官方 HUB 的时间）。

`BK` 为 4 帧 → 100 块；`CubeyStare` 为 27 帧 → 675 块。两次官方抓包的每一条
A9 请求与每个 0x29 块，都和 `internal/screen` 生成的字节逐字节一致。

### 3. “动画显示”切换：`0x2B` / `0x28`

官方 HUB 切到动画显示发送 9 字节：

```text
2B 42 04 04 00 B4 B4 B4 6E
```

切到时钟显示发送：

```text
2B 40 04 04 00 B4 B4 B4 70
```

校验和位于 byte 8，覆盖 byte 0..7（BIT8）。切到时钟后等 30 ms，再发
`SET_OLEDCLOCK 0x28`：byte 0 为 0x28，byte 7 为 BIT7 校验 0xD7，byte 8..15 是
本机时间的年（`uint16` **大端**）、月、日、时、分、秒、0。例如抓包中的
`07 EB 01 03 00 1E 0E 00` 是 2027-01-03 00:30:14。切换动画显示本身不会重新上传
帧，之前存入键盘的动画会在切回 USER 时继续显示。

## 已做与未做

已实现并验证：

- `internal/screen`：严格解析 `.scr`、65×7/≤100 帧约束、行主序预览与列主序上传；
- `royalaxe screen library / import / version / apply / animation`；
- 网页仪表盘：动态缩略预览、预设搜索、导入 `.scr`、应用预设、USER/时钟切换；
- 真机 XL98 / 固件 0x0113 / screen 0x0107：Linux 构建（Windows HID 后端）上传 BK
  成功，`readyPolls=4`、`blocks=100`、`frames=4`、`bytes=5460`；随后回读仍为 USER；
  发送 USER→时钟→USER 切换，回读 mode 66→64→66；
- v1.4.0 无参数/双击 `royalaxe` 打开的桌面控制台默认允许已验证的屏幕控制，
  但每次“应用”或模式切换仍需界面确认；`royalaxe ui --read-only` 或旧式
  `serve`（未加 `--allow-experimental-writes`）不会发送屏幕写入，CLI 写命令
  需要 `-confirm`。

未实现：

- “自定义”画板、文字、橡皮擦、加/减帧、“我的作品”、导入图片/编辑动画等编辑器；
- 不从初代 `.scr` 以外的厂商云服务下载素材；没有官方云接口或账号接入；
- 没有屏幕帧/像素回读。GET_OLEDEFFECT/GET_SCREENVERSION 只给效果类型和版本，
  A9 只给就绪状态；所以当前“写入成功”指握手、全部块发出与模式回读成功，**不能
  证明逐个像素已经在物理屏上显示正确**，也不能替代拍照/目视确认；
- 没有在 Linux 主机上做物理连接实测：本轮真机验证通过同一套 Go 代码的 Windows
  HID 后端完成，协议与帧生成路径和 Linux 共用。

## 安装与使用

日常不用命令行：双击 `royalaxe`，在浏览器控制台的“屏幕素材库”点
“导入 PresetScrWork.scr…”选择自己的官方 HUB 文件，然后点预设上的“应用”。
下面的 CLI 仅用于脚本或诊断：

```bash
royalaxe screen import -from /path/to/Dev/kb/XL98/PresetScrWork.scr
royalaxe screen library
royalaxe screen apply -name BK -confirm
royalaxe screen animation -off -confirm
royalaxe screen animation -on -confirm
```

默认素材库路径：Linux `$XDG_CONFIG_HOME/royalaxe/screen/PresetScrWork.scr`
（未设 XDG 时 `~/.config/...`）；Windows `%APPDATA%\royalaxe\screen\...`。
网页的“导入 PresetScrWork.scr…”只写同一个路径。`royalaxe ui --screen-library`
之类参数可以覆盖；HTTP API 从不接受浏览器提供的路径。
