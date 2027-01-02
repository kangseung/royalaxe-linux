# 设备候选与识别

下表的型号 ID 来自官方 macOS 客户端的 ROYALAXE 支持表；每个 ID 在返回的
`GET_INFOR` 中作为 16 位 little-endian 型号号使用。**2027-01-02 已在 USB 有线、
固件 0x0113 的 XL98（ID 932，PID 0x4015）上完成 8 个基础 GET 与可选屏幕效果
GET 的只读验证；其余条目
仍是只读候选。** 相同 PID 出现多次是正常现象，不能只按 PID 识别型号。

| 型号 ID | PID | 显示名 | 官方前端内部型号 |
| ---: | --- | --- | --- |
| 686 | 0x4010 | Y98 | yc500_y98 |
| 686 | 0x4011 | Y98 | yc500_y98 |
| 768 | 0x4011 | L98 | yc500_l98_soc |
| 768 | 0x4015 | L98 | yc500_l98_soc |
| 820 | 0x4011 | L75 | yc500_l75_soc |
| 820 | 0x4015 | L75 | yc500_l75_soc |
| 829 | 0x4011 | ROYALAXE Y68 | yc500_y68_soc |
| 829 | 0x4015 | ROYALAXE Y68 | yc500_y68_soc |
| 850 | 0x4011 | Y87 | yc500_y87_soc |
| 850 | 0x4015 | Y87 | yc500_y87_soc |
| 909 | 0x4011 | Y98 | yc500_y98_soc |
| 909 | 0x4015 | Y98 | yc500_y98_soc |
| 932 | 0x4011 | XL98 | yc500_xl98_soc |
| 932 | 0x4015 | XL98 | yc500_xl98_soc |
| 1006 | 0x4011 | L98 | yc500_l98_soc |
| 1006 | 0x4015 | L98 | yc500_l98_soc |
| 1007 | 0x4011 | L75 | yc500_l75_soc |
| 1007 | 0x4015 | L75 | yc500_l75_soc |
| 1029 | 0x4011 | A98 | yc500_ck8977_soc |
| 1029 | 0x4015 | A98 | yc500_ck8977_soc |
| 1038 | 0x4018 | F75 | yc500_f75_dm_single |
| 1383 | 0x4011 | AL98 | yc3121_al98_soc |
| 1383 | 0x4015 | AL98 | yc3121_al98_soc |
| 1551 | 0x4011 | AL98 | yc3121_al98p_hall_ry1049e_soc |
| 1551 | 0x4015 | AL98 | yc3121_al98p_hall_ry1049e_soc |
| 1605 | 0x4010 | K68 | yc500_k68_dm_single |
| 1784 | 0x4011 | E75 | yc3121_e75_soc |
| 1784 | 0x4015 | E75 | yc3121_e75_soc |
| 1954 | 0x4011 | XL98 | yc500_xl98l_soc |
| 1954 | 0x4015 | XL98 | yc500_xl98l_soc |
| 2487 | 0x4011 | D98 | yc500_d98_soc |
| 2487 | 0x4015 | D98 | yc500_d98_soc |

## 当前 USB 匹配规则

- `VID 0x3151`，`PID 0x4010 / 0x4011 / 0x4015 / 0x4018`：来自 macOS 支持表。
- `VID 0x1ca6`，`PID 0x4e01`：来自 Windows 包的 `E75/KB.ini`，有线的实验候选；
  macOS 支持表没有这一项，不能保证正常读取。
- 只有 descriptor 的顶层 collection 含 `Usage Page 0xffff, Usage 2` 才当作配置接口。
  `devices` 会列出候选和权限；`probe` / 仪表盘只读它。

## 未覆盖或未验证

- 蓝牙 GATT：官方 macOS 驱动的一部分表使用 `usage_page 0xff55/0xff66` 的 BLE，
  本预览不实现蓝牙，也不自动启动 BlueZ。
- 其他厂商使用 `0x342d`、`0x347a`、`0x374a`、`0x25aa` 等 VID 的设备不在 ROYALAXE
  型号表内，故意不探测。
- 公开 KeyBoardMAX 文档提到的较老 Y98/D98 有线/2.4G 的 `0x25a7` 系列不在本表；
  本版不宣称支持，避免误读其 128 字节缓冲区等特殊时序。
- Mac 官方前端有升级检查与云端灯效接口；本预览没有远端请求。

实机结果应记录连接方式（USB 有线 / 2.4G）、`devices --json`、`probe --json` 的
型号 ID 与每个 GET 是否回声。若 `GET_INFOR` 的 ID 不在上表，界面会显示“未收录型号”，
这比根据 PID 猜型号更安全。
