# InkBridge

InkBridge 是一个局域网数位屏原型。Windows 11 主机共享主显示器，iPad 通过 Safari 显示画面和回传输入。Pencil 落笔定位并按下鼠标左键，拖动时保持按下，抬笔时释放。单指上下滑动对应 Windows 垂直滚轮，指针留在原位。

## 界面语言

Windows 投影面板、iPad App 和 Safari 查看页支持简体中文、繁体中文和英文。Windows 面板默认跟随 Windows 显示语言，也可点击面板上的「语言」按钮在「跟随系统 → 简体中文 → 繁體中文 → English」之间实时切换（无需重启，选择保存在 `%APPDATA%\InkBridge\language.txt`；设置环境变量 `INKBRIDGE_LANG` 为 `system`、`zh-Hans`、`zh-Hant` 或 `en` 可指定启动语言）。iPad App 跟随系统语言，也可在 iPad 的 InkBridge 系统设置中单独选择，Safari 查看页按浏览器首选语言顺序匹配。没有匹配项时显示英文。

## USB 投影与设置

1. 在 Windows 11 x64 安装 Apple Devices，解压后双击 `InkBridge.exe`。面板默认不共享桌面。用数据线连接 iPad，解锁并按提示信任电脑，打开 iPad 上的 InkBridge，点击电脑上的「开始 USB 投影」。停止投影或关闭窗口会结束共享。
2. Windows 面板用 30、45、60 fps 三档设置发送上限，保存在 `%APPDATA%\InkBridge\usb-fps.txt`。面板显示实际采集方式、区域和每 5 秒平均发送帧率。「关于」按钮显示版本号（读取自 `version.txt`）、许可证（MIT）、作者 `Mizuki` 与仓库地址。独立客户端单进程运行，命令行版 `InkBridge-CLI.exe` 仅供需要日志、诊断或无线模式时使用，勿同时启动两个 USB 主机；`InkBridge-CLI.exe -version`（或 `--version`）打印版本号。
3. 投影后用一根手指快速轻点画布两下打开菜单，单次轻点不操作。单指拖动平移，Pencil 书写。菜单可切换 1× 至 4× 像素倍率，默认 2×。两端发送上限实时取较低值。轻点「完成」收起菜单。等待连接时可点「投影设置」预设参数。
4. 帧率和调试叠加可独立开关。帧率为 iPad 每秒解码完成的图片数，包含保活帧，不代表屏幕刷新率。调试信息显示接收帧率、吞吐、平均解码耗时、采样期间被新帧替换的待解码帧数和投影坐标。「关于」列出版本、构建号和手势。

构建 5 连接新主机沿用固定 2×。构建 6 连接旧 ROI 主机时仅 Windows 端能设置发送上限。

## 无线运行

1. 让 Windows 11 x64 电脑和 iPad 连到同一个可信的 Wi-Fi 或局域网。
2. 在 Windows 双击 `InkBridge-CLI.exe`。若 Windows 防火墙弹窗，只允许专用网络。让控制台保持打开。
3. 在 iPad Safari 打开控制台中属于 Windows 局域网网卡的完整 `http://` 地址，包括 `#` 和后面的访问凭据。若列出多个地址，使用连接同一 Wi-Fi 或路由器的网卡地址。`127.0.0.1` 是 Windows 本机测试入口。
4. 在 Windows 打开画图或有滚动内容的普通窗口。用 Pencil 在 iPad 画面上拖动，用一根手指上下滑动。按控制台的 `Ctrl+C` 停止分享。若 iPad 切到后台或断线，回到页面后点「连接」。

默认端口是 `8765`，被占用时可从 PowerShell 传入 `-port 8766`。原型使用 HTTP，连接地址里的凭据用于限制访问，屏幕和输入数据只适合在可信局域网传输。目标窗口在普通桌面会话中运行。

## 验收

- Windows 打开普通窗口，iPad 能看见画面变化和 Windows 光标。
- 在显示区四角分别用 Pencil 轻点，确认落点。黑边区域落笔时没有输入。
- 在画图里拖一条线。抬笔后移动 Pencil，确认笔迹停止。再按住 Pencil 并关掉 iPad Wi-Fi，恢复前用 Windows 本地鼠标确认左键已释放。主机输入租约为 2 秒。
- 将 Windows 光标放在可滚动的窗口内容里。单指向上滑应看到下方内容，向下滑反向滚动，Windows 光标位置保持不变。

## USB 有线模式

默认发送上限为 60 fps。用 `-usb -usb-fps 45` 对比原上限。每 5 秒的 `Active host capture-to-write` 统计变化帧从开始采集到写入返回的第 95 百分位和最大耗时，排除静止保活，不包括等待下一次采集和 iPad 解码显示。

1. 在 Mac 安装 Xcode 和 XcodeGen。从项目根目录运行以下命令，打开生成的 `ipad/InkBridge.xcodeproj`。选择 iPad 真机和自己的 Signing Team，点 Run 安装并启动 InkBridge。

   ```sh
   INKBRIDGE_VERSION=$(cat version.txt) xcodegen generate --spec ipad/project.yml
   ```

2. 在 Windows 11 x64 安装 Apple Devices，用支持数据传输的线连接 iPad，解锁并按提示信任 Windows。确认 Apple Devices 能看到 iPad，让 InkBridge 保持在 iPad 前台。
3. 如需命令行统计，在 PowerShell 运行 `.\InkBridge-CLI.exe -usb`。iPad 按窗口尺寸和倍率请求主屏可见区域。构建 4 连接新版主机仍会请求整屏。
4. 单指拖动 iPad 上的可写区域。可以沿两个方向拖到桌面四条边。Pencil 按当前可写区域定位，落笔期间锁定区域，抬笔后可继续拖动。黑边落笔会被忽略。
5. 用 Windows 画图的单像素图案检查 iPad 上的像素边缘，再拖到桌面右下角用 Pencil 写一笔，确认落点和抬笔。终端的 `USB send rate` 是实测发送帧率。用 Pencil 按住画布时拔线，确认 Windows 左键释放。保持 Windows 程序运行并重新接线，确认自动恢复。

可先独立运行 `.\InkBridge-CLI.exe -gpu-check`，检查主屏所属适配器和 D3D11 区域回读。无需连接 iPad，画面仅在内存中处理。USB 模式优先从主屏 DXGI 纹理复制可见区域，GPU 不可用或静止桌面平移时可用 GDI 区域采集。CPU 对该区域进行无损 PNG 编码。

连续画线时查看每 5 秒输出的统计。`scan` 是采集轮询频率，`capture` 和 `encode` 是每次采集和编码检查的平均耗时，`write` 是每个发送帧的平均写入耗时。静止时约每半秒发送一帧保活。发送帧率不代表 iPad 实际显示帧率。

USB 模式使用 Apple Mobile Device Service 的本机连接。有线版和 [USB 探针](usb-probe/README.md) 使用各自的 iPad App。

## 构建和检查

需要 Go 1.24 或更新版本。PowerShell 中运行以下命令，生成 `out` 下的单文件程序。

```powershell
$inkbridgeVersion = (Get-Content version.txt -Raw).Trim()
New-Item -ItemType Directory -Force out | Out-Null
go test ./...
go generate .
go build -tags lite -trimpath -ldflags "-s -w -H windowsgui" -o out/InkBridge.exe .
go build -trimpath -ldflags "-s -w" -o out/InkBridge-CLI.exe .
```

在 macOS 可用 `go test ./...` 运行主机接口和输入状态测试，用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o out/inkbridge-windows-x64.exe .` 交叉编译 Windows 程序。验收采集、输入和 Pencil 实际行为需要 Windows 与 iPad 真机。

源代码采用 [MIT 许可证](LICENSE)。
