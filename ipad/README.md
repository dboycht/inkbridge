# InkBridge for iPad

此源码包包含 iPad 应用、XcodeGen 配置、视口测试及 MIT 许可证。InkBridge 需要 iPadOS 17 或更新版本，通过 USB 数据线连接运行 InkBridge Windows 主机的电脑。

## 构建和安装

1. 在 Mac 上安装 Xcode 和 XcodeGen，解压源码包并进入包含 `version.txt` 的目录。
2. 生成并打开 Xcode 工程。

   ```sh
   INKBRIDGE_VERSION=$(cat version.txt) xcodegen generate --spec ipad/project.yml
   open ipad/InkBridge.xcodeproj
   ```

3. 把 iPad 连接 Mac。在 Xcode 中选择 `InkBridge` target，进入 **Signing & Capabilities** 选择自己的 **Team**。若当前 Bundle Identifier 无法用该团队签名，将其改为该团队可用的标识。
4. 选择 iPad 为运行目标，点击 **Run** 进行签名、安装和启动。若设备提示启用开发者模式，按 Xcode 和设备指引操作。
5. 安装后，将 iPad 接到 Windows 电脑。让 InkBridge 保持在 iPad 前台，Windows 在 InkBridge 面板点「开始 USB 投影」，或从 PowerShell 运行 `.\InkBridge-CLI.exe -usb`。

此附件为可构建源码包。真机安装由 Xcode 使用你的 Apple 开发团队签名。
