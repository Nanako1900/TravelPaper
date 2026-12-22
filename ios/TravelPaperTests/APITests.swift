import Foundation
import HTTPTypes
import OpenAPIRuntime
import Testing
@testable import TravelPaper

/// 手写的假传输层：按操作返回准备好的响应，记下发出的请求。不联网。
final class FakeTransport: ClientTransport, @unchecked Sendable {
    // `@unchecked`：请求在别的线程上发出，测试在主线程上看，所以每个可变的字段都由 `lock` 护着，读和写都是。
    struct Reply: Sendable {
        var status: Int
        var body: String?
        var headers: [String: String] = [:]
    }

    private struct State {
        var replies: [String: [Reply]] = [:]
        var requests: [(HTTPRequest, String?)] = []
        var failWith: URLError?
        var delay: Duration = .zero
        var respond: (@Sendable (HTTPRequest, String) -> Reply?)?
        var onRequest: (@Sendable (String) async -> Void)?
    }

    private let lock = NSLock()
    private var state = State()

    /// 发出过的请求和它的请求体，按次序。
    var requests: [(HTTPRequest, String?)] { lock.withLock { state.requests } }
    var failWith: URLError? {
        get { lock.withLock { state.failWith } }
        set { lock.withLock { state.failWith = newValue } }
    }
    /// 每个回答前等这么久，取消了也照样等（像一个慢的、不理会取消的请求）。
    var delay: Duration {
        get { lock.withLock { state.delay } }
        set { lock.withLock { state.delay = newValue } }
    }
    /// 按请求回答（排好的回答用完之后，或者没有为这个操作排回答时）：像一个有状态的服务端。
    var respond: (@Sendable (HTTPRequest, String) -> Reply?)? {
        get { lock.withLock { state.respond } }
        set { lock.withLock { state.respond = newValue } }
    }
    /// 请求记下之后、回答之前：测试在这里看这一刻手机上存着什么，或者让请求停在半路上（`Gate`）。
    var onRequest: (@Sendable (String) async -> Void)? {
        get { lock.withLock { state.onRequest } }
        set { lock.withLock { state.onRequest = newValue } }
    }

    func reply(_ operationID: String, _ reply: Reply) {
        lock.withLock { state.replies[operationID, default: []].append(reply) }
    }

    func send(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String) async throws
        -> (HTTPResponse, HTTPBody?) {
        var text: String?
        if let body { text = try await String(collecting: body, upTo: 1 << 20) }
        let (error, queued): (URLError?, Reply?) = lock.withLock {
            state.requests.append((request, text))
            if let failWith = state.failWith { return (failWith, nil) }
            let r = state.replies[operationID]?.first
            if r != nil { state.replies[operationID]?.removeFirst() }
            return (nil, r)
        }
        // 在锁外面叫：它自己可能也要看 `requests`。
        let next = error == nil ? queued ?? respond?(request, operationID) : nil
        await onRequest?(operationID)
        let wait = delay
        if wait > .zero {
            await Task.detached { try? await Task.sleep(for: wait) }.value
        }
        if let error { throw error }
        let reply = next ?? Reply(status: 500, body: #"{"error":{"code":"internal","message":"x","details":{}}}"#)
        var response = HTTPResponse(status: .init(code: reply.status))
        response.headerFields[.contentType] = "application/json"
        for (k, v) in reply.headers { response.headerFields[HTTPField.Name(k)!] = v }
        return (response, reply.body.map { HTTPBody($0) })
    }
}

/// 什么凭据也不加的鉴权层。
actor NoAuth: AuthProvider {
    private(set) var invalidated = 0
    func authorize(_ request: inout HTTPRequest) async {}
    func observe(_ response: HTTPResponse, for request: HTTPRequest) async {}
    func hasCredential() async -> Bool { true }
    func invalidate() async { invalidated += 1 }
}

@MainActor
func makeAPI(_ transport: FakeTransport, auth: any AuthProvider = NoAuth()) -> APIClient {
    APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: auth, session: .shared,
              network: NetworkState(startMonitoring: false), transport: transport)
}

@Suite @MainActor struct APIClientTests {
    @Test func nonSuccessBecomesAPIError() async throws {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"version conflict","details":{"current":{"version":4}}}}"#,
                               headers: ["X-Request-ID": "req-1"]))
        let api = makeAPI(t)
        do {
            _ = try await api.call { try await $0.getMe().ok.body.json }
            Issue.record("expected an error")
        } catch {
            #expect(error.code == .versionConflict)
            #expect(error.status == 409)
            #expect(error.requestID == "req-1")
            let current = try #require(error.current)
            #expect(String(decoding: current, as: UTF8.self).contains("4"))
        }
    }

    @Test func unauthenticatedClearsCredentials() async {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 401, body: #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#))
        let auth = NoAuth()
        let api = makeAPI(t, auth: auth)
        await #expect(throws: APIError.self) { _ = try await api.call { try await $0.getMe().ok.body.json } }
        #expect(await auth.invalidated == 1)
    }

    @Test func networkFailureIsNetworkAndMarksOffline() async {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let api = makeAPI(t)
        do {
            _ = try await api.call { try await $0.getMe().ok.body.json }
        } catch {
            #expect(error.code == .network)
        }
        #expect(api.network.isOnline == false)
    }

    @Test func decodesMeWithNullAvatar() async throws {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: #"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"tok"}"#))
        let me = try await makeAPI(t).call { try await $0.getMe().ok.body.json }
        #expect(me.displayName == "阿树")
        #expect(me.avatarUrl == nil)
    }

    @Test func toleratesUnknownFields() async throws {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: #"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"t","new_field":1}"#))
        _ = try await makeAPI(t).call { try await $0.getMe().ok.body.json }
    }

    @Test func timestampsWithAndWithoutFraction() throws {
        let c = FlexibleISO8601()
        let a = try c.decode("2026-12-01T01:00:00Z")
        let b = try c.decode("2026-12-01T01:00:00.000Z")
        #expect(a == b)
    }
}

@Suite struct APIErrorTests {
    @Test func parsesEnvelope() {
        let e = APIError.parse(status: 422, body: Data(#"{"error":{"code":"rule_violation","message":"m","details":{"rule":"split_total"}}}"#.utf8))
        #expect(e.code == .ruleViolation)
        #expect(e.rule == "split_total")
    }

    @Test func unknownCodeAndJunkBecomeUnknown() {
        #expect(APIError.parse(status: 418, body: Data(#"{"error":{"code":"teapot"}}"#.utf8)).code == .unknown)
        #expect(APIError.parse(status: 502, body: Data("<html>".utf8)).code == .unknown)
        #expect(APIError.parse(status: 500, body: nil).code == .unknown)
        // 服务端不能借 `network` 冒充客户端的码
        #expect(APIError.parse(status: 500, body: Data(#"{"error":{"code":"network"}}"#.utf8)).code == .unknown)
    }

    @Test func everyCodeHasChinese() {
        for code in APIErrorCode.allCases {
            let text = ErrorText.text(for: APIError(status: 400, code: code, message: "english"))
            #expect(!text.isEmpty, "\(code)")
            #expect(text != "english")
        }
    }

    @Test func ruleViolationSaysWhichRule() {
        let e = APIError(status: 422, code: .ruleViolation, message: "",
                         details: Data(#"{"rule":"payers_total"}"#.utf8))
        #expect(ErrorText.text(for: e) == "各人付的钱加起来要等于总额。")
        let unknownRule = APIError(status: 422, code: .ruleViolation, message: "",
                                   details: Data(#"{"rule":"new_rule"}"#.utf8))
        #expect(ErrorText.text(for: unknownRule) == Copy.errorMessages["rule_violation"])
    }

    @Test func offlineNetworkSaysNeedsNetwork() {
        #expect(ErrorText.text(for: APIError.network, offline: true) == Copy.offline.needsNetwork)
        #expect(ErrorText.text(for: APIError.network) == Copy.errorMessages["network"])
    }

    @Test func noAccess() {
        #expect(APIError(status: 404, code: .notFound, message: "").isNoAccess)
        #expect(APIError(status: 403, code: .forbidden, message: "").isNoAccess)
        #expect(!APIError(status: 409, code: .bookArchived, message: "").isNoAccess)
    }
}

@Suite struct DevSessionAuthTests {
    @Test func readsSessionCookie() {
        #expect(DevSessionAuth.sessionValue(fromSetCookie: "tp_session=abc.def; Path=/; HttpOnly; Secure") == "abc.def")
        #expect(DevSessionAuth.sessionValue(fromSetCookie: "tp_session=; Path=/; Max-Age=0") == "")
        #expect(DevSessionAuth.sessionValue(fromSetCookie: "other=1; Path=/") == nil)
    }

    @Test func keepsCookieInKeychainAndAddsHeaders() async throws {
        let keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
        let auth = DevSessionAuth(serverURL: URL(string: "http://127.0.0.1:9")!, session: .shared, keychain: keychain)
        var login = HTTPRequest(method: .post, scheme: "http", authority: "127.0.0.1", path: "/auth/dev-login")
        var response = HTTPResponse(status: .noContent)
        response.headerFields[.setCookie] = "tp_session=s3cret; Path=/; HttpOnly"
        await auth.observe(response, for: login)
        #expect(keychain.get("dev-session-cookie") == "s3cret")
        await auth.authorize(&login)
        #expect(login.headerFields[.cookie] == "tp_session=s3cret")
        await auth.invalidate()
        #expect(keychain.get("dev-session-cookie") == nil)
    }
}

@Suite @MainActor struct SessionTests {
    static let me = #"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"tok"}"#
    static let unauthenticated = #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#

    @Test func anyRequestAnswering401LogsOutAndClearsTheCache() async {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: Self.me))
        t.reply("listBooks", .init(status: 401, body: Self.unauthenticated))
        let api = makeAPI(t)
        let cache = LocalCache.make(inMemory: true)
        let session = SessionStore(api: api, cache: cache, vouchers: .make(inMemory: true))
        await session.refresh()
        #expect(session.account?.displayName == "阿树")
        cache.put(LocalCacheTests.Value(id: "b1"), for: .books)
        _ = try? await api.call { try await $0.listBooks().ok.body.json }
        #expect(session.state == .loggedOut)
        #expect((cache.get(.books) as Cached<LocalCacheTests.Value>?) == nil)
    }

    @Test func serverTroubleAtLaunchKeepsTheSavedAccount() async {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: Self.me))
        t.reply("getMe", .init(status: 429, body: #"{"error":{"code":"rate_limited","message":"x","details":{}}}"#))
        let cache = LocalCache.make(inMemory: true)
        let session = SessionStore(api: makeAPI(t), cache: cache, vouchers: .make(inMemory: true))
        await session.refresh()
        await session.refresh()
        #expect(session.account?.displayName == "阿树")
        #expect(session.lastError?.code == .rateLimited)
    }

    @Test func noSavedAccountAndNoAnswerIsUnreachable() async {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let session = SessionStore(api: makeAPI(t), cache: LocalCache.make(inMemory: true), vouchers: .make(inMemory: true))
        await session.refresh()
        #expect(session.state == .unreachable)
    }
}

@Suite struct AppConfigTests {
    @Test func devLoginOnlyForLocalHosts() {
        let yes = ["http://127.0.0.1:8080", "http://localhost:5318", "http://mac.local:8080", "http://192.168.1.20:8080",
                   "http://10.0.0.2", "http://172.20.1.1", "http://app.localhost"]
        let no = ["https://travel.example.invalid", "http://172.32.0.1", "http://8.8.8.8", "http://192.168.1.20.example.com"]
        for s in yes { #expect(AppConfig.isDevHost(URL(string: s)!), "\(s)") }
        for s in no { #expect(!AppConfig.isDevHost(URL(string: s)!), "\(s)") }
    }
}
