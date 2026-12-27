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

@MainActor
final class DisplayServer: ObservableObject {
    @Published private(set) var image: UIImage?
    @Published private(set) var status = "正在启动"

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
                        self.status = "等待 Windows USB 连接"
                    case .failed(let error):
                        self.stop()
                        self.status = "启动失败：\(error.localizedDescription)"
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
                    self.status = "已连接，等待画面"
                    incoming.start(queue: .main)
                    self.lastFrame = self.clock.now
                    self.receiveFrame(from: incoming)
                    self.startHeartbeat(for: incoming)
                }
            }
            current.start(queue: .main)
        } catch {
            status = "启动失败：\(error.localizedDescription)"
        }
    }

    func stop() {
        if let connection { disconnect(connection) }
        let current = listener
        listener = nil
        current?.cancel()
        status = "已暂停"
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
        guard !decoding, let (active, pixels) = pendingFrame else { return }
        pendingFrame = nil
        decoding = true
        decoder.async { [weak self, weak active] in
            let options = [kCGImageSourceShouldCacheImmediately: true] as CFDictionary
            let source = CGImageSourceCreateWithData(pixels as CFData, nil)
            let frame = source.flatMap { CGImageSourceCreateImageAtIndex($0, 0, options) }
            Task { @MainActor in
                guard let self else { return }
                self.decoding = false
                if let active, self.connection === active {
                    if let frame {
                        self.image = UIImage(cgImage: frame)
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
                self.sendInput(to: active, heartbeatOnly: true)
            }
        }
    }

    private func scheduleInput() {
        guard flush == nil, !sendingInput, !events.isEmpty, let active = connection else { return }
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
        guard !sendingInput, heartbeatOnly || !events.isEmpty else { return }
        guard let payload = try? encoder.encode(events), payload.count <= 8192 else {
            disconnect(active)
            return
        }
        sendingInput = true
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
        pendingFrame = nil
        connection = nil
        active.cancel()
        events.removeAll()
        image = nil
        status = "等待 Windows USB 连接"
    }
}
