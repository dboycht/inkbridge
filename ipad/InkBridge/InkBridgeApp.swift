import SwiftUI
import UIKit

@main
struct InkBridgeApp: App {
    @Environment(\.scenePhase) private var phase
    @StateObject private var server = DisplayServer()

    var body: some Scene {
        WindowGroup {
            PencilDisplay(server: server)
                .background(.black)
                .overlay {
                    if server.image == nil {
                        VStack(spacing: 12) {
                            Text("InkBridge").font(.largeTitle.bold())
                            Text(server.status)
                            Text("用 USB 连接 Windows，在电脑上运行 InkBridge 的 USB 模式。")
                                .foregroundStyle(.secondary)
                        }
                        .foregroundStyle(.white)
                        .multilineTextAlignment(.center)
                        .padding(24)
                        .allowsHitTesting(false)
                    }
                }
                .persistentSystemOverlays(server.image == nil ? .visible : .hidden)
                .ignoresSafeArea()
                .onChange(of: phase, initial: true) {
                    UIApplication.shared.isIdleTimerDisabled = phase == .active
                    if phase == .active {
                        server.start()
                    } else {
                        server.stop()
                    }
                }
        }
    }
}

private struct PencilDisplay: UIViewRepresentable {
    @ObservedObject var server: DisplayServer

    func makeUIView(context: Context) -> PencilView {
        let view = PencilView()
        view.send = { [weak server] event in server?.enqueue(event) ?? false }
        return view
    }

    func updateUIView(_ view: PencilView, context: Context) {
        view.image = server.image
    }
}

private final class PencilView: UIImageView {
    var send: ((PencilEvent) -> Bool)?
    private var pencil: UITouch?

    override var image: UIImage? {
        didSet {
            if image == nil { pencil = nil }
        }
    }

    init() {
        super.init(frame: .zero)
        isUserInteractionEnabled = true
        isMultipleTouchEnabled = true
        contentMode = .scaleAspectFit
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    private var displayRect: CGRect? {
        guard let size = image?.size, size.width > 0, size.height > 0,
              bounds.width > 0, bounds.height > 0 else { return nil }
        let scale = min(bounds.width / size.width, bounds.height / size.height)
        let width = size.width * scale
        let height = size.height * scale
        return CGRect(x: bounds.midX - width / 2, y: bounds.midY - height / 2, width: width, height: height)
    }

    private func sendPoint(_ kind: String, touch: UITouch) -> Bool {
        guard let rect = displayRect else { return false }
        let point = touch.location(in: self)
        guard kind != "down" || rect.contains(point) else { return false }
        let x = min(1, max(0, (point.x - rect.minX) / rect.width))
        let y = min(1, max(0, (point.y - rect.minY) / rect.height))
        return send?(PencilEvent(kind: kind, x: x, y: y)) ?? false
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard pencil == nil, let touch = touches.first(where: { $0.type == .pencil }),
              sendPoint("down", touch: touch) else { return }
        pencil = touch
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        for touch in event?.coalescedTouches(for: pencil) ?? [pencil] {
            if !sendPoint("move", touch: touch) {
                self.pencil = nil
                break
            }
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        _ = sendPoint("up", touch: pencil)
        self.pencil = nil
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        _ = send?(PencilEvent(kind: "cancel", x: 0, y: 0))
        self.pencil = nil
    }
}
