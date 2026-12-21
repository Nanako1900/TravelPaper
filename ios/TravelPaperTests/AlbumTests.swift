import CryptoKit
import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 图册的示例数据：字段只写契约要求的。
enum AlbumSample {
    static func photo(_ id: String, by: String = "me", date: String? = "2026-12-10", item: String? = nil,
                      version: Int = 1, filename: String? = nil, preview: String = "ready", mime: String = "image/heic",
                      sha: String = String(repeating: "0", count: 64), size: Int = 1_937_000,
                      taken: String? = "2026-12-10T05:41:00Z", state: String = "ready") -> String {
        let q = { (s: String?) in s.map { "\"\($0)\"" } ?? "null" }
        return """
        {"id":"\(id)","book_id":"b","version":\(version),"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z",
         "updated_by_member_id":"\(by)","uploaded_by_member_id":"\(by)","needs_client_preview":false,
         "filename":"\(filename ?? "IMG_\(id).HEIC")","size":\(size),"sha256":"\(sha)","mime":"\(mime)",
         "taken_at":\(q(taken)),"taken_at_source":"embedded","date":\(q(date)),"item_id":\(q(item)),
         "width":4032,"height":3024,"preview":"\(preview)","state":"\(state)","deleted_at":null}
        """
    }

    static func p(_ id: String, by: String = "me", date: String? = "2026-12-10", item: String? = nil,
                  version: Int = 1) throws -> AlbumPhoto {
        try decodeSchema(photo(id, by: by, date: date, item: item, version: version))
    }

    static func list(_ photos: [String], next: String? = nil) -> String {
        #"{"items":[\#(photos.joined(separator: ","))],"next_cursor":\#(next.map { "\"\($0)\"" } ?? "null")}"#
    }

    static func moved(_ photos: [String]) -> String { #"{"items":[\#(photos.joined(separator: ","))]}"# }

    static let summary = """
    {"total":2,"unsorted":0,"by_date":[{"date":"2026-12-10","count":2}],"by_item":[],"by_member":[],
     "used_bytes":71832000,"quota_bytes":20000000000,"max_file_bytes":200000000}
    """
}

// MARK: - 纯函数（网页 grouping.test.ts 和 AlbumPage 里的判断）

@Suite struct AlbumLogicTests {
    @Test func scopeReadsLikeTheWebURL() {
        // 景点优先于它的那一天，「未归类」只在单独时算。
        let s = AlbumScope(date: "2099-01-02", itemID: "i1", view: .place)
        #expect(s.filter == AlbumFilter(itemID: "i1"))
        #expect(s.filter.query == ["item_id": "i1"])
        #expect(s.defaultPlace == .item(date: "2099-01-02", itemID: "i1"))
        #expect(AlbumScope(date: "2099-01-03").filter.query == ["date": "2099-01-03"])
        #expect(AlbumScope(unsorted: true).filter.query == ["unsorted": "true"])
        #expect(AlbumScope(date: "2099-01-03", unsorted: true).unsorted == false)
        #expect(AlbumScope(date: "nope").date == nil)
        #expect(AlbumScope().defaultPlace == .auto)
        #expect(AlbumScope().isAll)
        #expect(AlbumScope(date: "2099-01-03").defaultPlace == .day("2099-01-03"))
        #expect(AlbumFilter().keyPart == "{}")
        #expect(AlbumFilter(date: "2099-01-03", itemID: "i").keyPart == #"{"date":"2099-01-03","item_id":"i"}"#)
    }

    @Test func groupsByDayUnsortedLastAndByPlaceInTheDaysOrder() throws {
        let photos = [
            try AlbumSample.p("1", date: "2099-01-01", item: "b"),
            try AlbumSample.p("2", date: "2099-01-01", item: nil),
            try AlbumSample.p("3", date: nil, item: nil),
            try AlbumSample.p("4", date: "2099-01-01", item: "a"),
        ]
        let days = AlbumLogic.group(photos, itemOrder: ["a": 0, "b": 1])
        #expect(days.map(\.date) == ["2099-01-01", nil])
        #expect(days[0].places.map(\.itemID) == ["a", "b", nil])
        #expect(days[0].places.map { $0.photos.map(\.id) } == [["4"], ["1"], ["2"]])
        #expect(days[1].photos.map(\.id) == ["3"])
        // 不认识的景点在认识的后面、没归到景点的前面。
        let unknown = AlbumLogic.group([try AlbumSample.p("5", item: "z"), try AlbumSample.p("6", item: nil),
                                        try AlbumSample.p("7", item: "a")], itemOrder: ["a": 0])
        #expect(unknown[0].places.map(\.itemID) == ["a", "z", nil])
    }

    @Test func wallBlocksByDayByPlaceAndFlat() throws {
        let photos = [try AlbumSample.p("1", item: "a"), try AlbumSample.p("2", item: nil),
                      try AlbumSample.p("3", date: nil)]
        let groups = AlbumLogic.group(photos, itemOrder: ["a": 0])
        let byDay = AlbumLogic.blocks(groups, view: .day, flat: false)
        #expect(byDay.map(\.id) == ["d|2026-12-10", "g|2026-12-10", "d|unsorted", "g|unsorted"])
        #expect(byDay.map(\.top) == [0, 8, 20, 8])
        let byPlace = AlbumLogic.blocks(groups, view: .place, flat: false)
        #expect(byPlace.map(\.id) == ["d|2026-12-10", "p|2026-12-10|a", "g|2026-12-10|a", "p|2026-12-10|none",
                                      "g|2026-12-10|none", "d|unsorted", "g|unsorted"])
        #expect(byPlace.map(\.top) == [0, 8, 6, 8, 6, 20, 8])
        let flat = AlbumLogic.blocks(AlbumLogic.group([try AlbumSample.p("1", item: "a")], itemOrder: [:]),
                                     view: .day, flat: true)
        #expect(flat.map(\.id) == ["g|2026-12-10"])
        #expect(flat.map(\.top) == [0])
    }

    @Test func helpers() throws {
        #expect(AlbumLogic.fileKind("IMG_0001.dng") == "DNG")
        #expect(AlbumLogic.fileKind("no-extension") == "?")
        #expect(AlbumLogic.fileKind("a.toolongext") == "?")
        #expect(AlbumLogic.canDelete([try AlbumSample.p("1", by: "me")], me: "me"))
        #expect(!AlbumLogic.canDelete([try AlbumSample.p("1", by: "me"), try AlbumSample.p("2", by: "you")], me: "me"))
        #expect(!AlbumLogic.canDelete([], me: "me"))
        #expect(AlbumLogic.chunks(Array(0..<401)).map(\.count) == [200, 200, 1])
    }

    /// 网页 formatBytes：十进制。
    @Test func formatsBytesLikeTheWeb() {
        #expect(AlbumLogic.formatBytes(71_832_000) == "71.8 MB")
        #expect(AlbumLogic.formatBytes(20_000_000_000) == "20 GB")
        #expect(AlbumLogic.formatBytes(1_500_000_000) == "1.5 GB")
        #expect(AlbumLogic.formatBytes(1_937_000) == "1.9 MB")
        #expect(AlbumLogic.formatBytes(25_300_000) == "25.3 MB")
        #expect(AlbumLogic.formatBytes(2_000_000) == "2 MB")
        #expect(AlbumLogic.formatBytes(150_400_000) == "150 MB")
        #expect(AlbumLogic.formatBytes(1000) == "1 KB")
        #expect(AlbumLogic.formatBytes(300) == "1 KB")
        #expect(AlbumLogic.formatBytes(99_400) == "99 KB")
    }

    @Test func namesDaysPlacesPeopleAndWhere() throws {
        let item = """
        {"id":"a",\(Sample.stamp),"date":"2026-12-10","sort":"a","title":"老街散步","type":"sight","time":\(Sample.exact("10:00")),
         "links":[],"estimate_per_person":false,"participant_ids":[],"needs_booking":false,"highlight":false,"attachment_ids":[]}
        """
        let day = try decodeSchema(ItinerarySample.day([item]), as: DayDetail.self)
        let names = AlbumNames(dates: ["2026-12-10", "2026-12-11"], days: [day], members: try ItinerarySample.members(),
                               timezone: "Asia/Tokyo")
        #expect(names.day("2026-12-11") == "第2天 · 12/11 周五")
        #expect(names.day("2026-12-31") == "12/31 周四")
        #expect(names.place("a") == "老街散步")
        #expect(names.place("gone") == nil)
        #expect(names.member("he") == "小禾")
        #expect(names.member("nobody") == "已退出")
        #expect(names.dayChoices.map(\.label) == ["第1天 12/10", "第2天 12/11"])
        let photo = try AlbumSample.p("1", by: "he", date: "2026-12-10", item: "a")
        #expect(names.where(photo) == "第1天 · 12/10 周四 · 老街散步")
        #expect(names.where(try AlbumSample.p("2", date: nil)) == "未归类")
        #expect(names.taken(photo) == "拍摄于 12/10 14:41")
        #expect(names.tileLabel(photo, selecting: false)
            == "看大图：IMG_1.HEIC，小禾 拍的，拍摄于 12/10 14:41，归在 第1天 · 12/10 周四 · 老街散步")
        #expect(names.tileLabel(photo, selecting: true).hasPrefix("选中 IMG_1.HEIC，"))
        #expect(names.placeLabel(.auto) == "按拍摄时间自动归到那一天")
        #expect(names.placeLabel(.unsorted) == "未归类")
        #expect(names.placeLabel(.day("2026-12-10")) == "第1天 · 12/10 周四")
        #expect(names.placeLabel(.item(date: "2026-12-10", itemID: "a")) == "第1天 · 12/10 周四 · 老街散步")
    }

    @Test func conditionalCopy() {
        #expect(AlbumCopy.selected(0) == "点照片来选")
        #expect(AlbumCopy.selected(2) == "已选 2 张")
    }

    @Test func placesAsTheAPIWantsThem() throws {
        #expect(AlbumPlace(date: "d", itemID: "i") == .item(date: "d", itemID: "i"))
        #expect(AlbumPlace(date: "d", itemID: nil) == .day("d"))
        #expect(AlbumPlace(date: nil, itemID: nil) == .auto)
        #expect(AlbumPlace.current(of: try AlbumSample.p("1", date: nil)) == .unsorted)
        #expect(AlbumPlace.current(of: try AlbumSample.p("1", item: "i")) == .item(date: "2026-12-10", itemID: "i"))
        let body = String(decoding: try AlbumStore.moveBody([try AlbumSample.p("1", version: 3)], .unsorted), as: UTF8.self)
        #expect(body == #"{"destination":{"date":null,"item_id":null},"photos":[{"id":"1","version":3}]}"#)
        let day = String(decoding: try AlbumStore.moveBody([try AlbumSample.p("1")], .day("2026-12-11")), as: UTF8.self)
        #expect(day.contains(#""destination":{"date":"2026-12-11"}"#))
    }

    /// 下载回来的文件名：`filename*` 优先，去掉路径，不能用时用备用的名字。
    @Test func downloadNames() {
        #expect(ContentDisposition.filename("attachment; filename*=UTF-8''IMG_1001.HEIC", fallback: "x") == "IMG_1001.HEIC")
        #expect(ContentDisposition.filename(#"attachment; filename="album.zip""#, fallback: "x") == "album.zip")
        #expect(ContentDisposition.filename("attachment; filename*=UTF-8''%E7%A4%BA%E4%BE%8B.zip", fallback: "x") == "示例.zip")
        #expect(ContentDisposition.filename(#"attachment; filename="a.zip"; filename*=UTF-8''b.zip"#, fallback: "x") == "b.zip")
        #expect(ContentDisposition.filename(#"attachment; filename="../../etc/passwd""#, fallback: "x") == "passwd")
        #expect(ContentDisposition.filename(#"attachment; filename="..""#, fallback: "album.zip") == "album.zip")
        #expect(ContentDisposition.filename(nil, fallback: "IMG_1.HEIC") == "IMG_1.HEIC")
        #expect(ContentDisposition.filename("attachment", fallback: "a/b.zip") == "b.zip")
    }
}

// MARK: - 下载用的假网络（URLSession 的下载任务不经过 FakeTransport）

/// 按路径回答的假网络，记下收到的请求。每个测试用自己的书号，互不干扰。
final class StubURLProtocol: URLProtocol {
    struct Stub: Sendable {
        var status = 200
        var headers: [String: String] = [:]
        var body = Data()
    }

    static let stubs = Mutex<[String: Stub]>([:])
    static let seen = Mutex<[URLRequest]>([])

    static func session() -> URLSession {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [StubURLProtocol.self]
        return URLSession(configuration: config)
    }

    static func requests(under prefix: String) -> [URLRequest] {
        seen.withLock { $0.filter { $0.url?.path.hasPrefix(prefix) == true } }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let request = self.request
        Self.seen.withLock { $0.append(request) }
        guard let url = request.url, let stub = Self.stubs.withLock({ $0[url.path] }),
              let response = HTTPURLResponse(url: url, statusCode: stub.status, httpVersion: "HTTP/1.1",
                                             headerFields: stub.headers) else {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: stub.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

/// 假的相册：记下交给它的文件的 SHA-256、名字和格式；可以拒绝权限或者不收。
final class FakePhotoLibrary: PhotoLibraryWriter {
    struct Added: Sendable {
        let sha256: String
        let filename: String
        let uniformType: String?
        let path: String
    }

    let allow: Bool
    let refuse: Bool
    let added = Mutex<[Added]>([])
    let asked = Mutex(0)

    init(allow: Bool = true, refuse: Bool = false) {
        self.allow = allow
        self.refuse = refuse
    }

    func requestAddOnly() async -> Bool {
        asked.withLock { $0 += 1 }
        return allow
    }

    func addPhoto(fileURL: URL, filename: String, uniformType: String?) async throws {
        if refuse { throw CocoaError(.fileWriteUnknown) }
        let data = try Data(contentsOf: fileURL)
        let sha = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
        added.withLock { $0.append(Added(sha256: sha, filename: filename, uniformType: uniformType, path: fileURL.path)) }
    }
}

// MARK: - 仓库对象的写入（网页 AlbumPage.test 的多选、删除、改归属、下载）

@Suite(.serialized) @MainActor struct AlbumStoreTests {
    func env(_ t: FakeTransport, session: URLSession = .shared, cache: LocalCache = LocalCache.make(inMemory: true))
        -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let api = APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: NoAuth(), session: session,
                            network: NetworkState(startMonitoring: false), transport: t)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: api, cache: cache)
    }

    func store(_ env: AppEnvironment, book: String = "b", writer: any PhotoLibraryWriter = FakePhotoLibrary()) -> AlbumStore {
        AlbumStore(bookID: book, env: env, summary: ItineraryStore(bookID: book, env: env).album, writer: writer)
    }

    func header(_ r: HTTPRequest, _ name: String) -> String? { r.headerFields[HTTPField.Name(name)!] }
    func compact(_ s: String?) -> String { (s ?? "").filter { !$0.isWhitespace } }
    func last(_ t: FakeTransport, _ suffix: String) -> (HTTPRequest, String?)? {
        t.requests.last { $0.0.path?.hasSuffix(suffix) == true }
    }

    @Test func moveToUnsortedSendsNullsWithCSRFOnlyAndReloadsTheAlbum() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        t.reply("moveAlbumPhotos", .init(status: 200, body: AlbumSample.moved([AlbumSample.photo("1", date: nil, version: 2)])))
        let ok = await album.move([try AlbumSample.p("1", by: "he", item: "a")], to: .unsorted)
        #expect(ok)
        let (r, body) = try #require(last(t, "/album/photos/move"))
        #expect(r.method == .post)
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(header(r, "If-Match") == nil)
        #expect(header(r, "Idempotency-Key") == nil)
        #expect(compact(body) == #"{"destination":{"date":null,"item_id":null},"photos":[{"id":"1","version":1}]}"#)
        #expect(env.toasts.current?.message == "已移动 1 张")
        #expect(env.toasts.current?.undo == nil)
        // 写完图册的每一份重新读（网页 invalidate keys.album）。
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/album") == true })
        #expect(t.requests.contains { $0.0.path?.contains("state=deleted") == true })
    }

    @Test func deleteOffersUndoThatRestoresTheDeletedVersions() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        t.reply("deleteAlbumPhotos", .init(status: 200, body: AlbumSample.moved([
            AlbumSample.photo("1", version: 2), AlbumSample.photo("2", version: 5),
        ])))
        let ok = await album.delete([try AlbumSample.p("1"), try AlbumSample.p("2", version: 4)])
        #expect(ok)
        let (r, body) = try #require(last(t, "/album/photos/delete"))
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(compact(body).contains(#"{"id":"1","version":1}"#))
        #expect(compact(body).contains(#"{"id":"2","version":4}"#))
        #expect(env.toasts.current?.message == "已删除 2 张")
        let undo = try #require(env.toasts.current?.undo)
        t.reply("restoreAlbumPhotos", .init(status: 200, body: AlbumSample.moved([
            AlbumSample.photo("1", version: 3), AlbumSample.photo("2", version: 6),
        ])))
        await undo()
        let (_, restoreBody) = try #require(last(t, "/album/photos/restore"))
        // 撤回带的是删除之后的版本。
        #expect(compact(restoreBody).contains(#"{"id":"1","version":2}"#))
        #expect(compact(restoreBody).contains(#"{"id":"2","version":5}"#))
        #expect(env.toasts.current?.message == "已恢复 2 张")
    }

    @Test func aConflictSaysSoAndReloads() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        t.reply("deleteAlbumPhotos", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":{"id":"1","version":7}}}}"#))
        let before = t.requests.count
        let ok = await album.delete([try AlbumSample.p("1")])
        #expect(!ok)
        #expect(env.toasts.current?.message == "有人刚改过这条。")
        #expect(env.toasts.current?.undo == nil)
        #expect(t.requests.count > before + 1, "冲突之后也重新读，拿到新的版本")
        #expect(!album.writing)
    }

    @Test func writesGoInBatchesOf200() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        let photos = try (0..<201).map { try AlbumSample.p("p\($0)") }
        t.reply("moveAlbumPhotos", .init(status: 200, body: AlbumSample.moved((0..<200).map { AlbumSample.photo("p\($0)") })))
        t.reply("moveAlbumPhotos", .init(status: 200, body: AlbumSample.moved([AlbumSample.photo("p200")])))
        #expect(await album.move(photos, to: .day("2026-12-11")))
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/photos/move") == true }.count == 2)
        #expect(env.toasts.current?.message == "已移动 201 张")
    }

    @Test func givingUpAnUnfinishedOneDeletesItWithIfMatch() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        t.reply("deleteAlbumPhoto", .init(status: 204, body: nil))
        t.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([])))
        await album.giveUp(try AlbumSample.p("u1", version: 3))
        let (r, _) = try #require(last(t, "/album/photos/u1"))
        #expect(r.method == .delete)
        #expect(header(r, "If-Match") == "\"3\"")
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(album.pendingError == nil)
        #expect(album.pending.value?.items.isEmpty == true)
    }

    @Test func pagesLoadMoreWithTheCursorAndTheSameFilter() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        t.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([AlbumSample.photo("1")], next: "c1")))
        t.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([AlbumSample.photo("2")])))
        let pages = album.pages(AlbumFilter(date: "2026-12-10"))
        #expect(album.pages(AlbumFilter(date: "2026-12-10")) === pages)
        await pages.reload()
        #expect(pages.hasMore)
        await pages.loadMore()
        #expect(pages.items.map(\.id) == ["1", "2"])
        #expect(!pages.hasMore)
        let second = try #require(t.requests.last?.0.path)
        #expect(second.contains("cursor=c1") && second.contains("date=2026-12-10") && second.contains("limit=100"))
    }

    @Test func tooManyForOneTicketSaysSoWithoutAsking() async throws {
        let t = FakeTransport()
        let env = env(t)
        let album = store(env)
        let url = await album.zip(.ids((0...AlbumLogic.maxSelection).map { "p\($0)" }), tag: "selection")
        #expect(url == nil)
        #expect(env.toasts.current?.message == "一次最多 10000 张，少选一些。")
        #expect(t.requests.isEmpty)
    }

    /// 勾选的几张：先领凭据，再用凭据下载压缩包，文件名照 Content-Disposition（网页「downloads the chosen ones as one ZIP」）。
    @Test func chosenPhotosDownloadAsOneZipThroughATicket() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        let album = store(env, book: "zip1")
        t.reply("createAlbumDownload", .init(status: 201, body: #"{"selection":"tkt_abc","expires_at":"2026-12-01T00:05:00Z"}"#))
        let zip = Data("PK\u{3}\u{4}zip".utf8)
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/zip1/album/download"] = .init(headers: ["Content-Disposition": #"attachment; filename="album.zip""#],
                                                           body: zip)
        }
        let file = try #require(await album.zip(.ids(["1", "2"]), tag: "selection"))
        defer { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
        #expect(file.lastPathComponent == "album.zip")
        #expect(try Data(contentsOf: file) == zip)
        let (r, body) = try #require(last(t, "/album/downloads"))
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(compact(body) == #"{"ids":["1","2"]}"#)
        let sent = try #require(StubURLProtocol.requests(under: "/api/v1/books/zip1").last)
        #expect(sent.url?.query == "selection=tkt_abc")
        #expect(album.zipping == nil)
    }

    /// 一天、整本按筛选下载；服务端说已经有一个在下载时，一句中文（网页「says so in words when a ZIP is already on its way」）。
    @Test func aZipAlreadyOnItsWayIsSaidInWords() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        let album = store(env, book: "zip2")
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/zip2/album/download"] = .init(
                status: 409, headers: ["Content-Type": "application/json"],
                body: Data(#"{"error":{"code":"download_in_progress","message":"x","details":{}}}"#.utf8))
        }
        let url = await album.zip(.filter(AlbumFilter(date: "2026-12-11")), tag: "here")
        #expect(url == nil)
        #expect(env.toasts.current?.message == "已经有一个压缩包在下载，等它下完再试。")
        let sent = try #require(StubURLProtocol.requests(under: "/api/v1/books/zip2").last)
        #expect(sent.url?.query == "date=2026-12-11")
        #expect(t.requests.isEmpty, "按筛选下载不用领凭据")
    }

    /// 存到手机：交给相册的字节和服务端给的原图逐字节相同（SHA-256 一致），文件名、格式照原图，用完删掉临时文件。
    @Test func savingToPhotosHandsOverTheExactOriginalBytes() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        var bytes = Data(count: 300_000)
        for i in bytes.indices { bytes[i] = UInt8(truncatingIfNeeded: i &* 31 &+ 7) }
        let sha = SHA256.hash(data: bytes).map { String(format: "%02x", $0) }.joined()
        let photo: AlbumPhoto = try decodeSchema(AlbumSample.photo("o1", filename: "IMG_0420.HEIC", sha: sha,
                                                                   size: bytes.count))
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/save1/album/photos/o1/original"] = .init(
                headers: ["Content-Disposition": "attachment; filename*=UTF-8''IMG_0420.HEIC",
                          "Content-Type": "application/octet-stream"], body: bytes)
        }
        let library = FakePhotoLibrary()
        let album = store(env, book: "save1", writer: library)
        let outcome = await album.saveToPhotos(photo)
        #expect(outcome == .saved)
        let added = try #require(library.added.withLock { $0.first })
        #expect(added.sha256 == sha)
        #expect(added.sha256 == photo.sha256)
        #expect(added.filename == "IMG_0420.HEIC")
        #expect(added.uniformType == "public.heic")
        #expect(!FileManager.default.fileExists(atPath: added.path), "临时文件用完删掉")
        #expect(env.toasts.current?.message == "已存到相册（原图原文件）")
        #expect(album.fetching.isEmpty)
        // 地址里没有凭据，只有路径。
        let sent = try #require(StubURLProtocol.requests(under: "/api/v1/books/save1").last)
        #expect(sent.url?.query == nil)
    }

    @Test func savingWithoutPermissionDoesNotDownload() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        let library = FakePhotoLibrary(allow: false)
        let album = store(env, book: "save2", writer: library)
        let outcome = await album.saveToPhotos(try AlbumSample.p("o2"))
        #expect(outcome == .denied)
        #expect(StubURLProtocol.requests(under: "/api/v1/books/save2").isEmpty)
        #expect(env.toasts.current?.message.contains("仅添加照片") == true)
    }

    @Test func photosRefusingTheFileIsSaid() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/save3/album/photos/o3/original"] = .init(body: Data("raw".utf8))
        }
        let album = store(env, book: "save3", writer: FakePhotoLibrary(refuse: true))
        let outcome = await album.saveToPhotos(try AlbumSample.p("o3"))
        #expect(outcome == .refused)
        #expect(env.toasts.current?.message == Copy.ios.album.saveFailed)
    }

    @Test func aMissingOriginalIsAnAPIError() async throws {
        let t = FakeTransport()
        let env = env(t, session: StubURLProtocol.session())
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/save4/album/photos/o4/original"] = .init(
                status: 404, body: Data(#"{"error":{"code":"not_found","message":"x","details":{}}}"#.utf8))
        }
        let album = store(env, book: "save4")
        let url = await album.original(try AlbumSample.p("o4"))
        #expect(url == nil)
        #expect(env.toasts.current?.message == Copy.errorMessages["not_found"])
    }

    @Test func uniformTypesFromTheMimeOrTheName() throws {
        #expect(AlbumSaver.uniformType(try decodeSchema(AlbumSample.photo("1", mime: "image/jpeg"))) == "public.jpeg")
        #expect(AlbumSaver.uniformType(try decodeSchema(AlbumSample.photo("1", filename: "a.png",
                                                                          mime: "application/octet-stream"))) == "public.png")
    }
}

// MARK: - 离线（网页 policy.ts：照片的列表存着，没传完的和删掉的不存）

@Suite @MainActor struct AlbumOfflineTests {
    @Test func theWallStillShowsOfflineButMineDoNot() async throws {
        let cache = LocalCache.make(inMemory: true)
        func env(_ t: FakeTransport) -> AppEnvironment {
            let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                                   resetState: false, inMemoryStore: true)
            return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                                  cache: cache)
        }
        let online = FakeTransport()
        online.reply("getMe", .init(status: 200, body: OfflineSample.me))
        let first = env(online)
        await first.session.refresh()
        online.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([AlbumSample.photo("1")])))
        online.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([AlbumSample.photo("u", filename: "IMG_2050.HEIC")])))
        online.reply("getAlbum", .init(status: 200, body: AlbumSample.summary))
        let a = AlbumStore(bookID: "b", env: first, summary: ItineraryStore(bookID: "b", env: first).album)
        await a.pages(AlbumFilter()).reload()
        await a.pending.load()
        await a.summary.load()
        #expect(a.pending.value?.items.count == 1)

        let off = FakeTransport()
        off.reply("getMe", .init(status: 200, body: OfflineSample.me))
        let second = env(off)
        await second.session.refresh()
        off.failWith = URLError(.notConnectedToInternet)
        let b = AlbumStore(bookID: "b", env: second, summary: ItineraryStore(bookID: "b", env: second).album)
        await b.pages(AlbumFilter()).reload()
        await b.pending.load()
        await b.summary.load()
        #expect(b.pages(AlbumFilter()).items.map(\.id) == ["1"])
        #expect(b.pages(AlbumFilter()).first.showsStale)
        #expect(b.summary.value?.total == 2)
        #expect(b.pending.value == nil)
        #expect(b.pending.error?.code == .network)
    }
}
