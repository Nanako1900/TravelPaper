import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 一行预订，改动的字段用 JSON 片段给（以逗号开头，盖过默认值）。网页 grouping.test.ts / deadline.test.ts 的 booking()。
enum BookingSample {
    static func json(_ id: String, _ extra: String = "") throws -> String {
        let base = """
        {"id":"\(id)","book_id":"b","version":1,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z",
         "updated_by_member_id":"me","title":"\(id)","item_id":null,"assignee_member_id":null,"due_date":null,
         "status":"todo","paid":null,"free_cancel_until":null,"confirmation_no":null,"note":null,"expense_id":null}
        """
        var object = try #require(try JSONSerialization.jsonObject(with: Data(base.utf8)) as? [String: Any])
        if !extra.isEmpty {
            let patch = try #require(try JSONSerialization.jsonObject(with: Data("{\(extra.dropFirst())}".utf8)) as? [String: Any])
            object.merge(patch) { $1 }
        }
        return String(decoding: try JSONSerialization.data(withJSONObject: object), as: UTF8.self)
    }

    static func booking(_ id: String, _ extra: String = "") throws -> Booking { try decodeSchema(json(id, extra)) }
}

/// pages/bookings/grouping.test.ts
@Suite struct BookingGroupingTests {
    let me = "me"

    @Test func putsMineAndUnclaimedFirstOthersNextDoneOrDroppedLast() throws {
        #expect(BookingsLogic.group(of: try BookingSample.booking("a"), me: me) == .yours)
        #expect(BookingsLogic.group(of: try BookingSample.booking("a", #","assignee_member_id":"me""#), me: me) == .yours)
        #expect(BookingsLogic.group(of: try BookingSample.booking("a", #","assignee_member_id":"he""#), me: me) == .others)
        #expect(BookingsLogic.group(of: try BookingSample.booking("a", #","assignee_member_id":"me","status":"booked""#),
                                    me: me) == .closed)
        #expect(BookingsLogic.group(of: try BookingSample.booking("a", #","status":"dropped""#), me: me) == .closed)
    }

    @Test func sortsByLatestBookingDayUndatedLastThenTitle() throws {
        let list = [try BookingSample.booking("无日期"), try BookingSample.booking("晚", #","due_date":"2027-01-10""#),
                    try BookingSample.booking("早", #","due_date":"2027-01-02""#),
                    try BookingSample.booking("他的", #","assignee_member_id":"he""#)]
        let g = BookingsLogic.grouped(list, me: me)
        #expect(g[.yours]?.map(\.id) == ["早", "晚", "无日期"])
        #expect(g[.others]?.map(\.id) == ["他的"])
        #expect(g[.closed]?.isEmpty == true)
    }

    @Test func listsBookedBeforeDropped() throws {
        let g = BookingsLogic.grouped([try BookingSample.booking("x", #","status":"dropped""#),
                                       try BookingSample.booking("y", #","status":"booked""#)], me: me)
        #expect(g[.closed]?.map(\.id) == ["y", "x"])
    }

    @Test func keepsAPinnedRowInItsGroupAfterItChanged() throws {
        let done = try BookingSample.booking("刚订好", #","status":"booked","assignee_member_id":"me""#)
        let g = BookingsLogic.grouped([done], me: me, pinned: ["刚订好": .yours])
        #expect(g[.yours]?.map(\.id) == ["刚订好"])
        #expect(g[.closed]?.isEmpty == true)
    }
}

/// pages/bookings/deadline.test.ts
@Suite struct BookingDeadlineTests {
    let today = "2027-01-10"

    @Test func classifiesPastTodayTomorrowSoonAndLater() {
        #expect(BookingsLogic.urgency("2027-01-08", today: today) == (.past, 2))
        #expect(BookingsLogic.urgency("2027-01-10", today: today) == (.today, 0))
        #expect(BookingsLogic.urgency("2027-01-11", today: today) == (.tomorrow, 1))
        #expect(BookingsLogic.urgency("2027-01-13", today: today) == (.soon, 3))
        #expect(BookingsLogic.urgency("2027-01-14", today: today) == (.later, 4))
    }

    @Test func saysInWordsWhenTheLatestBookingDayIsCloseOrPast() throws {
        let line = { (due: String) throws in BookingsLogic.deadlines(try BookingSample.booking("山庄", #","due_date":"\#(due)""#),
                                                                     today: today) }
        #expect(try line("2027-01-08") == [DeadlineLine(kind: .due, text: "最晚 1/8 订 · 已经过了 2 天", urgent: true)])
        #expect(try line("2027-01-10").first?.text == "最晚 1/10 订 · 就是今天")
        #expect(try line("2027-01-11").first?.text == "最晚 1/11 订 · 就是明天")
        #expect(try line("2027-01-12").first?.text == "最晚 1/12 订 · 还剩 2 天")
    }

    @Test func addsNothingWhenTheDeadlineIsFarAway() throws {
        let b = try BookingSample.booking("山庄", #","due_date":"2027-02-01""#)
        #expect(BookingsLogic.deadlines(b, today: today) == [DeadlineLine(kind: .due, text: "最晚 2/1 订", urgent: false)])
    }

    @Test func showsTheFreeCancellationDeadlineForBookedRowsNotTheBookingDay() throws {
        let b = try BookingSample.booking("山庄", #","status":"booked","due_date":"2027-01-01","free_cancel_until":"2027-01-12""#)
        #expect(BookingsLogic.deadlines(b, today: today)
                == [DeadlineLine(kind: .cancel, text: "1/12 前可以免费取消 · 还剩 2 天", urgent: true)])
    }

    @Test func showsNoDeadlinesForADroppedBooking() throws {
        let b = try BookingSample.booking("山庄", #","status":"dropped","due_date":"2027-01-01","free_cancel_until":"2027-01-02""#)
        #expect(BookingsLogic.deadlines(b, today: today).isEmpty)
    }
}

/// pages/bookings/describe.ts 与 forms.ts（标为已订）
@Suite struct BookingDescribeTests {
    @Test func saysWhoIsResponsible() throws {
        let members = try ItinerarySample.members()
        let line = { (extra: String) throws in BookingsLogic.ownerLine(try BookingSample.booking("x", extra), me: "me", members: members) }
        #expect(try line("") == "还没人认领")
        #expect(try line(#","assignee_member_id":"me""#) == "你负责")
        #expect(try line(#","assignee_member_id":"tt""#) == "团团 负责")
        #expect(try line(#","assignee_member_id":"zz""#) == "有人 负责")
        #expect(try line(#","assignee_member_id":"he","status":"booked""#) == "小禾订好了")
    }

    @Test func writesWhatWasPaidAndTheConfirmationNumber() throws {
        let book = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
        let b = try BookingSample.booking("x", #","paid":{"amount":36000,"currency":"JPY"},"confirmation_no":"SAMPLE-0001""#)
        #expect(BookingsLogic.paidLine(b, book: book) == "实付 JP¥36,000 · 确认号 SAMPLE-0001")
        #expect(BookingsLogic.paidLine(try BookingSample.booking("y"), book: book) == nil)
    }

    @Test func summarisesTheirVersionForTheConflictNotice() throws {
        let theirs = try BookingSample.booking("星原手作工坊", #","assignee_member_id":"he","note":"两个人去""#)
        #expect(BookingsLogic.conflictSummary(theirs, me: "me", members: try ItinerarySample.members())
                == "星原手作工坊 · 小禾 负责 · 待订 · 两个人去")
    }

    @Test func markBookedFormLeavesEverythingOptional() throws {
        let empty = BookingsLogic.MarkForm(currency: "JPY")
        let body = try empty.validate().get()
        #expect(body.paid == nil && body.confirmationNo == nil && body.recordExpense == nil)
        var filled = BookingsLogic.MarkForm(currency: "JPY")
        filled.amount = "36,000"
        filled.confirmationNo = "  A-1 "
        filled.recordExpense = true
        let full = try filled.validate().get()
        #expect(full.paid?.amount == 36000 && full.paid?.currency == "JPY")
        #expect(full.confirmationNo == "A-1")
        #expect(full.recordExpense == true)
    }

    @Test func markBookedFormExplainsWhatIsWrong() {
        var wrong = BookingsLogic.MarkForm(currency: "JPY")
        wrong.amount = "12.5"
        #expect(wrong.validate() == .failure(.init(field: .amount, message: "写一个整数，比如 36000")))
        var cny = BookingsLogic.MarkForm(currency: "CNY")
        cny.amount = "1.234"
        #expect(cny.validate() == .failure(.init(field: .amount, message: "写一个金额，最多 2 位小数")))
        var record = BookingsLogic.MarkForm(currency: "JPY")
        record.recordExpense = true
        #expect(record.validate() == .failure(.init(field: .amount, message: Copy.ledger.entry.paidRequired)))
        var long = BookingsLogic.MarkForm(currency: "JPY")
        long.confirmationNo = String(repeating: "1", count: 61)
        #expect(long.validate() == .failure(.init(field: .confirmationNo, message: "最多 60 个字")))
    }
}

/// 认领、放弃认领、标为已订：带对头，成功后换上新的一行，版本冲突时留着对方的版本（useBookingRowActions）。
/// 今天、行程、预订清单共用这一个。
@Suite @MainActor struct BookingsStoreWriteTests {
    static let listJSON = #"{"items":[{"id":"k1","book_id":"b","version":3,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"星原山庄 2 晚","status":"todo"}],"next_cursor":null}"#
    static let rowJSON = #"{"id":"k1","book_id":"b","version":4,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"星原山庄 2 晚","status":"todo","assignee_member_id":"me"}"#

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true))
    }

    func overview() -> Resource<BookOverview> {
        Resource(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
    }

    func loaded(_ t: FakeTransport) async throws -> (BookingsStore, AppEnvironment, Booking) {
        t.reply("listBookings", .init(status: 200, body: Self.listJSON))
        let env = env(t)
        let store = BookingsStore(bookID: "b", env: env)
        await store.list.load()
        return (store, env, try #require(store.list.value?.items.first))
    }

    @Test func claimSendsTheVersionSeenAndPutsTheAnswerInTheList() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("claimBooking", .init(status: 200, body: Self.rowJSON, headers: ["X-Change-Set": "cs-1"]))
        let outcome = await store.run(booking, .claim, env: env, overview: overview())
        guard case .saved = outcome else { Issue.record("expected saved, got \(outcome)"); return }
        #expect(store.list.value?.items.first?.assigneeMemberId == "me")
        #expect(store.list.value?.items.first?.version == 4)
        #expect(store.pending.isEmpty)
        #expect(env.toasts.current?.message == "已认领")
        #expect(env.toasts.current?.undo != nil)
        let request = try #require(t.requests.first { $0.0.path?.hasSuffix("/claim") == true }?.0)
        #expect(request.method == .post)
        #expect(request.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(request.headerFields[HTTPField.Name("Idempotency-Key")!]?.isEmpty == false)
        #expect(request.headerFields[HTTPField.Name("X-TP-CSRF")!] == APIClient.csrfFromSession)
    }

    @Test func aVersionConflictKeepsTheirVersionForTheUserToChoose() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        let theirs = #"{"id":"k1","book_id":"b","version":5,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"he","title":"星原山庄 2 晚","status":"todo","assignee_member_id":"he"}"#
        t.reply("claimBooking", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(theirs)}}}"#))
        #expect(await store.run(booking, .claim, env: env, overview: overview()) == .conflict)
        let conflict = try #require(store.conflict)
        #expect(conflict.bookingID == "k1")
        #expect(conflict.write == .claim)
        #expect(conflict.theirs.version == 5)
        #expect(conflict.theirs.assigneeMemberId == "he")
        store.useTheirs()
        #expect(store.conflict == nil)
        #expect(store.list.value?.items.first?.assigneeMemberId == "he")
    }

    @Test func keepMineWritesAgainOnTheirVersion() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        let theirs = Self.rowJSON.replacingOccurrences(of: #""version":4"#, with: #""version":7"#)
            .replacingOccurrences(of: #""assignee_member_id":"me""#, with: #""assignee_member_id":null"#)
        t.reply("claimBooking", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(theirs)}}}"#))
        t.reply("claimBooking", .init(status: 200, body: Self.rowJSON.replacingOccurrences(of: #""version":4"#, with: #""version":8"#)))
        await store.run(booking, .claim, env: env, overview: overview())
        await store.useMine(env: env, overview: overview())
        let second = t.requests.filter { $0.0.path?.hasSuffix("/claim") == true }.last?.0
        #expect(second?.headerFields[HTTPField.Name("If-Match")!] == "\"7\"")
        #expect(store.conflict == nil)
        #expect(store.list.value?.items.first?.version == 8)
    }

    @Test func unclaimIsAPostWithIfMatch() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("unclaimBooking", .init(status: 200, body: Self.rowJSON.replacingOccurrences(of: #""assignee_member_id":"me""#,
                                                                                           with: #""assignee_member_id":null"#)))
        await store.run(booking, .unclaim, env: env, overview: overview())
        let request = try #require(t.requests.first { $0.0.path?.hasSuffix("/unclaim") == true }?.0)
        #expect(request.method == .post)
        #expect(request.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(env.toasts.current?.message == "已放弃认领")
    }

    @Test func markBookedSendsWhatWasPaidAndCanRecordTheExpense() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("markBookingBooked", .init(status: 200, body: Self.rowJSON.replacingOccurrences(of: #""status":"todo""#,
                                                                                               with: #""status":"booked""#)))
        var form = BookingsLogic.MarkForm(currency: "JPY")
        form.amount = "36000"
        form.confirmationNo = "SAMPLE-0001"
        form.recordExpense = true
        let body = try form.validate().get()
        await store.run(booking, .markBooked(body), env: env, overview: overview(), message: Copy.ledger.entry.recorded)
        let (request, sent) = try #require(t.requests.first { $0.0.path?.hasSuffix("/mark-booked") == true })
        #expect(request.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(request.headerFields[HTTPField.Name("Idempotency-Key")!]?.isEmpty == false)
        let json = try #require(sent.flatMap { try JSONSerialization.jsonObject(with: Data($0.utf8)) as? [String: Any] })
        #expect((json["paid"] as? [String: Any])?["amount"] as? Int == 36000)
        #expect(json["confirmation_no"] as? String == "SAMPLE-0001")
        #expect(json["record_expense"] as? Bool == true)
        #expect(store.list.value?.items.first?.status == .booked)
        #expect(env.toasts.current?.message == Copy.ledger.entry.recorded)
    }

    @Test func otherErrorsSayWhatWentWrongAndChangeNothing() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        t.reply("claimBooking", .init(status: 403, body: #"{"error":{"code":"forbidden","message":"x","details":{}}}"#))
        let outcome = await store.run(booking, .claim, env: env, overview: overview())
        guard case .failed(let text) = outcome else { Issue.record("expected failed"); return }
        #expect(!text.isEmpty)
        #expect(env.toasts.current?.message == text)
        #expect(store.list.value?.items.first?.assigneeMemberId == nil)
        #expect(store.conflict == nil)
    }

    @Test func pinningKeepsTheGroupTheRowWasIn() throws {
        var pinned: [String: BookingGroup] = [:]
        BookingsLogic.pin(try BookingSample.booking("x"), me: "me", in: &pinned)
        BookingsLogic.pin(try BookingSample.booking("x", #","status":"booked""#), me: "me", in: &pinned)
        #expect(pinned == ["x": .yours])
    }

    /// 在别的页（预订清单、这一天怎么走）写的一行，回到今天页时照常按「轮到你」筛：只有今天页上点过的才留在原位
    /// （网页 MyBookings 的 touched 只算这一页的写入；预订清单的 pinned 也只在那一页开着时算）。
    @Test func onlyTodaysOwnWritesKeepARowOnToday() async throws {
        let t = FakeTransport()
        let (store, env, booking) = try await loaded(t)
        let today = TodayStore(bookID: "b", env: env, bookings: store.list)
        t.reply("claimBooking", .init(status: 200, body: Self.rowJSON, headers: ["X-Change-Set": "cs-1"]))
        await store.run(booking, .claim, env: env, overview: overview())
        #expect(today.touched.isEmpty)
        today.touch(booking.id)
        #expect(today.touched == [booking.id])
        #expect(TodayStore(bookID: "b", env: env, bookings: store.list).touched.isEmpty)
    }

    /// 今天页和行程读同一天时是同一个对象：行程里定下一个备选，今天页的「下一站」马上跟着变。
    @Test func todayAndTheItineraryShareTheDay() async throws {
        let e = env(FakeTransport())
        let book = BookStore(bookID: "b", env: e)
        let today = TodayStore(bookID: "b", env: e, bookings: book.bookings.list, itinerary: book.itinerary)
        #expect(today.day("2026-12-13") === book.itinerary.day("2026-12-13"))
        #expect(today.bookings === book.itinerary.bookings)
    }
}
