import AuthenticationServices
import Synchronization
import UIKit

/// 打开登录页、等它跳回 App 的回调地址。真的是系统的登录窗口；单元测试换成假的。
@MainActor
protocol LoginBrowser: Sendable {
    func open(_ url: URL, callbackScheme: String) async throws(AppLoginError) -> URL
}

/// `ASWebAuthenticationSession`。回调的协议名不登记在 Info.plist 里：只有这个窗口里的跳转会交给 App，
/// 别的 App 或网页打不开它，也就塞不进来一个假的回调。
@MainActor
final class SystemLoginBrowser: NSObject, LoginBrowser, ASWebAuthenticationPresentationContextProviding {
    private var anchor: ASPresentationAnchor?
    /// 系统不替我们留着它，窗口关上之前要自己拿着。
    private var running: ASWebAuthenticationSession?

    func open(_ url: URL, callbackScheme: String) async throws(AppLoginError) -> URL {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let scene = scenes.first { $0.activationState == .foregroundActive } ?? scenes.first
        guard running == nil, let window = scene?.keyWindow ?? scene?.windows.first else { throw .device }
        anchor = window
        defer {
            anchor = nil
            running = nil
        }
        let result = await withCheckedContinuation { (continuation: CheckedContinuation<Result<URL, AppLoginError>, Never>) in
            let waiting = Mutex<CheckedContinuation<Result<URL, AppLoginError>, Never>?>(continuation)
            // 只回答一次：窗口打不开时，系统可能既让 `start` 返回 false，又调用这个回调。
            let answer: @Sendable (Result<URL, AppLoginError>) -> Void = { result in
                waiting.withLock { held in
                    defer { held = nil }
                    return held
                }?.resume(returning: result)
            }
            let session = ASWebAuthenticationSession(url: url, callback: .customScheme(callbackScheme)) { @Sendable url, error in
                if let url {
                    answer(.success(url))
                } else {
                    let cancelled = (error as? ASWebAuthenticationSessionError)?.code == .canceledLogin
                    answer(.failure(cancelled ? .cancelled : .device))
                }
            }
            session.presentationContextProvider = self
            session.prefersEphemeralWebBrowserSession = !AppLoginContract.sharesSafariCookies
            running = session
            if !session.start() { answer(.failure(.device)) }
        }
        return try result.get()
    }

    func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        // 窗口在 `open` 里先找好了才会开始，这里一定有。
        anchor!
    }
}
