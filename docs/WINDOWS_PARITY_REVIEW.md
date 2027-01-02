# Windows HUB 对照审查（2027-01-02）

审查对象是 `_extracted/windows/app/RoyalaxeHUB.exe`（ROYALAXE HUB v1.0.5）及其
XL98 资源：`Dev/kb/XL98/KB.ini`、`Text/sc/ven.xml`、`Text/sc/text.xml`。在 XL98
USB 已连接时打开了官方 Windows HUB 的“灯光”页对照。为确认速度方向，点击了
官方速度滑块的最左“快”一次，随后关闭 HUB 并立即用保存的快照恢复原状态
（speed 2、option 8、`#B4B4B4`）。除此之外没有用官方 UI 修改其它配置。对照只
覆盖本仓库已经实现、且能在 XL98 上复现的功能，不是对官方完整 UI 的像素级复刻。

## 发现并修正的差异

### 1. XL98 灯效中文名（原先是 macOS 前端译名）

Windows 的 `ven.xml` 是 led 序号名称，`KB.ini` 的 `LedOptN` 第一列才是 mode
数值；两者不是同一个序号。例如 `LedOpt13=15,... ;峰回路转`，mode 15 才是峰回路转。
本仓库现在对型号 932（XL98）使用 Windows 的 19 个名称：

```text
1 常亮       2 呼吸       3 光谱循环   4 随波逐流
5 碧波荡漾   6 繁星点点   7 川流不息   8 如影随形
9 重峦叠嶂  10 正弦波    11 彩泉涌动  12 百花争艳
14 一石二鸟 15 峰回路转  16 多彩纵横  17 漫天飞雪
18 流星     19 踏雪无痕  22 音乐律动
```

此前界面使用 macOS 的 “Raindrop” 等译名（例如 mode 6 = 雨滴），和 Windows
HUB 的“繁星点点”不一致。现在 XL98 的 mode 6 显示为“繁星点点”，未列出的模式
显示为“模式 N”，不再伪造 Windows 名称。其它未验证型号仍保留通用解码名。

### 2. 亮度范围 0–4（0 = “关闭”）

Windows HUB “灯光”页的亮度滑块有五个标记：**关闭 / 25% / 50% / 75% / 100%**；
`KB.ini` 的 `LightRange=0x040400` 也支持 0 起点。此前的 Linux CLI/API/UI 只允许
1–4。现改为 0–4，网页按钮直接标 `关闭/25%/50%/75%/100%`，指标也用百分比。
实机验证了主灯和侧灯各一次 `0→4` 写入、静默 3 秒后回读 0、再恢复 4；证据见
`docs/evidence/xl98-brightness-zero-write-2027-01-02.json`。

CLI 中设置颜色/模式的 `-brightness` 现在以 `-1` 表示“保持当前值”，`0` 明确
表示关闭。Web 的 `brightness` 字段省略时仍保持当前值，显式 0 则发送关闭档。

### 3. 速度方向：Windows 左“快” = decoded speed 4

Windows 速度滑块左端写“快”、右端写“慢”。用官方 HUB 把主灯速度滑块点到最左
“快”后，设备回包的 `GET_LEDPARAM` 为 `87 06 00 04 08 ...`（raw speed byte 0），
按本仓库的 `4 - raw` 解码为 speed 4；随后已恢复原 speed 2 和
`#B4B4B4`/option 8 的 state。此前 Linux 按钮从左到右是 0→4，视觉方向与官方相反。
现在速度控件改为 **4→0（左快右慢）**，并标注“快”“慢”。底层 `speed` 数值和
写入编码（主灯 `4 - speed`，侧灯 raw）没有变。

另有一个只属于官方 Windows UI 的观察：从外部把设备 speed 从 2 改成 0 后重新
打开 HUB，其截图与原来完全相同（滑块仍在最右），设备实际 speed 仍是 0。
我们的仪表盘始终以最新设备快照为准，不照搬这个没有反映设备状态的刷新问题。

### 4. “全彩” / “单色” 与 option 低四位

官方 Windows 截图中 option 8 时“全彩”单选被选中。此前我们把 option 7/8 只叫
`non-dazzle`/`dazzle`，界面没有呈现。现在灯卡新增“颜色模式”：
低四位 7 显示“单色”、8 显示“全彩”，其他值显示原始 option 数值；
`set-solid` / `set-breath` 的颜色写入路径仍使用已验证的 option 7。

### 5. 配置档编号（1-based）

官方 Windows HUB 顶部显示“配置 1”，而设备 `GET_PROFILE` 原始字节为 0。
此前仪表盘直接显示原始 0。现在界面显示“配置 1”并在说明中保留原始值 0；
`GET_PROFILE` 的 JSON 字段仍为原始 profile 0/1/2/3，不改变协议。

## 仍不一致或未覆盖的部分

- 官方 Windows 是六标签的原生 VCL HUB（按键/灯光/屏幕/旋钮/宏/其它）；本仓库是
  只读诊断与已验证灯光/屏幕写入的本地网页仪表盘，不复制官方布局、美术、云功能或账号。
- 只读状态快照、键位表读取、灯光字段、键盘选项和回报率可见；Windows 的 19 个
  灯效中只对 AlwaysOn(1)、Breath(2) 的颜色/速度写入做了实机验证，其他模式只
  有准确名称，没有写入路径。
- Windows 的睡眠时间、DPI/轴、旋钮、宏、固件升级等功能没有实现或验证。
  v1.3.0 已实现 XL98 预设素材库（用户自备 `PresetScrWork.scr`）的解析、动态预览、
  上传与 USER/时钟显示切换；屏幕效果类型/版本仍可只读查询。自定义画板、文字、
  橡皮擦、加减帧、“我的作品”等编辑器没有实现。详见 `SCREEN_EFFECT.md`。
- 本审查只对照 Windows HUB；macOS 前端和 E75 未做像素级 UI 对比。

## 回归检查

`go test -count=1 ./...`、`go vet ./...`、JS syntax check 和全部文档链接检查通过。
真机状态在审查后恢复：主灯 mode 6 繁星点点 / speed 2 / 亮度 4 / option 8 /
`#B4B4B4`；侧灯 mode 1 常亮 / speed 0 / 亮度 4 / option 8 / `#FAFFFA`。
