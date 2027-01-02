# InkBridge for iPad

此源码包包含 iPad 应用、XcodeGen 配置、视口测试、一键装机脚本和 MIT 许可证。InkBridge 需要 iPadOS 17 或更新版本，通过 USB 数据线连接运行 InkBridge Windows 主机的电脑。

## 三种安装方式

| 方式 | 适合谁 | 需要改什么 |
| --- | --- | --- |
| 侧载未签名 `.ipa` | 没有 Mac、不想编译 | 不用改，用自己的 Apple ID 重签 |
| `install.sh` 一条命令 | 有 Mac，愿意用命令行 | `INKBRIDGE_TEAM`（必填）；Bundle ID 冲突时再设 `INKBRIDGE_BUNDLE_ID` |
| Xcode 图形界面 | 有 Mac，习惯 Xcode | Signing 页选 Team；冲突时改 Bundle Identifier |

iPad 应用的签名来自安装者自己的 Apple ID，源码里没有任何个人证书或团队信息；唯一与个人相关的是 Bundle Identifier，它已参数化。

### 侧载 `.ipa`（无需 Mac 编译）

Release 附件 `inkbridge-<版本>-ipad-unsigned.ipa` 不带签名。在电脑安装 [AltServer](https://altstore.io)（Windows / macOS）或 [Sideloadly](https://sideloadly.io)，按它们的指引登录自己的 Apple ID（免费账号即可），把 `.ipa` 安装到 iPad。免费账号签出的 App 7 天过期、同时最多 3 个；AltStore 可在同一 Wi-Fi 下自动续签。

### 一条命令装机

前提：Xcode 与 XcodeGen（`brew install xcodegen`），iPad 已连接并解锁。在源码包根目录运行：

```sh
INKBRIDGE_TEAM=<你的 Team ID> bash ipad/install.sh
```

Team ID 在 Xcode → Settings → Accounts 里查看（10 位字母数字）。脚本会生成工程、签名、安装，并回读设备上的版本与构建号。默认 Bundle Identifier 是 `dev.inkbridge.USBDisplay`；Apple 的 Bundle Identifier 全局唯一，如果它已被别的团队注册，用 `INKBRIDGE_BUNDLE_ID=com.example.inkbridge` 换成自己的。

### 用 Xcode 安装

1. 生成工程并打开。`INKBRIDGE_BUNDLE_ID` 的默认值是 `dev.inkbridge.USBDisplay`，如已被注册可换成自己的：

   ```sh
   INKBRIDGE_VERSION=$(cat version.txt) INKBRIDGE_BUNDLE_ID=com.example.inkbridge xcodegen generate --spec ipad/project.yml
   open ipad/InkBridge.xcodeproj
   ```

2. 在 Xcode 中选择 `InkBridge` target，进入 **Signing & Capabilities** 选择自己的 **Team**。若 Bundle Identifier 显示不可用，直接在该页改成可用的标识。
3. 选择 iPad 为运行目标，点击 **Run** 进行签名、安装和启动。若设备提示启用开发者模式，按 Xcode 和设备指引操作。

## 连接 Windows

安装后，将 iPad 接到 Windows 电脑。让 InkBridge 保持在 iPad 前台，Windows 在 InkBridge 面板点击「开始 USB 投影」，或从 PowerShell 运行 `.\InkBridge-CLI.exe -usb`。
