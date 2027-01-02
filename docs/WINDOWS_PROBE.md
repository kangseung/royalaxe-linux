# Windows 验证探针

正式目标是 Linux，但仓库的 `hidraw` 包在 Windows 上有一个同语义的只读实现。
它最初用于在 Windows 上验证读取协议，并已完成 XL98 真机读取；不应被宣传成
Windows 客户端替代品。默认只读，只有显式加 `--allow-experimental-writes` 或
`set-brightness -confirm` / `set-speed -confirm` / `set-solid -confirm` /
`set-breath -confirm` / `set-side-solid -confirm` / `set-side-breath -confirm` 才对
已验证的 XL98 / 固件 0x0113 开放主灯/侧灯亮度与速度、主灯常亮/呼吸颜色和
侧灯常亮/呼吸颜色写入。

## 运行

需要 Go 1.22+ 和一台装有 ROYALAXE USB/2.4G 接收器的 Windows 机器。

```powershell
go build -o .\dist\royalaxe-windows-amd64.exe .\cmd\royalaxe
.\dist\royalaxe-windows-amd64.exe devices --json
.\dist\royalaxe-windows-amd64.exe probe --json > snapshot.json
```

主灯/侧灯亮度写入（已实机验证 4→3→4；不要用于其他固件）：

```powershell
.\dist\royalaxe-windows-amd64.exe set-brightness -value 3 -confirm
.\dist\royalaxe-windows-amd64.exe set-brightness -target side -value 3 -confirm
.\dist\royalaxe-windows-amd64.exe set-speed -value 3 -confirm
.\dist\royalaxe-windows-amd64.exe set-speed -target side -value 3 -confirm
.\dist\royalaxe-windows-amd64.exe set-solid -color 0000FF -confirm
.\dist\royalaxe-windows-amd64.exe set-breath -color 0000FF -confirm
.\dist\royalaxe-windows-amd64.exe set-side-solid -color 0000FF -confirm
.\dist\royalaxe-windows-amd64.exe set-side-breath -color 0000FF -confirm
```

如果 `devices` 没有候选，先运行 `.\dist\royalaxe-windows-amd64.exe devices --all-hid`
查看 Windows 实际枚举到的接口（显示 VID/PID、Usage Page/Usage 和是否可打开），
再对照 [DEVICE_SUPPORT.md](DEVICE_SUPPORT.md)。`--all-hid` 只做系统枚举，不发送
任何 HID 查询，更不会向未知设备发 probe。

也可以打开只读网页仪表盘：

```powershell
.\dist\royalaxe-windows-amd64.exe serve --no-open
# 浏览器打开命令打印的 http://127.0.0.1:8787/
```

## 实现边界

- 用 `SetupAPI`（`SetupDiGetClassDevsW` 系列）枚举 HID 设备接口；
- 用 `CreateFileW` 打开 HID collection，`HidD_GetAttributes` 得到 VID/PID，
  `HidD_GetProductString` 得到显示名；
- `HidD_GetPreparsedData` + `HidP_GetCaps` 读取顶层 Usage Page / Usage 和
  Feature Report 长度，只把 `0xffff:2` 当作配置接口；`HIDP_STATUS_SUCCESS` 是
  `0x00110000` 而不是 0，修正后真机上只选出 `MI_02` 一个候选；
- `HidD_SetFeature` 发送 `0x00 + 64 字节`，`HidD_GetFeature` 读取 65 字节；
- 发送和等待回声的逻辑复用 `internal/protocol`，查询字节与 Linux 完全相同；
- `probe` 只有 GET；`set-brightness -confirm` 是唯一 SET 路径，默认关闭并限制在
  已验证的 XL98 / 固件 0x0113 主灯/侧灯亮度、主灯/侧灯速度与主灯/侧灯常亮/呼吸颜色。没有宏、固件、刷机或批量写入。

本机自动测试会实际调用 Windows 枚举 API，确认它能返回本机 HID 接口并记录数量；
如果拦截或权限策略让它失败，测试会报错。仓库不会尝试绕过 Windows 对系统键盘
collection 的访问控制；ROYALAXE 的 vendor collection 通常允许普通用户打开。
如果 `devices` 提示访问被拒，先确认官方 HUB 已关闭，再尝试普通、非提权终端。

无键盘时 `devices` 返回空列表是正常现象。连上键盘后应先用 `devices --json`
确认出现了 ROYALAXE 的候选节点，再运行 `probe`；若 `devices` 有候选但 `probe`
没有回声，请附上原始 JSON 和连接方式。
