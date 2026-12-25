import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 把图册里的一张放进阅读页（B）：放在哪、确认前说什么、写入、撤回、没放成。
@Suite(.timeLimit(.minutes(1))) @MainActor struct ReaderPhotoTests {
    /// 站点：一天、一项普通的日程、一项住宿、一项有备选的；放进去的照片记在 `photos` 里。照后端的规矩。
    final class Site: Sendable {
        struct State {
            var dayVersion = 0, dayPhotos = ["old"], dayPrimary = "old"
            var itemVersion = 3, itemPhotos: [String] = [], itemPrimary: String?
            var byKey: [String: String] = [:]
            var groups: [String: (day: String?, item: String?)] = [:]
            /// 接下来这一次：做了，回答丢掉。
            var lose = false
            var refuse: FakeTransport.Reply?
            var posts: [(target: String, version: String?, key: String?)] = []
        }

        let state = Mutex(State())
        var now: State { state.withLock { $0 } }
        func change(_ f: @Sendable (inout State) -> Void) { state.withLock { f(&$0) } }

        static func list(_ ids: [String]) -> String { "[" + ids.map { "\"\($0)\"" }.joined(separator: ",") + "]" }
        private static let reverted = ChangeSample.set("cs9", ops: [ChangeSample.op("o9")])
        static func value(_ s: String?) -> String { s.map { "\"\($0)\"" } ?? "null" }

        private static func day(_ s: State) -> String {
            #"{"date":"2026-12-10","version":\#(s.dayVersion),"updated_by_member_id":"b","drift":0,"item_count":3,"city":"雾川","title":"到雾川","photo_id":"\#(s.dayPrimary)","photo_ids":\#(list(s.dayPhotos))}"#
        }

        private static func detail(_ s: State) -> String {
            let walk = EditSample.itemJSON("walk", title: "老街散步", sort: "a1", version: s.itemVersion,
                                           extra: #","photo_ids":\#(list(s.itemPhotos))"#)
                .replacingOccurrences(of: #""cover_photo_id":null"#, with: #""cover_photo_id":\#(value(s.itemPrimary))"#)
            let stay = EditSample.itemJSON("stay", title: "入住河畔旅舍", sort: "a2", type: "stay")
            let open = EditSample.itemJSON("open", title: "晚上住哪", sort: "a3", type: "stay", extra: ItinerarySample.candidates)
            return #"{"day":\#(day(s)),"items":[\#(walk),\#(stay),\#(open)],"legs":[],"checks":[]}"#
        }

        func answer(_ request: HTTPRequest, _ op: String, _ body: String?) -> FakeTransport.Reply? {
            state.withLock { s in
                switch op {
                case "getDay": return .init(status: 200, body: Self.detail(s))
                case "useAlbumPhoto": return use(&s, request, body ?? "")
                case "revertChangeSet":
                    let id = request.path?.split(separator: "/").dropLast().last.map(String.init) ?? ""
                    guard let old = s.groups[id] else { return nil }
                    if let day = old.day { (s.dayPrimary, s.dayPhotos, s.dayVersion) = (day, [day], s.dayVersion + 1) }
                    if old.item != nil { (s.itemPrimary, s.itemPhotos, s.itemVersion) = (nil, [], s.itemVersion + 1) }
                    return .init(status: 200, body: #"{"change_set":\#(Self.reverted),"results":[{"op_id":"o1","outcome":"reverted","reason":null}]}"#)
                default: return nil
                }
            }
        }

        private func use(_ s: inout State, _ request: HTTPRequest, _ body: String) -> FakeTransport.Reply {
            let key = SettingsSample.header(request, "Idempotency-Key"), version = SettingsSample.header(request, "If-Match")
            let onDay = body.contains("2026-12-10")
            s.posts.append((onDay ? "day" : "item", version, key))
            func made(_ id: String) -> FakeTransport.Reply {
                .init(status: 201, body: #"{"id":"\#(id)","version":1,"origin":"own","source_name":"小禾"}"#,
                      headers: ["X-Change-Set": "cs-\(id)"])
            }
            if let refuse = s.refuse { return refuse }
            if let key, let id = s.byKey[key] { return made(id) }
            guard version == "\"\(onDay ? s.dayVersion : s.itemVersion)\"" else {
                return .init(status: 409, body: EditBSample.conflict(Self.day(s)))
            }
            let id = "new\(s.byKey.count + 1)"
            if let key { s.byKey[key] = id }
            if onDay {
                s.groups["cs-\(id)"] = (s.dayPrimary, nil)
                (s.dayPrimary, s.dayPhotos, s.dayVersion) = (id, s.dayPhotos + [id], s.dayVersion + 1)
            } else {
                s.groups["cs-\(id)"] = (nil, "none")
                (s.itemPrimary, s.itemPhotos, s.itemVersion) = (id, s.itemPhotos + [id], s.itemVersion + 1)
            }
            if s.lose {
                s.lose = false
                return PagesSample.error(503, "unavailable")
            }
            return made(id)
        }
    }

    let t = FakeTransport(), site = Site()
    static let date = "2026-12-10"

    static func photo(item: String? = nil, date: String? = Self.date, by: String = "b", preview: String = "ready") throws -> AlbumPhoto {
        try decodeSchema("""
        {"id":"p1",\(Sample.stamp),"uploaded_by_member_id":"\(by)","needs_client_preview":false,"filename":"示例-湖.jpg",
         "size":10,"sha256":"\(String(repeating: "a", count: 64))","mime":"image/jpeg","taken_at":null,"taken_at_source":"none",
         "date":\(Site.value(date)),"item_id":\(Site.value(item)),"width":3,"height":2,"preview":"\(preview)","state":"ready",
         "deleted_at":null}
        """)
    }

    func open() async throws -> (BookStore, AppEnvironment) {
        t.respond = { [unowned t, site] request, op in site.answer(request, op, t.requests.last { $0.0 == request }?.1) }
        let env = EditBSample.env(t), book = BookStore(bookID: "b", env: env)
        book.overview.set(BookOverview(
            book: try SettingsSample.book(), members: try LedgerSample.four(),
            days: [try decodeSchema(#"{"date":"2026-12-10","version":0,"drift":0,"item_count":3}"#)],
            counts: .init(inbox: 0, bookingsTodo: 0, bookingsTotal: 0)))
        await book.itinerary.day(Self.date).load()
        return (book, env)
    }

    func share(_ enabled: Bool = true, names: Bool = false, mode: String = "live", expires: String? = nil) throws -> ShareSettings {
        try decodeSchema("""
        {"enabled":\(enabled),"mode":"\(mode)","expires_at":\(Site.value(expires)),"expires_on":null,"token":null,"url":null,
         "include":{"stay_names":\(names),"ledger":false,"tax_refunds":false,"journals":false},"version":1,
         "updated_at":null,"updated_by_member_id":null}
        """)
    }

    // MARK: - B-1 放在哪

    @Test func startsWhereThePhotoBelongs() throws {
        #expect(ReaderPhoto.home(of: try Self.photo(), dates: [Self.date]) == .day(Self.date))
        #expect(ReaderPhoto.home(of: try Self.photo(item: "walk"), dates: [Self.date]) == .item(date: Self.date, itemID: "walk"))
        // 没归类的、那一天已经不在旅行里的：让人自己选。
        #expect(ReaderPhoto.home(of: try Self.photo(date: nil), dates: [Self.date]) == nil)
        #expect(ReaderPhoto.home(of: try Self.photo(), dates: ["2026-12-11"]) == nil)
    }

    @Test func anItemWithOptionsCannotTakeIt() async throws {
        let (book, _) = try await open()
        let model = ReaderPhotoModel(try Self.photo(item: "open"), book: book)
        #expect(model.items.map(\.id) == ["walk", "stay"] && model.itemsWithOptions.map(\.id) == ["open"])
        #expect(!model.ready && model.problem == Copy.ios.readerPhoto.hasOptions("晚上住哪"))
        model.pick(.item(date: Self.date, itemID: "removed"))
        #expect(!model.ready && model.problem == Copy.ios.readerPhoto.gone)
        model.pick(.item(date: Self.date, itemID: "walk"))
        #expect(model.ready && model.problem == nil)
    }

    // MARK: - B-2 确认前说的

    @Test func saysWhoCanSeeIt() throws {
        let c = Copy.ios.readerPhoto.self, now = Date(timeIntervalSince1970: 1_796_000_000)
        func said(stay: Bool, _ share: ShareSettings?) -> [String] { ReaderPhoto.audience(isStay: stay, share: share, now: now) }
        // 某一天、普通的日程：跟着只读链接走，拍到住处也一样。
        #expect(said(stay: false, try share()) == [c.publicNow, c.lodging])
        #expect(said(stay: false, try share(names: true)) == [c.publicNow])
        #expect(said(stay: false, try share(false)) == [c.publicLater, c.lodging])
        #expect(said(stay: false, try share(expires: "2020-01-01T00:00:00Z")) == [c.publicLater, c.lodging])
        #expect(said(stay: false, try share(mode: "final")) == [c.publicFinal, c.lodging])
        #expect(said(stay: false, nil) == [c.publicUnknown, c.lodging])
        // 住宿：没打开「住处的名字和地址」就看不到，不管链接开没开。
        #expect(said(stay: true, try share()) == [c.stayHidden])
        #expect(said(stay: true, try share(names: true)) == [c.publicNow])
        #expect(said(stay: true, nil) == [c.stayUnknown])
    }

    @Test func saysWhoTookItWhatItReplacesAndThatItStays() throws {
        let c = Copy.ios.readerPhoto.self, now = Date()
        let had = ReaderPhoto.Spot(version: 1, primaryID: "x", photoIDs: ["x"])
        #expect(ReaderPhoto.notes(by: "小禾", spot: had, share: try share(), now: now)
            == ["这张是小禾拍的。", c.publicNow, c.lodging, c.replaces, c.keeps])
        // 那里还没有配图：没有什么可换下的。
        #expect(!ReaderPhoto.notes(by: "你", spot: .init(version: 0, primaryID: nil, photoIDs: []), share: nil, now: now)
            .contains(c.replaces))
        // 说的开关名和只读链接设置里的一样。
        #expect(c.lodging.contains(ShareLogic.Part.stayNames.title) && c.stayHidden.contains(ShareLogic.Part.stayNames.title))
    }

    // MARK: - B-3、B-4 放、撤回

    @Test func putsSomeoneElsesPhotoOnTheDayAndUndoBringsTheOldOneBack() async throws {
        let (book, env) = try await open()
        let model = ReaderPhotoModel(try Self.photo(by: "b"), book: book)
        #expect(await model.confirm(env: env))
        let (request, body) = try #require(t.requests.first { $0.0.path?.hasSuffix("/use-as-cover") == true })
        #expect(request.path == "/api/v1/books/b/album/photos/p1/use-as-cover" && request.method == .post)
        #expect(SettingsSample.header(request, "If-Match") == "\"0\"")
        #expect(SettingsSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(SettingsSample.header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(try EditBSample.json(body) as NSDictionary == ["target": ["type": "day", "id": Self.date]])
        // 那一天马上是新的主图，阅读页画的就是它。
        #expect(book.itinerary.day(Self.date).value?.day.photoId == "new1")
        #expect(env.toasts.current?.message == Copy.ios.readerPhoto.done)
        await env.toasts.current?.undo?()
        #expect(book.itinerary.day(Self.date).value?.day.photoId == "old")
        #expect(env.toasts.current?.message == Copy.common.revert.done)
    }

    @Test func putsItOnAnItem() async throws {
        let (book, env) = try await open()
        let model = ReaderPhotoModel(try Self.photo(item: "walk"), book: book)
        #expect(await model.confirm(env: env))
        #expect(site.now.posts.map(\.version) == ["\"3\""] && site.now.itemPrimary == "new1")
        #expect(book.itinerary.day(Self.date).value?.items.first?.coverPhotoId == "new1")
    }

    // MARK: - B-6 没放成

    @Test func refusalsAreSaidAndNothingLooksDone() async throws {
        let (book, env) = try await open(), c = Copy.ios.readerPhoto.self
        let cases: [(FakeTransport.Reply, String)] = [
            (PagesSample.error(409, "preview_not_ready"), c.pending),
            (.init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"photo_limit"}}}"#),
             Copy.photos.rule.photo_limit),
            (PagesSample.error(409, "book_archived"), Copy.errorMessages["book_archived"]),
        ]
        for (reply, text) in cases {
            site.change { $0.refuse = reply }
            let model = ReaderPhotoModel(try Self.photo(), book: book)
            #expect(await model.confirm(env: env) == false)
            #expect(model.error == text && env.toasts.current == nil)
            #expect(book.itinerary.day(Self.date).value?.day.photoId == "old")
        }
        // 拒收的是确定没放：下一次是新的一次。
        #expect(Set(site.now.posts.compactMap(\.key)).count == 3)
    }

    /// 看着就放不了的，不用等服务端说。
    @Test func whatCannotWorkIsSaidBeforehand() async throws {
        site.change { $0.dayPhotos = (1...6).map { "x\($0)" } }
        let (book, env) = try await open()
        let full = ReaderPhotoModel(try Self.photo(), book: book)
        #expect(!full.ready && full.problem == Copy.photos.rule.photo_limit)
        full.pick(.item(date: Self.date, itemID: "walk"))
        #expect(full.ready)
        let raw = ReaderPhotoModel(try Self.photo(item: "walk", preview: "none"), book: book)
        #expect(!raw.ready && raw.problem == Copy.ios.readerPhoto.noPreview)
        #expect(await raw.confirm(env: env) == false && site.now.posts.isEmpty)
    }

    /// 对方刚改过同一天：没放，说是谁，读到最新的；看过再点才按新的版本放。
    @Test func aChangeByTheOtherPersonIsShownFirst() async throws {
        let (book, env) = try await open()
        site.change { ($0.dayVersion, $0.dayPrimary, $0.dayPhotos) = (1, "theirs", ["old", "theirs"]) }
        let model = ReaderPhotoModel(try Self.photo(), book: book)
        #expect(await model.confirm(env: env) == false)
        #expect(model.error == Copy.ios.readerPhoto.changed("小禾") && env.toasts.current == nil)
        #expect(site.now.dayPrimary == "theirs" && model.spot?.version == 1 && model.spot?.primaryID == "theirs")
        #expect(await model.confirm(env: env))
        #expect(site.now.posts.map(\.version) == ["\"0\"", "\"1\""] && site.now.dayPrimary == "new1")
    }

    // MARK: - 断网、换人、晚到

    /// 放上了、回答丢了：再点是同一次，不多一张。
    @Test func aLostAnswerIsNotPutTwice() async throws {
        let (book, env) = try await open()
        site.change { $0.lose = true }
        let model = ReaderPhotoModel(try Self.photo(), book: book)
        #expect(await model.confirm(env: env) == false)
        #expect(model.error != nil && env.toasts.current == nil)
        #expect(await model.confirm(env: env))
        #expect(site.now.dayPhotos == ["old", "new1"] && Set(site.now.posts.compactMap(\.key)).count == 1)
    }

    /// 放上了、回答丢了，又在别处撤回了：再点真的再放一次。
    @Test func afterItWasTakenBackElsewhereItIsPutAgain() async throws {
        let (book, env) = try await open()
        site.change { $0.lose = true }
        let model = ReaderPhotoModel(try Self.photo(), book: book)
        #expect(await model.confirm(env: env) == false)
        site.change { ($0.dayPhotos, $0.dayPrimary, $0.dayVersion) = (["old"], "old", 2) }
        #expect(await model.confirm(env: env))
        #expect(site.now.dayPhotos == ["old", "new2"] && env.toasts.current?.message == Copy.ios.readerPhoto.done)
    }

    @Test func offlineSaysSoAndKeepsTheChoice() async throws {
        let (book, env) = try await open()
        t.failWith = URLError(.notConnectedToInternet)
        let model = ReaderPhotoModel(try Self.photo(item: "walk"), book: book)
        #expect(await model.confirm(env: env) == false)
        #expect(model.error?.isEmpty == false && model.place == .item(date: Self.date, itemID: "walk"))
        #expect(env.toasts.current == nil)
    }

    /// 等的时候面板关掉了：成功照样有提示和撤回，没放成的另说一句；都不去收起后来打开的面板。
    @Test(arguments: [true, false]) func aLateAnswerIsAToast(_ ok: Bool) async throws {
        let (book, env) = try await open(), gate = Gate()
        if !ok { site.change { $0.refuse = PagesSample.error(409, "preview_not_ready") } }
        t.onRequest = { op in if op == "useAlbumPhoto" { await gate.pass() } }
        let model = ReaderPhotoModel(try Self.photo(), book: book)
        let putting = Task { await model.confirm(env: env) }
        await gate.arrived()
        model.isOpen = { false }
        await gate.release()
        #expect(await putting.value == false)
        #expect(env.toasts.current?.message == (ok ? Copy.ios.readerPhoto.done : Copy.ios.readerPhoto.pending))
    }

    /// 换了人登录：上一个人的没放成不给他看，也不替他发。
    @Test func nothingIsSaidToTheNextPerson() async throws {
        let (book, env) = try await open()
        t.onRequest = { op in if op == "useAlbumPhoto" { await MainActor.run { env.outbox.owner = { "u2" } } } }
        let model = ReaderPhotoModel(try Self.photo(), book: book)
        #expect(await model.confirm(env: env) == false)
        #expect(model.error == nil && env.toasts.current == nil)
    }
}
