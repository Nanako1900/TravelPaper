import Foundation
import UIKit

/// 登录没成的几种情况。不带任何地址、授权码或服务端的原话，打印出来也不会泄露。
enum AppLoginError: Error, Equatable {
    /// 人自己关掉了登录窗口，或者在 Nanako 那边点了拒绝：什么也不说（和网页一样）。
    case cancelled
    /// 服务端说没登录成（和网页一样的三种，不认识的是 `other`）。
    case refused(Reason)
    /// 回来的地址不是这次登录的（`state` 不对、缺参数、参数重复）。
    case badCallback
    /// 登录窗口打不开，或者令牌存不进钥匙串。
    case device
    /// 换令牌时没连上，或者服务端拒绝了。
    case exchange(APIErrorCode)

    enum Reason: String, Equatable {
        case serverError = "server_error"
        case temporarilyUnavailable = "temporarily_unavailable"
        case authorizationFailed = "authorization_failed"
        case other
    }

    /// 界面上说的一句（网页 copy/loginError.ts）；`nil` 是不用说。
    func text(offline: Bool) -> String? {
        switch self {
        case .cancelled: nil
        case .refused(.other), .badCallback, .device: Copy.loginErrorCopy.other
        case .refused(let reason): Copy.loginErrorCopy.codes[reason.rawValue]
        case .exchange(let code):
            switch code {
            case .network, .rateLimited, .unavailable:
                ErrorText.text(for: APIError(status: 0, code: code, message: ""), offline: offline)
            default: Copy.loginErrorCopy.other
            }
        }
    }
}

/// 正式登录（设计文档 §3）：PKCE 和 `state` → 系统的登录窗口 → 回调里的一次性授权码 → 换成 App 会话的令牌，存进钥匙串。
/// 猜的地址和字段都在 `AppLoginContract`。中间的值（`state`、`code_verifier`、授权码）只在这一次调用的内存里。
@MainActor
final class AppLogin {
    let auth: AppSessionAuth
    private let serverURL: URL
    private let session: URLSession
    private let browser: any LoginBrowser
    private let scheme: String
    private let deviceName: String

    init(serverURL: URL, session: URLSession, auth: AppSessionAuth, browser: any LoginBrowser = SystemLoginBrowser(),
         scheme: String = Bundle.main.bundleIdentifier ?? "", deviceName: String? = nil) {
        self.serverURL = serverURL
        self.session = session
        self.auth = auth
        self.browser = browser
        self.scheme = scheme
        self.deviceName = Self.cleanDeviceName(deviceName ?? UIDevice.current.name)
    }

    /// 服务端要登记的回调地址，逐字比对。
    var redirect: String { "\(scheme):\(AppLoginContract.callbackPath)" }

    func run() async throws(AppLoginError) {
        let pkce = PKCE()
        let state = PKCE.random()
        let url = serverURL.appending(path: AppLoginContract.loginPath)
            .appending(queryItems: AppLoginContract.loginQuery(challenge: pkce.challenge, state: state, redirect: redirect))
        let callback = try await browser.open(url, callbackScheme: scheme)
        let code = try code(from: callback, state: state)
        let token = try await exchange(code: code, verifier: pkce.verifier)
        guard await auth.store(token) else { throw .device }
    }

    /// 从回调里取授权码。先认地址和 `state`，再看是成功还是出错：不是这次登录的回调一概不理。
    private func code(from callback: URL, state: String) throws(AppLoginError) -> String {
        guard let parts = URLComponents(url: callback, resolvingAgainstBaseURL: false),
              parts.scheme?.lowercased() == scheme.lowercased(), (parts.host ?? "").isEmpty,
              parts.path == AppLoginContract.callbackPath else { throw .badCallback }
        let items = parts.queryItems ?? []
        func values(_ name: String) -> [String] { items.filter { $0.name == name }.map { $0.value ?? "" } }
        guard values(AppLoginContract.stateParameter) == [state] else { throw .badCallback }
        let codes = values(AppLoginContract.codeParameter)
        let errors = values(AppLoginContract.errorParameter)
        if let error = errors.first {
            guard errors.count == 1, codes.isEmpty else { throw .badCallback }
            throw error == AppLoginContract.deniedError ? .cancelled : .refused(.init(rawValue: error) ?? .other)
        }
        guard codes.count == 1, let code = codes.first, !code.isEmpty else { throw .badCallback }
        return code
    }

    /// 授权码加 `code_verifier` 换令牌。只发一次（授权码只能用一次），不跟随跳转，服务端的原话丢掉。
    private func exchange(code: String, verifier: String) async throws(AppLoginError) -> String {
        var request = URLRequest(url: serverURL.appending(path: AppLoginContract.exchangePath))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        let body = AppLoginContract.ExchangeBody(client: AppLoginContract.client, code: code, codeVerifier: verifier,
                                                 deviceName: deviceName)
        request.httpBody = try? JSONEncoder().encode(body)
        guard let (data, response) = try? await session.data(for: request, delegate: NoRedirects()),
              let status = (response as? HTTPURLResponse)?.statusCode else { throw .exchange(.network) }
        guard (200..<300).contains(status) else { throw .exchange(APIError.parse(status: status, body: data).code) }
        guard let answer = try? JSONDecoder().decode(AppLoginContract.ExchangeAnswer.self, from: data)
        else { throw .exchange(.unknown) }
        return answer.token
    }

    /// 设备名：去掉控制、格式、行和段的分隔符，最多 64 个 Unicode 码点（服务端按码点数，一个表情可能就占好几个）。
    /// iOS 16 起系统只给「iPhone」这样的通用名字，不带人名。
    static func cleanDeviceName(_ name: String) -> String {
        let dropped: Set<Unicode.GeneralCategory> = [.control, .format, .lineSeparator, .paragraphSeparator]
        let kept = name.unicodeScalars.filter {
            !$0.properties.isDefaultIgnorableCodePoint && !dropped.contains($0.properties.generalCategory)
        }
        let plain = String(String.UnicodeScalarView(kept)).trimmingCharacters(in: .whitespacesAndNewlines)
        let short = String(String.UnicodeScalarView(plain.unicodeScalars.prefix(AppLoginContract.deviceNameLimit)))
            .trimmingCharacters(in: .whitespacesAndNewlines)
        return short.isEmpty ? "iPhone" : short
    }
}

/// 换令牌的请求不跟随跳转：307 会把授权码和 `code_verifier` 原样再发到别处。
private final class NoRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? { nil }
}

extension SessionStore {
    /// 用 Nanako 登录，再读一次「我是谁」。登录成功后换了人的清理和开发登录走同一条路（`refresh`）。
    func logIn(with login: AppLogin) async throws(AppLoginError) {
        try await login.run()
        await refresh()
        // 刚换来的令牌就不认：回到登录页，说没登录成。
        if state == .loggedOut { throw .refused(.other) }
    }
}
