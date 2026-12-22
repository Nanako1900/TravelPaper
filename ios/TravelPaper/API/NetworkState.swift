import Foundation
import Network
import Observation

/// 网络是否可用。两个来源：系统的路径监视（有没有网），和最近一次请求有没有收到回答。
/// 对照网页 lib/network.ts：页面据此显示「没连上网络 · 显示的是…的内容」。
@MainActor
@Observable
final class NetworkState {
    /// 系统说有网，并且最近一次请求收到了回答。
    private(set) var isOnline = true
    /// 系统说完全没网（飞行模式之类）。
    private(set) var systemOffline = false
    private var lastReachable = true
    private let monitor = NWPathMonitor()

    init(startMonitoring: Bool = true) {
        guard startMonitoring else { return }
        monitor.pathUpdateHandler = { [weak self] path in
            let offline = path.status != .satisfied
            Task { @MainActor in self?.setSystemOffline(offline) }
        }
        monitor.start(queue: DispatchQueue(label: "org.travelpaper.network"))
    }

    nonisolated func noteReachable(_ reachable: Bool) async {
        await MainActor.run { self.setReachable(reachable) }
    }

    func setReachable(_ reachable: Bool) {
        lastReachable = reachable
        isOnline = reachable && !systemOffline
    }

    func setSystemOffline(_ offline: Bool) {
        systemOffline = offline
        if !offline { lastReachable = true }
        isOnline = lastReachable && !offline
    }
}
