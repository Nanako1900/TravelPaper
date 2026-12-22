import Foundation
import HTTPTypes
import OSLog
import Synchronization
import OpenAPIRuntime
import Security
import Testing
@testable import TravelPaper

/// 假的登录窗口：记下打开的地址，按测试给的办法回答。
@MainActor
final class FakeLoginBrowser: LoginBrowser {
    private(set) var opened: [URL] = []
    private let answer: (URL) -> Result<URL, AppLoginError>

    init(_ answer: @escaping (URL) -> Result<URL, AppLoginError>) { self.answer = answer }

    func open(_ url: URL, callbackScheme: String) async throws(AppLoginError) -> URL {
        opened.append(url)
        return try answer(url).get()
    }
}

/// 假的 B9，在 URLSession 里面：按「主机 + 路径」回答，记下每个请求和它的内容。每个测试用自己的主机。
final class LoginURLProtocol: URLProtocol {
    struct Seen: Sendable {
        let request: URLRequest
        let body: Data
    }

    typealias Handler = @Sendable (URLRequest, Data) -> (Int, [String: String], String)?
    static let handlers = Mutex<[String: Handler]>([:])
    static let seen = Mutex<[Seen]>([])

    static func session() -> URLSession {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [LoginURLProtocol.self]
        return URLSession(configuration: config)
    }

    static func seen(_ host: String) -> [Seen] { seen.withLock { $0.filter { $0.request.url?.host() == host } } }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        var body = request.httpBody ?? Data()
        if let stream = request.httpBodyStream {
            stream.open()
            var buffer = [UInt8](repeating: 0, count: 4096)
            while case let n = stream.read(&buffer, maxLength: buffer.count), n > 0 { body.append(contentsOf: buffer[..<n]) }
            stream.close()
        }
        let one = Seen(request: request, body: body)
        Self.seen.withLock { $0.append(one) }
        guard let url = request.url, let handler = Self.handlers.withLock({ $0[url.host() ?? ""] }),
              let (status, headers, text) = handler(request, body),
              let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: "HTTP/1.1",
                                             headerFields: headers.merging(["Content-Type": "application/json"]) { a, _ in a })
        else {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        if (300..<400).contains(status), let to = headers["Location"].flatMap(URL.init(string:)) {
            var next = request
            next.url = to
            client?.urlProtocol(self, wasRedirectedTo: next, redirectResponse: response)
        }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(text.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}

/// 一次登录要用的全部：自己的主机、自己的钥匙串、假的登录窗口、整个 App 的环境。
@MainActor
struct LoginRig {
    nonisolated static let code = "one-time-code-Zq81"
    nonisolated static let unauthenticated = #"{"error":{"code":"unauthenticated","message":"english words","details":{}}}"#

    let host = "login-\(UUID().uuidString.lowercased()).example.invalid"
    let keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
    let token = "tok-\(UUID().uuidString)"
    let server: URL
    let auth: AppSessionAuth
    let browser: FakeLoginBrowser
    let login: AppLogin
    let env: AppEnvironment
    var account: String { AppSessionAuth.account(for: server) }
    var stored: String? { keychain.get(account) }

    init(callback: @escaping (URL) -> Result<URL, AppLoginError> = { .success(LoginRig.callback($0)) }) {
        server = URL(string: "https://\(host)")!
        let session = LoginURLProtocol.session()
        auth = AppSessionAuth(serverURL: server, keychain: keychain)
        browser = FakeLoginBrowser(callback)
        login = AppLogin(serverURL: server, session: session, auth: auth, browser: browser,
                         scheme: "org.example.travelpaper", deviceName: "示例 iPhone")
        let network = NetworkState(startMonitoring: false)
        let api = APIClient(serverURL: server, auth: auth, session: session, network: network)
        let config = AppConfig(serverURL: server, devLogin: false, fixedNow: nil, resetState: false, inMemoryStore: true,
                               appLogin: true)
        env = AppEnvironment(config: config, network: network, api: api, cache: .make(inMemory: true), login: login)
        serve()
    }

    /// 平常的回答：换到 `token`，`/me` 是阿树，退出 204；没带对令牌的 401。`override` 先看。
    func serve(_ override: LoginURLProtocol.Handler? = nil) {
        let token = token
        LoginURLProtocol.handlers.withLock {
            $0[host] = { request, body in
                if let answer = override?(request, body) { return answer }
                if request.url?.path == "/auth/app-sessions" { return (201, [:], #"{"token":"\#(token)","expires_at":"x"}"#) }
                guard request.value(forHTTPHeaderField: "Authorization") == "Bearer \(token)" else {
                    return (401, [:], Self.unauthenticated)
                }
                switch request.url?.path {
                case "/api/v1/me": return (200, [:], #"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"c"}"#)
                case "/auth/logout": return (204, [:], "")
                default: return (401, [:], Self.unauthenticated)
                }
            }
        }
    }

    func requests(_ path: String) -> [LoginURLProtocol.Seen] {
        LoginURLProtocol.seen(host).filter { $0.request.url?.path == path }
    }

    nonisolated static func query(_ url: URL, _ name: String) -> String? {
        URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == name }?.value
    }

    /// 服务端跳回来的地址。`items` 换掉平常的 `code` 和 `state`。
    nonisolated static func callback(_ login: URL, base: String? = nil, _ items: [(String, String)]? = nil) -> URL {
        var url = URLComponents(string: base ?? query(login, "redirect_uri")!)!
        url.queryItems = (items ?? [("code", code), ("state", query(login, "state")!)]).map { URLQueryItem(name: $0.0, value: $0.1) }
        return url.url!
    }

    func failure() async -> AppLoginError? {
        do throws(AppLoginError) {
            try await env.session.logIn(with: login)
            return nil
        } catch { return error }
    }
}

@Suite struct PKCETests {
    /// RFC 7636 附录 B 的例子。
    @Test func matchesTheRFCExample() {
        let bytes: [UInt8] = [116, 24, 223, 180, 151, 153, 224, 37, 79, 250, 96, 125, 216, 173, 187, 186, 22, 212, 37, 77,
                              105, 214, 191, 240, 91, 88, 5, 88, 83, 132, 141, 121]
        let verifier = PKCE.base64URL(Data(bytes))
        #expect(verifier == "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
        #expect(PKCE(verifier: verifier).challenge == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM")
    }

    @Test func everyVerifierIsNewAndWellFormed() {
        let all = (0..<50).map { _ in PKCE().verifier }
        #expect(Set(all).count == 50)
        #expect(all.allSatisfy { $0.wholeMatch(of: /[A-Za-z0-9\-_]{43}/) != nil })
    }
}

@Suite(.serialized) @MainActor struct AppLoginFlowTests {
    @Test func logsInWithPKCEAndKeepsTheTokenOnlyInTheKeychain() async throws {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        #expect(rig.env.session.account?.displayName == "阿树")
        #expect(rig.stored == rig.token)

        let opened = try #require(rig.browser.opened.first)
        #expect(opened.path == "/auth/login")
        #expect(LoginRig.query(opened, "client") == "ios")
        #expect(LoginRig.query(opened, "code_challenge_method") == "S256")
        #expect(LoginRig.query(opened, "redirect_uri") == "org.example.travelpaper:/login/callback")

        let sent = try #require(rig.requests("/auth/app-sessions").first)
        let body = try #require(try JSONSerialization.jsonObject(with: sent.body) as? [String: String])
        #expect(Set(body.keys) == ["client", "code", "code_verifier", "device_name"])
        #expect(body["code"] == LoginRig.code)
        #expect(body["device_name"] == "示例 iPhone")
        // 登录页拿到的只有摘要，换的时候才给原值。
        #expect(PKCE(verifier: body["code_verifier"] ?? "").challenge == LoginRig.query(opened, "code_challenge"))
        #expect(!opened.absoluteString.contains(body["code_verifier"] ?? "-"))
        #expect(sent.request.value(forHTTPHeaderField: "Authorization") == nil)

        let me = try #require(rig.requests("/api/v1/me").last?.request)
        #expect(me.value(forHTTPHeaderField: "Authorization") == "Bearer \(rig.token)")
        #expect(me.value(forHTTPHeaderField: "Cookie") == nil)
    }

    @Test func aCallbackThatIsNotOursIsRefusedBeforeAnyExchange() async {
        typealias Items = [(String, String)]
        let bad: [(URL) -> URL] = [
            { LoginRig.callback($0, [("code", "c"), ("state", "someone-elses")]) },
            { LoginRig.callback($0, [("code", "c")]) },
            { LoginRig.callback($0, [("login_error", "access_denied")]) },
            { LoginRig.callback($0, [("state", LoginRig.query($0, "state")!)]) },
            { LoginRig.callback($0, [("code", ""), ("state", LoginRig.query($0, "state")!)]) },
            { let s = LoginRig.query($0, "state")!; return LoginRig.callback($0, [("code", "a"), ("code", "b"), ("state", s)]) },
            { let s = LoginRig.query($0, "state")!; return LoginRig.callback($0, [("code", "a"), ("state", s), ("state", "t")]) },
            { let s = LoginRig.query($0, "state")!
                return LoginRig.callback($0, [("code", "a"), ("login_error", "server_error"), ("state", s)]) },
            { LoginRig.callback($0, base: "org.example.other:/login/callback") },
            { LoginRig.callback($0, base: "org.example.travelpaper:/login/callback2") },
            { LoginRig.callback($0, base: "org.example.travelpaper://evil/login/callback") },
        ]
        for (i, make) in bad.enumerated() {
            let rig = LoginRig { .success(make($0)) }
            #expect(await rig.failure() == .badCallback, "\(i)")
            #expect(LoginURLProtocol.seen(rig.host).isEmpty, "\(i)")
            #expect(rig.stored == nil)
        }
    }

    @Test func cancellingSaysNothing() async {
        let closed = LoginRig { _ in .failure(.cancelled) }
        let denied = LoginRig { url in
            .success(LoginRig.callback(url, [("login_error", "access_denied"), ("state", LoginRig.query(url, "state")!)]))
        }
        for rig in [closed, denied] {
            let error = await rig.failure()
            #expect(error == .cancelled)
            #expect(error?.text(offline: false) == nil)
            #expect(LoginURLProtocol.seen(rig.host).isEmpty)
        }
    }

    @Test func serverErrorsUseTheWordsOfTheWeb() async {
        let words = ["server_error": Copy.loginErrorCopy.codes.server_error,
                     "temporarily_unavailable": Copy.loginErrorCopy.codes.temporarily_unavailable,
                     "authorization_failed": Copy.loginErrorCopy.codes.authorization_failed,
                     "<b>made up</b>": Copy.loginErrorCopy.other]
        for (code, expected) in words {
            let rig = LoginRig { url in
                .success(LoginRig.callback(url, [("login_error", code), ("state", LoginRig.query(url, "state")!)]))
            }
            #expect(await rig.failure()?.text(offline: false) == expected)
        }
    }

    @Test func aFailedExchangeStoresNothing() async {
        let answers: [((Int, [String: String], String)?, AppLoginError)] = [
            ((401, [:], LoginRig.unauthenticated), .exchange(.unauthenticated)),
            ((500, [:], "<html>"), .exchange(.unknown)),
            ((201, [:], "{}"), .exchange(.unknown)),
            // 令牌里夹着换行或空格：不能进请求头。
            ((201, [:], #"{"token":"a\r\nX-Evil: 1"}"#), .device),
            ((201, [:], #"{"token":""}"#), .device),
        ]
        for (answer, expected) in answers {
            let rig = LoginRig()
            rig.serve { request, _ in request.url?.path == "/auth/app-sessions" ? answer : nil }
            #expect(await rig.failure() == expected)
            #expect(rig.stored == nil)
            #expect(rig.requests("/auth/app-sessions").count == 1)
            #expect(expected.text(offline: false) == Copy.loginErrorCopy.other)
        }
        let offline = LoginRig()
        LoginURLProtocol.handlers.withLock { $0[offline.host] = nil }
        #expect(await offline.failure() == .exchange(.network))
    }

    @Test func theExchangeNeverFollowsARedirect() async {
        let rig = LoginRig()
        let elsewhere = "elsewhere-\(UUID().uuidString.lowercased()).example.invalid"
        rig.serve { request, _ in
            request.url?.path == "/auth/app-sessions" ? (307, ["Location": "https://\(elsewhere)/take"], "") : nil
        }
        #expect(await rig.failure() != nil)
        #expect(LoginURLProtocol.seen(elsewhere).isEmpty)
        #expect(rig.stored == nil)
    }

    @Test func aTokenTheServerRefusesAtOnceEndsLoggedOutWithAWord() async {
        let rig = LoginRig()
        rig.serve { request, _ in request.url?.path == "/api/v1/me" ? (401, [:], LoginRig.unauthenticated) : nil }
        #expect(await rig.failure() == .refused(.other))
        #expect(rig.env.session.state == .loggedOut)
        #expect(rig.stored == nil)
    }

    @Test func anInviteWaitingForTheLoginComesBackToTheClaimStep() async {
        let rig = LoginRig()
        let router = AppRouter()
        router.handle(.join(token: "sample"), loggedIn: false)
        router.wantsLogin = true
        #expect(await rig.failure() == nil)
        if case .loggedIn = rig.env.session.state { router.loggedIn() }
        #expect(router.place == .invite("sample", .claim))
        // 取消时还在登录页上，能返回封面。
        let cancelled = LoginRig { _ in .failure(.cancelled) }
        router.openInvite("sample", step: .cover)
        router.wantsLogin = true
        #expect(await cancelled.failure() == .cancelled)
        #expect(router.wantsLogin && router.place == .invite("sample", .cover))
    }
}

@Suite(.serialized) @MainActor struct AppSessionTests {
    @Test func signingOutRevokesOnTheServerAndForgetsHere() async throws {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        await rig.env.session.logout()
        let sent = try #require(rig.requests("/auth/logout").first?.request)
        #expect(sent.httpMethod == "POST")
        #expect(sent.value(forHTTPHeaderField: "Authorization") == "Bearer \(rig.token)")
        #expect(sent.value(forHTTPHeaderField: "X-TP-CSRF") == nil)
        #expect(rig.stored == nil)
        #expect(rig.env.session.state == .loggedOut)
        #expect(rig.env.cache.owner == nil)
    }

    @Test func signingOutWithoutANetworkStillForgetsTheToken() async {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        LoginURLProtocol.handlers.withLock { $0[rig.host] = nil }
        await rig.env.session.logout()
        #expect(rig.stored == nil)
        #expect(rig.env.session.state == .loggedOut)
    }

    @Test func manyRejectedRequestsLogOutOnceAndTheNextLoginWorks() async throws {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        var cleared = 0
        rig.env.session.onClearLocal = { cleared += 1 }
        let api = try #require(rig.env.api)
        // `/books` 一律 401（会话在服务端撤销了）。
        await withTaskGroup(of: Void.self) { group in
            for _ in 0..<5 { group.addTask { _ = try? await api.call { try await $0.listBooks().ok.body.json } } }
        }
        #expect(cleared == 1)
        #expect(rig.stored == nil)
        #expect(rig.env.session.state == .loggedOut)
        // 没有自己再打开登录窗口；人再登录一次就好。
        #expect(rig.browser.opened.count == 1)
        #expect(await rig.failure() == nil)
        #expect(rig.env.session.account?.id == "u1")
    }

    @Test func aLate401OfTheOldTokenDoesNotLogOutTheNewOne() async throws {
        let rig = LoginRig()
        #expect(await rig.auth.store("old-token"))
        let api = try #require(rig.env.api)
        let old = try #require(await api.urlRequest(for: "/api/v1/books"))
        #expect(await rig.failure() == nil)
        // 上传、下载走的路。
        await api.rejected(old)
        #expect(rig.stored == rig.token)
        #expect(rig.env.session.account != nil)
        // 生成的客户端走的路：请求发出去之后换了令牌，才回来 401。
        let auth = rig.auth
        let gate = AuthMiddleware(auth: auth)
        let request = HTTPRequest(method: .get, scheme: "https", authority: rig.host, path: "/api/v1/books")
        await #expect(throws: APIError.network) {
            _ = try await gate.intercept(request, body: nil, baseURL: rig.server, operationID: "x") { _, _, _ in
                _ = await auth.store("newer-token")
                throw APIError(status: 401, code: .unauthenticated, message: "x")
            }
        }
        #expect(rig.stored == "newer-token")
    }

    /// 上一个人的请求在换了人之后才回来：丢掉，不会写进新的人的离线缓存里。没带凭据的（邀请封面）照常用。
    @Test func aLateAnswerForTheOldAccountIsDropped() async throws {
        let rig = LoginRig()
        #expect(await rig.auth.store("old-token"))
        let auth = rig.auth
        let gate = AuthMiddleware(auth: auth)
        let request = HTTPRequest(method: .get, scheme: "https", authority: rig.host, path: "/api/v1/books")
        await #expect(throws: APIError.network) {
            _ = try await gate.intercept(request, body: nil, baseURL: rig.server, operationID: "x") { _, _, _ in
                _ = await auth.store("new-token")
                return (HTTPResponse(status: .ok), nil)
            }
        }
        await auth.invalidate()
        let (response, _) = try await gate.intercept(request, body: nil, baseURL: rig.server, operationID: "x") { _, _, _ in
            _ = await auth.store("new-token")
            return (HTTPResponse(status: .ok), nil)
        }
        #expect(response.status == .ok)
    }

    @Test func aDifferentPersonNeverSeesTheOldOfflineCopies() async {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        rig.env.cache.put(LocalCacheTests.Value(id: "b1"), for: .books)
        #expect((rig.env.cache.get(.books) as Cached<LocalCacheTests.Value>?) != nil)
        rig.serve { request, _ in
            request.url?.path == "/api/v1/me"
                ? (200, [:], #"{"id":"u2","display_name":"小禾","avatar_url":null,"csrf_token":"c"}"#) : nil
        }
        #expect(await rig.failure() == nil)
        #expect(rig.env.session.account?.id == "u2")
        #expect((rig.env.cache.get(.books) as Cached<LocalCacheTests.Value>?) == nil)
    }

    @Test func onlyTheConfiguredOriginGetsTheToken() async throws {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        let api = try #require(rig.env.api)
        func header(_ path: String) async -> String? {
            await api.urlRequest(for: path)?.value(forHTTPHeaderField: "Authorization")
        }
        #expect(await header("/api/v1/x") == "Bearer \(rig.token)")
        for other in ["http://\(rig.host)/x", "https://\(rig.host):8443/x", "https://elsewhere.example.invalid/x",
                      "//elsewhere.example.invalid/x"] {
            #expect(await header(other) == nil, "\(other)")
        }
        // 换了要连的站点：上一个站点的令牌读不到。
        let other = AppSessionAuth(serverURL: URL(string: "https://elsewhere.example.invalid")!, keychain: rig.keychain)
        #expect(await other.hasCredential() == false)
    }

    @Test func theKeychainItemStaysOnThisDevice() async throws {
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword,
                                    kSecAttrService as String: rig.keychain.service,
                                    kSecMatchLimit as String: kSecMatchLimitAll,
                                    kSecReturnAttributes as String: true]
        var out: AnyObject?
        #expect(SecItemCopyMatching(query as CFDictionary, &out) == errSecSuccess)
        let items = try #require(out as? [[String: Any]])
        #expect(items.count == 1)
        #expect(items.first?[kSecAttrAccessible as String] as? String
            == kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly as String)
        #expect(items.first?[kSecAttrSynchronizable as String] as? Bool != true)
    }

    @Test func aReinstallForgetsTheOldTokenOnce() throws {
        let rig = LoginRig()
        let folder = FileManager.default.temporaryDirectory.appending(path: "installed-\(UUID().uuidString)")
        rig.keychain.set("left-over", for: rig.account)
        AppSessionAuth.forgetAfterReinstall(serverURL: rig.server, keychain: rig.keychain, folder: folder)
        #expect(rig.stored == nil)
        rig.keychain.set("mine", for: rig.account)
        AppSessionAuth.forgetAfterReinstall(serverURL: rig.server, keychain: rig.keychain, folder: folder)
        #expect(rig.stored == "mine")
    }

    /// 走完登录、读、出错、上传、退出，令牌、授权码和 `code_verifier` 不在日志、地址、错误、离线缓存和 App 的文件里。
    @Test func secretsAreNowhereButTheHeaderAndTheKeychain() async throws {
        let started = Date()
        let rig = LoginRig()
        #expect(await rig.failure() == nil)
        let api = try #require(rig.env.api)
        rig.env.cache.put(LocalCacheTests.Value(id: "b1"), for: .books)
        let sent = try #require(rig.requests("/auth/app-sessions").first)
        let body = try #require(try JSONSerialization.jsonObject(with: sent.body) as? [String: String])
        let secrets = [rig.token, LoginRig.code, try #require(body["code_verifier"])]
        func clean(_ text: String) -> Bool { !secrets.contains { text.contains($0) } }

        // 服务端的回答里带着令牌时，登录的错误里也没有。
        let echo = LoginRig()
        let leak = rig.token
        echo.serve { request, _ in
            request.url?.path == "/auth/app-sessions"
                ? (400, [:], #"{"error":{"code":"invalid_request","message":"\#(leak)","details":{"code":"\#(LoginRig.code)"}}}"#) : nil
        }
        #expect(clean(String(reflecting: await echo.failure())))

        let rows = try rig.env.cache.containerForTests.mainContext.fetch(.init(predicate: nil, sortBy: [SortDescriptor(\CachedAnswer.key)]))
        #expect(!rows.isEmpty)
        #expect(rows.allSatisfy { clean($0.key) && clean(String(decoding: $0.data, as: UTF8.self)) })
        #expect(clean(String(describing: UserDefaults.standard.dictionaryRepresentation())))
        _ = await api.urlRequest(for: "/api/v1/x")
        await rig.env.session.logout()
        let urls = LoginURLProtocol.seen(rig.host).compactMap { $0.request.url?.absoluteString }
        #expect(!urls.isEmpty && urls.allSatisfy(clean))

        // 先写一句自己的，确认读得到这个进程的日志。
        let canary = "canary-\(UUID().uuidString)"
        Logger(subsystem: "tests", category: "login").notice("\(canary, privacy: .public)")
        let log = try OSLogStore(scope: .currentProcessIdentifier)
        let entries = Array(try log.getEntries(at: log.position(date: started)))
        #expect(entries.contains { $0.composedMessage.contains(canary) })
        #expect(entries.allSatisfy { clean($0.composedMessage) })
    }

    /// 真的后台会话把 `Authorization` 送到了服务器。
    @Test func aBackgroundUploadCarriesTheToken() async throws {
        let server = try await PutServer()
        defer { server.stop() }
        let base = try #require(URL(string: "http://127.0.0.1:\(server.url.port ?? 0)"))
        let keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
        let auth = AppSessionAuth(serverURL: base, keychain: keychain)
        #expect(await auth.store("background-token"))
        let api = APIClient(serverURL: base, auth: auth, session: .shared, network: NetworkState(startMonitoring: false))
        let transfer = BackgroundTransfer(identifier: "tests.\(UUID().uuidString)", inBackground: { false })
        defer { transfer.invalidate() }
        let file = FileManager.default.temporaryDirectory.appending(path: "x-\(UUID().uuidString)")
        try Data("x".utf8).write(to: file)
        try await api.putFile("/content", file: file, contentType: "application/octet-stream", tag: "k.content",
                              transfer: transfer)
        #expect(server.lastHead.lowercased().contains("authorization: bearer background-token"))
        #expect(!server.lastHead.lowercased().contains("x-tp-csrf"))
    }
}

@Suite struct AppLoginConfigTests {
    /// 仓库里的开关是关的；关着时发布版没有登录按钮（`canLogIn`）。
    @Test func theSwitchIsOffInTheRepository() {
        #expect(Bundle.main.object(forInfoDictionaryKey: "TPAppLogin") as? String == "NO")
        #expect(!AppConfig(serverURL: nil, devLogin: false, fixedNow: nil, resetState: false, inMemoryStore: false).canLogIn)
        let on = AppConfig.load(environment: ["TP_SERVER_URL": "http://127.0.0.1:5318", "TP_APP_LOGIN": "1"])
        #expect(on.appLogin && !on.devLogin && on.canLogIn)
        // 令牌不走明文。
        let plain = AppConfig.load(environment: ["TP_SERVER_URL": "http://travel.example.invalid", "TP_APP_LOGIN": "1"])
        #expect(!plain.appLogin)
    }

    /// 回调的协议名不登记：别的 App 打不开它，塞不进来一个假的回调。
    @Test func theCallbackSchemeIsNotRegistered() {
        #expect(Bundle.main.object(forInfoDictionaryKey: "CFBundleURLTypes") == nil)
    }

    @MainActor @Test func deviceNamesAreShortAndPlain() {
        #expect(AppLogin.cleanDeviceName("  示例\u{0}\n iPhone\u{202E} ") == "示例 iPhone")
        #expect(AppLogin.cleanDeviceName("\u{200B}") == "iPhone")
        #expect(AppLogin.cleanDeviceName(String(repeating: "长", count: 200)).count == 64)
        // 服务端按码点数（B9 的契约）：一家人的表情是一个字、好几个码点。
        #expect(AppLogin.cleanDeviceName(String(repeating: "👨‍👩‍👧‍👦", count: 64)).unicodeScalars.count == 64)
        #expect(AppLogin.cleanDeviceName("示例\u{2028}手机\u{2029}") == "示例手机")
    }
}

/// 一直不回答的服务端；取消了就停（和 URLSession 一样）。
private struct SilentTransport: ClientTransport {
    func send(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String) async throws
        -> (HTTPResponse, HTTPBody?) {
        try await Task.sleep(for: .seconds(30))
        throw URLError(.timedOut)
    }
}

@Suite @MainActor struct SessionEdgeTests {
    let server = URL(string: "https://travel.example.invalid")!

    /// 重启后还没解锁：钥匙串读不到。不发请求，也不当成退出，手机上的东西都留着。
    @Test func aLockedKeychainNeitherSendsNorSignsOut() async throws {
        var keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
        keychain.copy = { _ in (errSecInteractionNotAllowed, nil) }
        let t = FakeTransport()
        t.reply("getMe", .init(status: 401, body: LoginRig.unauthenticated))
        let api = makeAPI(t, auth: AppSessionAuth(serverURL: server, keychain: keychain))
        let cache = LocalCache.make(inMemory: true)
        let me: Me = try decodeSchema(#"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"c"}"#)
        cache.put(Account(me), for: .me)
        let env = AppEnvironment(config: AppConfig(serverURL: server, devLogin: false, fixedNow: nil, resetState: false,
                                                   inMemoryStore: true),
                                 network: NetworkState(startMonitoring: false), api: api, cache: cache)
        await env.session.refresh()
        #expect(t.requests.isEmpty)
        #expect(env.session.account?.id == "u1")
        #expect(cache.owner == "u1")
        #expect(await api.urlRequest(for: "/files/x") == nil)
        // 读得到、但没有令牌：照常问服务端，401 就是没登录。
        keychain.copy = { _ in (errSecItemNotFound, nil) }
        #expect(await !AppSessionAuth(serverURL: server, keychain: keychain).isLocked())
    }

    /// 没网时退出不用等到请求超时。
    @Test func signingOutDoesNotWaitForASilentServer() async throws {
        let auth = NoAuth()
        let api = APIClient(serverURL: server, auth: auth, session: .shared, network: NetworkState(startMonitoring: false),
                            transport: SilentTransport())
        let env = AppEnvironment(config: AppConfig(serverURL: server, devLogin: false, fixedNow: nil, resetState: false,
                                                   inMemoryStore: true),
                                 network: NetworkState(startMonitoring: false), api: api, cache: .make(inMemory: true))
        env.session.logoutWait = .milliseconds(100)
        let start = ContinuousClock.now
        await env.session.logout()
        #expect(ContinuousClock.now - start < .seconds(10))
        #expect(env.session.state == .loggedOut)
        #expect(await auth.invalidated == 1)
    }
}
