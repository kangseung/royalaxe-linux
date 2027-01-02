# 屏幕功能审查与当前只读进度

## 官方 Windows HUB 有什么

2027-01-02 在 XL98 USB 已连接时打开了官方 Windows HUB v1.0.5 的“屏幕”页。
该页有：

- “动画显示”开关（当时为开启）；
- “预设动画 / 自定义 / 我的作品”三组页面；
- 多条点阵动画（BK、CubeyStare、GreenBubz 等），每条有缩略预览。

官方 Windows 目录里对应 `Dev/kb/XL98/PresetScrWork.scr`（约 1.7 MB）、
`KB.ini` 中的 `ShowScreen=1`、`siScreen=65,7`、`MaxScreenFrame=100`、
`LatticeW=15`，以及程序内部的 BurnScreen / WriteBitmap / SetGIFParam 流程。
这些原厂动画和素材没有复制进本仓库。

## 已经做到的只读部分

XL98 所在的 YC500ROYALAXECommon 类实现了 `GET_OLEDEFFECT 0xAB`。在 XL98
USB / 固件 0x0113 上实机读取到：

```text
ab 42 02 04 00 00 00 54 ...（64 字节）
mode=66 (USER), rawSpeed=2, value=4, option=0, RGB=#000054
```

`probe` 和 `/api/snapshot` 现新增可选 `oledEffect` 字段，仪表盘增加“屏幕效果”
只读区块。该查询是只读的；若某设备不支持，不把它计为普通 probe 失败。脱敏原
响应在 `docs/evidence/xl98-oled-effect-read-2027-01-02.json`。

这是当前 OLED 屏幕**效果类型**（这里为 USER，即用户素材），不是素材本身，也没有
读取或上传动画帧。

## 还不能声称完成的屏幕部分

- 预设动画缩略图、画板、文字、橡皮擦、加/减帧、我的作品等 Windows UI 功能。
- 从设备读取/向设备写入屏幕帧。官方通用设备类里能看到 TFT/GIF 帧的候选命令
  （`SETTFTLCDDATA 0x25`、`SET_SCREEN_24BITDATA 0x29`、`SET_OLEDGIFDATA 0x24`、
  `SET_USERGIF 0x19`、`SET_USERGIFSTART 0x18`），**但那些方法不在 XL98 的
  macOS 设备类中，也还没有 XL98 的硬件验证**；不能直接把它们当成已支持。
- 屏幕帧的尺寸、像素格式、每帧延迟、块序号/校验、写后静默和回读方式目前都没有
  被逆向到足以安全写入。它比单字段灯效写入风险高，不能靠猜测发帧。

## 下一步可以验证什么

1. 先只读：确认 XL98 是否有可用的屏幕版本/帧计数/当前动画 ID 查询；记录 Windows
   HUB 改设置前后的响应。
2. 在保持原屏幕内容可恢复的前提下，抓取一次官方 HUB 发送的完整 Feature Report
   序列（不复制原厂素材，只验证协议）。
3. 再用最小单帧、可恢复的实验验证块写入和静默策略；在此之前不开放屏幕写入
   路径，也不在默认 probe 中加入串联 SET。

所以答案不是“做不到”，而是“能做，但目前只证明了屏幕效果类型可读；素材写入
还需要额外的抓包/逆向和实机恢复验证”。
