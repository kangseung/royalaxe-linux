# 静态分析记录

此文件记录公开仓库为什么这样写。它只包含安装包元数据、结构结论和互操作性协议事实，
不包含原厂代码正文或图片。分析对象是用户提供的本地文件。

## 输入与校验

| 文件 | SHA-256 | 结构 |
| --- | --- | --- |
| `ROYALAXE-HUB-Install-Release-v1.0.5-20260607.exe` | `9ff797bb0f42e6b28cd7f08bd032d2624a5d8a56e9a0d5bdefd0b10bbca33489` | Inno Setup 5.3.3，32 位 Delphi/VCL，入口程序 `app/RoyalaxeHUB.exe`（FileVersion 1.0.0.0），`Cfg.ini` 的 `Ver=0x105` |
| `ROYALAXE_setup_mac.dmg` | `d471360ea65c23ccebd50e832853e2da81f38be32848ba2c231c5fa8e6d9db0b` | UDIF/HFS+，应用 `ROYALAXE Driver 1.0.0.app`（Electron，x86_64；`Info.plist` CFBundleIdentifier `com.rongyuan.driverElectron`） |

Windows 安装器没有 Authenticode 数字签名。签名有无不是安全结论，但公开仓库不应
宣称这是厂商签名发行物，也不应把安装包重新分发。

macOS app 的 `package.json` 显示 AppVersion `260.2.91`、SDKVersion `v187`；
`Resources/app` 中有 `dist/index.js`（约 5 MB）、`dist/main.js`、Electron 依赖、
`sqlite3` 原生模块和 `iot_driver`（x86_64 Mach-O，约 10.7 MB）。

## 已确认的架构

```text
renderer: dist/index.js
   ├─ require("@grpc/grpc-js")  → 127.0.0.1:3814 DriverGrpc
   ├─ sendMsg       : SendMsg{devicePath, msg[64], checksumType, dangleDevType}
   └─ readMsg       : ReadMsg{devicePath} → ResRead.msg

main: Electron 外壳 → 启动 iot_driver
iot_driver: Rust / Tokio + HIDAPI → 64 字节 Feature Report
```

macOS DMG 的原生 `iot_driver` 符号表保留了 Rust 名称，可以看到 HID sender、
Feature Report、设备枚举、BLE 等模块；服务端器械在 `0.0.0.0:3814` 上提供
`watchDevList`、`sendMsg`、`readMsg`、`setLightType` 等方法。预览版即不使用
这个本地 gRPC 服务，也不启动任何后台守护进程。

Windows 版本不是 Electron：它是 VCL 程序。`Dev/kb/E75` 和 `Dev/kb/XL98` 有
`KB.ini`、布局、灯效图片及 `Text/*.xml`。这解释了为什么本次优先枚举 E75/XL98。
Windows `KB.ini` 还列出了 E75 有线 `VID=0x1ca6 PID=0x4e01` 和无线注释
`VID_Wireless=0x3151`、`PID_Wireless=0x4011`。macOS 的支持表只列 `0x3151`，
所以有线 E75 被放在“实验候选”而不是“已验证支持”。

## 型号与能力

macOS 的 `supportYC500Dev` 表按 `(id, vid, pid, name, displayName)` 枚举
ROYALAXE 设备。负的 32 位 id 可以还原成与正 id 相同的型号编号
（`abs(id) - 2^31`）：例如 E75 的正 id 是 1784，XL98 有 932 / 1954。
仅凭 PID 不能区分型号，因为 0x4011 / 0x4015 被许多产品共用；`GET_INFOR`
返回的型号 ID 才是实际判别方法。

README 和 [DEVICE_SUPPORT.md](DEVICE_SUPPORT.md) 中的 32 个组合全部来自这张表。
这是**前端声明支持的设备表**，不是逐台实机验收结果。

## 协议事实的来源分层

1. **官方 macOS 前端代码**：命令常量、profile 字段、校验和公式、Feature Report
   长度、灯效字节、键位/宏/升级流程的代码路径、型号表。
2. **官方 iot_driver 的静态检查**：HIDAPI 的 Feature Report 发送/读取接口、
   vendor collection usage `0xffff/2`、型号与报告路由。没有改官方驱动的运行行为。
3. **公开 MIT 交叉参考**（KeyBoardMAX，见 NOTICE）：Y98/D98 的 report ID 0 处理、
   `BIT7` 校验和、读取命令的应答布局，以及“写后不能立即查询”的实测警告。
4. **本仓库新写的代码**：Linux ioctl、descriptor 解析、只读查询顺序、防旧应答
   回声检查、UI 和 JSON API。用模拟 transport 的单元测试验证；真实硬件尚待验。

关于 Zword：我查看了 <https://zword.to/>，从官方 GitHub release 下载了 Windows
x64 版 Zword 0.2.6（zip SHA-256
`11d001626cc3f854c68bd082ad0c03f449cac486297d8983b14fd0026402f613`，与发行版
`SHA256SUMS` 匹配），用 `find-function`、`decompile` 在本地私有索引中检查了
`iot_driver` 的 `DJDevApi::send_msg`、gRPC server 和 YZW 设备相关符号。它帮助确认
了函数边界与异步发送路径；但具体灯效/GET 应答语义仍应以上游前端和实物为准，
不能把反编译器的推断当测量结果。Zword 的二进制和分析库均没有放进本仓库。

## 静态分析阶段没有做的事

- 静态分析阶段没有运行 Windows 安装器或官方客户端，也没有连接、修改或刷写真实键盘；
  后续 2027-01-02 的只读真机记录另见 [HARDWARE_VALIDATION.md](HARDWARE_VALIDATION.md)；
- 没有绕过数字签名、账号认证、付费或固件校验；没有提取/发布厂商固件；
- 没有把原厂 Electron 壳、JS、图片、字体、DLL、dylib 或驱动放进仓库；
- 静态分析阶段没有实现配置写入。后来只在 XL98 / 固件 0x0113 上验证了主灯/侧灯
  亮度各 4→3→4、主灯速度 2→3→2、主灯 AlwaysOn/Breath 与侧灯 AlwaysOn/Breath 颜色
  （#0000FF→恢复原状态）；
  没有对改键、宏、屏幕、其他灯效字段或 OTA 做“支持”声明。
