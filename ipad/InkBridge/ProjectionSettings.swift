import SwiftUI

struct ConnectionGuide: View {
    let status: String
    let zoom, limit: Int
    let open: () -> Void

    var body: some View {
        ZStack {
            LinearGradient(colors: [Color(red: 0.06, green: 0.12, blue: 0.20),
                                    Color(red: 0.07, green: 0.22, blue: 0.25)],
                           startPoint: .topLeading, endPoint: .bottomTrailing).ignoresSafeArea()
            ScrollView {
                VStack(spacing: 22) {
                    HStack(spacing: 14) {
                        Image(systemName: "display")
                        Image(systemName: "cable.connector.horizontal").font(.title2).foregroundStyle(.mint)
                        Image(systemName: "ipad.landscape")
                    }
                    .font(.system(size: 50, weight: .light))
                    Text("InkBridge").font(.system(size: 40, weight: .bold, design: .rounded))
                    Label(status, systemImage: "circle.dotted")
                        .font(.headline).foregroundStyle(.mint)
                    VStack(alignment: .leading, spacing: 18) {
                        Text("首次连接").font(.headline)
                        Label("在 Windows 上安装 Apple Devices，用数据线连接 iPad。", systemImage: "1.circle")
                        Label("解锁 iPad。如出现「信任此电脑」提示，点「信任」。", systemImage: "2.circle")
                        Label("在电脑上打开 InkBridge.exe，点「开始 USB 投影」。", systemImage: "3.circle")
                        Divider().overlay(.white.opacity(0.3))
                        Label("投影后，用一根手指快速轻点两下打开菜单。", systemImage: "hand.tap")
                        Label("单指拖动平移桌面，用 Pencil 书写。", systemImage: "hand.draw")
                    }
                    .frame(maxWidth: 460, alignment: .leading)
                    .padding(24).background(.white.opacity(0.08), in: RoundedRectangle(cornerRadius: 22))
                    Button(action: open) {
                        Label("投影设置    \(zoom)×  ·  \(limit) fps", systemImage: "slider.horizontal.3")
                            .padding(.horizontal, 12).padding(.vertical, 6)
                    }
                    .buttonStyle(.borderedProminent).tint(.mint).foregroundStyle(.black)
                }
                .foregroundStyle(.white)
                .padding(36).frame(maxWidth: .infinity)
            }
            .defaultScrollAnchor(.center)
        }
    }
}

struct ProjectionSettings: View {
    @ObservedObject var server: DisplayServer
    @Binding var zoom: Int
    @Binding var limit: Int
    @Binding var showFPS: Bool
    @Binding var debug: Bool
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                Section("传输参数") {
                    if let frame = server.image {
                        Label("正在投影", systemImage: "checkmark.circle.fill").foregroundStyle(.teal)
                        LabeledContent("可见区域", value: "\(frame.pixels.width) × \(frame.pixels.height) px")
                        LabeledContent("生效上限", value: frame.limit.map { "\($0) fps" } ?? "由旧版主机控制")
                        LabeledContent("接收速率", value: String(format: "%.2f MiB/s", server.stats.mib))
                    } else {
                        Label(server.status, systemImage: "cable.connector")
                    }
                    LabeledContent("传输方式", value: "USB · 无损 PNG")
                }
                Section {
                    Picker("像素倍率", selection: $zoom) {
                        ForEach([1, 2, 3, 4], id: \.self) { Text("\($0)×").tag($0) }
                    }.pickerStyle(.segmented)
                } header: { Text("画面倍率") } footer: {
                    Text("1× 显示更多桌面，2× 为默认比例，3× 和 4× 适合描绘细节。")
                }
                Section {
                    Picker("帧率上限", selection: $limit) {
                        ForEach([30, 45, 60], id: \.self) { Text("\($0) fps").tag($0) }
                    }.pickerStyle(.segmented)
                } header: { Text("帧率上限") } footer: {
                    Text("与 Windows 设置取较低值。静止时自动降帧。")
                }
                Section {
                    Toggle("显示帧率", isOn: $showFPS)
                    Toggle("显示调试信息", isOn: $debug)
                } header: { Text("画布叠加显示") } footer: {
                    Text("帧率按 iPad 每秒解码完成的画面统计。调试信息包含接收速度、解码耗时、丢弃的待解码帧和投影位置。")
                }
                Section {
                    NavigationLink {
                        Form {
                            Section("InkBridge") {
                                LabeledContent("版本", value: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "—")
                                LabeledContent("构建号", value: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "—")
                            }
                            Section("画布操作") {
                                Label("单指双击画布打开菜单，点「完成」返回画布", systemImage: "hand.tap")
                                Label("单指拖动平移桌面", systemImage: "hand.draw")
                                Label("Pencil 落笔锁定视口，抬笔后可平移", systemImage: "pencil.tip")
                            }
                        }.navigationTitle("关于 InkBridge")
                    } label: { Label("关于 InkBridge", systemImage: "info.circle") }
                    Button("恢复默认设置") { zoom = 2; limit = 60; showFPS = false; debug = false }
                }
            }
            .navigationTitle("投影设置").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("完成") { dismiss() } } }
        }.tint(.teal)
    }
}

struct MetricsOverlay: View {
    let stats: StreamStats
    let showFPS, debug: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if showFPS { Text(String(format: "解码  %.1f fps", stats.fps)).bold().foregroundStyle(.mint) }
            if debug {
                Text(String(format: "USB  %.1f fps   %.2f MiB/s", stats.received, stats.mib))
                Text(String(format: "解码  %.2f ms   跳过 %d 帧", stats.decodeMS, stats.skipped))
                Text("桌面  " + stats.desktop)
                Text("区域  " + stats.region)
            }
        }
        .font(.system(.footnote, design: .monospaced))
        .foregroundStyle(.white).padding(10)
        .background(.black.opacity(0.78), in: RoundedRectangle(cornerRadius: 12))
    }
}
