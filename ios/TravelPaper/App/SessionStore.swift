import Foundation
import Observation

/// 「现在是谁」。启动时读 `GET /api/v1/me`：200 是登录着，401 是没登录；没网时用上次存下的。
/// 对照网页 features/auth。
@MainActor
@Observable
final class SessionStore {
    enum State: Equatable {
        case checking
        case loggedOut
        case loggedIn(Account)
        /// 没网，也没存过：只能说连不上（界面给「重试」）。
        case unreachable
    }

    private(set) var state: State = .checking
    /// `.unreachable` 时是什么错（没网还是服务器出错），登录页照着说。
    private(set) var lastError: APIError?
    private let api: APIClient?
    private let cache: LocalCache
    private let vouchers: Vouchers
    /// 退出时最多等服务端多久。
    @ObservationIgnored var logoutWait: Duration = .seconds(5)
    @ObservationIgnored private var leaving: Task<Void, Never>?
    /// 登录过期过几次。
    @ObservationIgnored private var expirations = 0

    init(api: APIClient?, cache: LocalCache, vouchers: Vouchers) {
        self.api = api
        self.cache = cache
        self.vouchers = vouchers
        api?.events.onExpired = { [weak self] in self?.expired() }
    }

    var account: Account? {
        if case .loggedIn(let account) = state { return account }
        return nil
    }

    func refresh() async {
        guard let api else { state = .loggedOut; return }
        // 重启后还没解锁时打不开的，现在再打开。
        cache.reopen()
        vouchers.reread()
        do {
            let me = try await api.call { try await $0.getMe().ok.body.json }
            let account = Account(me)
            cache.put(account, for: .me)
            // 换了一个人：上一个人存在手机上的凭证全部删掉。
            vouchers.indexFor(owner: account.id)
            onAccount?(account.id)
            state = .loggedIn(account)
        } catch {
            lastError = error
            switch error.code {
            case .unauthenticated, .forbidden:
                // 凭据已经没用了：清掉凭据和这台手机上别人的旅书，回到登录页。
                await api.auth.invalidate()
                clearLocal()
                state = .loggedOut
            default:
                // 没网、服务器出错、太频繁：凭据可能还有效，先用上次存下的，或者让人重试。
                if let saved: Account = cache.get(.me)?.value {
                    state = .loggedIn(saved)
                } else {
                    state = .unreachable
                }
            }
        }
    }

    /// 开发登录。只在调试配置里出现（`AppConfig.devLogin`）。
    func devLogin(name: String) async throws(APIError) {
        guard let api else { throw APIError.network }
        _ = try await api.call {
            try await $0.devLogin(body: .json(.init(name: name)))
        }
        await refresh()
    }

    /// 退出。正在退出时再叫一次（连点两下）：等同一次，不再退一遍——那时可能已经有人登录了。
    func logout() async {
        if let leaving { return await leaving.value }
        let task = Task { await leave() }
        leaving = task
        await task.value
        leaving = nil
    }

    private func leave() async {
        let before = expirations
        if let api {
            // 告诉服务端作废这个会话，最多等几秒：没网时人不该等半分钟才退得出去。
            await withTaskGroup(of: Void.self) { group in
                group.addTask {
                    _ = try? await api.call { try await $0.logout(headers: .init(xTpCsrf: APIClient.csrfFromSession)) }
                }
                group.addTask { [logoutWait] in try? await Task.sleep(for: logoutWait) }
                await group.next()
                group.cancelAll()
            }
            // 等的时候登录过期了：已经退出、清过了。这时可能又有人登录了，不能动他的。
            guard before == expirations else {
                if account == nil { onSignOut?() }
                return
            }
            await api.auth.invalidate()
        }
        clearLocal()
        onSignOut?()
        state = .loggedOut
    }

    /// 服务端说登录过期了（任何一个请求收到 401，凭据已经由接口层清掉）。
    func expired() {
        guard state != .loggedOut else { return }
        expirations += 1
        clearLocal()
        state = .loggedOut
    }

    /// 这台手机上这个人的东西：离线缓存和存下的凭证。
    private func clearLocal() {
        cache.clearAll()
        vouchers.clearAll()
        onClearLocal?()
    }

    /// 清掉本机数据时一起清的别处（内存里的图）。由 `AppEnvironment` 接上。
    var onClearLocal: (() -> Void)?
    /// 人自己点了退出（登录过期不算）。
    var onSignOut: (() -> Void)?
    /// 服务端说了现在登录的是谁。
    var onAccount: ((String) -> Void)?
}

/// 登录的账号。`Me` 去掉了 `csrf_token`（它只放内存），可以存进离线缓存。
struct Account: Codable, Equatable, Sendable {
    let id: String
    let displayName: String
    let avatarURL: String?

    init(id: String, displayName: String, avatarURL: String?) {
        self.id = id
        self.displayName = displayName
        self.avatarURL = avatarURL
    }

    init(_ me: Me) {
        self.init(id: me.id, displayName: me.displayName, avatarURL: me.avatarUrl)
    }

    enum CodingKeys: String, CodingKey {
        case id
        case displayName = "display_name"
        case avatarURL = "avatar_url"
    }
}
