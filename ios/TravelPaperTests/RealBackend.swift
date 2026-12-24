import CryptoKit
import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 用真的后端走一遍（iOS 03「合并之前」）。只有环境里有 `TP_REAL_URL` 时才跑，由 `scripts/real-backend.sh` 起后端、
/// 填地址；平常的单元测试和 CI 不受影响。各组一个接一个跑：规则和记录在同一个代理上。
@Suite(.serialized, .enabled(if: RealBackend.url != nil)) @MainActor
struct RealBackendTests {}

/// 脚本起的后端，前面是 `Tools/RealBackend/proxy.mjs`。
enum RealBackend {
    static let url = ProcessInfo.processInfo.environment["TP_REAL_URL"].flatMap(URL.init(string:))

    struct Seen: Decodable {
        let method: String
        let path: String
        let status: Int
        let mode: String
    }

    enum Trouble: String {
        /// 服务端收到了、做完了，答案没送回来。
        case lose
        /// 根本没送到。
        case refuse
    }

    private static func control(_ method: String, _ path: String, _ body: [String: Any]? = nil) async throws -> Data {
        var r = URLRequest(url: try #require(url).appending(path: "__proxy\(path)"))
        r.httpMethod = method
        r.httpBody = try body.map { try JSONSerialization.data(withJSONObject: $0) }
        return try await URLSession.shared.data(for: r).0
    }

    /// 接下来 `times` 次符合的请求出这个问题。
    static func next(_ trouble: Trouble, _ method: String, _ path: String, times: Int = 1) async throws {
        _ = try await control("POST", "/rules", ["method": method, "path": path, "mode": trouble.rawValue, "times": times])
    }

    static func reset() async throws { _ = try await control("DELETE", "") }

    static func seen(_ method: String, _ path: String) async throws -> [Seen] {
        try JSONDecoder().decode([Seen].self, from: try await control("GET", "/log"))
            .filter { $0.method == method && $0.path.range(of: path, options: .regularExpression) != nil }
    }
}

/// 一台手机：自己的钥匙串和磁盘，`env` 是 App 里真的那一整套对象。`relaunch` 像关掉重开。
@MainActor
final class RealPhone {
    let name: String
    private let root: URL
    private let keychain: Keychain
    private let background: Bool
    private(set) var env: AppEnvironment

    init(_ name: String, background: Bool = false) throws {
        self.name = name
        self.background = background
        root = FileManager.default.temporaryDirectory.appending(path: "real-\(UUID().uuidString)")
        keychain = Keychain(service: "org.travelpaper.real.\(UUID().uuidString)")
        env = try Self.make(root, keychain, background: background)
    }

    private static func make(_ root: URL, _ keychain: Keychain, background: Bool) throws -> AppEnvironment {
        let url = try #require(RealBackend.url)
        let config = AppConfig(serverURL: url, devLogin: true, fixedNow: nil, resetState: false, inMemoryStore: true)
        let network = NetworkState(startMonitoring: false), session = APIClient.makeSession()
        let api = APIClient(serverURL: url, auth: DevSessionAuth(serverURL: url, session: session, keychain: keychain),
                            session: session, network: network)
        let id = "org.travelpaper.real.\(root.lastPathComponent)"
        return AppEnvironment(config: config, network: network, api: api, cache: LocalCache.make(inMemory: true),
                              outbox: OutboxStore(root: root.appending(path: "outbox")),
                              uploads: UploadStore(root: root.appending(path: "uploads")),
                              attachments: AttachmentStore(root: root.appending(path: "attachments")),
                              transfer: background ? BackgroundTransfer(identifier: id) : nil)
    }

    static func signedIn(_ name: String, background: Bool = false) async throws -> RealPhone {
        let phone = try RealPhone(name, background: background)
        try await phone.signIn()
        return phone
    }

    /// 登录，再做 `RootView` 看到登录了会做的事。
    func signIn(as other: String? = nil) async throws {
        try await env.session.devLogin(name: other ?? name)
        try #require(env.session.account?.displayName == other ?? name)
        env.wakeUploads()
        await env.outbox.run(force: true)
    }

    func relaunch() async throws {
        env = try Self.make(root, keychain, background: background)
        await env.session.refresh()
    }

    var api: APIClient { env.api! }

    /// 网络断了、回来了（系统的路径监视说的）。
    func offline(_ off: Bool) async {
        env.network.setSystemOffline(off)
        guard !off else { return }
        env.wakeUploads()
        await env.outbox.run(force: true)
    }

    struct Answer {
        let status: Int
        let json: JSONValue
        let changeSet: String?

        subscript(key: String) -> JSONValue { json[key] }
        var id: String { json["id"].text ?? "" }
        var version: Int { json["version"].int ?? 0 }
    }

    /// 不经过 App 的页面直接调一个接口（另一台设备做的事、去服务端数一数）。
    @discardableResult
    func call(_ method: HTTPRequest.Method, _ path: String, _ body: [String: JSONValue]? = nil, version: Int? = nil,
              expect: Range<Int>? = 200..<300, sourceLocation: SourceLocation = #_sourceLocation) async throws -> Answer {
        var r = try #require(await api.urlRequest(for: "/api/v1\(path)", method: method))
        if let body {
            r.httpBody = JSONValue.data(body)
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        if let version { r.setValue(APIClient.ifMatch(version), forHTTPHeaderField: "If-Match") }
        let (data, response) = try await api.session.data(for: r)
        let http = try #require(response as? HTTPURLResponse)
        if let expect, !expect.contains(http.statusCode) {
            Issue.record("\(method) \(path): \(http.statusCode) \(String(decoding: data, as: UTF8.self))",
                         sourceLocation: sourceLocation)
        }
        return Answer(status: http.statusCode, json: (try? JSONDecoder().decode(JSONValue.self, from: data)) ?? .null,
                      changeSet: http.value(forHTTPHeaderField: "X-Change-Set"))
    }

    func list(_ path: String) async throws -> [JSONValue] { try await call(.get, path)["items"].array }

    /// 按提示里的「撤回」，等它说完，返回它说的话。
    @discardableResult
    func undo(sourceLocation: SourceLocation = #_sourceLocation) async -> String? {
        guard let undo = env.toasts.current?.undo else {
            Issue.record("没有「撤回」：\(env.toasts.current?.message ?? "没有提示")", sourceLocation: sourceLocation)
            return nil
        }
        await undo()
        return env.toasts.current?.message
    }
}

extension JSONValue {
    subscript(key: String) -> JSONValue {
        if case .object(let o) = self { return o[key] ?? .null }
        return .null
    }
    var array: [JSONValue] { if case .array(let a) = self { a } else { [] } }
    var text: String? { if case .string(let s) = self { s } else { nil } }
    var int: Int? { if case .int(let i) = self { i } else { nil } }
    var flag: Bool? { if case .bool(let b) = self { b } else { nil } }
}

/// 一本新的书：阿树开的，小禾用邀请链接认领了自己的名字，团团还没认领。
@MainActor
struct RealTrip {
    let me: RealPhone
    let friend: RealPhone
    let id: String
    let store: BookStore
    let theirs: BookStore

    static let days = ["2026-12-10", "2026-12-11", "2026-12-12"]
    var path: String { "/books/\(id)" }
    var meID: String { store.book?.me ?? "" }
    var friendID: String { theirs.book?.me ?? "" }
    var activeIDs: [String] { store.members.filter { $0.status == .active }.map(\.id) }

    /// `phones`：已经登录着的两台（阿树、小禾）。开发登录有限额，一组里开好几本书时共用。
    static func make(_ title: String = "示例之旅", background: Bool = false,
                     phones: (me: RealPhone, friend: RealPhone)? = nil) async throws -> RealTrip {
        try await RealBackend.reset()
        let me: RealPhone, friend: RealPhone
        if let phones {
            (me, friend) = phones
        } else {
            me = try await RealPhone.signedIn("阿树", background: background)
            friend = try await RealPhone.signedIn("小禾")
        }
        let book = try await me.call(.post, "/books", [
            "title": .string(title), "start_date": .string(days[0]), "end_date": .string(days[2]),
            "timezone": .string("Asia/Tokyo"), "local_currency": .string("JPY"), "settle_currency": .string("CNY"),
            "member_names": .array([.string("小禾"), .string("团团")]),
        ])
        let token = try await inviteToken(me, book.id)
        let invite = InviteStore(token: token, env: friend.env)
        await invite.cover.load()
        let name = try #require(invite.cover.value?.unclaimed.first { $0.name == "小禾" })
        try #require(await invite.accept(name) == .joined(book.id))
        let store = BookStore(bookID: book.id, env: me.env), theirs = BookStore(bookID: book.id, env: friend.env)
        await store.overview.load()
        await theirs.overview.load()
        for day in days {
            await store.itinerary.day(day).load()
            await theirs.itinerary.day(day).load()
        }
        try #require(store.book != nil && theirs.book != nil)
        return RealTrip(me: me, friend: friend, id: book.id, store: store, theirs: theirs)
    }

    private static var shared: (me: RealPhone, friend: RealPhone)?

    /// 阿树和小禾各一台登录着的手机，不换人、不断网的几组共用（开发登录有限额）。
    static func pair() async throws -> (me: RealPhone, friend: RealPhone) {
        if let shared { return shared }
        let made = (me: try await RealPhone.signedIn("阿树"), friend: try await RealPhone.signedIn("小禾"))
        shared = made
        return made
    }

    static func inviteToken(_ phone: RealPhone, _ book: String) async throws -> String {
        let url = try await phone.call(.put, "/books/\(book)/invite", ["enabled": .bool(true)])["url"].text
        return try #require(url.flatMap { URL(string: $0)?.lastPathComponent })
    }

    /// 我加一项（走编辑面板的那条路）。
    func item(_ title: String, _ change: (inout ItemFormValues) -> Void = { _ in }) async throws -> Item {
        var v = ItemForm.values(nil, activeIDs: activeIDs)
        v.title = title
        change(&v)
        try #require(ItemForm.validate(v).isEmpty)
        return try #require(await store.edits.add(ItemForm.createBody(v, activeIDs: activeIDs, date: Self.days[0]),
                                                  date: Self.days[0], env: me.env))
    }

    /// 我打开这一项的编辑面板。
    func editor(_ item: Item) -> ItemEditorModel {
        ItemEditorModel(item: item, date: item.date, activeIDs: activeIDs, book: store.book, edits: store.edits)
    }

    /// 服务端现在的这一项。
    func server(_ item: Item) async throws -> Item { try await theirs.itinerary.item(item.id) }

    func expense(_ amount: String, _ description: String,
                 _ change: (inout ExpenseForm.Values) -> Void = { _ in }) throws -> ExpenseSheetModel {
        let model = ExpenseSheetModel(request: .create(ExpensePrefill()), book: try #require(store.book),
                                      members: store.members, today: Self.days[0], seen: store.ledger.listedExpenses)
        model.values.amount = amount
        model.values.description = description
        model.values.category = "food"
        change(&model.values)
        return model
    }

    /// 服务端现在的账（我看得到的）。
    func expenses() async throws -> [JSONValue] { try await me.list("\(path)/expenses?limit=100") }
}

/// 等真的服务端：最多 20 秒。
@MainActor
func eventuallyReal(_ what: String = "", sourceLocation: SourceLocation = #_sourceLocation, _ condition: () -> Bool) async {
    for _ in 0..<400 where !condition() { try? await Task.sleep(for: .milliseconds(50)) }
    if !condition() { Issue.record("等不到：\(what)", sourceLocation: sourceLocation) }
}

/// 这个人的 AI（本机后端上走一遍 OAuth：登记、同意、换令牌），改动先等他确认。
struct RealAI {
    let token: String

    @MainActor
    static func connect(_ phone: RealPhone, book: String) async throws -> RealAI {
        let base = try #require(RealBackend.url), session = phone.api.session, back = "http://127.0.0.1:9/callback"
        var r = URLRequest(url: base.appending(path: "oauth/register"))
        r.httpMethod = "POST"
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.httpBody = JSONValue.data(["client_name": .string("示例 AI"), "redirect_uris": .array([.string(back)]),
                                     "token_endpoint_auth_method": .string("none")])
        let client = try #require(try await json(r, session)["client_id"].text)
        let verifier = String(repeating: "a", count: 64)
        let challenge = Data(SHA256.hash(data: Data(verifier.utf8))).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
        let resource = "\(base.absoluteString)/mcp"
        var page = try #require(await phone.api.urlRequest(for: "/oauth/authorize", query: [
            .init(name: "client_id", value: client), .init(name: "redirect_uri", value: back),
            .init(name: "response_type", value: "code"), .init(name: "resource", value: resource),
            .init(name: "scope", value: "mcp"), .init(name: "code_challenge", value: challenge),
            .init(name: "code_challenge_method", value: "S256"), .init(name: "state", value: "s"),
        ]))
        page.setValue("text/html", forHTTPHeaderField: "Accept")
        let html = String(decoding: try await session.data(for: page).0, as: UTF8.self)
        let id = try #require(html.firstMatch(of: #/name="request_id" value="([^"]+)"/#)).1
        var consent = try #require(await phone.api.urlRequest(for: "/oauth/authorize", method: .post))
        form(&consent, ["request_id": String(id), "book_ids": book, "access": "write", "hold_changes": "true", "decision": "allow"])
        let to = try #require(try await json(consent, session)["redirect_to"].text.flatMap { URLComponents(string: $0) })
        let code = try #require(to.queryItems?.first { $0.name == "code" }?.value)
        var exchange = URLRequest(url: base.appending(path: "oauth/token"))
        exchange.httpMethod = "POST"
        form(&exchange, ["grant_type": "authorization_code", "client_id": client, "code": code, "redirect_uri": back,
                         "code_verifier": verifier, "resource": resource])
        return RealAI(token: try #require(try await json(exchange, session)["access_token"].text))
    }

    private static func form(_ r: inout URLRequest, _ fields: [String: String]) {
        var c = URLComponents()
        c.queryItems = fields.map { URLQueryItem(name: $0.key, value: $0.value) }
        r.httpBody = Data((c.percentEncodedQuery ?? "").replacingOccurrences(of: "+", with: "%2B").utf8)
        r.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
    }

    private static func json(_ r: URLRequest, _ session: URLSession) async throws -> JSONValue {
        let (data, response) = try await session.data(for: r)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        try #require((200..<300).contains(status), "\(r.url?.path() ?? "") \(status) \(String(decoding: data, as: UTF8.self))")
        return try JSONDecoder().decode(JSONValue.self, from: data)
    }

    /// 加一项，返回状态码（202：先等本人确认）。
    func add(_ title: String, to book: String, date: String) async throws -> Int {
        var r = URLRequest(url: try #require(RealBackend.url).appending(path: "api/v1/books/\(book)/items"))
        r.httpMethod = "POST"
        r.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.httpBody = JSONValue.data(["title": .string(title), "date": .string(date)])
        return (try await URLSession.shared.data(for: r).1 as? HTTPURLResponse)?.statusCode ?? 0
    }
}
