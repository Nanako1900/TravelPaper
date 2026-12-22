import Foundation

/// 正式登录里**契约还没写、由 App 这边猜的东西**，全部在这一个文件里（后端任务书 B9 还没合并，openapi.yaml 里没有）。
/// 后端的 B9 PR（还没合并）的契约对过一遍：地址、参数、字段和错误分类都一样。B9 合并后重新生成接口、逐条再对一次，再联调；别的文件不写任何地址、参数名和字段名。
///
/// 任务书和设计文档写明的：`/auth/login` 带 `client=ios`、`code_challenge`（只收 S256）和 App 的回调地址；回调带一次性
/// 授权码；用授权码加 `code_verifier` 换令牌，换的时候提供设备名；之后带 `Authorization` 头，不带 CSRF。其余都是猜的。
enum AppLoginContract {
    // 1. 发起：GET /auth/login?client=ios&code_challenge=…&code_challenge_method=S256&redirect_uri=…&state=…
    static let loginPath = "auth/login"
    /// 客户端标识（设计文档 §3 的 `client=ios`）。
    static let client = "ios"

    static func loginQuery(challenge: String, state: String, redirect: String) -> [URLQueryItem] {
        [URLQueryItem(name: "client", value: client),
         URLQueryItem(name: "code_challenge", value: challenge),
         URLQueryItem(name: "code_challenge_method", value: "S256"),
         URLQueryItem(name: "redirect_uri", value: redirect),
         URLQueryItem(name: "state", value: state)]
    }

    // 2. 回调：<应用标识>:/login/callback?code=…&state=…，失败时 ?login_error=…&state=…
    /// 回调地址用应用标识当协议名（RFC 8252 §7.1 的倒写域名），服务端登记的要和它逐字相同。
    /// 换成 https 回调要 Associated Domains 的 `webcredentials:`，也就是所有者的域名和团队（README「正式登录」）。
    static let callbackPath = "/login/callback"
    static let codeParameter = "code"
    /// 服务端原样带回 `state`。B9 任务书 v2 写了必须支持；没带回来时 App 拒绝这次登录。
    static let stateParameter = "state"
    /// 出错的分类和网页同名（openapi loginCallback 的 `login_error`）。
    static let errorParameter = "login_error"
    /// 用户在 Nanako 那边点了拒绝。网页这时什么也不带、什么也不说；App 的回调要能和成功分开，所以猜一个值。
    static let deniedError = "access_denied"

    // 3. 换取：POST /auth/app-sessions，JSON，2xx 的回答里有 `token`。
    static let exchangePath = "auth/app-sessions"

    struct ExchangeBody: Encodable {
        let client: String
        let code: String
        let codeVerifier: String
        let deviceName: String
        enum CodingKeys: String, CodingKey {
            case client, code
            case codeVerifier = "code_verifier"
            case deviceName = "device_name"
        }
    }

    struct ExchangeAnswer: Decodable {
        let token: String
    }

    /// 设备名的长度上限，按 Unicode 码点数。
    static let deviceNameLimit = 64

    // 4. 使用：`Authorization: Bearer <令牌>`。
    static let scheme = "Bearer"

    // 5. 注销自己的会话：现有的 POST /auth/logout 带 `Authorization`（`SessionStore.logout` 走生成的客户端）。
    // 6. 登录窗口不和 Safari 共用 cookie：退出后再登录会重新问是谁，能换账号；代价是每次都要在 Nanako 那边登录。
    static let sharesSafariCookies = false
}
