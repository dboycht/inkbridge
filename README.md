# InkBridge

InkBridge 是一个局域网数位屏原型。Windows 11 主机共享主显示器，iPad 通过 Safari 显示画面和回传输入。Pencil 落笔定位并按下鼠标左键，拖动时保持按下，抬笔时释放。单指上下滑动对应 Windows 垂直滚轮，指针留在原位。

## 运行

1. 让 Windows 11 x64 电脑和 iPad 连到同一个可信的 Wi-Fi 或局域网。
2. 在 Windows 双击 `inkbridge-*-windows-x64.exe`。若 Windows 防火墙弹窗，只允许专用网络。让控制台保持打开。
3. 在 iPad Safari 打开控制台中属于 Windows 局域网网卡的完整 `http://` 地址，包括 `#` 和后面的访问凭据。若列出多个地址，使用连接同一 Wi-Fi 或路由器的网卡地址。`127.0.0.1` 是 Windows 本机测试入口。
4. 在 Windows 打开画图或有滚动内容的普通窗口。用 Pencil 在 iPad 画面上拖动，用一根手指上下滑动。按控制台的 `Ctrl+C` 停止分享。若 iPad 切到后台或断线，回到页面后点「连接」。

默认端口是 `8765`，被占用时可从 PowerShell 传入 `-port 8766`。原型使用 HTTP，连接地址里的凭据用于限制访问，屏幕和输入数据只适合在可信局域网传输。目标窗口在普通桌面会话中运行。

## 验收

- Windows 打开普通窗口，iPad 能看见画面变化和 Windows 光标。
- 在显示区四角分别用 Pencil 轻点，确认落点。黑边区域落笔时没有输入。
- 在画图里拖一条线。抬笔后移动 Pencil，确认笔迹停止。再按住 Pencil 并关掉 iPad Wi-Fi，恢复前用 Windows 本地鼠标确认左键已释放。主机输入租约为 2 秒。
- 将 Windows 光标放在可滚动的窗口内容里。单指向上滑应看到下方内容，向下滑反向滚动，Windows 光标位置保持不变。

## 构建和检查

需要 Go 1.24 或更新版本。PowerShell 中运行以下命令，生成 `out` 下的单文件程序。

```powershell
$inkbridgeVersion = (Get-Content version.txt -Raw).Trim()
New-Item -ItemType Directory -Force out | Out-Null
go test ./...
go build -trimpath -o "out/inkbridge-$inkbridgeVersion-windows-x64.exe" .
```

在 macOS 可用 `go test ./...` 运行主机接口和输入状态测试，用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o out/inkbridge-windows-x64.exe .` 交叉编译 Windows 程序。验收采集、输入和 Pencil 实际行为需要 Windows 与 iPad 真机。

源代码采用 [MIT 许可证](LICENSE)。
