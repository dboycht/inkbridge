import Combine
import Foundation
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
    private var timeout: Task<Void, Never>?
    private var events: [PencilEvent] = []
    private let encoder = JSONEncoder()

    func start() {
        guard listener == nil else { return }
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: 48766)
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
                    self.receiveFrame(from: incoming)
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
            return false
        }
        events.append(event)
        return true
    }

    private func receiveFrame(from active: NWConnection) {
        timeout?.cancel()
        timeout = Task { @MainActor [weak self, weak active] in
            do {
                try await Task.sleep(for: .seconds(3))
            } catch {
                return
            }
            guard let self, let active, self.connection === active else { return }
            self.disconnect(active)
        }
        receive(4, from: active) { [weak self, weak active] header in
            guard let self, let active else { return }
            let size = header.reduce(0) { ($0 << 8) | Int($1) }
            guard (1...(2 << 20)).contains(size) else {
                self.disconnect(active)
                return
            }
            self.receive(size, from: active) { [weak self, weak active] jpeg in
                guard let self, let active else { return }
                self.reply(to: active, jpeg: jpeg)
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

    private func reply(to active: NWConnection, jpeg: Data) {
        guard let frame = UIImage(data: jpeg), let payload = try? encoder.encode(events),
              payload.count <= 8192 else {
            disconnect(active)
            return
        }
        image = frame
        events.removeAll(keepingCapacity: true)
        var size = UInt32(payload.count).bigEndian
        let message = Data(bytes: &size, count: MemoryLayout<UInt32>.size) + payload
        active.send(content: message, completion: .contentProcessed { [weak self, weak active] error in
            Task { @MainActor in
                guard let self, let active, self.connection === active else { return }
                if error == nil {
                    self.receiveFrame(from: active)
                } else {
                    self.disconnect(active)
                }
            }
        })
    }

    private func disconnect(_ active: NWConnection) {
        timeout?.cancel()
        timeout = nil
        connection = nil
        active.cancel()
        events.removeAll()
        image = nil
        status = "等待 Windows USB 连接"
    }
}
