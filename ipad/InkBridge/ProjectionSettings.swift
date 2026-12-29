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
                        Text("First connection").font(.headline)
                        Label("Install Apple Devices on Windows and connect your iPad with a USB cable.", systemImage: "1.circle")
                        Label("Unlock your iPad. If asked to trust this computer, tap Trust.", systemImage: "2.circle")
                        Label("Open InkBridge.exe on your PC and select Start USB projection.", systemImage: "3.circle")
                        Divider().overlay(.white.opacity(0.3))
                        Label("Once projection starts, double-tap with one finger to open the menu.", systemImage: "hand.tap")
                        Label("Drag with one finger to pan, and use Apple Pencil to write.", systemImage: "hand.draw")
                    }
                    .frame(maxWidth: 460, alignment: .leading)
                    .padding(24).background(.white.opacity(0.08), in: RoundedRectangle(cornerRadius: 22))
                    Button(action: open) {
                        Label("Projection Settings    \(zoom)×  ·  \(limit) fps", systemImage: "slider.horizontal.3")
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
                Section("Connection details") {
                    if let frame = server.image {
                        Label("Projecting", systemImage: "checkmark.circle.fill").foregroundStyle(.teal)
                        LabeledContent("Visible area", value: "\(frame.pixels.width) × \(frame.pixels.height) px")
                        LabeledContent("Effective limit", value: frame.limit.map { "\($0) fps" } ?? String(localized: "Controlled by older host"))
                        LabeledContent("Receive rate", value: String(format: "%.2f MiB/s", server.stats.mib))
                    } else {
                        Label(server.status, systemImage: "cable.connector")
                    }
                    LabeledContent("Transport", value: String(localized: "USB · Lossless PNG"))
                }
                Section {
                    Picker("Pixel scale", selection: $zoom) {
                        ForEach([1, 2, 3, 4], id: \.self) { Text("\($0)×").tag($0) }
                    }.pickerStyle(.segmented)
                } header: { Text("Display scale") } footer: {
                    Text("1× shows more of the desktop, 2× is the default, and 3× and 4× help with fine detail.")
                }
                Section {
                    Picker("Frame rate limit", selection: $limit) {
                        ForEach([30, 45, 60], id: \.self) { Text("\($0) fps").tag($0) }
                    }.pickerStyle(.segmented)
                } header: { Text("Frame rate limit") } footer: {
                    Text("Uses the lower of the iPad and Windows settings. The rate drops when the screen is static.")
                }
                Section {
                    Toggle("Show frame rate", isOn: $showFPS)
                    Toggle("Show diagnostics", isOn: $debug)
                } header: { Text("Canvas overlays") } footer: {
                    Text("Frame rate counts frames decoded per second on iPad. Diagnostics show receive rate, decode time, skipped frames, and projection position.")
                }
                Section {
                    NavigationLink {
                        Form {
                            Section("InkBridge") {
                                LabeledContent("Version", value: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "—")
                                LabeledContent("Build", value: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "—")
                            }
                            Section("Canvas gestures") {
                                Label("Double-tap with one finger to open the menu. Tap Done to return to the canvas.", systemImage: "hand.tap")
                                Label("Drag with one finger to pan the desktop", systemImage: "hand.draw")
                                Label("Touch down with Apple Pencil to lock the view. Lift it to pan.", systemImage: "pencil.tip")
                            }
                        }.navigationTitle("About InkBridge")
                    } label: { Label("About InkBridge", systemImage: "info.circle") }
                    Button("Restore defaults") { zoom = 2; limit = 60; showFPS = false; debug = false }
                }
            }
            .navigationTitle("Projection Settings").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
        }.tint(.teal)
    }
}

struct MetricsOverlay: View {
    let stats: StreamStats
    let showFPS, debug: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if showFPS { Text(String(format: String(localized: "Decoded  %.1f fps"), locale: .current, stats.fps)).bold().foregroundStyle(.mint) }
            if debug {
                Text(String(format: "USB  %.1f fps   %.2f MiB/s", stats.received, stats.mib))
                Text(String(format: String(localized: "Decode  %.2f ms   Skipped %d"), locale: .current, stats.decodeMS, stats.skipped))
                Text(String(format: String(localized: "Desktop  %@"), stats.desktop))
                Text(String(format: String(localized: "Area  %@"), stats.region))
            }
        }
        .font(.system(.footnote, design: .monospaced))
        .foregroundStyle(.white).padding(10)
        .background(.black.opacity(0.78), in: RoundedRectangle(cornerRadius: 12))
    }
}
