import SwiftUI
import UIKit

@main
struct InkBridgeApp: App {
    @Environment(\.scenePhase) private var phase
    @StateObject private var server = DisplayServer()
    @AppStorage("ink.zoom") private var zoom = 2
    @AppStorage("ink.limit") private var limit = 60
    @State private var settings = false
    @AppStorage("ink.doubleTapGuideSeen") private var guideSeen = false
    @AppStorage("ink.fps") private var showFPS = false
    @AppStorage("ink.debug") private var debug = false

    var body: some Scene {
        WindowGroup {
            PencilDisplay(server: server, zoom: zoom, limit: limit, editing: settings) {
                guideSeen = true
                settings = true
            }
                .background(.black)
                .ignoresSafeArea()
                .overlay {
                    if server.image == nil {
                        ConnectionGuide(status: server.status, zoom: zoom, limit: limit) { settings = true }
                    }
                }
                .overlay(alignment: .bottom) {
                    if !guideSeen && !settings && server.image != nil && phase == .active {
                        VStack(spacing: 5) {
                            Label("Double-tap the canvas with one finger to open Projection Settings", systemImage: "hand.tap")
                                .font(.headline)
                            Text("Drag with one finger to pan · Write with Apple Pencil")
                                .font(.subheadline)
                        }
                        .foregroundStyle(.white)
                        .padding(.horizontal, 22).padding(.vertical, 14)
                        .background(.black.opacity(0.82), in: RoundedRectangle(cornerRadius: 18))
                        .padding(.bottom, 32)
                        .allowsHitTesting(false)
                        .task {
                            do { try await Task.sleep(for: .seconds(8)) } catch { return }
                            withAnimation { guideSeen = true }
                        }
                    }
                }
                .overlay(alignment: .topLeading) {
                    if server.image != nil && (showFPS || debug) {
                        MetricsOverlay(stats: server.stats, showFPS: showFPS, debug: debug)
                            .padding(14).allowsHitTesting(false)
                    }
                }
                .sheet(isPresented: $settings) {
                    ProjectionSettings(server: server, zoom: $zoom, limit: $limit, showFPS: $showFPS, debug: $debug)
                        .presentationDetents([.large])
                }
                .persistentSystemOverlays(server.image == nil ? .visible : .hidden)
                .statusBarHidden(server.image != nil)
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
    let zoom, limit: Int
    let editing: Bool
    let reveal: () -> Void

    func makeUIView(context: Context) -> PencilView {
        let view = PencilView()
        view.send = { [weak server] event in server?.enqueue(event) ?? false }
        view.request = { [weak server] view in server?.request(view) }
        return view
    }

    func updateUIView(_ view: PencilView, context: Context) {
        view.reveal = reveal
        view.configure(zoom: CGFloat(zoom), limit: limit, editing: editing)
        view.image = server.image
    }
}

private final class PencilView: UIView {
    var reveal: (() -> Void)?
    private var zoom: CGFloat = 2
    private var limit = 60

    func configure(zoom: CGFloat, limit: Int, editing: Bool) {
        if editing || self.zoom != zoom { cancelStroke() }
        if self.zoom != zoom, let viewport, image != nil {
            let old = viewport.alignedRect(at: origin)
            let ratio = zoom / self.zoom
            origin = CGPoint(x: bounds.midX - (bounds.midX - old.minX) * ratio,
                             y: bounds.midY - (bounds.midY - old.minY) * ratio)
        }
        self.zoom = zoom
        self.limit = limit
    }

    @objc private func showSettings() {
        if image != nil && pencil == nil { reveal?() }
    }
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
        let tap = UITapGestureRecognizer(target: self, action: #selector(showSettings))
        // Keep single taps inert. Only finger taps can open the menu.
        tap.numberOfTouchesRequired = 1
        tap.numberOfTapsRequired = 2
        tap.require(toFail: pan)
        tap.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.direct.rawValue)]
        tap.cancelsTouchesInView = false
        addGestureRecognizer(tap)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    private var viewport: PixelViewport? {
        guard bounds.width > 0, bounds.height > 0 else { return nil }
        return PixelViewport(
            bounds: bounds, sourceWidth: Int(sourceSize.width), sourceHeight: Int(sourceSize.height),
            displayScale: window?.screen.nativeScale ?? traitCollection.displayScale, zoom: zoom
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
        var view = viewport.request(at: origin)
        view.limit = limit
        request?(view)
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
