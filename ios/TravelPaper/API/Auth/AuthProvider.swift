import Foundation
import HTTPTypes

/// 鉴权是可替换的一层（任务书「登录先怎么接」）。对上只暴露三件事：
/// 给请求加上凭据、现在是不是登录着、退出。
///
/// - `DevSessionAuth`：后端已有的开发登录（cookie 会话加 `X-TP-CSRF`），只在调试版存在，只连本机后端。
/// - `AppSessionAuth`：正式登录（设计文档 §3，后端 B9 的 App 会话），发布版只用它。由 `TP_APP_LOGIN` 打开（README「正式登录」）。
protocol AuthProvider: Sendable {
    /// 给即将发出的请求加上凭据。`needsCSRF` 是网页会话的写请求要带的 `X-TP-CSRF`。
    func authorize(_ request: inout HTTPRequest) async
    /// 看一眼响应：登录接口种下的会话凭据在这里收进钥匙串。
    func observe(_ response: HTTPResponse, for request: HTTPRequest) async
    /// 有没有存着的凭据（不联网判断）。
    func hasCredential() async -> Bool
    /// 服务端说凭据失效（401）时清掉。
    func invalidate() async
    /// 收到 401 的那个请求带的 `Authorization` 是不是现在的凭据。不是的话（换了令牌之后才回来），不退出登录。
    func isCurrent(authorization: String?) async -> Bool
    /// 凭据可能有，但现在读不到（重启后还没解锁过）。这时不发请求：不带凭据发出去会收到 401，把还登录着的人退出去。
    func isLocked() async -> Bool
}

extension AuthProvider {
    func isCurrent(authorization: String?) async -> Bool { true }
    func isLocked() async -> Bool { false }
}

extension HTTPRequest {
    var isWrite: Bool { method != .get && method != .head }
}
