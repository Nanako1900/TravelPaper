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
    private let api: APIClient?
    private let cache: LocalCache

    init(api: APIClient?, cache: LocalCache) {
        self.api = api
        self.cache = cache
    }

    var account: Account? {
        if case .loggedIn(let account) = state { return account }
        return nil
    }

    func refresh() async {
        guard let api else { state = .loggedOut; return }
        do {
            let me = try await api.call { try await $0.getMe().ok.body.json }
            let account = Account(me)
            cache.put(account, for: .me)
            state = .loggedIn(account)
        } catch {
            switch error.code {
            case .unauthenticated:
                cache.clearAll()
                state = .loggedOut
            case .network, .unavailable, .internal, .unknown:
                if let saved: Account = cache.get(.me)?.value {
                    state = .loggedIn(saved)
                } else {
                    state = .unreachable
                }
            default:
                state = .loggedOut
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

    func logout() async {
        if let api {
            _ = try? await api.call { try await $0.logout(headers: .init(xTpCsrf: APIClient.csrfFromSession)) }
            await api.auth.invalidate()
        }
        cache.clearAll()
        state = .loggedOut
    }

    /// 服务端说登录过期了（任何一个请求收到 401）。
    func expired() {
        cache.clearAll()
        state = .loggedOut
    }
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
