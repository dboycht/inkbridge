import Combine
import Foundation
import Network

@MainActor
final class ProbeServer: ObservableObject {
    static let port = NWEndpoint.Port(rawValue: 48765)!
    private static let request = Data("IBP1".utf8)
    private static let reply = Data("IBP2".utf8)
    private static let frameSize = 12

    @Published private(set) var status = "准备启动"
    @Published private(set) var received = 0
    @Published private(set) var sent = 0

    private var listener: NWListener?
    private var connection: NWConnection?
    private var idleTimeout: Task<Void, Never>?

    func start() {
        guard listener == nil else { return }
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: Self.port)

        do {
            let current = try NWListener(using: parameters)
            current.stateUpdateHandler = { [weak self, weak current] state in
                Task { @MainActor in
                    guard let self, let current, self.listener === current else { return }
                    switch state {
                    case .ready:
                        self.status = "等待 Windows USB 探针"
                    case .failed(let error):
                        self.stop()
                        self.status = "监听失败：\(error.localizedDescription)"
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
                    self.accept(incoming)
                }
            }
            listener = current
            status = "正在启动监听"
            current.start(queue: .main)
        } catch {
            status = "监听失败：\(error.localizedDescription)"
        }
    }

    func stop() {
        if let connection {
            disconnect(connection)
        }
        let current = listener
        listener = nil
        current?.cancel()
        status = "已暂停"
    }

    private func accept(_ incoming: NWConnection) {
        received = 0
        sent = 0
        connection = incoming
        incoming.stateUpdateHandler = { [weak self, weak incoming] state in
            Task { @MainActor in
                guard let self, let incoming, self.connection === incoming else { return }
                switch state {
                case .ready:
                    self.status = "USB 会话已接通"
                    self.receive(incoming)
                case .failed, .cancelled:
                    self.disconnect(incoming)
                default:
                    break
                }
            }
        }
        incoming.start(queue: .main)
    }

    private func receive(_ active: NWConnection) {
        idleTimeout?.cancel()
        idleTimeout = Task { @MainActor [weak self, weak active] in
            do {
                try await Task.sleep(for: .seconds(2))
            } catch {
                return
            }
            guard let self, let active, self.connection === active else { return }
            self.disconnect(active, status: "等待 Windows 探针超时")
        }
        active.receive(minimumIncompleteLength: Self.frameSize, maximumLength: Self.frameSize) {
            [weak self, weak active] data, _, complete, error in
            Task { @MainActor in
                guard let self, let active, self.connection === active else { return }
                guard error == nil, let data, data.count == Self.frameSize, data.starts(with: Self.request) else {
                    self.disconnect(active, status: complete || error != nil ? "连接已断开" : "收到无效探针消息")
                    return
                }
                self.received += 1
                let reply = Self.reply + data.dropFirst(Self.request.count)
                active.send(content: reply, completion: .contentProcessed { [weak self, weak active] error in
                    Task { @MainActor in
                        guard let self, let active, self.connection === active else { return }
                        if error == nil {
                            self.sent += 1
                        }
                        if error != nil || complete {
                            self.disconnect(active)
                        } else {
                            self.receive(active)
                        }
                    }
                })
            }
        }
    }

    private func disconnect(_ active: NWConnection, status: String = "连接已断开") {
        idleTimeout?.cancel()
        idleTimeout = nil
        connection = nil
        active.cancel()
        self.status = status
    }
}
