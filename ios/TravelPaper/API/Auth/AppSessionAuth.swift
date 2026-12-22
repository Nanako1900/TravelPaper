import Foundation
import HTTPTypes

/// 正式登录之后的凭据（设计文档 §3，后端 B9 的 App 会话）：每个请求带 `Authorization`，不带 cookie 和 `X-TP-CSRF`。
/// 令牌只在钥匙串里（只在这台设备上，不进备份），由 `AppLogin` 换来后存进来。
actor AppSessionAuth: AuthProvider {
    private let keychain: Keychain
    private let account: String
    /// 从钥匙串读过一次的令牌（后台上传、图片每个请求都要用）。
    private var token: String?

    init(serverURL: URL, keychain: Keychain = Keychain()) {
        self.keychain = keychain
        account = Self.account(for: serverURL)
    }

    /// 令牌按站点存：换了要连的站点，上一个站点的令牌不会发给新的站点。
    static func account(for serverURL: URL) -> String {
        "app-session:\(serverURL.scheme ?? "")://\(serverURL.host() ?? ""):\(serverURL.port.map(String.init) ?? "")"
    }

    func authorize(_ request: inout HTTPRequest) async {
        request.headerFields[.cookie] = nil
        request.headerFields[HTTPField.Name("X-TP-CSRF")!] = nil
        request.headerFields[.authorization] = current().map(Self.header)
    }

    func observe(_ response: HTTPResponse, for request: HTTPRequest) async {}

    func hasCredential() async -> Bool { current() != nil }

    func isLocked() async -> Bool { token == nil && keychain.isLocked(account) }

    /// 退出，或者服务端不认了。读不到令牌时不碰钥匙串：重启后第一次解锁之前读不到，但令牌还在、还有效。
    func invalidate() async {
        guard current() != nil else { return }
        keychain.remove(account)
        token = nil
    }

    /// 一个 401 说的是不是现在这个令牌。换了令牌之后才回来的旧请求，不能把新登录的人退出去。
    func isCurrent(_ sent: HTTPFields) async -> Bool {
        sent[.authorization] == current().map(Self.header)
    }

    /// 存下换来的令牌。钥匙串不收时返回 false，也不留在内存里（不会有「这次能用、下次又没登录」）。
    func store(_ new: String) -> Bool {
        guard Self.isToken(new), keychain.set(new, for: account) else { return false }
        token = new
        return true
    }

    /// 能放进请求头的令牌（RFC 6750 的 b64token），不会带进换行、空格或别的头。
    static func isToken(_ s: String) -> Bool {
        s.count <= 4096 && s.wholeMatch(of: /[A-Za-z0-9\-._~+\/]+=*/) != nil
    }

    private static func header(_ token: String) -> String { "\(AppLoginContract.scheme) \(token)" }

    private func current() -> String? {
        if token == nil { token = keychain.get(account) }
        return token
    }

    /// 钥匙串在删掉 App 之后还在：重装后第一次打开时先清掉，不会一打开就是上一个人。
    /// 认「第一次」靠一个空的标记文件（只看它在不在，没解锁时也看得到）；写不下标记就什么也不清。
    static func forgetAfterReinstall(serverURL: URL, keychain: Keychain,
                                     folder: URL = .applicationSupportDirectory) {
        let marker = folder.appending(path: "installed")
        guard !FileManager.default.fileExists(atPath: marker.path) else { return }
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        guard (try? Data().write(to: marker, options: .noFileProtection)) != nil else { return }
        keychain.remove(account(for: serverURL))
    }
}
