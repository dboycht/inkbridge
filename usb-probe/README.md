# InkBridge USB 直连探针

探针测试 Windows 11 x64 与 iPad 的 USB 双向消息和断线时的左键释放。Windows 通过 Apple Mobile Device Service 打开 USB 设备上的探针端口，iPad App 在回环地址应答。

## 准备

1. 在 Windows 安装 Apple Devices。用支持数据传输的 USB 线连接并解锁 iPad，按提示点「信任」。确认 Apple Devices 能识别 iPad。测试时只连接这一台苹果移动设备。
2. 用 Mac 的 Xcode 打开验收包中的 `ipad/InkBridgeUSB.xcodeproj`，连接 iPad，选择 iPad 真机和自己的 Signing Team，再点 Run 安装并启动 `InkBridge USB`。若系统提示，按提示开启开发者模式。Personal Team 若提示标识符已经被占用，可在 Signing & Capabilities 改为自己的唯一标识符。
3. 将 iPad 的数据线换接到 Windows。在 iPad「设置」和 Windows「设置」里关闭 Wi-Fi，再回到 iPad 探针 App 并保持在前台。

## 验收

在解压目录打开 PowerShell，运行下面的命令。两端都应显示递增计数，Windows 会显示一条 `Windows -> iPad -> Windows` 和往返耗时。每个响应必须带回当前请求编号。

```powershell
.\inkbridge-1.0.1-usb-probe-windows-x64.exe
```

按 `Ctrl+C` 停止，再执行带 `-hold-test` 的命令。将鼠标放到无操作风险的空白区域，看到往返数据后用键盘按一次 Enter。看到 `LEFT DOWN confirmed` 再拔掉 iPad 数据线。Windows 应显示 `LEFT UP confirmed after session stopped.`，检查本地鼠标已经松开。若等到 `15-second hold limit` 才释放，应重做拔线测试。测试期间请保持终端在普通 Windows 桌面内并且别按物理鼠标左键。

```powershell
.\inkbridge-1.0.1-usb-probe-windows-x64.exe -hold-test
```

失去连接或回包超时会结束会话并释放探针持有的按钮。保持测试设有 15 秒的上限。重新插线后，回到 iPad 探针页面并重新启动 Windows 探针。

## 从源码构建

在项目根目录用 Go 运行 `go test -race ./usb-probe/windows`。以下命令在 Mac 生成 Windows x64 探针和可用 Xcode 打开的 iPad 工程，需要 Go、Xcode 和 XcodeGen。

```sh
mkdir -p out
probe_version=$(cat version.txt)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o "out/inkbridge-$probe_version-usb-probe-windows-x64.exe" ./usb-probe/windows
INKBRIDGE_VERSION="$probe_version" xcodegen generate --spec usb-probe/ipad/project.yml
```

Windows 安装与信任步骤见 [Apple 设备识别指南](https://support.apple.com/en-us/108643)。USB 连接消息参考 [libusbmuxd](https://github.com/libimobiledevice/libusbmuxd)。
