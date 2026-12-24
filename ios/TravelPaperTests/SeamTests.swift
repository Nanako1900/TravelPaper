import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 照片、账、回到前台三处合在一起之后的复查：每一条都是「修之前失败、修之后通过」。
@Suite(.serialized) @MainActor struct SeamTests {
    static let failing = FakeTransport.Reply(
        status: 503, body: #"{"error":{"code":"unavailable","message":"x","details":{}}}"#)
    static let expired = FakeTransport.Reply(
        status: 401, body: #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#)

    func folder() throws -> URL {
        let url = FileManager.default.temporaryDirectory.appending(path: "seam-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    func login(_ env: AppEnvironment, _ t: FakeTransport, as person: String = "me") async {
        t.reply("getMe", .init(status: 200, body: PhotoSample.me(person)))
        await env.session.refresh()
    }

    // MARK: - 登录、退出

    /// 过期后重新登录，第一笔又碰上服务器出错：不能还当成「没登录」，那样就不会自己再试。
    @Test func afterLoggingInAgainTheOutboxNoLongerWaitsForALogin() async throws {
        let t = FakeTransport(), env = PhotoSample.env(t)
        await login(env, t)
        t.reply("createExpense", Self.expired)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        #expect(env.outbox.needsLogin && env.session.state == .loggedOut)
        await login(env, t)
        t.reply("createExpense", Self.failing)
        await env.outbox.run(force: true)
        #expect(!env.outbox.needsLogin)
        #expect(env.outbox.items.first?.tries == 1)
    }

    /// 连点两下「仍然退出」：只退出一次。第二次等完时可能已经有人登录了。
    @Test func signingOutTwiceAtOnceIsOneSignOut() async {
        let auth = NoAuth()
        let api = APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: auth, session: .shared,
                            network: NetworkState(startMonitoring: false), transport: FakeTransport())
        let cache = LocalCache.make(inMemory: true)
        let session = SessionStore(api: api, cache: cache, vouchers: .make(inMemory: true))
        async let a: Void = session.logout()
        async let b: Void = session.logout()
        _ = await (a, b)
        #expect(await auth.invalidated == 1)
    }

    /// 退出还在等服务端时登录过期、换了人登录：等完不能把新的人退出去。
    @Test func aSlowSignOutLeavesTheNextPersonAlone() async {
        let t = FakeTransport(), gate = Gate(), env = PhotoSample.env(t)
        await login(env, t)
        t.reply("logout", .init(status: 204))
        t.onRequest = { op in if op == "logout" { await gate.pass() } }
        let leaving = Task { await env.session.logout() }
        await gate.arrived()
        env.session.expired()
        await login(env, t, as: "you")
        await gate.release()
        await leaving.value
        #expect(env.session.account?.id == "you")
    }

    /// 等发件箱传小票的时候换了人：不能再用新的人的身份传一次。
    @Test func aReceiptIsNotSentAgainAsTheNextPerson() async throws {
        let t = FakeTransport(), gate = Gate(), server = LedgerServer(), env = PhotoSample.env(t)
        let me = Mutex("u1")
        env.outbox.owner = { me.withLock { $0 } }
        t.respond = server.answer
        t.onRequest = { op in if op == "uploadAttachment" { await gate.pass() } }
        OutboxSync.enqueue(env.outbox.store, key: "k1", owner: "u1", bookID: "b", body: OutboxSyncTests.body(),
                           receipt: LedgerSafetyTests.photo, sentAt: nil)
        let loop = Task { await env.outbox.run(force: true) }
        await gate.arrived()
        let sheet = Task {
            await env.outbox.uploadReceipt(LedgerSafetyTests.photo, key: "k1", bookID: "b", expenseID: "e1", changeSetID: nil)
        }
        for _ in 0..<100 { await Task.yield() }
        me.withLock { $0 = "u2" }
        await gate.release()
        await loop.value
        _ = await sheet.value
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/attachments") == true }.count == 1)
    }

    // MARK: - 开发登录

    @Test func aLateAnswerOfThePreviousDevLoginIsDropped() async throws {
        let keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)"), account = "dev-session-cookie"
        defer { keychain.remove(account) }
        let auth = DevSessionAuth(serverURL: URL(string: "http://127.0.0.1:9")!, session: .shared, keychain: keychain)
        let gate = AuthMiddleware(auth: auth)
        let request = HTTPRequest(method: .get, scheme: "http", authority: "127.0.0.1", path: "/api/v1/books")
        for status in [200, 401] {
            keychain.set("old", for: account)
            await #expect(throws: APIError.network) {
                _ = try await gate.intercept(request, body: nil, baseURL: URL(string: "http://127.0.0.1:9")!,
                                             operationID: "x") { _, _, _ in
                    keychain.set("new", for: account)
                    if status == 401 { throw APIError(status: 401, code: .unauthenticated, message: "x") }
                    return (HTTPResponse(status: .ok), nil)
                }
            }
        }
        // 上传、下载走的路。
        let api = makeAPI(FakeTransport(), auth: auth)
        keychain.set("old", for: account)
        let old = try #require(await api.urlRequest(for: "/api/v1/books"))
        keychain.set("new", for: account)
        await api.rejected(old)
        #expect(keychain.get(account) == "new")
    }

    @Test func theCsrfTokenOfThePreviousDevLoginIsNotKept() async {
        let host = "\(UUID().uuidString.lowercased()).example.invalid", account = "dev-session-cookie"
        let keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
        defer { keychain.remove(account) }
        LoginURLProtocol.handlers.withLock {
            $0[host] = { request, _ in
                // 问「我是谁」的途中换了人登录。
                keychain.set("b", for: account)
                let who = request.value(forHTTPHeaderField: "Cookie") == "tp_session=a" ? "a" : "b"
                return (200, [:], #"{"csrf_token":"csrf-\#(who)"}"#)
            }
        }
        keychain.set("a", for: account)
        let auth = DevSessionAuth(serverURL: URL(string: "https://\(host)")!, session: LoginURLProtocol.session(),
                                  keychain: keychain)
        var first = HTTPRequest(method: .post, scheme: "https", authority: host, path: "/api/v1/books")
        await auth.authorize(&first)
        var second = HTTPRequest(method: .post, scheme: "https", authority: host, path: "/api/v1/books")
        await auth.authorize(&second)
        #expect(second.headerFields[.cookie] == "tp_session=b")
        #expect(second.headerFields[HTTPField.Name("X-TP-CSRF")!] == "csrf-b")
    }

    @Test func aLockedKeychainHoldsBackTheDevLoginToo() async {
        var keychain = Keychain(service: "org.travelpaper.tests.\(UUID().uuidString)")
        keychain.copy = { _ in (errSecInteractionNotAllowed, nil) }
        let auth = DevSessionAuth(serverURL: URL(string: "http://127.0.0.1:9")!, session: .shared, keychain: keychain)
        #expect(await auth.isLocked())
    }

    // MARK: - 重启后还没解锁

    /// 解锁之前打不开离线缓存：解锁后重新打开，没网也看得到读过的。
    @Test func theOfflineCopiesComeBackAfterTheFirstUnlock() async throws {
        let base = try folder(), t = FakeTransport()
        LocalCache.make(inMemory: false, base: base).put(Account(id: "me", displayName: "阿树", avatarURL: nil), for: .me)
        let cache = try lockedCache(base)
        #expect(cache.owner == nil)
        let env = AppEnvironment(config: AppConfig(serverURL: nil, devLogin: false, fixedNow: nil, resetState: false,
                                                   inMemoryStore: true),
                                 network: NetworkState(startMonitoring: false), api: makeAPI(t), cache: cache)
        t.failWith = URLError(.notConnectedToInternet)
        await env.session.refresh()
        #expect(env.session.state == .unreachable)
        try lock(base, false)
        await env.unlocked()
        #expect(env.session.account?.id == "me")
    }

    /// 解锁之前打开的 App 里换了人：磁盘上那个人的也要清掉，下次打开不能又是他。
    @Test func signingOutAlsoClearsTheCopiesThatWereLocked() async throws {
        let base = try folder()
        LocalCache.make(inMemory: false, base: base).put(Account(id: "me", displayName: "阿树", avatarURL: nil), for: .me)
        let cache = try lockedCache(base)
        try lock(base, false)
        cache.clearAll()
        #expect(LocalCache.make(inMemory: false, base: base).owner == nil)
    }

    private func lock(_ base: URL, _ on: Bool) throws {
        let dir = base.appending(path: "LocalCache")
        for name in try FileManager.default.contentsOfDirectory(atPath: dir.path) {
            try FileManager.default.setAttributes([.posixPermissions: on ? 0 : 0o600],
                                                  ofItemAtPath: dir.appending(path: name).path)
        }
    }

    private func lockedCache(_ base: URL) throws -> LocalCache {
        try lock(base, true)
        return LocalCache.make(inMemory: false, base: base)
    }

    @Test func vouchersThatCouldNotBeReadAreNotWiped() async throws {
        let root = try folder(), index = root.appending(path: "index.json")
        let entry = Vouchers.Entry(id: "v1", bookID: "b", meta: try OfflineSample.att("v1"), files: [.content], bytes: 1,
                                   savedAt: Date(timeIntervalSince1970: 1_797_000_000))
        try CacheCoding.encoder.encode(Vouchers.Index(owner: "me", entries: ["v1": entry])).write(to: index)
        try FileManager.default.setAttributes([.posixPermissions: 0], ofItemAtPath: index.path)
        let vouchers = Vouchers(root: root)
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: index.path)
        #expect(vouchers.indexFor(owner: "me").entries.keys.sorted() == ["v1"])
    }

    // MARK: - 手机的时间往回调了

    private func run(_ item: QueuedExpense, now: Date) async -> (sent: Int, state: QueuedExpense.State?) {
        let store = OutboxStore.make(inMemory: true)
        _ = store.insert(item)
        var sent = 0
        _ = await OutboxSync.run(.init(store: store, owner: { "u1" }, now: { now },
                                       createExpense: { _, _, _, _ throws(APIError) in sent += 1; throw APIError.network },
                                       uploadReceipt: { _, _, _, _, _ throws(APIError) in }))
        return (sent, store.item(item.key)?.state)
    }

    private func item(first: Date?, next: Date) -> QueuedExpense {
        QueuedExpense(key: "k", owner: "u1", bookID: "b", body: OutboxSyncTests.body(), createdAt: next, state: .waiting,
                      firstSentAt: first, tries: 1, nextTryAt: next)
    }

    @Test func anExpenseDoesNotWaitForADayThatWasTakenBack() async {
        let now = Date(timeIntervalSince1970: 1_797_000_000)
        #expect(await run(item(first: now, next: now.addingTimeInterval(60)), now: now).sent == 0)
        #expect(await run(item(first: now, next: now.addingTimeInterval(86400)), now: now).sent == 1)
    }

    /// 「第一次发出」在将来：不知道真的过了多久，可能超过了服务端记得的 24 小时，由人决定。
    @Test func anExpenseSentInTheFutureIsNotResentBlindly() async {
        let now = Date(timeIntervalSince1970: 1_797_000_000)
        let r = await run(item(first: now.addingTimeInterval(7200), next: now), now: now)
        #expect(r.sent == 0 && r.state == .check)
        let near = await run(item(first: now.addingTimeInterval(20), next: now), now: now)
        #expect(near.sent == 1, "对时差几秒不算")
    }

    @Test func aPhotoSentInTheFutureIsNotResentBlindly() async throws {
        let t = FakeTransport(), env = PhotoSample.env(t)
        env.attachments.deps.later = { _, _ in {} }
        await login(env, t)
        t.failWith = URLError(.networkConnectionLost)
        AttachmentUploads(bookID: "b", target: nil, env: env).add([LocalFile(data: EditBSample.png, name: "一.png")])
        await eventually { env.attachments.items.first?.state == .failed }
        let before = t.requests.count
        env.attachments.deps.now = { Date().addingTimeInterval(-7200) }
        env.attachments.wake()
        await eventually { env.attachments.items.first?.state == .check }
        #expect(env.attachments.items.first?.state == .check && t.requests.count == before)
    }

    @Test func anAlbumPhotoDoesNotWaitForADayThatWasTakenBack() async {
        var tries = 0
        let h = QueueHarness { _, d in
            d.register = { _, _ throws(APIError) in
                tries += 1
                throw APIError(status: 503, code: .unavailable, message: "x")
            }
        }
        h.add(QueueHarness.file("a.jpg"))
        await h.flush()
        #expect(tries == 1 && h.status == [.waiting])
        h.clock = h.clock.addingTimeInterval(-86400)
        h.queue.wake()
        await h.flush()
        #expect(tries == 2)
    }

    // MARK: - 照片

    /// 书归档了、日期改了，没传上：在 App 里拍的只有这一份，不能删。
    @Test(arguments: [(409, APIErrorCode.bookArchived), (403, .forbidden), (400, .invalidRequest)])
    func aRefusedAlbumPhotoStaysOnThePhone(_ status: Int, _ code: APIErrorCode) async throws {
        let store = UploadStore(root: try folder())
        let path = store.newFilePath(name: "a.jpg")
        try Data([1, 2, 3]).write(to: store.url(path))
        let h = QueueHarness(store: store) { _, d in
            d.register = { _, _ throws(APIError) in throw APIError(status: status, code: code, message: "x") }
        }
        h.add(PickedFile(file: path, name: "a.jpg", size: 3, mime: "image/jpeg"))
        await h.flush()
        #expect(h.status == [.failed] && h.queue.items.first?.error?.apiCode == code)
        #expect(store.exists(path))
        #expect(UploadStore(root: store.root).load()?.count == 1, "重开以后还在")
    }

    // MARK: - 一页一页读的

    /// 正在读第三页时回到前台：列表收回第一页，那次读到的第三页不能接在第一页后面（中间少一页）。
    @Test(arguments: ["listExpenses", "listAlbumPhotos", "listInbox"])
    func comingBackWhileAPageLoadsLeavesNoGap(_ operation: String) async throws {
        let t = FakeTransport(), gate = Gate(), env = PhotoSample.env(t)
        t.respond = { r, op in op == operation ? Self.page(op, r) : nil }
        t.onRequest = { [unowned t] _ in
            if t.requests.last?.0.path?.contains("cursor=c3") == true { await gate.pass() }
        }
        let list = list(operation, env)
        await list.reload()
        await list.more()
        #expect(list.ids() == ["1", "2"])
        let paging = Task { await list.more() }
        await gate.arrived()
        await list.back()
        await gate.release()
        await paging.value
        #expect(list.ids() == ["1"])
    }

    /// 回到前台正在重读翻过的几页时写了一笔：重读到的旧的几页不能接在新的第一页后面。
    @Test func aWriteWhileThePagesAreRereadLeavesNoGap() async throws {
        let t = FakeTransport(), gate = Gate(), env = PhotoSample.env(t), written = Mutex(false), hold = Mutex(false)
        t.respond = { r, op in
            guard op == "listExpenses" else { return nil }
            if written.withLock({ $0 }), r.path?.contains("cursor=") == false { return Self.page(op, ids: ["0"], next: "c1") }
            return Self.page(op, r)
        }
        t.onRequest = { [unowned t] _ in
            if hold.withLock({ $0 }), t.requests.last?.0.path?.contains("cursor=c2") == true { await gate.pass() }
        }
        let list = list("listExpenses", env)
        await list.reload()
        await list.more()
        hold.withLock { $0 = true }
        let back = Task { await list.back() }
        await gate.arrived()
        written.withLock { $0 = true }
        await list.reload()
        await gate.release()
        await back.value
        #expect(list.ids() == ["0"])
    }

    private struct List {
        let ids: () -> [String]
        let reload: () async -> Void
        let back: () async -> Void
        let more: () async -> Void
    }

    private func list(_ operation: String, _ env: AppEnvironment) -> List {
        switch operation {
        case "listExpenses":
            let p = ExpensePages(bookID: "b", filters: LedgerFilters(), api: env.api, cache: env.cache)
            return List(ids: { p.items.map(\.id) }, reload: p.reload, back: p.reloadOnReturn, more: p.loadMore)
        case "listAlbumPhotos":
            let p = AlbumPages(bookID: "b", filter: AlbumFilter(), api: env.api, cache: env.cache)
            return List(ids: { p.items.map(\.id) }, reload: p.reload, back: p.reloadOnReturn, more: p.loadMore)
        default:
            let p = InboxStore(bookID: "b", env: env)
            return List(ids: { p.items.map(\.id) }, reload: p.reload, back: p.reloadOnReturn, more: p.loadMore)
        }
    }

    private nonisolated static func page(_ op: String, _ r: HTTPRequest) -> FakeTransport.Reply {
        let path = r.path ?? ""
        if path.contains("cursor=c3") { return page(op, ids: ["3"], next: nil) }
        if path.contains("cursor=c2") { return page(op, ids: ["2"], next: "c3") }
        return page(op, ids: ["1"], next: "c2")
    }

    private nonisolated static func page(_ op: String, ids: [String], next: String?) -> FakeTransport.Reply {
        let items = ids.map { id in
            switch op {
            case "listExpenses": LedgerSample.expenseJSON(id)
            case "listAlbumPhotos":
                AlbumSample.photo(id, by: "a", date: nil, filename: "\(id).jpg", preview: "ready", mime: "image/jpeg",
                                  sha: String(repeating: "a", count: 64), size: 10, state: "ready")
            default: EditBSample.attachment(id)
            }
        }
        let cursor = next.map { "\"\($0)\"" } ?? "null"
        return .init(status: 200, body: #"{"items":[\#(items.joined(separator: ","))],"next_cursor":\#(cursor)}"#)
    }

    // MARK: - 没存的字和重读

    /// 我在改书名，回到前台重读时别人已经改了：我没看见，保存要带我看着的那一版（服务端会说冲突）。
    @Test func anUnsavedFieldIsSavedOnTheVersionThePersonSaw() {
        var edit = HeldEdit<Int>()
        #expect(edit.sync("", server: "示例之旅", source: 1) == "示例之旅")
        // 我改成「雾川」，还没存。别的字段变了：带新的版本，不无故冲突。
        #expect(edit.target(server: "示例之旅", source: 2) == 2)
        // 别人改了同一格。
        #expect(edit.sync("雾川", server: "星原", source: 3) == "雾川")
        #expect(edit.target(server: "星原", source: 3) == 1)
        // 存上了（用我的）：之后写在新的上面。
        #expect(edit.sync("雾川", server: "雾川", source: 4) == "雾川")
        #expect(edit.target(server: "雾川", source: 4) == 4)
        // 没动过的跟着服务端。
        #expect(edit.sync("雾川", server: "星原", source: 5) == "星原")
        #expect(edit.target(server: "星原", source: 5) == 5)
    }
}
