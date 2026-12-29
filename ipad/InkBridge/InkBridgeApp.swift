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
                .statusBarHidden(server.image != nil)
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
        view.request = { [weak server] view in server?.request(view) }
        return view
    }

    func updateUIView(_ view: PencilView, context: Context) {
        view.image = server.image
    }
}

private final class PencilView: UIView {
    var request: ((ViewRequest) -> Void)?
    var send: ((PencilEvent) -> Bool)?
    private var pencil: UITouch?
    private var strokeViewport: PixelViewport?
    private var strokeRect: CGRect?
    private let pixels = CALayer()
    private var origin = CGPoint.zero
    private var sourceSize = CGSize.zero

    var image: RegionFrame? {
        didSet {
            let newSize = image?.desktop ?? .zero
            if sourceSize != newSize {
                cancelStroke()
                sourceSize = newSize
                origin = .zero
                setNeedsLayout()
            }
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            pixels.contents = image?.pixels
            positionPixels()
            CATransaction.commit()
        }
    }

    init() {
        super.init(frame: .zero)
        isMultipleTouchEnabled = true
        clipsToBounds = true
        pixels.contentsGravity = .resize
        pixels.magnificationFilter = .nearest
        pixels.minificationFilter = .nearest
        layer.addSublayer(pixels)
        let pan = UIPanGestureRecognizer(target: self, action: #selector(panView))
        pan.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.direct.rawValue)]
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = false
        addGestureRecognizer(pan)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    private var viewport: PixelViewport? {
        guard bounds.width > 0, bounds.height > 0 else { return nil }
        return PixelViewport(
            bounds: bounds, sourceWidth: Int(sourceSize.width), sourceHeight: Int(sourceSize.height),
            displayScale: window?.screen.nativeScale ?? traitCollection.displayScale
        )
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        if let strokeViewport, let viewport,
           strokeViewport.bounds != viewport.bounds || strokeViewport.displayScale != viewport.displayScale {
            cancelStroke()
        }
        positionPixels()
    }

    private func positionPixels() {
        guard let viewport else { return }
        if image != nil { origin = viewport.clamp(origin) }
        request?(viewport.request(at: origin))
        guard let image else { return }
        let desktop = viewport.alignedRect(at: origin)
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        pixels.contentsScale = viewport.displayScale
        pixels.frame = CGRect(x: desktop.minX + image.offset.x * viewport.block,
                              y: desktop.minY + image.offset.y * viewport.block,
                              width: CGFloat(image.pixels.width) * viewport.block,
                              height: CGFloat(image.pixels.height) * viewport.block)
        CATransaction.commit()
    }

    @objc private func panView(_ pan: UIPanGestureRecognizer) {
        let delta = pan.translation(in: self)
        pan.setTranslation(.zero, in: self)
        guard image != nil, pencil == nil, pan.state == .began || pan.state == .changed || pan.state == .ended else { return }
        origin.x += delta.x
        origin.y += delta.y
        positionPixels()
    }

    private func cancelStroke() {
        guard pencil != nil else { return }
        _ = send?(PencilEvent(kind: "cancel", x: 0, y: 0))
        clearStroke()
    }

    private func clearStroke() {
        pencil = nil
        strokeViewport = nil
        strokeRect = nil
    }

    private func sendPoint(_ kind: String, touch: UITouch) -> Bool {
        guard let viewport = strokeViewport, let rect = strokeRect else { return false }
        let point = touch.location(in: self)
        guard kind != "down" || rect.contains(point) else { return false }
        let source = viewport.sourcePoint(for: point, in: rect)
        return send?(PencilEvent(kind: kind, x: source.x, y: source.y)) ?? false
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard image != nil, pencil == nil, let viewport,
              let touch = touches.first(where: { $0.type == .pencil }),
              pixels.frame.contains(touch.location(in: self)) else { return }
        strokeViewport = viewport
        strokeRect = viewport.alignedRect(at: origin)
        guard sendPoint("down", touch: touch) else {
            clearStroke()
            return
        }
        pencil = touch
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        for touch in event?.coalescedTouches(for: pencil) ?? [pencil] {
            if !sendPoint("move", touch: touch) {
                clearStroke()
                break
            }
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        _ = sendPoint("up", touch: pencil)
        clearStroke()
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let pencil, touches.contains(pencil) else { return }
        cancelStroke()
    }
}
