# InkBridge

InkBridge 将 Windows 11 主显示器投影到平板或手机，并接收触摸或笔输入。iPad 可通过 Safari 连接，或通过 InkBridge App 用 USB 连接。Android 8.0 或更新设备使用原生 InkBridge App，通过 USB 数据线连接。

## 界面语言

Windows 投影面板、iPad App、Android App 和 Safari 查看页支持简体中文、繁体中文和英文。Windows 面板默认跟随 Windows 显示语言，也可点击面板上的「语言」按钮在「跟随系统 → 简体中文 → 繁體中文 → English」之间实时切换（无需重启，选择保存在 `%APPDATA%\InkBridge\language.txt`；设置环境变量 `INKBRIDGE_LANG` 为 `system`、`zh-Hans`、`zh-Hant` 或 `en` 可指定启动语言）。iPad 和 Android App 跟随系统语言，iPad 也可在 InkBridge 系统设置中单独选择。Safari 查看页按浏览器首选语言顺序匹配。没有匹配项时显示英文。

## USB 投影与设置

1. 在 Windows 11 x64 安装 Apple Devices，解压后双击 `InkBridge.exe`。面板默认不共享桌面。用数据线连接 iPad，解锁并按提示信任电脑，打开 iPad 上的 InkBridge，点击电脑上的「开始 USB 投影」。停止投影或关闭窗口会结束共享。连接 Android 时，电脑需安装 Android SDK Platform-Tools（`adb` 在 PATH），手机开启 USB 调试并授权；点面板标题右侧的「设备」切到 Android，再点「开始 USB 投影」，手机上的 InkBridge 会自动打开并连接。
2. Windows 面板用 30、45、60 fps 三档设置发送上限，保存在 `%APPDATA%\InkBridge\usb-fps.txt`。面板显示实际采集方式、区域和每 5 秒平均发送帧率。「关于」按钮显示版本号（读取自 `version.txt`）、许可证（MIT）、作者 `Mizuki` 与仓库地址。独立客户端单进程运行，命令行版 `InkBridge-CLI.exe` 仅供需要日志、诊断或无线模式时使用，勿同时启动两个 USB 主机；`InkBridge-CLI.exe -version`（或 `--version`）打印版本号。
3. 投影后用一根手指快速轻点画布两下打开菜单，单次轻点不操作。单指拖动平移，Pencil 书写。菜单可切换 1× 至 4× 像素倍率，默认 2×。两端发送上限实时取较低值。轻点「完成」收起菜单。等待连接时可点「投影设置」预设参数。
4. 帧率和调试叠加可独立开关。帧率为 iPad 每秒解码完成的图片数，包含保活帧，不代表屏幕刷新率。调试信息显示接收帧率、吞吐、平均解码耗时、采样期间被新帧替换的待解码帧数和投影坐标。「关于」列出版本、构建号和手势。

构建 5 连接新主机沿用固定 2×。构建 6 连接旧 ROI 主机时仅 Windows 端能设置发送上限。

## 无线运行

1. 让 Windows 11 x64 电脑和 iPad 连到同一个可信的 Wi-Fi 或局域网。
2. 在 Windows 双击 `InkBridge-CLI.exe`。若 Windows 防火墙弹窗，只允许专用网络。让控制台保持打开。
3. 在 iPad Safari 打开控制台中属于 Windows 局域网网卡的完整 `http://` 地址，包括 `#` 和后面的访问凭据。若列出多个地址，使用连接同一 Wi-Fi 或路由器的网卡地址。`127.0.0.1` 是 Windows 本机测试入口。
4. 在 Windows 打开画图或有滚动内容的普通窗口。iPad 上 Pencil 落笔按下左键，拖动时保持按下，抬笔时释放。单指上下滑动对应 Windows 垂直滚轮，指针留在原位。按控制台的 `Ctrl+C` 停止分享。若 iPad 切到后台或断线，回到页面后点「连接」。

默认端口是 `8765`，被占用时可从 PowerShell 传入 `-port 8766`。原型使用 HTTP，连接地址里的凭据用于限制访问，屏幕和输入数据只适合在可信局域网传输。目标窗口在普通桌面会话中运行。

## Android USB 连接

1. 在 Windows 安装 Android SDK Platform-Tools，确认 PowerShell 可以运行 `adb`。Android 打开 USB 调试，通过数据线连接 Windows，解锁手机并允许这台电脑调试。
2. 在 Windows 运行 `.\InkBridge-CLI.exe -android-usb`，或在面板把「设备」切到 Android 后点「开始 USB 投影」。主机会通过 USB 建立固定端口的 ADB reverse，只在 Windows 回环地址监听，并自动在手机上打开 InkBridge 完成连接，手机上不需要输入任何地址；也可以在手机 App 点「连接」（前提是 Windows 已开始共享；否则手机按 USB 状态提示「未检测到电脑」「未开启 USB 调试」或「已连接电脑，请在电脑上点击「开始 USB 投影」」）。USB 链路本身可信，两端不交换密钥。连接后画面与输入在同一条 USB 上双向持续传输。Windows 复用 iPad 的 DXGI／GDI 可见区域采集、无损 PNG 编码和逐点输入。Android 保留笔迹采样，只在解码跟不上时跳过等待显示的旧画面。
3. **单指拖动**模拟按住 Windows 鼠标左键拖动，抬起即释放。**单指双击**打开「投影设置」，单次轻触不发送输入。**双指拖动**平移画面，放大后可以查看桌面其他位置。
4. 倍率为 1× 至 4×，默认 2×。每个 Windows 像素在 1× 对应 Android 的 1×1 物理像素，在 2× 对应 2×2，其余倍率依此类推。桌面超出屏幕时可双指平移，桌面尺寸较小的方向会居中。帧率上限为 30、45 或 60 fps，默认 60 fps。实际解码帧率随桌面变化、设备和网络而异。
5. 未连接时可以从底部导航进入「设置」。全屏投影时双击画布，可打开设置、查看诊断或断开投影。诊断里的 PNG 接收速率统计压缩画面数据量，持续书写时应同时观察接收帧率、解码耗时和跳过帧数。App 切到后台时结束会话。重新插上同一台手机后，保持 Windows 运行，待反向端口恢复后 InkBridge 会再次自动打开并连接。按 Windows 控制台的 `Ctrl+C` 可停止分享。

### Android 安装与构建

Android 原生界面使用 Kotlin、Jetpack Compose 和 Material 3，最低支持 Android 8.0。界面跟随系统深浅色，Android 12 起使用系统动态配色。构建需要 JDK 21 和 Android SDK Platform 36。从项目根目录构建并整理调试 APK。

```sh
./android/gradlew -p android :app:assembleDebug
mkdir -p out
cp android/app/build/outputs/apk/debug/app-debug.apk out/InkBridge-Android.apk
```

将生成的调试版 `out/InkBridge-Android.apk` 安装到 Android 8.0 或更新设备后，按上面的 USB 连接步骤操作。此版本需要同版本的 Windows 主机。

`./android/gradlew -p android :app:assembleRelease` 生成启用了 R8 和资源压缩的 Release APK。为真机分发时需使用发布签名。

## 验收

- Windows 打开普通窗口，iPad 能看见画面变化和 Windows 光标。
- 在显示区四角分别用 Pencil 轻点，确认落点。黑边区域落笔时没有输入。
- 在画图里拖一条线。抬笔后移动 Pencil，确认笔迹停止。再按住 Pencil 并关掉 iPad Wi-Fi，恢复前用 Windows 本地鼠标确认左键已释放。主机输入租约为 2 秒。
- 将 Windows 光标放在可滚动的窗口内容里。单指向上滑应看到下方内容，向下滑反向滚动，Windows 光标位置保持不变。

## Android 验收

- Android 8.0 或更新设备通过 USB 数据线连接 Windows。Windows 运行配套的 `.\InkBridge-CLI.exe -android-usb`，Android 输入控制台打印的完整地址（含 `#` 凭据）后能连接并显示画面。可关闭手机 Wi-Fi 和移动数据验证链路。
- 在 Windows 打开有细字或单像素线条的图，确认 Android 全屏隐藏系统栏和标题栏，连接详情显示无损 PNG，1× 和 2× 像素边缘清晰。改变窗口内容并连续画线，观察画面更新和跟手情况。
- 单指拖动 Windows 画图中的画布应按住左键连续画线，抬指后笔迹停止；单次轻触不触发输入，单指快速双击打开设置。
- 在 2× 和 1× 下双指拖动画面，确认可以移到桌面边缘。单指画线时加入第二指，应立即释放左键，随后抬起其中一指也不应继续画线。
- 连续画圆和 S 形曲线，确认笔迹与手势连续。拖动中切到后台或拔掉 USB 数据线，确认 Windows 释放左键，再检查重连。
- 检查 30、45、60 fps 三档和默认 60 fps。分别切换帧率显示、诊断叠加，查看连接详情与关于，并用「恢复默认」确认设置恢复且选择能在重启 App 后保存。

自动回归使用专用的英文竖屏 Android 模拟器、ADB reverse 和本机模拟 USB 主机。保持 App 的默认 2× 倍率，从项目根目录运行以下命令。将 `emulator-5580` 换成专用模拟器的 adb 序列号。`ANDROID_HOME` 指向装有 Platform 36 和 Build Tools 36.0.0 的 SDK，PATH 中需有 JDK 21、Python 3 和 ffmpeg。

```sh
python3 android/tests/smoke.py emulator-5580 out/InkBridge-Android.apk
```

自动回归覆盖 USB 双向帧、无损区域、沉浸全屏、2× 实体像素显示、三种手势、曲线历史采样、抬手释放、后台断开与重连。Windows 与 Android 真机联调按本节前面的步骤验收。

## USB 有线模式

默认发送上限为 60 fps。用 `-usb -usb-fps 45` 对比原上限。每 5 秒的 `Active host capture-to-write` 统计变化帧从开始采集到写入返回的第 95 百分位和最大耗时，排除静止保活，不包括等待下一次采集和 iPad 解码显示。

1. iPad 端有三种装法，详见 [iPad 构建和安装](ipad/README.md)：侧载 Release 里的未签名 `.ipa`（AltStore / Sideloadly 用自己的 Apple ID 重签，不用改任何东西）；`INKBRIDGE_TEAM=<Team ID> bash ipad/install.sh` 一条命令装机；或用 XcodeGen 生成工程后在 Xcode 里选自己的 Team 点 Run。源码不含个人证书或团队信息，Bundle Identifier 已参数化为 `INKBRIDGE_BUNDLE_ID`（默认 `dev.inkbridge.USBDisplay`，冲突时换成自己的）：

   ```sh
   INKBRIDGE_VERSION=$(cat version.txt) INKBRIDGE_BUNDLE_ID=com.example.inkbridge xcodegen generate --spec ipad/project.yml
   ```

2. 在 Windows 11 x64 安装 Apple Devices，用支持数据传输的线连接 iPad，解锁并按提示信任 Windows。确认 Apple Devices 能看到 iPad，让 InkBridge 保持在 iPad 前台。
3. 如需命令行统计，在 PowerShell 运行 `.\InkBridge-CLI.exe -usb`。iPad 按窗口尺寸和倍率请求主屏可见区域。构建 4 连接新版主机仍会请求整屏。
4. 单指拖动 iPad 上的可写区域。可以沿两个方向拖到桌面四条边。Pencil 按当前可写区域定位，落笔期间锁定区域，抬笔后可继续拖动。黑边落笔会被忽略。
5. 用 Windows 画图的单像素图案检查 iPad 上的像素边缘，再拖到桌面右下角用 Pencil 写一笔，确认落点和抬笔。终端的 `USB send rate` 是实测发送帧率。用 Pencil 按住画布时拔线，确认 Windows 左键释放。保持 Windows 程序运行并重新接线，确认自动恢复。

可先独立运行 `.\InkBridge-CLI.exe -gpu-check`，检查主屏所属适配器和 D3D11 区域回读。无需连接 iPad，画面仅在内存中处理。USB 模式优先从主屏 DXGI 纹理复制可见区域，GPU 不可用或静止桌面平移时可用 GDI 区域采集。CPU 对该区域进行无损 PNG 编码。

连续画线时查看每 5 秒输出的统计。`scan` 是采集轮询频率，`capture` 和 `encode` 是每次采集和编码检查的平均耗时，`write` 是每个发送帧的平均写入耗时。静止时约每半秒发送一帧保活。发送帧率不代表 iPad 实际显示帧率。

USB 模式使用 Apple Mobile Device Service 的本机连接。有线版和 [USB 探针](usb-probe/README.md) 使用各自的 iPad App。

## iPad 发布附件

在仓库根目录运行 `bash ipad/package-source.sh` 生成 `out/inkbridge-<版本>-ipad-source.zip`，运行 `bash ipad/package-ipa.sh` 生成未签名的 `out/inkbridge-<版本>-ipad-unsigned.ipa`（Release 配置，供 AltStore / Sideloadly 侧载），两者一起作为同版本 Release 的 iPad 附件。源码包解压后可以用 `ipad/install.sh` 或 XcodeGen + Xcode 以自己的 Apple ID 签名装机，详见 [iPad 构建和安装](ipad/README.md)。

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
