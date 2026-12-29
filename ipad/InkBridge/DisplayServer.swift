import Combine
import Foundation
import ImageIO
import Network
import UIKit

struct PencilEvent: Encodable {
    let kind: String
    let x: Double
    let y: Double
}

struct RegionFrame {
    let limit: Int?
    let desktop: CGSize
    let offset: CGPoint
    let pixels: CGImage
}

private struct InputBatch: Encodable {
    let view: ViewRequest
    let events: [PencilEvent]
}

struct StreamStats {
    var fps = 0.0
    var received = 0.0
    var mib = 0.0
    var decodeMS = 0.0
    var skipped = 0
    var region = "—"
    var desktop = "—"
}

@MainActor
final class DisplayServer: ObservableObject {
    @Published private(set) var image: RegionFrame?
    @Published private(set) var stats = StreamStats()
    private var sampleStart = CACurrentMediaTime()
    private var decoded = 0, received = 0, bytes = 0, skipped = 0
    private var decodeSeconds = 0.0

    private func resetSample() {
        decoded = 0
        received = 0
        bytes = 0
        skipped = 0
        decodeSeconds = 0
        sampleStart = CACurrentMediaTime()
    }

    private func sample() {
        let elapsed = CACurrentMediaTime() - sampleStart
        guard elapsed >= 1, let image else { return }
        stats = StreamStats(fps: Double(decoded) / elapsed, received: Double(received) / elapsed,
                            mib: Double(bytes) / elapsed / 1048576,
                            decodeMS: decodeSeconds * 1000 / Double(max(1, decoded)), skipped: skipped,
                            region: "\(image.pixels.width) × \(image.pixels.height)  @ \(Int(image.offset.x)), \(Int(image.offset.y))",
                            desktop: "\(Int(image.desktop.width)) × \(Int(image.desktop.height))")
        resetSample()
    }
    private var requested: ViewRequest?
    private var sent: ViewRequest?

    func request(_ view: ViewRequest) {
        guard requested != view else { return }
        requested = view
        scheduleInput()
    }
    @Published private(set) var status = String(localized: "Starting")

    private var listener: NWListener?
    private var connection: NWConnection?
    private var heartbeat: Task<Void, Never>?
    private var flush: Task<Void, Never>?
    private let clock = ContinuousClock()
    private var lastFrame: ContinuousClock.Instant?
    private var sendingInput = false
    private var decoding = false
    private var pendingFrame: (NWConnection, Data)?
    private let decoder = DispatchQueue(label: "dev.inkbridge.frames", qos: .userInitiated)
    private var events: [PencilEvent] = []
    private let encoder = JSONEncoder()

    func start() {
        guard listener == nil else { return }
        let tcp = NWProtocolTCP.Options()
        tcp.noDelay = true
        let parameters = NWParameters(tls: nil, tcp: tcp)
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: 48768)
        do {
            let current = try NWListener(using: parameters)
            listener = current
            current.stateUpdateHandler = { [weak self, weak current] state in
                Task { @MainActor in
                    guard let self, let current, self.listener === current else { return }
                    switch state {
                    case .ready:
                        self.status = String(localized: "Waiting for a Windows USB connection")
                    case .failed(let error):
                        self.stop()
                        self.status = String(format: String(localized: "Could not start: %@"), error.localizedDescription)
                    default:
                        break
                    }
                }
            }
            current.newConnectionHandler = { [weak self, weak current] incoming in
                Task { @MainActor in
                    guard let self, let current, self.listener === current, self.connection == nil else {
                        incoming.cancel()
                        return
                    }
                    self.connection = incoming
                    self.resetSample()
                    self.status = String(localized: "Connected, waiting for video")
                    incoming.start(queue: .main)
                    self.lastFrame = self.clock.now
                    self.receiveFrame(from: incoming)
                    self.startHeartbeat(for: incoming)
                }
            }
            current.start(queue: .main)
        } catch {
            status = String(format: String(localized: "Could not start: %@"), error.localizedDescription)
        }
    }

    func stop() {
        if let connection { disconnect(connection) }
        let current = listener
        listener = nil
        current?.cancel()
        status = String(localized: "Paused")
    }

    func enqueue(_ event: PencilEvent) -> Bool {
        guard image != nil else { return false }
        if events.count >= 64 {
            events = [PencilEvent(kind: "cancel", x: 0, y: 0)]
            scheduleInput()
            return false
        }
        events.append(event)
        scheduleInput()
        return true
    }

    private func receiveFrame(from active: NWConnection) {
        receive(4, from: active) { [weak self, weak active] header in
            guard let self, let active else { return }
            let size = header.reduce(0) { ($0 << 8) | Int($1) }
            guard (1...(32 << 20)).contains(size) else {
                self.disconnect(active)
                return
            }
            self.receive(size, from: active) { [weak self, weak active] frame in
                guard let self, let active else { return }
                self.lastFrame = self.clock.now
                self.received += 1
                self.bytes += frame.count
                if self.pendingFrame != nil { self.skipped += 1 }
                self.pendingFrame = (active, frame)
                self.decodeLatest()
                self.receiveFrame(from: active)
            }
        }
    }

    private func receive(_ count: Int, from active: NWConnection, then consume: @escaping @MainActor @Sendable (Data) -> Void) {
        active.receive(minimumIncompleteLength: count, maximumLength: count) {
            [weak self, weak active] data, _, complete, error in
            Task { @MainActor in
                guard let self, let active, self.connection === active else { return }
                guard !complete, error == nil, let data, data.count == count else {
                    self.disconnect(active)
                    return
                }
                consume(data)
            }
        }
    }

    private func decodeLatest() {
        guard !decoding, let (active, packet) = pendingFrame else { return }
        pendingFrame = nil
        let settings = packet.prefix(4) == Data("ROI2".utf8)
        let header = settings ? 24 : 20
        guard packet.count > header, settings || packet.prefix(4) == Data("ROI1".utf8) else {
            disconnect(active)
            return
        }
        func field(_ offset: Int) -> Int {
            packet.dropFirst(offset).prefix(4).reduce(0) { ($0 << 8) | Int($1) }
        }
        let w = field(4), h = field(8), x = field(12), y = field(16)
        let limit = settings ? field(20) : nil
        guard w <= 65535, h <= 65535, x < w, y < h else {
            disconnect(active)
            return
        }
        decoding = true
        decoder.async { [weak self, weak active] in
            let pixels = packet.dropFirst(header)
            let started = CACurrentMediaTime()
            let options = [kCGImageSourceShouldCacheImmediately: true] as CFDictionary
            let source = CGImageSourceCreateWithData(pixels as CFData, nil)
            let frame = source.flatMap { CGImageSourceCreateImageAtIndex($0, 0, options) }
            let duration = CACurrentMediaTime() - started
            Task { @MainActor in
                guard let self else { return }
                self.decoding = false
                if let active, self.connection === active {
                    if let frame, frame.width <= w - x, frame.height <= h - y {
                        self.decoded += 1
                        self.decodeSeconds += duration
                        self.image = RegionFrame(limit: limit, desktop: CGSize(width: w, height: h),
                                                 offset: CGPoint(x: x, y: y), pixels: frame)
                    } else {
                        self.disconnect(active)
                    }
                }
                self.decodeLatest()
            }
        }
    }

    private func startHeartbeat(for active: NWConnection) {
        sendInput(to: active, heartbeatOnly: true)
        heartbeat = Task { @MainActor [weak self, weak active] in
            while !Task.isCancelled {
                do {
                    try await Task.sleep(for: .milliseconds(250))
                } catch {
                    return
                }
                guard let self, let active, self.connection === active else { return }
                if let lastFrame = self.lastFrame, lastFrame.duration(to: self.clock.now) >= .seconds(3) {
                    self.disconnect(active)
                    return
                }
                self.sample()
                self.sendInput(to: active, heartbeatOnly: true)
            }
        }
    }

    private func scheduleInput() {
        guard flush == nil, !sendingInput, !events.isEmpty || requested != sent,
              let active = connection else { return }
        flush = Task { @MainActor [weak self, weak active] in
            do {
                try await Task.sleep(for: .milliseconds(8))
            } catch {
                return
            }
            guard let self, let active, self.connection === active else { return }
            self.flush = nil
            self.sendInput(to: active, heartbeatOnly: false)
        }
    }

    private func sendInput(to active: NWConnection, heartbeatOnly: Bool) {
        guard !sendingInput, let requested, heartbeatOnly || !events.isEmpty || requested != sent else { return }
        let batch = InputBatch(view: requested, events: events)
        guard let payload = try? encoder.encode(batch), payload.count <= 8192 else {
            disconnect(active)
            return
        }
        sendingInput = true
        sent = requested
        events.removeAll(keepingCapacity: true)
        var size = UInt32(payload.count).bigEndian
        let message = Data(bytes: &size, count: MemoryLayout<UInt32>.size) + payload
        active.send(content: message, completion: .contentProcessed { [weak self, weak active] error in
            Task { @MainActor in
                guard let self, let active, self.connection === active else { return }
                self.sendingInput = false
                if error == nil {
                    self.scheduleInput()
                } else {
                    self.disconnect(active)
                }
            }
        })
    }

    private func disconnect(_ active: NWConnection) {
        heartbeat?.cancel()
        heartbeat = nil
        flush?.cancel()
        flush = nil
        lastFrame = nil
        sendingInput = false
        sent = nil
        pendingFrame = nil
        connection = nil
        active.cancel()
        events.removeAll()
        image = nil
        stats = StreamStats()
        status = String(localized: "Waiting for a Windows USB connection")
    }
}
