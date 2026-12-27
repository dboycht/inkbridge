import SwiftUI
import UIKit

@main
struct InkBridgeUSBApp: App {
    @Environment(\.scenePhase) private var phase
    @StateObject private var probe = ProbeServer()

    var body: some Scene {
        WindowGroup {
            VStack(alignment: .leading, spacing: 16) {
                Text("InkBridge USB")
                    .font(.largeTitle.bold())
                Text(probe.status)
                    .font(.title3)
                LabeledContent("收到 Windows 探针", value: probe.received.formatted())
                    .monospacedDigit()
                LabeledContent("已发回响应", value: probe.sent.formatted())
                    .monospacedDigit()
                Text("保持此页面在前台，并在 Windows 启动 USB 探针。")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: 460)
            .padding(24)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .onChange(of: phase, initial: true) {
                if phase == .active {
                    probe.start()
                    UIApplication.shared.isIdleTimerDisabled = true
                } else {
                    probe.stop()
                    UIApplication.shared.isIdleTimerDisabled = false
                }
            }
        }
    }
}
