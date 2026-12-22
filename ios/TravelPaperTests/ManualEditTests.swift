import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 第 5 段 B 的样本：待整理里的一张、一张配图、一行预订。
enum EditBSample {
    static func attachment(_ id: String = "a1", role: String = "inbox", version: Int = 2, filename: String = "IMG_0412.png",
                           target: String = "null", by: String = "me") -> String {
        """
        {"id":"\(id)","book_id":"b","version":\(version),"created_at":"2026-12-01T00:20:00Z",
         "updated_at":"2026-12-01T00:20:00Z","updated_by_member_id":"\(by)","role":"\(role)","mime":"image/png",
         "size":10,"filename":"\(filename)","taken_at":null,"uploaded_by_member_id":"me","visibility":"private",
         "target":\(target),"photo":null,
         "urls":{"content":"/api/v1/books/b/attachments/\(id)/content","thumb":"/api/v1/books/b/attachments/\(id)/thumb"}}
        """
    }

    static func inbox(_ items: [String], next: String? = nil) -> String {
        #"{"items":[\#(items.joined(separator: ","))],"next_cursor":\#(next.map { "\"\($0)\"" } ?? "null")}"#
    }

    static func conflict(_ current: String) -> String {
        #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(current)}}}"#
    }

    static let png = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13])
    static let jpeg = Data([0xFF, 0xD8, 0xFF, 0xE0, 0, 16, 0x4A, 0x46, 0x49, 0x46, 0, 1])
    static let pdf = Data("%PDF-1.7\n".utf8)

    @MainActor
    static func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true))
    }

    static func header(_ request: HTTPRequest, _ name: String) -> String? {
        request.headerFields[HTTPField.Name(name)!]
    }

    static func json(_ text: String?) throws -> [String: Any] {
        try #require(text.flatMap { try JSONSerialization.jsonObject(with: Data($0.utf8)) as? [String: Any] })
    }
}

// MARK: - fileChecks.test.ts

@Suite struct FileChecksTests {
    @Test func acceptsPhotosAndPDFsUpTo20MB() {
        #expect(FileChecks.check(LocalFile(data: EditBSample.jpeg, name: "小票.jpg")) == nil)
        #expect(FileChecks.check(LocalFile(data: EditBSample.png, name: "截图.png")) == nil)
        #expect(FileChecks.check(LocalFile(data: EditBSample.pdf, name: "订单.pdf")) == nil)
        var big = EditBSample.jpeg
        big.append(Data(count: FileChecks.maxBytes - big.count))
        #expect(FileChecks.check(LocalFile(data: big, name: "大.jpg")) == nil)
    }

    @Test func saysPlainlyWhyAFileCannotGoUp() {
        #expect(FileChecks.check(LocalFile(data: Data("<svg/>".utf8), name: "图.svg")) == "图.svg 不是图片或 PDF，传不了。")
        var big = EditBSample.jpeg
        big.append(Data(count: FileChecks.maxBytes))
        #expect(FileChecks.check(LocalFile(data: big, name: "大.jpg")) == "大.jpg 超过 20 MB，传不了。")
        #expect(FileChecks.check(FileChecks.local(data: Data(), name: "空.png")) == "空.png 是空文件。")
    }

    /// 从「文件」选了一个很大的 PDF：不整个读进内存，只读到刚好超过上限，照样说太大了。
    @Test @MainActor func aHugeFileFromFilesIsNotReadWhole() throws {
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("tp-huge-\(UUID().uuidString).pdf")
        var big = Data("%PDF-1.7\n".utf8)
        big.append(Data(count: FileChecks.maxBytes + 4096))
        try big.write(to: url)
        defer { try? FileManager.default.removeItem(at: url) }
        let file = try #require(FilePickers.read(url))
        #expect(file.data.count == FileChecks.maxBytes + 1)
        #expect(file.mime == "application/pdf")
        #expect(FileChecks.check(file) == Copy.attachments.check.size(file.name))
        // 小的原样读完。
        try Data("%PDF-1.7\n".utf8).write(to: url)
        #expect(FilePickers.read(url)?.data == Data("%PDF-1.7\n".utf8))
        // 空文件也交出去（队列说它是空的）。
        try Data().write(to: url)
        #expect(FilePickers.read(url)?.data.isEmpty == true)
    }

    @Test func refusesAPDFWhereOnlyAPictureWillDo() {
        #expect(FileChecks.check(LocalFile(data: EditBSample.pdf, name: "订单.pdf"), imagesOnly: true)
                == "订单.pdf 不是图片或 PDF，传不了。")
    }

    @Test func knowsTheTypeByItsContent() {
        #expect(FileChecks.sniff(Data("GIF89a".utf8)) == "image/gif")
        #expect(FileChecks.sniff(Data("RIFF\u{0}\u{0}\u{0}\u{0}WEBP".utf8)) == "image/webp")
        #expect(FileChecks.sniff(Data("hello".utf8)) == nil)
        // 名字说是 png、内容是 JPEG：按内容。
        #expect(LocalFile(data: EditBSample.jpeg, name: "x.png").mime == "image/jpeg")
    }
}

// MARK: - photoForm.test.ts

@Suite struct PhotoFormTests {
    @Test func startsAsOurOwnPictureWhichAsksForNothingMore() {
        let v = PhotoForm.Values()
        #expect(v.origin == .own)
        #expect(!PhotoForm.needsSource(.own))
        #expect(PhotoForm.validate(v, isPlace: true).isEmpty)
    }

    @Test func needsASourceAndItsHTTPSAddressForAPictureFromElsewhereOrAnAI() {
        for origin in [PhotoForm.Origin.external, .aiGenerated] {
            let empty = PhotoForm.validate(.init(origin: origin), isPlace: false)
            #expect(empty[.sourceName] == "写上来源，没有来源不能保存")
            #expect(empty[.sourceURL] == "这类图要写来源网址")
        }
        let http = PhotoForm.validate(.init(origin: .external, sourceName: "示例观光协会", sourceURL: "http://example.org/a"),
                                      isPlace: false)
        #expect(http[.sourceURL] == "网址要以 https:// 开头")
        #expect(http[.sourceName] == nil)
        let long = PhotoForm.validate(.init(origin: .external, sourceName: String(repeating: "名", count: 201),
                                            sourceURL: "https://example.org/a"), isPlace: false)
        #expect(long[.sourceName] == "最多 200 个字")
        #expect(PhotoForm.validate(.init(origin: .external, sourceName: "示例", sourceURL: "https://example.org/p.jpg"),
                                   isPlace: false).isEmpty)
    }

    @Test func refusesAnAIPictureOnAStayOrSight() {
        let v = PhotoForm.Values(origin: .aiGenerated, sourceName: "示例工具", sourceURL: "https://example.org")
        #expect(PhotoForm.validate(v, isPlace: true)[.origin] == "AI 生成的图不能当作住处或景点的实景照片。")
        #expect(PhotoForm.validate(v, isPlace: false).isEmpty)
    }

    @Test func sendsOnlyTheOriginForOurOwnPictureAndTheSourceTrimmedForOthers() throws {
        let own = PhotoForm.credit(.init(origin: .own, sourceName: "忽略", sourceURL: "https://x.org"))
        #expect(own == .init(origin: .own))
        let web = PhotoForm.credit(.init(origin: .external, sourceName: "  示例观光协会 ", sourceURL: " https://example.org/a "))
        #expect(web == .init(origin: .external, sourceName: "示例观光协会", sourceUrl: "https://example.org/a"))
    }
}

// MARK: - pages/bookings/forms.ts

@Suite struct BookingFormTests {
    static let row = #"{"id":"k1","book_id":"b","version":3,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"星原山庄 2 晚","status":"todo","due_date":"2026-12-04","free_cancel_until":"2026-12-08"}"#
    static let booked = #"{"id":"k2","book_id":"b","version":5,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"河畔旅舍 2 晚","status":"booked","assignee_member_id":"m2","paid":{"amount":36000,"currency":"JPY"},"confirmation_no":"SAMPLE-0001"}"#

    @Test func addingRequiresATitleAndSendsTrimmedValues() {
        #expect(BookingForm.validate(BookingForm.AddValues())[.title] == "写一下要订什么")
        #expect(BookingForm.validate(BookingForm.AddValues(title: String(repeating: "订", count: 101)))[.title] == "最多 100 个字")
        #expect(BookingForm.validate(BookingForm.AddValues(title: "x", note: String(repeating: "备", count: 501)))[.note]
                == "最多 500 个字")
        let body = BookingForm.addBody(.init(title: "  办电话卡 ", dueDate: "", note: "  "))
        #expect(body.title == "办电话卡")
        #expect(body.dueDate == nil)
        #expect(body.note == nil)
    }

    @Test func editingSendsOnlyWhatChanged() throws {
        let b: Booking = try decodeSchema(Self.row)
        var v = BookingForm.editDefaults(b, currency: "JPY")
        #expect(v.title == "星原山庄 2 晚" && v.assignee == "" && v.dueDate == "2026-12-04" && v.currency == "JPY")
        #expect(BookingForm.editPatch(b, v).isEmpty)
        v.title = " 星原山庄 两晚 "
        v.dueDate = ""
        v.assignee = "me"
        v.amount = "100" // 还没订：实付不发。
        let patch = BookingForm.editPatch(b, v)
        #expect(patch == ["title": .string("星原山庄 两晚"), "due_date": .null, "assignee_member_id": .string("me")])
    }

    @Test func aBookedRowCanChangeWhatWasPaid() throws {
        let b: Booking = try decodeSchema(Self.booked)
        var v = BookingForm.editDefaults(b, currency: "CNY")
        #expect(v.amount == "36000" && v.currency == "JPY" && v.confirmationNo == "SAMPLE-0001")
        #expect(BookingForm.editPatch(b, v).isEmpty)
        v.amount = "36,500"
        v.confirmationNo = ""
        #expect(BookingForm.editPatch(b, v) == ["paid": .object(["amount": .int(36500), "currency": .string("JPY")]),
                                                "confirmation_no": .null])
        v.amount = ""
        #expect(BookingForm.editPatch(b, v)["paid"] == .null)
        v.amount = "12.5"
        #expect(BookingForm.validate(v)[.amount] == "写一个整数，比如 36000")
    }

    @Test func otherWritesFollowTheStatus() throws {
        let todo: Booking = try decodeSchema(Self.row.replacingOccurrences(of: #""status":"todo""#,
                                                                           with: #""status":"todo","assignee_member_id":"me""#))
        #expect(BookingForm.otherWrites(todo, me: "me").map(\.kind) == [.unclaim, .drop, .delete])
        #expect(BookingForm.otherWrites(todo, me: "m2").map(\.kind) == [.drop, .delete])
        let booked: Booking = try decodeSchema(Self.booked)
        #expect(BookingForm.otherWrites(booked, me: "me").map(\.kind) == [.reopen, .delete])
    }
}

// MARK: - pages/inbox/targets.ts

@Suite struct InboxTargetsTests {
    @Test func describesEachKindAndSearchesTheDetailToo() throws {
        let book = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
        let bookings: [Booking] = [try decodeSchema(BookingFormTests.row), try decodeSchema(BookingFormTests.booked)]
        let options = InboxTargets.bookings(bookings)
        #expect(options.map(\.label) == ["星原山庄 2 晚", "河畔旅舍 2 晚"])
        #expect(options.map(\.detail) == ["待订", "已订"])
        #expect(InboxTargets.filter(options, query: " 已订 ").map(\.id) == ["k2"])
        #expect(InboxTargets.filter(options, query: "").count == 2)
        let day: DayDetail = try decodeSchema(EditSample.day([EditSample.museum, EditSample.lunch]))
        let items = InboxTargets.items([day])
        #expect(items.map(\.detail) == ["12/10 周四 · 10:00", "12/10 周四 · 12:00"])
        #expect(items.first?.target == AttachmentTarget(_type: .item, id: "a"))
        _ = book
    }
}

// MARK: - 写入（假的服务端）

/// 预订的改、删、加：带对头，版本冲突时留着对方的版本（BookingsEdit.test.tsx）。
@Suite @MainActor struct BookingEditWriteTests {
    func loaded(_ t: FakeTransport) async throws -> (BookingsStore, AppEnvironment, Booking) {
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        let env = EditBSample.env(t)
        let store = BookingsStore(bookID: "b", env: env)
        await store.list.load()
        return (store, env, try #require(store.list.value?.items.first))
    }

    func overview() -> Resource<BookOverview> {
        Resource(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
    }

    @Test func editsWithIfMatchAndOnlyTheChangedFieldsThenUndoes() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        let saved = BookingsStoreWriteTests.rowJSON.replacingOccurrences(of: "星原山庄 2 晚", with: "星原山庄 两晚")
        t.reply("patchBooking", .init(status: 200, body: saved, headers: ["X-Change-Set": "cs-9"]))
        let outcome = await store.run(booking, .edit(["title": .string("星原山庄 两晚"), "due_date": .null]), env: env,
                                      overview: overview())
        guard case .saved = outcome else { Issue.record("expected saved, got \(outcome)"); return }
        let (request, body) = try #require(t.requests.first { $0.0.method == .patch })
        #expect(EditBSample.header(request, "If-Match") == "\"3\"")
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        let json = try EditBSample.json(body)
        #expect(json["title"] as? String == "星原山庄 两晚")
        #expect(json["due_date"] is NSNull)
        #expect(json.count == 2)
        #expect(store.list.value?.items.first?.title == "星原山庄 两晚")
        #expect(env.toasts.current?.message == "已保存")
        t.reply("revertChangeSet", .init(status: 200, body: #"{"reverted_change_set_id":"cs-10","changes":1}"#))
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        await env.toasts.current?.undo?()
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/changes/cs-9/revert") == true })
        #expect(store.list.value?.items.first?.title == "星原山庄 2 晚")
    }

    @Test func dropAndReopenAreStatusPatches() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("patchBooking", .init(status: 200, body: BookingsStoreWriteTests.rowJSON
            .replacingOccurrences(of: #""status":"todo""#, with: #""status":"dropped""#)))
        await store.run(booking, .drop, env: env, overview: overview())
        #expect(try EditBSample.json(t.requests.last { $0.0.method == .patch }?.1) as NSDictionary == ["status": "dropped"])
        #expect(env.toasts.current?.message == "已标为不用了")
        #expect(store.list.value?.items.first?.status == .dropped)
    }

    @Test func deletesIntoTheTrashWithIfMatch() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("deleteBooking", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-d"]))
        #expect(await store.run(booking, .delete, env: env, overview: overview()) == .removed)
        let request = try #require(t.requests.first { $0.0.method == .delete }?.0)
        #expect(EditBSample.header(request, "If-Match") == "\"3\"")
        #expect(store.list.value?.items.isEmpty == true)
        #expect(env.toasts.current?.message == "已删除")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func anEditOnANewerVersionKeepsTheirsAndCanKeepMine() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        let theirs = BookingsStoreWriteTests.rowJSON.replacingOccurrences(of: #""version":4"#, with: #""version":6"#)
            .replacingOccurrences(of: #""updated_by_member_id":"me""#, with: #""updated_by_member_id":"m2""#)
        t.reply("patchBooking", .init(status: 409, body: EditBSample.conflict(theirs)))
        let patch: [String: JSONValue] = ["note": .string("要带护照")]
        #expect(await store.run(booking, .edit(patch), env: env, overview: overview(), quiet: true) == .conflict)
        #expect(store.conflict?.write == .edit(patch))
        #expect(store.conflict?.theirs.version == 6)
        #expect(Copy.bookings.anyway[BookingsStore.Kind.edit.rawValue] == "还是用我的")
        t.reply("patchBooking", .init(status: 200, body: theirs.replacingOccurrences(of: #""version":6"#, with: #""version":7"#)))
        await store.useMine(env: env, overview: overview())
        let second = try #require(t.requests.last { $0.0.method == .patch })
        #expect(EditBSample.header(second.0, "If-Match") == "\"6\"")
        #expect(try EditBSample.json(second.1)["note"] as? String == "要带护照")
        #expect(store.conflict == nil)
    }

    @Test func aFailedWriteFromASheetSaysWhyThereNotInAToast() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.failWith = URLError(.notConnectedToInternet)
        let outcome = await store.run(booking, .edit(["title": .string("x")]), env: env, overview: overview(), quiet: true)
        guard case .failed(let text) = outcome else { Issue.record("expected failed"); return }
        #expect(!text.isEmpty)
        #expect(env.toasts.current == nil)
    }

    @Test func addsABookingWithAnIdempotencyKeyThenReadsTheListAgain() async throws {
        let t = FakeTransport()
        let (store, env, _) = try await loaded(t)
        t.reply("createBooking", .init(status: 201, body: BookingsStoreWriteTests.rowJSON, headers: ["X-Change-Set": "cs-a"]))
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        let failure = await store.create(BookingForm.addBody(.init(title: "办电话卡", dueDate: "2026-12-09")),
                                         key: "add-key", env: env, overview: overview())
        #expect(failure == nil)
        let (request, body) = try #require(t.requests.first { $0.0.method == .post })
        // 面板给的键：没加上再点一次时还是它，服务端收到过的话不会多出一项。
        #expect(EditBSample.header(request, "Idempotency-Key") == "add-key")
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        let json = try EditBSample.json(body)
        #expect(json["title"] as? String == "办电话卡")
        #expect(json["due_date"] as? String == "2026-12-09")
        #expect(env.toasts.current?.message == "已加上")
        #expect(t.requests.filter { $0.0.method == .get && $0.0.path?.contains("/bookings") == true }.count == 2)
    }

    /// 标为已订并记到账本：那一行连上了一笔账，账要重新读（BookingsExpense.test.tsx）。
    @Test func markingBookedWithAnExpenseReadsTheLedgerAgain() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        var reloaded = 0
        store.expenseChanged = { reloaded += 1 }
        t.reply("markBookingBooked", .init(status: 200, body: BookingsStoreWriteTests.rowJSON
            .replacingOccurrences(of: #""status":"todo""#, with: #""status":"booked","expense_id":"e9""#)))
        var form = BookingsLogic.MarkForm(currency: "JPY")
        form.amount = "3000"
        form.recordExpense = true
        let outcome = await store.run(booking, .markBooked(try form.validate().get()), env: env, overview: overview(),
                                      message: Copy.ledger.entry.recorded)
        guard case .saved(let saved) = outcome else { Issue.record("expected saved"); return }
        #expect(saved.expenseId == "e9")
        #expect(reloaded == 1)
        // 没有连上账的写入不重新读账。
        t.reply("patchBooking", .init(status: 200, body: BookingsStoreWriteTests.rowJSON
            .replacingOccurrences(of: #""status":"todo""#, with: #""status":"booked","expense_id":"e9""#)))
        await store.run(saved, .edit(["note": .string("x")]), env: env, overview: overview())
        #expect(reloaded == 1)
    }

    /// 撤回「标为已订并记到账本」：那笔账也撤了，账要重新读（网页撤回后这本书的查询都重新取）。
    @Test func undoingMarkBookedWithAnExpenseReadsTheLedgerAgain() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        var reloaded = 0
        store.expenseChanged = { reloaded += 1 }
        t.reply("markBookingBooked", .init(status: 200, body: BookingsStoreWriteTests.rowJSON
            .replacingOccurrences(of: #""status":"todo""#, with: #""status":"booked","expense_id":"e9""#),
            headers: ["X-Change-Set": "cs-m"]))
        var form = BookingsLogic.MarkForm(currency: "JPY")
        form.amount = "3000"
        form.recordExpense = true
        _ = await store.run(booking, .markBooked(try form.validate().get()), env: env, overview: overview())
        #expect(reloaded == 1)
        t.reply("revertChangeSet", .init(status: 200, body: #"{"change_set":null,"results":[{"op_id":"o1","outcome":"reverted","reason":null}]}"#))
        t.reply("listBookings", .init(status: 200, body: BookingsStoreWriteTests.listJSON))
        await env.toasts.current?.undo?()
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/changes/cs-m/revert") == true })
        #expect(reloaded == 2)
    }
}

/// 附件和配图的写入（Attachments.test.tsx、InboxPage.test.tsx、Photos.test.tsx 的请求部分）。
@Suite @MainActor struct AttachmentWriteTests {
    @Test func uploadsAreMultipartWithTheTargetAndTheOriginalBytes() async throws {
        let t = FakeTransport()
        let api = makeAPI(t)
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment(role: "voucher"), headers: ["X-Change-Set": "cs-1"]))
        let (a, cs) = try await AttachmentAPI.upload(api: api, bookID: "b", file: LocalFile(data: EditBSample.png, name: "订单.png"),
                                                     target: .init(_type: .booking, id: "k1"), changeSet: "cs-0", key: "key-1")
        #expect(a.id == "a1" && cs == "cs-1")
        let (request, body) = try #require(t.requests.first)
        #expect(request.method == .post)
        #expect(EditBSample.header(request, "Idempotency-Key") == "key-1")
        #expect(EditBSample.header(request, "X-Change-Set") == "cs-0")
        #expect(EditBSample.header(request, "If-Match") == nil)
        let text = try #require(body)
        let compact = text.filter { !$0.isWhitespace }
        #expect(text.contains(#"form-data; name="target"; filename="blob""#))
        #expect(compact.contains(#"{"id":"k1","type":"booking"}"#))
        // `name` 在 `filename` 前面（有的服务端只认这个次序）。
        #expect(text.contains(#"form-data; name="file"; filename="订单.png""#))
        #expect(text.lowercased().contains("content-type: image/png"))
    }

    @Test func aBatchIsOneChangeSetAndRefusedFilesNeverLeave() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment("a1"), headers: ["X-Change-Set": "cs-1"]))
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment("a2"), headers: ["X-Change-Set": "cs-1"]))
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        var refreshed = 0
        uploads.refresh = { refreshed += 1 }
        uploads.add([LocalFile(data: EditBSample.png, name: "一.png"), LocalFile(data: Data("x".utf8), name: "说明.txt"),
                     LocalFile(data: EditBSample.jpeg, name: "二.jpg")])
        #expect(uploads.entries.first { $0.file.name == "说明.txt" }?.status == .rejected)
        for _ in 0..<200 where uploads.entries.contains(where: { $0.status != .rejected }) { await Task.yield() }
        try await Task.sleep(for: .milliseconds(50))
        let sent = t.requests.filter { $0.0.method == .post }
        #expect(sent.count == 2)
        #expect(EditBSample.header(sent[0].0, "X-Change-Set") == nil)
        #expect(EditBSample.header(sent[1].0, "X-Change-Set") == "cs-1")
        #expect(uploads.uploaded == ["a1", "a2"])
        #expect(uploads.entries.map(\.file.name) == ["说明.txt"])
        #expect(env.toasts.current?.message == "2 张放进待整理了")
        #expect(refreshed == 2)
    }

    @Test func aFailedUploadKeepsItsReasonAndRetries() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        t.reply("uploadAttachment", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"attachment_limit"}}}"#))
        let uploads = AttachmentUploads(bookID: "b", target: .init(_type: .item, id: "i1"), env: env)
        uploads.add([LocalFile(data: EditBSample.png, name: "一.png")])
        for _ in 0..<200 where uploads.entries.first?.status != .failed { await Task.yield() }
        try await Task.sleep(for: .milliseconds(20))
        #expect(uploads.entries.first?.status == .failed)
        #expect(uploads.entries.first?.error == "这里已经放满 100 份附件了。")
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment(role: "voucher")))
        uploads.retry(try #require(uploads.entries.first?.id))
        for _ in 0..<200 where !uploads.entries.isEmpty { await Task.yield() }
        try await Task.sleep(for: .milliseconds(20))
        #expect(uploads.entries.isEmpty)
        #expect(env.toasts.current?.message == "已加上")
    }

    /// 传的时候断了（服务端可能其实收到了）：「重试」用同一个幂等键、同一个改动组，收到过的话取回第一次的那份，
    /// 不会多出一份。
    @Test func aRetryAfterALostAnswerSendsTheSameKeyAndChangeSet() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        // 一批两张：第一张传好了（改动组 cs-1），第二张没有回答（服务端出错）。
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment("a1"), headers: ["X-Change-Set": "cs-1"]))
        t.reply("uploadAttachment", .init(status: 503, body: #"{"error":{"code":"internal","message":"x","details":{}}}"#))
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([LocalFile(data: EditBSample.png, name: "一.png"), LocalFile(data: EditBSample.jpeg, name: "二.jpg")])
        for _ in 0..<300 where uploads.entries.first?.status != .failed || uploads.entries.count != 1 { await Task.yield() }
        try await Task.sleep(for: .milliseconds(20))
        #expect(uploads.entries.first?.status == .failed)
        // 再传一张（新的一批）之后才点「重试」：第二张还是原来的键和改动组。
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment("a3"), headers: ["X-Change-Set": "cs-2"]))
        uploads.add([LocalFile(data: EditBSample.png, name: "三.png")])
        for _ in 0..<300 where uploads.entries.count != 1 || uploads.uploaded.count != 2 { await Task.yield() }
        try await Task.sleep(for: .milliseconds(20))
        t.reply("uploadAttachment", .init(status: 201, body: EditBSample.attachment("a2"), headers: ["X-Change-Set": "cs-1"]))
        uploads.retry(try #require(uploads.entries.first?.id))
        for _ in 0..<300 where !uploads.entries.isEmpty { await Task.yield() }
        try await Task.sleep(for: .milliseconds(20))
        let sent = t.requests.filter { $0.0.method == .post }
        #expect(sent.count == 4)
        let key = try #require(EditBSample.header(sent[1].0, "Idempotency-Key"))
        #expect(EditBSample.header(sent[3].0, "Idempotency-Key") == key)
        #expect(EditBSample.header(sent[0].0, "Idempotency-Key") != key)
        #expect(EditBSample.header(sent[2].0, "Idempotency-Key") != key)
        #expect(EditBSample.header(sent[1].0, "X-Change-Set") == "cs-1")
        #expect(EditBSample.header(sent[2].0, "X-Change-Set") == nil)
        #expect(EditBSample.header(sent[3].0, "X-Change-Set") == "cs-1")
        #expect(uploads.uploaded == ["a1", "a3", "a2"])
    }

    @Test func removingSendsTheVersionSeenAndKeepsTheirsOnAConflict() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        let removal = AttachmentRemoval(bookID: "b", env: env)
        var kept: TravelPaper.Attachment?
        removal.putTheirs = { kept = $0 }
        let a: TravelPaper.Attachment = try decodeSchema(EditBSample.attachment(role: "voucher"))
        t.reply("deleteAttachment", .init(status: 409, body: EditBSample.conflict(EditBSample.attachment(role: "voucher", version: 4, by: "m2"))))
        #expect(await removal.remove(a) == false)
        #expect(removal.conflict?.version == 4)
        #expect(kept?.version == 4)
        t.reply("deleteAttachment", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-r"]))
        #expect(await removal.remove(try #require(removal.conflict)))
        let second = try #require(t.requests.last?.0)
        #expect(second.method == .delete)
        #expect(EditBSample.header(second, "If-Match") == "\"4\"")
        #expect(env.toasts.current?.message == "已删掉")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func addsAPhotoWithItsCreditAndNoIfMatch() async throws {
        let t = FakeTransport()
        let api = makeAPI(t)
        t.reply("addPhoto", .init(status: 201, body: EditBSample.attachment(role: "photo"), headers: ["X-Change-Set": "cs-p"]))
        let credit = PhotoForm.credit(.init(origin: .external, sourceName: "示例观光协会", sourceURL: "https://example.org/a"))
        _ = try await AttachmentAPI.addPhoto(api: api, bookID: "b", file: LocalFile(data: EditBSample.jpeg, name: "湖.jpg"),
                                             target: .init(_type: .day, id: "2026-12-10"), credit: credit, key: "photo-key")
        let (request, body) = try #require(t.requests.first)
        #expect(EditBSample.header(request, "If-Match") == nil)
        // 面板给的键（没加上再点一次「加上」时还是它）。
        #expect(EditBSample.header(request, "Idempotency-Key") == "photo-key")
        let text = try #require(body)
        let compact = text.filter { !$0.isWhitespace }.replacingOccurrences(of: "\\/", with: "/")
        #expect(compact.contains(#""type":"day""#) && compact.contains(#""id":"2026-12-10""#))
        #expect(compact.contains(#""origin":"external""#) && compact.contains(#""source_url":"https://example.org/a""#))
        #expect(text.contains(#"form-data; name="file"; filename="湖.jpg""#))
    }

    @Test func aRefusedPhotoSaysWhyByRule() {
        let limit = APIError.parse(status: 422, body: Data(#"{"error":{"code":"rule_violation","message":"x","details":{"rule":"photo_limit"}}}"#.utf8))
        #expect(AttachmentAPI.photoFailureText(limit, offline: false) == "这里已经有 6 张配图了，删掉一张才能再加。")
        let ai = APIError.parse(status: 422, body: Data(#"{"error":{"code":"rule_violation","message":"x","details":{"rule":"photo_origin_restricted"}}}"#.utf8))
        #expect(AttachmentAPI.photoFailureText(ai, offline: false) == "AI 生成的图不能当作住处或景点的实景照片。")
        let credit = APIError.parse(status: 400, body: Data(#"{"error":{"code":"invalid_request","message":"x","details":{"fields":["photo"]}}}"#.utf8))
        #expect(AttachmentAPI.photoFailureText(credit, offline: false) == "来源信息没通过检查，看一下来源名字和网址。")
    }

    @Test func choosingTheMainPicturePatchesTheTargetWithItsVersion() async throws {
        let t = FakeTransport()
        let api = makeAPI(t)
        t.reply("patchBook", .init(status: 200, body: nil, headers: ["X-Change-Set": "cs-b"]))
        t.reply("patchDay", .init(status: 200, body: nil, headers: ["X-Change-Set": "cs-d"]))
        t.reply("patchItem", .init(status: 200, body: nil, headers: ["X-Change-Set": "cs-i"]))
        // 回答的内容不重要，只看请求；解不出内容时 `.ok` 也会读头。
        _ = try? await AttachmentAPI.setPrimary(api: api, bookID: "b", target: .init(_type: .book, id: "b"), version: 5, photoID: "p2")
        _ = try? await AttachmentAPI.setPrimary(api: api, bookID: "b", target: .init(_type: .day, id: "2026-12-10"), version: 0,
                                                photoID: "p3")
        _ = try? await AttachmentAPI.setPrimary(api: api, bookID: "b", target: .init(_type: .item, id: "i1"), version: 7, photoID: nil)
        let patches = t.requests.filter { $0.0.method == .patch }
        #expect(patches.count == 3)
        #expect(EditBSample.header(patches[0].0, "If-Match") == "\"5\"")
        #expect(try EditBSample.json(patches[0].1) as NSDictionary == ["cover_photo_id": "p2"])
        #expect(patches[1].0.path?.hasSuffix("/days/2026-12-10") == true)
        #expect(EditBSample.header(patches[1].0, "If-Match") == "\"0\"")
        #expect(try EditBSample.json(patches[1].1) as NSDictionary == ["photo_id": "p3"])
        #expect(EditBSample.header(patches[2].0, "If-Match") == "\"7\"")
        #expect(try EditBSample.json(patches[2].1)["cover_photo_id"] is NSNull)
    }
}

/// 待整理：读、归、删、冲突（InboxPage.test.tsx）。
@Suite @MainActor struct InboxStoreTests {
    func loaded(_ t: FakeTransport) async throws -> (InboxStore, AppEnvironment) {
        t.reply("listInbox", .init(status: 200, body: EditBSample.inbox([EditBSample.attachment("a1"),
                                                                         EditBSample.attachment("a2", filename: "订单截图.png")],
                                                                        next: "c2")))
        let env = EditBSample.env(t)
        let store = InboxStore(bookID: "b", env: env)
        await store.reload()
        return (store, env)
    }

    @Test func asksForAHundredAtATimeAndPagesOn() async throws {
        let t = FakeTransport()
        let (store, _) = try await loaded(t)
        let first = try #require(t.requests.first?.0)
        #expect(first.path?.contains("limit=100") == true)
        #expect(store.items.map(\.id) == ["a1", "a2"])
        #expect(store.hasMore)
        t.reply("listInbox", .init(status: 200, body: EditBSample.inbox([EditBSample.attachment("a3")])))
        await store.loadMore()
        #expect(t.requests.last?.0.path?.contains("cursor=c2") == true)
        #expect(store.items.map(\.id) == ["a1", "a2", "a3"])
        #expect(!store.hasMore)
        #expect(!CachePolicy.shouldPersist(.inbox("b")))
    }

    @Test func filesOntoABookingWithIfMatchAndUndo() async throws {
        let t = FakeTransport()
        let (store, env) = try await loaded(t)
        let a = store.items[0]
        t.reply("fileAttachment", .init(status: 200, body: EditBSample.attachment(role: "voucher", version: 3,
                                                                                 target: #"{"type":"booking","id":"k1"}"#),
                                         headers: ["X-Change-Set": "cs-f"]))
        t.reply("listInbox", .init(status: 200, body: EditBSample.inbox([EditBSample.attachment("a2")])))
        #expect(await store.file(a, to: .init(_type: .booking, id: "k1")))
        let (request, body) = try #require(t.requests.first { $0.0.path?.hasSuffix("/a1/file") == true })
        #expect(EditBSample.header(request, "If-Match") == "\"2\"")
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(try EditBSample.json(body)["target"] as? NSDictionary == ["type": "booking", "id": "k1"])
        #expect(store.items.map(\.id) == ["a2"])
        #expect(env.toasts.current?.message == "已归好")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func onAVersionConflictSaysWhoAndCanStillDoIt() async throws {
        let t = FakeTransport()
        let (store, _) = try await loaded(t)
        let a = store.items[0]
        t.reply("fileAttachment", .init(status: 409, body: EditBSample.conflict(EditBSample.attachment(version: 5, by: "m2"))))
        #expect(await store.file(a, to: .init(_type: .item, id: "i1")) == false)
        let c = try #require(store.shownConflict)
        #expect(c.kind == .file && c.theirs.version == 5 && c.theirs.role == .inbox)
        t.reply("fileAttachment", .init(status: 200, body: EditBSample.attachment(role: "voucher", version: 6)))
        #expect(await store.useMine())
        #expect(EditBSample.header(try #require(t.requests.last { $0.0.method == .post }?.0), "If-Match") == "\"5\"")
        #expect(store.shownConflict == nil)
    }

    @Test func deletesIntoTheTrashAndAConflictedDeleteCanStillGo() async throws {
        let t = FakeTransport()
        let (store, env) = try await loaded(t)
        let a = store.items[0]
        t.reply("deleteAttachment", .init(status: 409, body: EditBSample.conflict(EditBSample.attachment(version: 3, by: "m2"))))
        #expect(await store.remove(a) == false)
        #expect(store.shownConflict?.kind == .delete)
        t.reply("deleteAttachment", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-x"]))
        #expect(await store.useMine())
        #expect(store.items.map(\.id) == ["a2"] || store.items.isEmpty)
        #expect(env.toasts.current?.message == "已删掉")
    }

    /// 记成一笔账之后挂上去：加进那一组改动；挂不上只说一句（账已经记上了）。
    @Test func filingIntoTheExpensesChangeSetJoinsItAndOnlyToastsAFailure() async throws {
        let t = FakeTransport()
        let (store, env) = try await loaded(t)
        let a = store.items[0]
        t.reply("fileAttachment", .init(status: 409, body: EditBSample.conflict(EditBSample.attachment(version: 5))))
        #expect(await store.file(a, to: .init(_type: .expense, id: "e1"), changeSet: "cs-e",
                                 message: Copy.inbox.toast.recorded) == false)
        #expect(EditBSample.header(try #require(t.requests.last?.0), "X-Change-Set") == "cs-e")
        #expect(store.shownConflict == nil)
        #expect(env.toasts.current?.message == "账记上了，小票没挂上，再试一次。")
    }
}
