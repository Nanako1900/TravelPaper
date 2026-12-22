#if DEBUG
import Foundation
import HTTPTypes

/// 开发登录：`POST /auth/dev-login` 种下会话 cookie，`GET /api/v1/me` 取 `csrf_token`，
/// 之后的写请求带 `X-TP-CSRF`（backend/README.md「登录与容器」）。
///
/// cookie 由这里自己收进钥匙串、自己加到请求上，不经过系统的 cookie 存储（那会落到磁盘文件里），
/// 也绕开「Secure 的 cookie 不在 http 上发送」：开发后端是本机的 http。
/// `csrf_token` 只放内存，登录状态变了就重新取。
///
/// 只在调试配置里使用（`TP_DEV_LOGIN = YES`），只连本机后端。
actor DevSessionAuth: AuthProvider {
    static let cookieName = "tp_session"
    private let keychain: Keychain
    private let account = "dev-session-cookie"
    private let serverURL: URL
    private let session: URLSession
    private var csrf: String?

    init(serverURL: URL, session: URLSession, keychain: Keychain = Keychain()) {
        self.serverURL = serverURL
        self.session = session
        self.keychain = keychain
    }

    func authorize(_ request: inout HTTPRequest) async {
        if let cookie = keychain.get(account) {
            request.headerFields[.cookie] = "\(Self.cookieName)=\(cookie)"
        }
        let path = request.path ?? ""
        let csrfName = HTTPField.Name("X-TP-CSRF")!
        guard request.isWrite, !path.hasPrefix("/auth/dev-login") else { return }
        request.headerFields[csrfName] = await csrfToken()
    }

    func observe(_ response: HTTPResponse, for request: HTTPRequest) async {
        let path = request.path ?? ""
        if path.hasPrefix("/auth/logout"), response.status.kind == .successful {
            await invalidate()
            return
        }
        for field in response.headerFields where field.name == .setCookie {
            if let value = Self.sessionValue(fromSetCookie: field.value) {
                if value.isEmpty { keychain.remove(account) } else { keychain.set(value, for: account) }
                csrf = nil
            }
        }
        if path.hasPrefix("/auth/dev-login") { csrf = nil }
    }

    func hasCredential() async -> Bool { keychain.get(account) != nil }

    func invalidate() async {
        keychain.remove(account)
        csrf = nil
    }

    /// 写请求要带的 `X-TP-CSRF`。第一次用时读 `/api/v1/me`。
    private func csrfToken() async -> String? {
        if let csrf { return csrf }
        var request = URLRequest(url: serverURL.appending(path: "api/v1/me"))
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let cookie = keychain.get(account) {
            request.setValue("\(Self.cookieName)=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        guard let (data, response) = try? await session.data(for: request),
              (response as? HTTPURLResponse)?.statusCode == 200,
              let me = try? JSONDecoder().decode(MeToken.self, from: data)
        else { return nil }
        csrf = me.csrfToken
        return me.csrfToken
    }

    private struct MeToken: Decodable {
        let csrfToken: String
        enum CodingKeys: String, CodingKey { case csrfToken = "csrf_token" }
    }

    /// `tp_session=abc; Path=/; HttpOnly` → `abc`；清除 cookie（`Max-Age=0`）→ 空串；别的 cookie → nil。
    static func sessionValue(fromSetCookie header: String) -> String? {
        let parts = header.split(separator: ";").map { $0.trimmingCharacters(in: .whitespaces) }
        guard let first = parts.first, first.hasPrefix("\(cookieName)=") else { return nil }
        let value = String(first.dropFirst(cookieName.count + 1))
        let expired = parts.dropFirst().contains { $0.lowercased() == "max-age=0" || $0.lowercased().hasPrefix("max-age=-") }
        return expired ? "" : value
    }
}
#endif
