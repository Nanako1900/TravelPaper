import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 从契约的 JSON 解出一个值（时间戳和接口一样宽松地读）。
func decodeSchema<T: Decodable>(_ json: String, as: T.Type = T.self) throws -> T {
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .custom { d in
        try FlexibleISO8601().decode(try d.singleValueContainer().decode(String.self))
    }
    return try decoder.decode(T.self, from: Data(json.utf8))
}

/// 示例数据的小零件，字段只写契约要求的。
enum Sample {
    static let stamp = #""book_id":"b","version":1,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me""#

    static func item(_ id: String, _ time: String) throws -> Item {
        try decodeSchema("""
        {"id":"\(id)",\(stamp),"date":"2030-03-01","sort":"a","title":"\(id)","type":"sight","time":\(time),
         "links":[],"estimate_per_person":false,"participant_ids":[],"needs_booking":false,"highlight":false,
         "attachment_ids":[]}
        """)
    }

    static func exact(_ start: String) -> String { #"{"kind":"exact","start":"\#(start)"}"# }

    static func leg(_ id: String, from: String?, to: String?) throws -> Leg {
        let f = from.map { "\"\($0)\"" } ?? "null", t = to.map { "\"\($0)\"" } ?? "null"
        return try decodeSchema("""
        {"id":"\(id)",\(stamp),"date":"2030-03-01","from_item_id":\(f),"to_item_id":\(t),"mode":"walk",
         "cost_per_person":false,"minutes":10}
        """)
    }

    static func booking(_ id: String, item: String? = nil, assignee: String? = nil, status: String = "booked",
                        due: String? = nil, note: String? = nil, version: Int = 1) throws -> Booking {
        func q(_ s: String?) -> String { s.map { "\"\($0)\"" } ?? "null" }
        return try decodeSchema("""
        {"id":"\(id)","book_id":"b","version":\(version),"created_at":"2026-12-01T00:00:00Z",
         "updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"\(id)","item_id":\(q(item)),
         "assignee_member_id":\(q(assignee)),"due_date":\(q(due)),"status":"\(status)","note":\(q(note))}
        """)
    }

    static func day(_ date: String, city: String?, stay: String? = nil) throws -> DaySummary {
        func q(_ s: String?) -> String { s.map { "\"\($0)\"" } ?? "null" }
        return try decodeSchema("""
        {"date":"\(date)","version":0,"city":\(q(city)),"title":null,"stay_title":\(q(stay)),"drift":0,"item_count":0}
        """)
    }

    static func attention(_ kind: String, type: String = "booking", book: String = "b1", id: String = "k1",
                          subject: String? = "雾川到星原的特急", date: String? = "2030-03-01", actor: String? = nil,
                          count: Int? = nil) throws -> Attention {
        func q(_ s: String?) -> String { s.map { "\"\($0)\"" } ?? "null" }
        return try decodeSchema("""
        {"kind":"\(kind)","target":{"book_id":"\(book)","type":"\(type)","id":"\(id)"},"subject":\(q(subject)),
         "date":\(q(date)),"actor_member_id":\(q(actor))\(count.map { ",\"count\":\($0)" } ?? "")}
        """)
    }
}

/// pages/today/dayPosition.test.ts
@Suite struct DayPositionTests {
    let day: [Item]

    init() throws {
        day = [
            try Sample.item("a", Sample.exact("09:00")),
            try Sample.item("b", #"{"kind":"range","start":"10:00","end":"12:00"}"#),
            try Sample.item("c", #"{"kind":"period","label":"下午"}"#),
            try Sample.item("d", Sample.exact("15:00")),
        ]
    }

    @Test func findsTheItemUnderWayAndTheNextOne() {
        #expect(TodayLogic.nowAndNext(day, clock: "08:00") == .init(currentID: nil, nextID: "a"))
        #expect(TodayLogic.nowAndNext(day, clock: "09:30") == .init(currentID: "a", nextID: "b"))
        #expect(TodayLogic.nowAndNext(day, clock: "11:00") == .init(currentID: "b", nextID: "d"))
        #expect(TodayLogic.nowAndNext(day, clock: "15:00") == .init(currentID: "d", nextID: nil))
    }

    @Test func treatsARangeThatHasEndedAsOver() {
        #expect(TodayLogic.nowAndNext(day, clock: "13:00") == .init(currentID: nil, nextID: "d"))
    }

    @Test func legToTakesTheLegThatEndsAtTheItemFromTheStayForTheFirst() throws {
        let legs = [try Sample.leg("l1", from: nil, to: "a"), try Sample.leg("l2", from: "a", to: "b")]
        #expect(TodayLogic.legTo(legs, items: day, itemID: "b")?.id == "l2")
        #expect(TodayLogic.legTo(legs, items: day, itemID: "a")?.id == "l1")
        #expect(TodayLogic.legTo(legs, items: day, itemID: "d") == nil)
    }

    @Test func todaysBookingsInDayOrderWithoutTheStayOrDroppedOnes() throws {
        let list = [
            try Sample.booking("x", item: "d"), try Sample.booking("y", item: "a"), try Sample.booking("stay", item: "b"),
            try Sample.booking("gone", item: "c", status: "dropped"), try Sample.booking("free"),
        ]
        #expect(TodayLogic.todaysBookings(list, items: day, stayItemID: "b").map(\.id) == ["y", "x"])
        #expect(TodayLogic.stayBooking(list, stayItemID: "b")?.id == "stay")
        #expect(TodayLogic.stayBooking(list, stayItemID: nil) == nil)
    }
}

/// pages/today/routeSegments.test.ts、myTurn（TodayPage.test 里的预订清单）
@Suite struct RouteAndBookingsTests {
    @Test func groupsConsecutiveDaysByCityAndCountsNightsUpToTheMove() throws {
        let days = [
            try Sample.day("2030-03-01", city: "A", stay: "旅舍"), try Sample.day("2030-03-02", city: "A"),
            try Sample.day("2030-03-03", city: "B", stay: "山庄"), try Sample.day("2030-03-04", city: "B"),
            try Sample.day("2030-03-05", city: "B"),
        ]
        #expect(TodayLogic.routeSegments(days, endDate: "2030-03-05") == [
            .init(city: "A", from: "2030-03-01", to: "2030-03-03", nights: 2, stayTitle: "旅舍"),
            .init(city: "B", from: "2030-03-03", to: "2030-03-05", nights: 2, stayTitle: "山庄"),
        ])
    }

    @Test func treatsDaysWithNoCityAsOneSegment() throws {
        let days = [try Sample.day("2030-03-01", city: nil), try Sample.day("2030-03-02", city: nil)]
        #expect(TodayLogic.routeSegments(days, endDate: "2030-03-02").count == 1)
    }

    @Test func myTurnKeepsToDosThatAreMineOrUnclaimedByDueDate() throws {
        let list = [
            try Sample.booking("mine", assignee: "me", status: "todo", due: "2030-03-05"),
            try Sample.booking("nobody", status: "todo", due: "2030-03-01"),
            try Sample.booking("other", assignee: "x", status: "todo", due: "2030-03-01"),
            try Sample.booking("done", assignee: "me", status: "booked"),
            try Sample.booking("undated", status: "todo"),
        ]
        #expect(TodayLogic.myTurn(list, me: "me").map(\.id) == ["nobody", "mine", "undated"])
        #expect(TodayLogic.myTurn(list, me: "me", keep: ["done", "other"]).map(\.id)
                == ["nobody", "other", "mine", "done", "undated"])
    }

    @Test func metaLineSaysWhoAndByWhen() throws {
        let members: [Member] = []
        #expect(BookingRow.metaLine(try Sample.booking("a", status: "todo", due: "2026-12-04"), me: "me",
                                    members: members) == "还没人认领 · 最晚 12/4 订")
        #expect(BookingRow.metaLine(try Sample.booking("a", assignee: "me", status: "todo", note: "两间"), me: "me",
                                    members: members) == "你负责 · 两间")
        #expect(BookingRow.metaLine(try Sample.booking("a", assignee: "me"), me: "me", members: members)
                == "你订好了 · 可以顺手记到账本")
    }
}

/// lib/attention.test.ts
@Suite struct AttentionTests {
    let names: (String) -> String? = { ["he": "小禾", "me": "你"][$0] }

    @Test func phrasesEachKindFromItsData() throws {
        func text(_ a: Attention) -> String { TodayLogic.attentionText(a, nameOf: names) }
        #expect(text(try Sample.attention("booking_due")) == "「雾川到星原的特急」最晚 3/1 要订")
        #expect(text(try Sample.attention("free_cancel_due")) == "「雾川到星原的特急」3/1 前可以免费取消")
        #expect(text(try Sample.attention("sale_opens", date: nil)) == "「雾川到星原的特急」快开售了")
        #expect(text(try Sample.attention("booking_due", date: nil)) == "「雾川到星原的特急」该订了")
        #expect(text(try Sample.attention("decision_due", date: nil)) == "「雾川到星原的特急」还没定下选哪个")
        #expect(text(try Sample.attention("expense_changed", actor: "he")) == "小禾改了一笔账「雾川到星原的特急」")
        #expect(text(try Sample.attention("final_set", actor: "gone")) == "有人定了稿")
        #expect(text(try Sample.attention("held_change_set")) == "你的 AI 有改动等你确认")
        #expect(text(try Sample.attention("approval_needed", type: "book", id: "b1", actor: "he"))
                == "小禾想删除这本书，等你同意")
        #expect(text(try Sample.attention("approval_needed", type: "member", id: "m3", subject: "团团", actor: "he"))
                == "小禾想把团团移出这本书，等你同意")
    }

    @Test func picksThePageFromTheTargetType() throws {
        #expect(TodayLogic.attentionLink(try Sample.attention("booking_due")) == .bookings)
        #expect(TodayLogic.attentionLink(try Sample.attention("booking_due", type: "item", id: "i")) == .day("2030-03-01"))
        #expect(TodayLogic.attentionLink(try Sample.attention("decision_due", type: "item", id: "i")) == .itemByID("i"))
        #expect(TodayLogic.attentionLink(try Sample.attention("held_change_set", type: "change_set", id: "c"))
                == .activity(held: true))
        #expect(TodayLogic.attentionLink(try Sample.attention("booking_due", type: "transfer", id: "t")) == .ledger)
        #expect(TodayLogic.attentionLink(try Sample.attention("booking_due", type: "member", id: "m")) == .settings)
    }

    @Test func foldsTheFilesWaitingInTheInboxIntoOneLinePerBook() throws {
        func file(_ book: String, _ id: String) throws -> Attention {
            try Sample.attention("inbox_pending", type: "attachment", book: book, id: id, subject: nil, date: nil)
        }
        let lines = TodayLogic.mergeAttention([
            try Sample.attention("booking_due"), try file("b1", "a1"), try file("b2", "a9"), try file("b1", "a2"),
            try file("b1", "a3"),
        ])
        #expect(lines.map(\.kind) == [.bookingDue, .inboxPending, .inboxPending])
        #expect(lines.map(\.target.bookId) == ["b1", "b1", "b2"])
        #expect(lines.map(\.count) == [nil, 3, 1])
        #expect(TodayLogic.attentionText(lines[1], nameOf: names) == "待整理里有 3 个文件等你归档")
        #expect(TodayLogic.attentionText(lines[2], nameOf: names) == "待整理里有一个文件等你归档")
        #expect(TodayLogic.attentionLink(lines[1]) == .inbox)
    }

    @Test func keepsTheServersCountAndAddsUpRepeats() throws {
        func line(_ book: String, _ count: Int) throws -> Attention {
            try Sample.attention("inbox_pending", type: "attachment", book: book, id: "\(book)-newest", subject: nil,
                                 date: nil, count: count)
        }
        let lines = TodayLogic.mergeAttention([try line("b1", 4), try line("b2", 1), try line("b1", 2)])
        #expect(lines.map(\.target.bookId) == ["b1", "b2"])
        #expect(lines.map(\.count) == [6, 1])
    }
}

/// 网页里带判断的文案函数，在 Swift 里拼回来的结果要和网页逐字一样（copy/today.ts）。
@Suite struct TodayCopyTests {
    @Test func countdownAndBookingsLeft() {
        #expect(TodayCopy.countdown(0) == "今天出发")
        #expect(TodayCopy.countdown(1) == "明天出发")
        #expect(TodayCopy.countdown(9) == "还有 9 天出发")
        #expect(TodayCopy.bookingsLeft(0) == "都订好了")
        #expect(TodayCopy.bookingsLeft(4) == "还有 4 件没订")
    }

    @Test func compare() {
        #expect(TodayCopy.compareChanged(total: 6, ai: 5) == "改了 6 处，其中 5 处经 AI")
        #expect(TodayCopy.compareChanged(total: 2, ai: 0) == "改了 2 处")
        #expect(TodayCopy.compareManual(1) == "另有 1 处是手动改的。")
        #expect(TodayCopy.compareManual(0) == "都是 AI 改的，可以逐处看。")
    }

    @Test func duringHeading() {
        #expect(TodayCopy.duringHeading(city: "雾川", title: "雾川一日") == "今天在雾川")
        #expect(TodayCopy.duringHeading(city: nil, title: "雾川一日") == "雾川一日")
        #expect(TodayCopy.duringHeading(city: nil, title: nil) == "今天")
    }

    @Test func checks() throws {
        func check(_ kind: String, _ minutes: Int?) throws -> Components.Schemas.DayCheck {
            try decodeSchema(#"{"kind":"\#(kind)","minutes":\#(minutes.map(String.init) ?? "null")}"#)
        }
        #expect(TodayCopy.check(try check("tight_connection", 20)) == "前一项结束加上路上的时间，比下一项晚了约 20 分钟。")
        #expect(TodayCopy.check(try check("tight_connection", nil)) == "前后两项的时间排得太紧。")
        #expect(TodayCopy.check(try check("long_transit", 0)) == "这天花在路上的时间比较长。")
        #expect(TodayCopy.check(try check("late_return", nil)) == "最后一段回住处比较晚，确认一下末班车。")
    }
}

@Suite struct TodayHelpersTests {
    @Test func departureWindowIsTheDayAndTheDayBefore() {
        #expect(TodayLogic.departureCountdown(today: "2026-12-14", departure: "2026-12-14") == 0)
        #expect(TodayLogic.departureCountdown(today: "2026-12-13", departure: "2026-12-14") == 1)
        #expect(TodayLogic.departureCountdown(today: "2026-12-12", departure: "2026-12-14") == nil)
        #expect(TodayLogic.departureCountdown(today: "2026-12-15", departure: "2026-12-14") == nil)
    }

    @Test func navigateLinkEncodesEveryValue() {
        let url = Maps.navigateURL(name: " 雾川 汤屋&#? ", address: "1-2 河畔/东")
        #expect(url?.absoluteString == "https://www.google.com/maps/dir/?api=1&destination="
                + "%E9%9B%BE%E5%B7%9D%20%E6%B1%A4%E5%B1%8B%26%23%3F%201-2%20%E6%B2%B3%E7%95%94%2F%E4%B8%9C"
                + "&travelmode=transit")
        #expect(Maps.navigateURL(name: "  ", address: nil) == nil)
        #expect(Maps.safeHTTPURL("javascript:alert(1)") == nil)
        #expect(Maps.safeHTTPURL("https://maps.app.goo.gl/x") != nil)
    }

    @Test func inviteLinkIsAbsoluteAndNilWhenClosed() throws {
        let server = URL(string: "http://127.0.0.1:5318")!
        let open: InviteState = try decodeSchema(#"{"enabled":true,"url":"/join/sample-invite-token"}"#)
        #expect(TodayStore.inviteURL(open, server: server)?.absoluteString == "http://127.0.0.1:5318/join/sample-invite-token")
        let full: InviteState = try decodeSchema(#"{"enabled":true,"url":"https://example.org/join/t"}"#)
        #expect(TodayStore.inviteURL(full, server: server)?.absoluteString == "https://example.org/join/t")
        let closed: InviteState = try decodeSchema(#"{"enabled":false,"url":null}"#)
        #expect(TodayStore.inviteURL(closed, server: server) == nil)
    }

    @Test func revertMessage() {
        #expect(ChangeSets.message([.reverted, .reverted]) == "已撤回")
        #expect(ChangeSets.message([.reverted, .skipped(settled: false)]) == "有几处这期间被人改过，没有撤回。")
        #expect(ChangeSets.message([.reverted, .skipped(settled: true)]) == "有几处涉及的账已经结清，没有撤回。")
        #expect(ChangeSets.message([.skipped(settled: false)]) == "这期间有人又改过，没能撤回。")
        #expect(ChangeSets.message([.skipped(settled: true), .skipped(settled: false)]) == "账已经结清，没能撤回。")
    }

    @Test func legSummary() throws {
        let leg = try Sample.leg("l", from: "a", to: "b")
        let book: Book = try decodeSchema("""
        {"id":"b",\(Sample.stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14",
         "timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before",
         "me":"me"}
        """)
        #expect(LegText.summary(leg, book: book) == "步行 · 约 10 分钟")
    }
}

/// 认领和标为已订：带对头，成功后换上新的一行，版本冲突时留着对方的版本（useBookingRowActions）。
@Suite @MainActor struct TodayStoreWriteTests {
    static let listJSON = #"{"items":[{"id":"k1","book_id":"b","version":3,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"me","title":"星原山庄 2 晚","status":"todo"}],"next_cursor":null}"#

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true))
    }

    func overview(_ env: AppEnvironment) -> Resource<BookOverview> {
        Resource(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
    }

    @Test func claimSendsTheVersionSeenAndPutsTheAnswerInTheList() async throws {
        let t = FakeTransport()
        t.reply("listBookings", .init(status: 200, body: Self.listJSON))
        t.reply("claimBooking", .init(status: 200, body: Self.listJSON
            .replacingOccurrences(of: #"{"items":["#, with: "")
            .replacingOccurrences(of: #"],"next_cursor":null}"#, with: "")
            .replacingOccurrences(of: #""version":3"#, with: #""version":4,"assignee_member_id":"me""#),
                                      headers: ["X-Change-Set": "cs-1"]))
        let env = env(t)
        let store = TodayStore(bookID: "b", env: env)
        await store.bookings.load()
        let booking = try #require(store.bookings.value?.items.first)
        await store.run(booking, .claim, env: env, overview: overview(env))
        #expect(store.bookings.value?.items.first?.assigneeMemberId == "me")
        #expect(store.bookings.value?.items.first?.version == 4)
        #expect(store.touched == ["k1"])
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
        t.reply("listBookings", .init(status: 200, body: Self.listJSON))
        let theirs = #"{"id":"k1","book_id":"b","version":5,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"he","title":"星原山庄 2 晚","status":"todo","assignee_member_id":"he"}"#
        t.reply("claimBooking", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(theirs)}}}"#))
        let env = env(t)
        let store = TodayStore(bookID: "b", env: env)
        await store.bookings.load()
        let booking = try #require(store.bookings.value?.items.first)
        await store.run(booking, .claim, env: env, overview: overview(env))
        let conflict = try #require(store.conflict)
        #expect(conflict.bookingID == "k1")
        #expect(conflict.theirs.version == 5)
        #expect(conflict.theirs.assigneeMemberId == "he")
        store.useTheirs()
        #expect(store.conflict == nil)
        #expect(store.bookings.value?.items.first?.assigneeMemberId == "he")
    }
}
