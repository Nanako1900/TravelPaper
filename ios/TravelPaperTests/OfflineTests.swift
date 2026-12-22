import Foundation
import Testing
import UIKit
@testable import TravelPaper

enum OfflineSample {
    static func attachment(_ id: String, role: String = "voucher", mime: String = "image/png", size: Int = 1000,
                           book: String = "b") -> String {
        """
        {"id":"\(id)","book_id":"\(book)","version":1,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z",
         "updated_by_member_id":"me","role":"\(role)","mime":"\(mime)","size":\(size),"filename":"\(id).png",
         "uploaded_by_member_id":"me","visibility":"book","target":{"type":"booking","id":"k1"},"photo":null,
         "urls":{"content":"/api/v1/books/\(book)/attachments/\(id)/content","thumb":"/api/v1/books/\(book)/attachments/\(id)/thumb"}}
        """
    }

    static func att(_ id: String, role: String = "voucher", mime: String = "image/png", size: Int = 1000,
                    book: String = "b") throws -> TravelPaper.Attachment {
        try decodeSchema(attachment(id, role: role, mime: mime, size: size, book: book))
    }

    static let overview = """
    {"book":{"id":"b",\(Sample.stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14",
      "timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","cover_photo_id":null,"archived":false,
      "phase":"before","me":"me"},
     "members":[\(ItinerarySample.member("me", "阿树"))],
     "days":[{"date":"2026-12-13","version":0,"city":"星原","title":"星原一日","stay_title":"星原山庄","item_count":1,"drift":0}],
     "counts":{"inbox":0,"bookings_todo":1,"bookings_total":1}}
    """

    static let album = """
    {"total":1,"unsorted":0,"by_date":[{"date":"2026-12-13","count":1}],"by_item":[],"by_member":[],
     "used_bytes":10,"quota_bytes":100,"max_file_bytes":10}
    """

    static let attention = #"{"items":[{"kind":"booking_due","target":{"book_id":"b","type":"booking","id":"k1"},"subject":"星原山庄 2 晚","date":"2026-12-07","actor_member_id":null}],"next_cursor":null}"#

    static let me = #"{"id":"me","display_name":"阿树","avatar_url":null,"csrf_token":"secret"}"#
}

/// 凭证存在手机上（features/vouchers/vouchers.test.ts）。
@Suite @MainActor struct VoucherStoreTests {
    func store() -> Vouchers { Vouchers.make(inMemory: true) }

    /// 按地址给字节：预览 10、文件 100（网页测试的 sizeOf），记下取过哪些。
    final class Files {
        var fetched: [String] = []
        var sizeOf: (String) -> Int = { $0.hasSuffix("thumb") ? 10 : 100 }
        var fail = false
        func fetch(_ path: String) -> Data? {
            fetched.append(path)
            return fail ? nil : Data(count: sizeOf(path))
        }
    }

    func keep(_ v: Vouchers, _ files: Files, metas: [String: TravelPaper.Attachment], book: String = "b", owner: String = "person-a",
              wanted: [String]? = nil) async {
        await v.keep(bookID: book, owner: owner, wanted: wanted ?? metas.keys.sorted()) { metas[$0] } fetch: { files.fetch($0) }
    }

    @Test func keepsThePreviewAndTheFileOfEachVoucherForItsOwnerOnly() async throws {
        let v = store(), files = Files()
        await keep(v, files, metas: ["v1": try OfflineSample.att("v1")])
        let entry = try #require(v.index.entries["v1"])
        #expect(entry.files == [.thumb, .content])
        #expect(entry.bytes == 110)
        #expect(entry.bookID == "b")
        let file = try #require(v.file(owner: "person-a", id: "v1", kind: .content))
        #expect(file.pathExtension == "png")
        #expect((try? Data(contentsOf: file))?.count == 100)
        #expect(v.meta(owner: "person-a", id: "v1")?.value.id == "v1")
        #expect(v.file(owner: "person-b", id: "v1", kind: .content) == nil)
        #expect(v.file(owner: nil, id: "v1", kind: .thumb) == nil)
        #expect(v.meta(owner: "person-b", id: "v1") == nil)
        #expect(v.saved(owner: "person-a") == ["v1"])
        #expect(v.saved(owner: "person-b").isEmpty)
        // 图片地址也找得到它（离线时的缩略图）。
        #expect(v.file(owner: "person-a", path: "/api/v1/books/b/attachments/v1/thumb") != nil)
    }

    @Test func neverKeepsWhatIsNotAVoucherOrWhatIMayNotSee() async throws {
        let v = store(), files = Files()
        await keep(v, files, metas: ["r": try OfflineSample.att("r", role: "receipt"), "i": try OfflineSample.att("i", role: "inbox"),
                                     "p": try OfflineSample.att("p", role: "photo")], wanted: ["r", "i", "p", "gone"])
        #expect(v.index.entries.isEmpty)
        #expect(files.fetched.isEmpty)
    }

    @Test func aPdfHasNoPreviewAndABigFileKeepsOnlyItsPreview() async throws {
        let v = store(), files = Files()
        let big = Vouchers.maxFileBytes + 1
        await keep(v, files, metas: ["pdf": try OfflineSample.att("pdf", mime: "application/pdf"),
                                     "big": try OfflineSample.att("big", size: big),
                                     "bigPdf": try OfflineSample.att("bigPdf", mime: "application/pdf", size: big)])
        #expect(v.index.entries["pdf"]?.files == [.content])
        #expect(v.file(owner: "person-a", id: "pdf", kind: .content)?.pathExtension == "pdf")
        #expect(v.index.entries["big"]?.files == [.thumb])
        #expect(v.index.entries["bigPdf"]?.files == [])
        // 已经齐了：下次不再下载。
        files.fetched = []
        await keep(v, files, metas: ["pdf": try OfflineSample.att("pdf", mime: "application/pdf"),
                                     "big": try OfflineSample.att("big", size: big),
                                     "bigPdf": try OfflineSample.att("bigPdf", mime: "application/pdf", size: big)])
        #expect(files.fetched.isEmpty)
    }

    @Test func staysUnderTheTotalCapOlderBooksGiveWayTheCurrentOneNever() async throws {
        let v = store(), files = Files()
        let half = Vouchers.maxTotalBytes / 2 + 1
        files.sizeOf = { $0.hasSuffix("thumb") ? 0 : half }
        await keep(v, files, metas: ["old": try OfflineSample.att("old", size: 1, book: "b0")], book: "b0")
        try await Task.sleep(for: .milliseconds(5))
        await keep(v, files, metas: ["new": try OfflineSample.att("new", size: 1)], book: "b1")
        #expect(Array(v.index.entries.keys) == ["new"])
        #expect(v.index.entries.values.reduce(0) { $0 + $1.bytes } <= Vouchers.maxTotalBytes)
        // 当前这本书里放不下的不硬塞。
        await keep(v, files, metas: ["new": try OfflineSample.att("new", size: 1), "more": try OfflineSample.att("more", size: 1)],
                   book: "b1")
        #expect(!(v.index.entries["more"]?.files.contains(.content) ?? false))
    }

    @Test func deletesAVoucherThatIsNoLongerOnAnyBookingOfItsBook() async throws {
        let v = store(), files = Files()
        let metas = ["v1": try OfflineSample.att("v1"), "v2": try OfflineSample.att("v2")]
        await keep(v, files, metas: metas)
        let old = try #require(v.file(owner: "person-a", id: "v1", kind: .content))
        await keep(v, files, metas: metas, wanted: ["v2"])
        #expect(Array(v.index.entries.keys) == ["v2"])
        #expect(!FileManager.default.fileExists(atPath: old.path))
    }

    @Test func wipesEverythingWhenSomeoneElseIsLoggedIn() async throws {
        let v = store(), files = Files()
        await keep(v, files, metas: ["v1": try OfflineSample.att("v1")])
        let old = try #require(v.file(owner: "person-a", id: "v1", kind: .content))
        let idx = v.indexFor(owner: "person-b")
        #expect(idx == Vouchers.Index(owner: "person-b"))
        #expect(!FileManager.default.fileExists(atPath: old.path))
        await keep(v, files, metas: ["v1": try OfflineSample.att("v1")])
        #expect(v.indexFor(owner: nil) == Vouchers.Index(owner: nil))
        v.clearAll()
        #expect(v.index == Vouchers.Index())
    }

    @Test func survivesARelaunchAndForgetsABookThatCannotBeOpened() async throws {
        let root = FileManager.default.temporaryDirectory.appending(path: "vouchers-test-\(UUID().uuidString)")
        let files = Files()
        await keep(Vouchers(root: root), files, metas: ["v1": try OfflineSample.att("v1")])
        let again = Vouchers(root: root)
        #expect(again.saved(owner: "person-a") == ["v1"])
        #expect(again.meta(owner: "person-a", id: "v1")?.value.filename == "v1.png")
        again.removeBook("b")
        #expect(again.saved(owner: "person-a").isEmpty)
        #expect(Vouchers(root: root).index.entries.isEmpty)
    }

    @Test func aFailedDownloadStopsQuietlyAndTheNextTryContinues() async throws {
        let v = store(), files = Files()
        files.fail = true
        await keep(v, files, metas: ["v1": try OfflineSample.att("v1"), "v2": try OfflineSample.att("v2")])
        #expect(v.saved(owner: "person-a").isEmpty)
        #expect(files.fetched.count == 1)
        files.fail = false
        await keep(v, files, metas: ["v1": try OfflineSample.att("v1"), "v2": try OfflineSample.att("v2")])
        #expect(v.saved(owner: "person-a") == ["v1", "v2"])
    }

    /// 进书时的存凭证还在路上，人已经退出了：回来的描述和文件都不能替上一个人再存到手机上。
    @Test func loggingOutWhileKeepingLeavesNothingOnThePhone() async throws {
        let root = FileManager.default.temporaryDirectory.appending(path: "vouchers-test-\(UUID().uuidString)")
        let v = Vouchers(root: root), files = Files()
        let attachment = try OfflineSample.att("v1")
        await v.keep(bookID: "b", owner: "person-a", wanted: ["v1", "v2"]) { _ in
            v.clearAll()
            return attachment
        } fetch: { files.fetch($0) }
        #expect(v.index == Vouchers.Index())
        #expect(files.fetched.isEmpty)
        #expect(((try? FileManager.default.contentsOfDirectory(atPath: root.path)) ?? []).isEmpty)
        #expect(Vouchers(root: root).index == Vouchers.Index())
        // 打开一张凭证时也一样：退出之后不再替上一个人存。
        #expect(await v.keepOne(attachment, bookID: "b", owner: "person-a") { files.fetch($0) } == false)
        #expect(await v.keepContent(Data(count: 5), of: attachment, bookID: "b", owner: "person-a") == nil)
        #expect(v.index == Vouchers.Index())
        #expect(files.fetched.isEmpty)
    }

    @Test func aFileOnlyViewedOnceGoesAwayOnLogout() async throws {
        let v = store()
        let file = try #require(await v.viewOnce(Data(count: 5), of: try OfflineSample.att("big", size: Vouchers.maxFileBytes + 1)))
        #expect(FileManager.default.fileExists(atPath: file.path))
        #expect(file.pathExtension == "png")
        v.clearAll()
        #expect(!FileManager.default.fileExists(atPath: file.path))
    }

    @Test func readsTheAttachmentIdAndKindFromAFileAddress() {
        #expect(Vouchers.parseFileURL("/api/v1/books/b1/attachments/a%201/thumb")! == ("a 1", .thumb))
        #expect(Vouchers.parseFileURL("http://x/api/v1/books/b/attachments/z/content?x=1")! == ("z", .content))
        #expect(Vouchers.parseFileURL("/api/v1/public/books/t/photos/p") == nil)
        #expect(Vouchers.parseFileURL("/api/v1/books/b/attachments/z/raw") == nil)
    }
}

/// 断网后重开 App（第 2 段的做完标准）：上一次在线时读到的，每一页的仓库对象在没有网络时都还能拿出来，
/// 并且说是哪一刻存的。每个测试先用一个在线的环境读一遍（存进同一个离线缓存），再用一个连不上的环境新建仓库对象。
@Suite @MainActor struct OfflineRelaunchTests {
    let cache = LocalCache.make(inMemory: true)
    let vouchers = Vouchers.make(inMemory: true)

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t), cache: cache,
                              vouchers: vouchers)
    }

    /// 登录过（离线缓存属于这个人），然后第一次在线。
    func online() async -> (FakeTransport, AppEnvironment) {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: OfflineSample.me))
        let env = env(t)
        await env.session.refresh()
        return (t, env)
    }

    /// 重开 App，没有网络。
    func offline() async -> AppEnvironment {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let env = env(t)
        await env.session.refresh()
        #expect(env.session.account?.id == "me")
        return env
    }

    func expectStale<T>(_ r: Resource<T>, sourceLocation: SourceLocation = #_sourceLocation) {
        #expect(r.value != nil, sourceLocation: sourceLocation)
        #expect(r.showsStale, sourceLocation: sourceLocation)
        #expect(r.error?.code == .network, sourceLocation: sourceLocation)
    }

    @Test func theBookAndItsBookingsAndDaysStillShow() async throws {
        let (t, env) = await online()
        t.reply("getBook", .init(status: 200, body: OfflineSample.overview))
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        t.reply("getDay", .init(status: 200, body: ItinerarySample.day([try json(ItinerarySample.item("s"))])))
        t.reply("getAlbum", .init(status: 200, body: OfflineSample.album))
        let book = BookStore(bookID: "b", env: env)
        await book.overview.load()
        await book.bookings.list.load()
        await book.itinerary.day("2026-12-13").load()
        await book.itinerary.album.load()
        #expect(book.itinerary.day("2026-12-13").value != nil)

        let off = await offline()
        let again = BookStore(bookID: "b", env: off)
        await again.overview.load()
        await again.bookings.list.load()
        await again.itinerary.day("2026-12-13").load()
        await again.itinerary.album.load()
        expectStale(again.overview)
        expectStale(again.bookings.list)
        expectStale(again.itinerary.day("2026-12-13"))
        expectStale(again.itinerary.album)
        // 行程和预订清单共用同一份预订。
        #expect(again.itinerary.bookings === again.bookings.list)
        #expect(again.bookings.list.value?.items.first?.title == "星原山庄 2 晚")
        // 这一天怎么走读的也是这一天：站和路段都在。
        let detail = try #require(again.itinerary.day("2026-12-13").value)
        #expect(RouteLogic.build(items: detail.items, legs: detail.legs, morning: nil, night: "星原山庄").end != nil)
        // 只是提示的「还缺什么」不存，离线时没有（网页 policy.ts）。
        await again.itinerary.completeness("2026-12-13").load()
        #expect(again.itinerary.completeness("2026-12-13").value == nil)
    }

    @Test func todaysQueriesStillShow() async throws {
        let (t, env) = await online()
        t.reply("listAttention", .init(status: 200, body: OfflineSample.attention))
        t.reply("getDay", .init(status: 200, body: ItinerarySample.day([try json(ItinerarySample.item("s"))])))
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        let today = TodayStore(bookID: "b", env: env)
        await today.attention.load()
        await today.day("2026-12-13").load()
        await today.bookings.load()

        let again = TodayStore(bookID: "b", env: await offline())
        await again.attention.load()
        await again.day("2026-12-13").load()
        await again.bookings.load()
        expectStale(again.attention)
        expectStale(again.day("2026-12-13"))
        expectStale(again.bookings)
        // 邀请链接不存在手机上（网页 policy.ts）。
        await again.invite.load()
        #expect(again.invite.value == nil)
    }

    /// 账本的每一份和全部同行人（第 3 段 A）：在线读过的，断网重开还在，并且说是哪一刻的。
    @Test func theLedgerStillShows() async throws {
        let (t, env) = await online()
        t.reply("listBalances", .init(status: 200, body: #"{"balances":[{"member_id":"me","paid":{"amount":100,"currency":"CNY"},"owed":{"amount":50,"currency":"CNY"},"net":{"amount":50,"currency":"CNY"},"pending_refunds":{"amount":0,"currency":"CNY"}}],"my_net":{"amount":50,"currency":"CNY"},"my_spent":{"amount":50,"currency":"CNY"},"pending_refunds":{"amount":0,"currency":"CNY"},"refund_summary":{"shared":{"in_transit":{"amount":0,"currency":"CNY"},"below_threshold":{"amount":0,"currency":"CNY"},"missing_rate_count":0,"unknown_threshold_count":0},"mine":{"in_transit":{"amount":0,"currency":"CNY"},"below_threshold":{"amount":0,"currency":"CNY"},"missing_rate_count":0,"unknown_threshold_count":0}},"suggested_payer_member_id":null,"settled":false}"#))
        t.reply("listRates", .init(status: 200, body: #"{"settle_currency":"CNY","rates":[],"missing":["USD"]}"#))
        t.reply("listMembers", .init(status: 200, body: #"{"items":[\#(LedgerSample.member("me", "阿树", order: 1))],"next_cursor":null}"#))
        t.reply("listExpenses", .init(status: 200, body: try LedgerStoreReadTests.page(["e1"], next: nil)))
        let ledger = LedgerStore(bookID: "b", env: env)
        await ledger.balances.load()
        await ledger.rates.load()
        await ledger.members.load()
        await ledger.pages(LedgerFilters()).reload()

        let again = LedgerStore(bookID: "b", env: await offline())
        await again.balances.load()
        await again.rates.load()
        await again.members.load()
        await again.pages(LedgerFilters()).reload()
        expectStale(again.balances)
        expectStale(again.rates)
        expectStale(again.members)
        expectStale(again.pages(LedgerFilters()).first)
        #expect(again.balances.value?.myNet.amount == 50)
        #expect(again.rates.value?.missing == ["USD"])
        #expect(again.members.value?.items.map(\.name) == ["阿树"])
        #expect(again.pages(LedgerFilters()).items.map(\.id) == ["e1"])
    }

    @Test func aVoucherSeenOnlineOpensOfflineWithWhenItWasSaved() async throws {
        let (t, env) = await online()
        let owner = try #require(env.cache.owner)
        t.reply("getAttachment", .init(status: 200, body: OfflineSample.attachment("v1")))
        let store = ItineraryStore(bookID: "b", env: env)
        await store.attachment("v1").load()
        let meta = try #require(store.attachment("v1").value)
        await env.vouchers.keepOne(meta, bookID: "b", owner: owner) { $0.hasSuffix("thumb") ? Self.png : Data(count: 100) }
        #expect(env.vouchers.saved(owner: owner) == ["v1"])

        let off = await offline()
        let again = ItineraryStore(bookID: "b", env: off)
        await again.attachment("v1").load()
        expectStale(again.attachment("v1"))
        #expect(again.attachment("v1").savedAt == off.vouchers.meta(owner: owner, id: "v1")?.savedAt)
        #expect(off.vouchers.file(owner: off.cache.owner, id: "v1", kind: .content) != nil)
        // 缩略图从手机上读，不用网络。
        #expect(await off.images.image("/api/v1/books/b/attachments/v1/thumb") != nil)
        // 不是凭证、也没存过的附件离线时打不开。
        await again.attachment("other").load()
        #expect(again.attachment("other").value == nil)
        #expect(again.attachment("other").error?.code == .network)
    }

    /// 今天页看到的凭证（挂在日程上、没有预订的也算）自己存到手机；断网重开点一下就开，写着哪一刻存的。
    @Test func todaysVouchersOpenOfflineWithoutHavingBeenTapped() async throws {
        let (t, env) = await online()
        t.reply("getAttachment", .init(status: 200, body: OfflineSample.attachment("ticket", mime: "application/pdf")))
        let book = BookStore(bookID: "b", env: env)
        await book.keep(vouchers: ["ticket"], env: env) { _ in Data(count: 100) }
        // 已经存全：再看一次今天页不再取。
        let before = t.requests.count
        await book.keep(vouchers: ["ticket"], env: env) { _ in Data(count: 100) }
        #expect(t.requests.count == before)

        let off = await offline(), again = BookStore(bookID: "b", env: off)
        var shown: [VoucherPage.Opened] = []
        await VoucherPage.open("ticket", env: off, bookStore: again) { shown.append($0) }
        guard case .ready(let file, _, let saved) = shown.last else {
            Issue.record("没打开：\(shown)")
            return
        }
        #expect(try Data(contentsOf: file).count == 100 && saved != nil)
        // 没存过的说打不开。
        await VoucherPage.open("never", env: off, bookStore: again) { shown.append($0) }
        #expect(shown.last == .failed)
    }

    /// 信号差（请求半天不回答）：存着的先打开，不等它。后来知道已经删掉了，就不再显示。
    @Test func aSavedVoucherDoesNotWaitForTheNetwork() async throws {
        let (_, env) = await online()
        let owner = try #require(env.cache.owner)
        await env.vouchers.keepOne(try OfflineSample.att("v1"), bookID: "b", owner: owner) { _ in Data(count: 100) }
        let slow = FakeTransport()
        slow.reply("getMe", .init(status: 200, body: OfflineSample.me))
        let there = self.env(slow)
        await there.session.refresh()
        slow.reply("getAttachment", .init(status: 404, body: #"{"error":{"code":"not_found","message":"x","details":{}}}"#))
        let asked = slow.requests.count
        var shown: [VoucherPage.Opened] = [], requestsWhenReady: Int?
        await VoucherPage.open("v1", env: there, bookStore: BookStore(bookID: "b", env: there)) { state in
            shown.append(state)
            if case .ready = state { requestsWhenReady = slow.requests.count }
        }
        #expect(requestsWhenReady == asked)
        #expect(shown.count == 3 && shown.last == .failed)
    }

    @Test func loggingOutOrAnExpiredSessionClearsTheVouchers() async throws {
        let (t, env) = await online()
        let owner = try #require(env.cache.owner)
        await env.vouchers.keepOne(try OfflineSample.att("v1"), bookID: "b", owner: owner) { _ in Data(count: 5) }
        #expect(!env.vouchers.saved(owner: owner).isEmpty)
        t.reply("logout", .init(status: 204, body: nil))
        await env.session.logout()
        #expect(env.vouchers.index == Vouchers.Index())
        #expect(env.cache.owner == nil)
    }

    @Test func aBookThatCannotBeOpenedLosesItsVouchers() async throws {
        let (_, env) = await online()
        let owner = try #require(env.cache.owner)
        await env.vouchers.keepOne(try OfflineSample.att("v1"), bookID: "b", owner: owner) { _ in Data(count: 5) }
        let router = AppRouter()
        router.onLostBook = { [vouchers = env.vouchers] in vouchers.removeBook($0) }
        router.open(book: "b")
        router.leaveBook(because: APIError(status: 404, code: .notFound, message: "x"))
        #expect(env.vouchers.saved(owner: owner).isEmpty)
        #expect(router.homeNotice == .notFound)
    }

    @Test func theBookWarmUpKeepsTheVouchersOfItsBookingsAndSeenDays() async throws {
        let (t, env) = await online()
        let list = BookingsStoreWriteTests.listJSON.replacingOccurrences(of: #""status":"todo"}"#,
                                                                         with: #""status":"todo","attachment_ids":["v1"]}"#)
        t.reply("listBookings", .init(status: 200, body: list))
        t.reply("getDay", .init(status: 200, body: ItinerarySample.day([try json(ItinerarySample.item("s", extra: ""))
            .replacingOccurrences(of: #""attachment_ids":[]"#, with: #""attachment_ids":["v2"]"#)])))
        t.reply("getAttachment", .init(status: 200, body: OfflineSample.attachment("v1")))
        t.reply("getAttachment", .init(status: 200, body: OfflineSample.attachment("v2", mime: "application/pdf")))
        let book = BookStore(bookID: "b", env: env)
        await book.itinerary.day("2026-12-13").load()
        await book.keepVouchers(env: env) { Data(count: $0.hasSuffix("thumb") ? 10 : 100) }
        let owner = try #require(env.cache.owner)
        #expect(env.vouchers.saved(owner: owner) == ["v1", "v2"])
        #expect(env.vouchers.index.entries["v2"]?.files == [.content])
        // 同一天再来一次：都齐了，不再取描述。
        let before = t.requests.count
        t.reply("listBookings", .init(status: 200, body: list))
        await book.keepVouchers(env: env) { _ in nil }
        #expect(t.requests.count == before + 1)
        // 离线时不做（预订清单是旧的）。
        let off = await offline()
        let again = BookStore(bookID: "b", env: off)
        await again.keepVouchers(env: off) { _ in nil }
        #expect(off.vouchers.saved(owner: owner) == ["v1", "v2"])
    }

    /// 一个 2×2 的 PNG（当作缩略图）。
    static let png: Data = UIGraphicsImageRenderer(size: CGSize(width: 2, height: 2)).pngData { ctx in
        UIColor.gray.setFill()
        ctx.fill(CGRect(x: 0, y: 0, width: 2, height: 2))
    }

    private func json(_ item: Item) throws -> String {
        String(decoding: try CacheCoding.encoder.encode(item), as: UTF8.self)
    }
}
