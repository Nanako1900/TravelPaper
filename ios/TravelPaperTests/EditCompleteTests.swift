import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 一个只有一项日程的服务端，规矩照后端 itinerary/{details,position}.go：版本不对是 409；住宿的入住日就是日程的日期，
/// 退房日要晚于它、在旅行里；挪动时住宿和备选等距跟着挪；同一个幂等键只挪一次。
final class ItemServer: Sendable {
    private struct State {
        var item: [String: JSONValue]
        var moves: [String: JSONValue] = [:]
        var log: [String] = []
        /// 接下来这一步：做了、回答丢掉。
        var lose = false
        var refuse: Set<String> = []
        var groups: [String] = []
        /// 动态里的改动组，新的在前。
        var changes: [String] = []
        var changesDown = false
    }

    static let start = "2026-12-10", end = "2026-12-15"
    private let state: Mutex<State>

    init(_ json: String) throws {
        guard case .object(let o) = try JSONDecoder().decode(JSONValue.self, from: Data(json.utf8)) else { throw CancellationError() }
        state = Mutex(State(item: o))
    }

    var item: Item { get throws { try decodeSchema(String(decoding: JSONValue.data(state.withLock(\.item)), as: UTF8.self)) } }
    /// 做成了的写入，按次序：`patch`、`move`。
    var done: [String] { state.withLock(\.log) }
    /// 每次写入带的改动组。
    var groups: [String] { state.withLock(\.groups) }
    /// 动态读不到。
    func hideChanges() { state.withLock { $0.changesDown = true } }
    func loseNext() { state.withLock { $0.lose = true } }
    /// 之后的这一种写入一律 503，传空集放开。
    func refuse(_ what: Set<String>) { state.withLock { $0.refuse = what } }

    /// 别人在另一台手机上改的。
    func theirs(_ change: [String: JSONValue], by who: String = "m2") {
        state.withLock { s in
            s.item = Self.merge(change, into: s.item)
            Self.bump(&s.item, by: who)
            s.changes.insert(Self.change("theirs-\(s.changes.count)", s.item), at: 0)
        }
    }

    private static func merge(_ patch: [String: JSONValue], into old: [String: JSONValue]) -> [String: JSONValue] {
        var out = old
        for (key, value) in patch {
            if case .object(let p) = value, case .object(let o) = old[key] ?? .null {
                out[key] = .object(merge(p, into: o))
            } else {
                out[key] = value
            }
        }
        return out
    }

    private static func bump(_ item: inout [String: JSONValue], by who: String) {
        item["version"] = .int((item["version"]?.int ?? 0) + 1)
        item["updated_by_member_id"] = .string(who)
        item["updated_at"] = .string(String(format: "2026-12-01T00:00:%02dZ", item["version"]?.int ?? 0))
    }

    /// 新的一组改动：和这一项的这一版是同一刻记下的。
    private static func change(_ id: String, _ item: [String: JSONValue]) -> String {
        """
        {"id":"\(id)","book_id":"b","created_at":"\(item["updated_at"]?.text ?? "")","summary":null,"status":"applied","op_count":1,
         "pre_snapshot_id":null,"actor":{"member_id":"\(item["updated_by_member_id"]?.text ?? "")","via":"web","client_name":null,"ai_connection_id":null},
         "ops":[{"id":"o-\(id)","entity":"item","entity_id":"x","action":"update","title":"x","fields":[],"reverted":false}]}
        """
    }

    private static func text(_ v: JSONValue) -> String { String(decoding: (try? JSONEncoder().encode(v)) ?? Data(), as: UTF8.self) }
    private static func rule(_ name: String) -> FakeTransport.Reply {
        .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"\#(name)"}}}"#)
    }

    private static func problem(_ item: [String: JSONValue]) -> String? {
        for key in ["stay", "transport"] where item[key] ?? .null != .null && item["type"]?.text != key { return "item_type_details_mismatch" }
        guard case .object(let stay) = item["stay"] ?? .null else { return nil }
        let into = stay["check_in_date"]?.text ?? "", out = stay["check_out_date"]?.text ?? ""
        if into != item["date"]?.text || out <= into { return "invalid_date_range" }
        return out > end ? "date_outside_book" : nil
    }

    /// 等距挪；有一个退房日出了旅行就整个不挪。
    private static func shift(_ stay: JSONValue, to date: String) -> JSONValue? {
        guard case .object(var s) = stay else { return stay }
        let nights = DateText.daysBetween(s["check_in_date"]?.text ?? "", s["check_out_date"]?.text ?? "")
        let out = DateText.addDays(date, nights)
        guard out <= end else { return nil }
        (s["check_in_date"], s["check_out_date"]) = (.string(date), .string(out))
        return .object(s)
    }

    func answer(_ r: HTTPRequest, _ op: String, body: String?) -> FakeTransport.Reply? {
        guard op == "patchItem" || op == "moveItem" else {
            if op == "listChanges" {
                return state.withLock { s in
                    s.changesDown ? .init(status: 503, body: nil)
                        : .init(status: 200, body: #"{"items":[\#(s.changes.joined(separator: ","))],"next_cursor":null}"#)
                }
            }
            guard op == "getDay" else { return nil }
            let date = String((r.path ?? "").suffix(10)), item = state.withLock(\.item)
            return .init(status: 200, body: EditSample.day(item["date"]?.text == date ? [Self.text(.object(item))] : [], date: date))
        }
        let sent = body.flatMap { try? JSONDecoder().decode(JSONValue.self, from: Data($0.utf8)) } ?? .null
        let key = LedgerServer.key(r), version = r.headerFields[HTTPField.Name("If-Match")!]
        let group = r.headerFields[HTTPField.Name("X-Change-Set")!]
        return state.withLock { s in
            let what = op == "patchItem" ? "patch" : "move"
            if s.refuse.contains(what) { return .init(status: 503, body: nil) }
            if op == "moveItem", let first = s.moves[key] { return .init(status: 200, body: Self.text(first)) }
            guard version == "\"\(s.item["version"]?.int ?? 0)\"" else {
                return EditWriteTests.conflict(Self.text(.object(s.item)))
            }
            var next = s.item
            if op == "patchItem" {
                guard case .object(let patch) = sent else { return .init(status: 400, body: nil) }
                next = Self.merge(patch, into: next)
                if let p = Self.problem(next) { return Self.rule(p) }
            } else {
                let date = sent["date"].text ?? ""
                guard date >= Self.start, date <= Self.end, let stay = Self.shift(next["stay"] ?? .null, to: date) else {
                    return Self.rule("date_outside_book")
                }
                (next["date"], next["stay"]) = (.string(date), stay)
            }
            Self.bump(&next, by: "m1")
            s.item = next
            s.log.append(what)
            let made = group ?? "cs-\(s.log.count)"
            s.groups.append(made)
            if group == nil { s.changes.insert(Self.change(made, next), at: 0) }
            if op == "moveItem" { s.moves[key] = .object(next) }
            if s.lose {
                s.lose = false
                return .init(status: 502, body: nil)
            }
            return .init(status: 200, body: Self.text(.object(next)), headers: ["X-Change-Set": made])
        }
    }
}

/// iOS 03 第二部分 B：预估花费、链接、住宿、交通，改入住日，换类型。
@Suite @MainActor struct EditCompleteTests {
    static let money = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
    nonisolated static let links = #"[{"label":"旅舍主页","url":"https://example.org/inn"}]"#

    /// 12/11 入住，12/13 退房（两晚），房型和确认号面板不管。
    nonisolated static func inn(date: String = "2026-12-11", out: String = "2026-12-13", extra: String = "") -> String {
        item("山间旅舍", type: "stay", date: date, stay: """
        {"check_in_date":"\(date)","check_out_date":"\(out)","check_in_time":"15:00","check_out_time":"11:00",
         "room":"三人间","guests":3,"confirmation_no":"SAMPLE-1"}
        """, extra: extra)
    }

    nonisolated static let train = item("去星原", type: "transport", transport: """
    {"from":"雾川","to":"星原","service":"特急","number":"星风 3 号","depart_time":"11:12","arrive_time":"13:20",
     "seat_class":"指定席","pax":3,"fare":{"amount":4800,"currency":"JPY"},"booking_rule":null,"reservation_no":"R-9",
     "seats":"3 车 5A","pickup":null}
    """)

    nonisolated static func item(_ title: String, type: String = "sight", date: String = "2026-12-11", stay: String = "null",
                     transport: String = "null", extra: String = "") -> String {
        """
        {"id":"x","book_id":"b","version":4,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z",
         "updated_by_member_id":"m1","date":"\(date)","sort":"a","title":"\(title)","type":"\(type)",
         "time":{"kind":"none"},"note":null,"links":\(links),"place":null,
         "estimate":{"min":1000,"max":2000,"currency":"JPY"},"estimate_per_person":false,"participant_ids":[],
         "needs_booking":false,"highlight":false,"transport":\(transport),"stay":\(stay),"cover_photo_id":null,
         "booking_id":null,"attachment_ids":[]\(extra)}
        """
    }

    /// 一个开着的编辑面板，后面是 `ItemServer`。
    @MainActor struct Panel {
        let server: ItemServer
        let t: FakeTransport
        let env: AppEnvironment
        let edits: ItineraryEdits
        let model: ItemEditorModel

        func save() async -> ItineraryEdits.Outcome { await model.submit(env: env) }
        func keepMine() async -> ItineraryEdits.Outcome { await model.keepMine(env: env) }
        var said: String? { env.toasts.current?.message }
        /// 冲突说明里写的。
        var conflict: String {
            edits.itemConflict.map { model.theirsText($0, members: []) } ?? "没有冲突"
        }
        /// 我发出去的补丁，按次序。
        var patches: [[String: JSONValue]] {
            t.requests.filter { $0.0.method == .patch }.compactMap { r in
                guard case .object(let o)? = r.1.flatMap({ try? JSONDecoder().decode(JSONValue.self, from: Data($0.utf8)) }) else { return nil }
                return o
            }
        }
        var moveKeys: [String] { t.requests.filter { $0.0.path?.hasSuffix("/move") == true }.map { LedgerServer.key($0.0) } }
    }

    static func book() throws -> Book {
        try decodeSchema(#"{"id":"b",\#(Sample.stamp),"title":"示例之旅","start_date":"\#(ItemServer.start)","end_date":"\#(ItemServer.end)","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"m1"}"#)
    }

    func open(_ json: String) async throws -> Panel {
        let server = try ItemServer(json), t = FakeTransport(), env = LedgerSafetyTests().env(t)
        t.respond = { [unowned t] r, op in server.answer(r, op, body: t.requests.last { $0.0 == r }?.1) }
        let store = ItineraryStore(bookID: "b", env: env), book = try Self.book()
        let overview = Resource<BookOverview>(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
        overview.set(.init(book: book, members: [], days: [], counts: try decodeSchema(Self.counts)))
        let edits = ItineraryEdits(bookID: "b", env: env, itinerary: store, overview: overview)
        let item = try server.item
        await store.day(item.date).load()
        let model = ItemEditorModel(item: item, date: item.date, activeIDs: EditSample.ids, book: book, edits: edits)
        return Panel(server: server, t: t, env: env, edits: edits, model: model)
    }

    nonisolated static let counts = #"{"inbox":0,"bookings_todo":0,"bookings_total":0}"#

    // MARK: - 每一栏都能改、只发改了的

    @Test func openingAndSavingWithoutAChangeSendsNothing() async throws {
        for json in [Self.inn(), Self.train] {
            let p = try await open(json)
            #expect(await p.save() == .done && p.server.done.isEmpty && p.said == "没有改动")
        }
    }

    @Test func eachStayAndTransportFieldGoesOutAlone() async throws {
        let stay = try await open(Self.inn())
        stay.model.values.stay.checkOut = "2026-12-14"
        stay.model.values.stay.checkInTime = "16"
        stay.model.values.stay.checkOutTime = ""
        #expect(await stay.save() == .done)
        #expect(stay.patches == [["stay": .object(["check_out_date": .string("2026-12-14"), "check_in_time": .string("16:00"),
                                                  "check_out_time": .null])]])
        let now = try #require(try stay.server.item.stay)
        #expect(now.room == "三人间" && now.confirmationNo == "SAMPLE-1", "面板不管的不能丢")

        let ride = try await open(Self.train)
        ride.model.values.transport.number = "星风 5 号"
        ride.model.values.transport.seats = " "
        #expect(await ride.save() == .done)
        #expect(ride.patches == [["transport": .object(["number": .string("星风 5 号"), "seats": .null])]])
        #expect(try ride.server.item.transport?.fare?.amount == 4800)
    }

    @Test func estimateGoesOutWholeAndLinksAreReplaced() async throws {
        let p = try await open(Self.item("博物馆"))
        #expect(p.model.values.estimate == EstimateValues(min: "1000", max: "2000", currency: "JPY", perPerson: false))
        p.model.values.estimate = EstimateValues(min: "12.5", max: "", currency: "CNY", perPerson: true)
        p.model.values.links.append(LinkValues(label: "", url: "https://tickets.example.org/a?b=1"))
        #expect(await p.save() == .done)
        let item = try p.server.item
        #expect(item.estimate == .init(min: 1250, max: 1250, currency: "CNY") && item.estimatePerPerson)
        #expect(item.links.map(\.label) == ["旅舍主页", "tickets.example.org"])
        // 只换「每人」也带着金额：不然和对方的金额拼在一起，意思就变了。
        p.model.values.estimate.perPerson = false
        #expect(await p.save() == .done)
        #expect(p.patches.last?.keys.sorted() == ["estimate", "estimate_per_person"])
        // 清掉。
        p.model.values.estimate.min = ""
        p.model.values.links = [LinkValues()]
        #expect(await p.save() == .done)
        let now1 = try p.server.item
        #expect(now1.estimate == nil && now1.links.isEmpty)
    }

    @Test func aNewStayOrRideIsWrittenWholeWithPeopleCounted() throws {
        var v = ItemForm.values(nil, activeIDs: EditSample.ids, date: "2026-12-11")
        v.title = "山庄"; v.type = .stay
        #expect(ItemForm.createBody(v, activeIDs: EditSample.ids, date: "2026-12-11")["stay"] == .null, "没写退房日就先不写住宿")
        v.stay.checkOut = "2026-12-12"
        #expect(ItemForm.createBody(v, activeIDs: EditSample.ids, date: "2026-12-11")["stay"] == .object([
            "check_in_date": .string("2026-12-11"), "check_out_date": .string("2026-12-12"), "check_in_time": .null, "check_out_time": .null]))
        v.type = .transport
        v.transport = TransportValues(from: "雾川", to: "星原", service: "特急")
        v.participants = ["m1", "m2"]
        let body = ItemForm.createBody(v, activeIDs: EditSample.ids, date: "2026-12-11")
        #expect(body["stay"] == nil && body["transport"]?["pax"] == .int(2) && body["transport"]?["number"] == .null)
    }

    // MARK: - 校验

    @Test func saysWhatIsMissingInEachNewField() throws {
        let base = try EditSample.item(Self.inn())
        var v = ItemForm.values(base, activeIDs: EditSample.ids)
        let context = ItemFormContext(base: base, start: ItemServer.start, end: ItemServer.end)
        #expect(ItemForm.validate(v, context).isEmpty)
        v.estimate.min = "3000"
        v.links = [LinkValues(label: "x", url: "example.org"), LinkValues(label: "", url: "https://me:pw@example.org")]
        v.stay.checkOut = "2026-12-11"
        v.stay.checkInTime = "下午"
        var e = ItemForm.validate(v, context)
        #expect(e[.estimateMax] == "不能比前面那个数小" && e[.linkURL(0)] != nil && e[.linkURL(1)] != nil)
        #expect(e[.checkOut] == "退房日要晚于入住日" && e[.checkInTime] == "时刻写成 15:00 这样")
        v.stay.checkOut = "2026-12-16"
        v.estimate = EstimateValues(min: "", max: "5")
        e = ItemForm.validate(v, context)
        #expect(e[.checkOut] == "要在这趟旅行里：12/10 周四 到 12/15 周二" && e[.estimateMin] == "先填大约多少")
        v.type = .transport
        v.transport = TransportValues(from: "雾川", departTime: "25")
        e = ItemForm.validate(v, context)
        #expect(e[.to] == "写一下到哪里" && e[.service] == "写一下坐什么" && e[.departTime] != nil && e[.checkOut] == nil)
    }

    // MARK: - 改入住日

    @Test func changingTheCheckInDayMovesTheItemAndSaysWhereItEndsUp() async throws {
        let p = try await open(Self.inn())
        let base = try #require(p.model.base)
        #expect(ItemForm.moveNote(p.model.values, base: base) == nil)
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        #expect(p.model.values.stay.checkOut == "2026-12-14", "退房日跟着挪")
        #expect(ItemForm.moveNote(p.model.values, base: base) == "保存后这一项会挪到 12/12 周六，退房日是 12/14 周一，住 2 晚。")
        #expect(await p.save() == .done)
        #expect(p.server.done == ["move"] && p.patches.isEmpty, "入住日只能走移动")
        #expect(p.said == "已保存，这一项在 12/12 周六")
        #expect(p.edits.itinerary.day("2026-12-11").value?.items.isEmpty == true)
        #expect(p.edits.itinerary.day("2026-12-12").value?.items.map(\.id) == ["x"])
    }

    /// 往后挪、少住几晚：先挪的话中间那一刻退房日是 12/17，服务端会拒绝。往前挪、多住几晚反过来。
    @Test(arguments: [("2026-12-11", "2026-12-15", "2026-12-13", "2026-12-15", ["patch", "move"]),
                      ("2026-12-13", "2026-12-14", "2026-12-10", "2026-12-15", ["move", "patch"])])
    func theOrderNeverLeavesTheTripOnTheWay(_ from: String, _ out: String, _ to: String, _ until: String, _ steps: [String]) async throws {
        let p = try await open(Self.inn(date: from, out: out))
        p.model.values.stay.checkIn = to
        p.model.values.stay.checkOut = until
        p.model.values.note = "带伞"
        #expect(await p.save() == .done)
        let now = try p.server.item
        #expect(now.date == to && now.stay?.checkInDate == to && now.stay?.checkOutDate == until && now.note == "带伞")
        #expect(p.server.done == steps)
        // 两步在同一组改动里，一次撤回。
        #expect(p.server.groups == ["cs-1", "cs-1"] && p.env.toasts.current?.undo != nil)
    }

    /// 第二步没成：说清哪一半存了；再点一次只存剩下的，带新的版本，不会再挪。
    @Test func whenOnlyTheMoveWasSavedTheRestIsSentAgainWithoutMoving() async throws {
        let p = try await open(Self.inn(date: "2026-12-12", out: "2026-12-14"))
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-11")
        p.model.values.note = "带伞"
        p.server.refuse(["patch"])
        #expect(await p.save() == .failed)
        #expect(p.edits.error?.hasPrefix("入住日已经改到 12/11 周五，别的改动还没存上：") == true)
        #expect(p.said == nil && p.model.values.note == "带伞")
        p.server.refuse([])
        #expect(await p.save() == .done)
        #expect(p.server.done == ["move", "patch"])
        let now2 = try p.server.item
        #expect(now2.date == "2026-12-11" && now2.note == "带伞" && now2.version == 6)
        #expect(p.server.groups == ["cs-1", "cs-1"], "撤回时两步一起")
    }

    @Test func whenOnlyTheRestWasSavedTheMoveIsSentAgain() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "带伞"
        p.server.refuse(["move"])
        #expect(await p.save() == .failed)
        #expect(p.edits.error?.hasPrefix("别的改动已经存好了，入住日还没改成：") == true)
        p.server.refuse([])
        #expect(await p.save() == .done)
        #expect(p.server.done == ["patch", "move"] && p.patches.count == 1)
        #expect(Set(p.moveKeys).count == 1, "没等到回答的挪动再发时用同一个键")
    }

    /// 第二步碰上别人刚改过：说清存了哪一半；「还是用我的」只存剩下的，对方改的留着。
    @Test func aConflictOnTheSecondStepKeepsWhatWasSaved() async throws {
        let p = try await open(Self.inn(date: "2026-12-12", out: "2026-12-14"))
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-11")
        p.model.values.note = "带伞"
        p.server.refuse(["patch"])
        #expect(await p.save() == .failed)
        p.server.refuse([])
        p.server.theirs(["title": .string("星原旅舍")])
        #expect(await p.save() == .conflict)
        #expect(p.edits.error?.hasPrefix("入住日已经改到 12/11 周五") == true)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.title == "星原旅舍" && now.note == "带伞" && now.date == "2026-12-11")
        #expect(p.server.done == ["move", "patch"])
    }

    @Test func theOtherOptionsMoveTooAndCannotLeaveTheTrip() async throws {
        let options = #"""
        ,"undecided":false,"decide_by":null,"chosen_candidate_id":"c1","candidates":[
         {"id":"c1","photo_ids":[],"name":"山间旅舍","place":null,"estimate":null,"estimate_per_person":false,"links":[],"note":null,
          "stay":{"check_in_date":"2026-12-11","check_out_date":"2026-12-13"}},
         {"id":"c2","photo_ids":[],"name":"湖边小屋","place":null,"estimate":null,"estimate_per_person":false,"links":[],"note":null,
          "stay":{"check_in_date":"2026-12-11","check_out_date":"2026-12-14"}}]
        """#
        let p = try await open(Self.inn(extra: options))
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-13")
        let base = try #require(p.model.base)
        #expect(ItemForm.moveNote(p.model.values, base: base)?.hasSuffix("备选的住宿也会跟着挪同样的天数。") == true)
        #expect(await p.save() == .failed)
        #expect(p.model.errors[.checkIn] == "备选「湖边小屋」的退房日会变成 12/16 周三，超出了这趟旅行。")
        #expect(p.server.done.isEmpty && p.t.requests.filter { $0.0.method != .get }.isEmpty)
    }

    // MARK: - 换类型

    @Test func changingTheTypeListsWhatGoesAndSendsNullInTheSamePatch() async throws {
        let p = try await open(Self.inn())
        let lost = ItemForm.lost(p.model.values, base: p.model.base, to: .food, book: Self.money)
        #expect(lost.map(\.label) == ["入住", "退房", "房型", "确认号"], "面板里看不到的房型、确认号也要说")
        #expect(ItemForm.lost(p.model.values, base: p.model.base, to: .stay, book: Self.money).isEmpty)
        // 取消：什么都没改。
        #expect(await p.save() == .done && p.server.done.isEmpty)
        p.model.values.type = .food
        #expect(await p.save() == .done)
        #expect(p.patches == [["type": .string("food"), "stay": .null]])
        #expect(try p.server.item.stay == nil)

        let ride = try await open(Self.train)
        let gone = ItemForm.lost(ride.model.values, base: ride.model.base, to: .stay, book: Self.money)
        #expect(gone.map(\.label) == ["交通", "班次", "出发", "到达", "座席", "人数", "票价", "预约号", "座位"])
        ride.model.values.type = .stay
        ride.model.values.stay.checkOut = "2026-12-12"
        #expect(await ride.save() == .done)
        #expect(ride.patches.first?["transport"] == .null && ride.patches.first?["stay"]?["check_out_date"] == .string("2026-12-12"))
        #expect(ItemForm.lost(ItemForm.values(try EditSample.item(Self.item("散步")), activeIDs: []), base: nil, to: .food, book: Self.money).isEmpty)
    }

    // MARK: - 两个人同时改：每一栏

    struct Clash: Sendable, CustomTestStringConvertible {
        let testDescription: String
        let item: String
        /// 对方改的。
        let theirs: [String: JSONValue]
        /// 冲突说明里必须看得到的。
        let shown: [String]
        /// 我改的同一栏。
        let mine: @Sendable (inout ItemFormValues) -> Void
        /// 「还是用我的」之后，这一栏在服务端是我的。
        let isMine: @Sendable (Item) -> Bool
        /// 我没动这一栏、只写了备注时，「还是用我的」之后对方改的还在。
        let isTheirs: @Sendable (Item) -> Bool
    }

    nonisolated static func ride(_ name: String, _ key: String, _ theirs: String, _ shown: String, _ path: WritableKeyPath<TransportValues, String> & Sendable,
                                 _ mine: String, _ read: @escaping @Sendable (Transport) -> String?) -> Clash {
        Clash(testDescription: name, item: train, theirs: ["transport": .object([key: .string(theirs)])], shown: [shown],
              mine: { $0.transport[keyPath: path] = mine }, isMine: { $0.transport.flatMap(read) == mine },
              isTheirs: { $0.transport.flatMap(read) == theirs })
    }

    nonisolated static func money(_ min: Int, _ max: Int, _ currency: String) -> JSONValue {
        .object(["min": .int(min), "max": .int(max), "currency": .string(currency)])
    }

    nonisolated static let clashes: [Clash] = [
        Clash(testDescription: "花费的金额", item: item("博物馆"), theirs: ["estimate": money(3000, 5000, "JPY")], shown: ["预估花费：JP¥3,000–5,000 合计"],
              mine: { $0.estimate.min = "1500" }, isMine: { $0.estimate?.min == 1500 && $0.estimate?.max == 2000 && !$0.estimatePerPerson },
              isTheirs: { $0.estimate?.min == 3000 && $0.estimate?.max == 5000 }),
        Clash(testDescription: "花费的币种", item: item("博物馆"), theirs: ["estimate": money(1000, 2000, "CNY")], shown: ["预估花费：CN¥10.00–20.00 合计"],
              mine: { $0.estimate.max = "1800" }, isMine: { $0.estimate == .init(min: 1000, max: 1800, currency: "JPY") },
              isTheirs: { $0.estimate?.currency == "CNY" }),
        Clash(testDescription: "每人还是合计", item: item("博物馆"), theirs: ["estimate_per_person": .bool(true)], shown: ["预估花费：JP¥1,000–2,000 每人"],
              mine: { $0.estimate.min = "1500" }, isMine: { $0.estimate?.min == 1500 && !$0.estimatePerPerson },
              isTheirs: { $0.estimatePerPerson }),
        Clash(testDescription: "链接", item: item("博物馆"),
              theirs: ["links": .array([.object(["label": .string("旅舍主页"), "url": .string("https://example.org/new")])])],
              shown: ["链接：旅舍主页（https://example.org/new）", "你填的链接：旅舍主页（https://example.org/inn）、订单（https://example.org/order）"],
              mine: { $0.links.append(LinkValues(label: "订单", url: "https://example.org/order")) },
              isMine: { $0.links.map(\.url) == ["https://example.org/inn", "https://example.org/order"] },
              isTheirs: { $0.links.map(\.url) == ["https://example.org/new"] }),
        Clash(testDescription: "入住日", item: inn(),
              theirs: ["date": .string("2026-12-12"), "stay": .object(["check_in_date": .string("2026-12-12"), "check_out_date": .string("2026-12-14")])],
              shown: ["日期：12/12 周六", "入住：12/12 周六 15:00 起"],
              mine: { $0.stay = ItemForm.changingCheckIn($0.stay, to: "2026-12-10") },
              isMine: { $0.date == "2026-12-10" && $0.stay?.checkOutDate == "2026-12-12" }, isTheirs: { $0.date == "2026-12-12" }),
        Clash(testDescription: "退房日", item: inn(), theirs: ["stay": .object(["check_out_date": .string("2026-12-15")])], shown: ["退房：12/15 周二 11:00 前"],
              mine: { $0.stay.checkOut = "2026-12-12" }, isMine: { $0.stay?.checkOutDate == "2026-12-12" },
              isTheirs: { $0.stay?.checkOutDate == "2026-12-15" }),
        Clash(testDescription: "入住时刻", item: inn(), theirs: ["stay": .object(["check_in_time": .string("17:00")])], shown: ["入住：12/11 周五 17:00 起"],
              mine: { $0.stay.checkInTime = "14:00" }, isMine: { $0.stay?.checkInTime == "14:00" }, isTheirs: { $0.stay?.checkInTime == "17:00" }),
        Clash(testDescription: "退房时刻", item: inn(), theirs: ["stay": .object(["check_out_time": .string("09:30")])], shown: ["退房：12/13 周日 9:30 前"],
              mine: { $0.stay.checkOutTime = "12:00" }, isMine: { $0.stay?.checkOutTime == "12:00" }, isTheirs: { $0.stay?.checkOutTime == "09:30" }),
        ride("从哪里", "from", "雾川北", "车次：雾川北 → 星原", \.from, "雾川东", \.from),
        ride("到哪里", "to", "星原南", "车次：雾川 → 星原南", \.to, "星原东", \.to),
        ride("坐什么", "service", "快速", "班次：快速 星风 3 号", \.service, "慢车", \.service),
        ride("车次", "number", "星风 7 号", "班次：特急 星风 7 号", \.number, "星风 5 号", \.number),
        ride("出发时刻", "depart_time", "12:12", "出发：12:12", \.departTime, "10:12", \.departTime),
        ride("到达时刻", "arrive_time", "14:20", "到达：14:20", \.arriveTime, "12:20", \.arriveTime),
        ride("座席", "seat_class", "自由席", "座席：自由席", \.seatClass, "绿色车厢", \.seatClass),
        ride("座位", "seats", "4 车 1A", "座位：4 车 1A", \.seats, "3 车 5B", \.seats),
    ]

    /// 两个人改了同一栏：说明里写出对方的，选「还是用我的」才换成我的。
    @Test(arguments: clashes) func whenBothChangedAFieldTheOtherSideIsShownFirst(_ c: Clash) async throws {
        let p = try await open(c.item)
        p.server.theirs(c.theirs)
        c.mine(&p.model.values)
        #expect(await p.save() == .conflict)
        #expect(p.server.done.isEmpty, "没问就盖掉了")
        for line in c.shown { #expect(p.conflict.components(separatedBy: "\n").contains(line), "\(p.conflict)") }
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(c.isMine(now), "\(now)")
    }

    /// 我改的是别的：对方改的这一栏在说明里看得到，「还是用我的」之后也还在。
    @Test(arguments: clashes) func whatOnlyTheyChangedSurvivesKeepingMine(_ c: Clash) async throws {
        let p = try await open(c.item)
        p.server.theirs(c.theirs)
        p.model.values.note = "带伞"
        #expect(await p.save() == .conflict)
        #expect(c.shown.allSatisfy { $0.hasPrefix("你填的") || p.conflict.contains($0) }, "\(p.conflict)")
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.note == "带伞" && c.isTheirs(now), "\(now)")
        p.model.useTheirs()
    }

    @Test func theyChangedTheTypeWhileIChangedTheStay() async throws {
        let p = try await open(Self.inn())
        p.server.theirs(["type": .string("food"), "stay": .null])
        p.model.values.stay.checkOut = "2026-12-12"
        #expect(await p.save() == .conflict)
        #expect(p.conflict.contains("类型：吃") && p.conflict.contains("退房：没写"), "\(p.conflict)")
        #expect(await p.keepMine() == .done)
        let now3 = try p.server.item
        #expect(now3._type == .stay && now3.stay?.checkOutDate == "2026-12-12")
    }

    @Test func usingTheirsFillsTheFormWithTheirs() async throws {
        let p = try await open(Self.inn())
        p.server.theirs(["stay": .object(["check_out_date": .string("2026-12-15")])])
        p.model.values.stay.checkOut = "2026-12-12"
        #expect(await p.save() == .conflict)
        p.model.useTheirs()
        #expect(p.model.values.stay.checkOut == "2026-12-15" && p.edits.itemConflict == nil && p.server.done.isEmpty)
    }

    // MARK: - 断网、回答丢了、换账号

    @Test func offlineKeepsEverythingAndSaysSo() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay.checkOut = "2026-12-14"
        p.t.failWith = URLError(.notConnectedToInternet)
        p.env.network.setSystemOffline(true)
        #expect(await p.save() == .failed)
        #expect(p.edits.error == Copy.offline.needsNetwork && p.model.values.stay.checkOut == "2026-12-14")
        p.t.failWith = nil
        p.env.network.setSystemOffline(false)
        #expect(await p.save() == .done && p.server.done == ["patch"])
    }

    /// 存上了、回答丢了：再点一次服务端说版本不对，而它现在的就是我要的——算存好了，不拿自己的改动来问人。
    @Test func aLostAnswerToAPatchIsNotShownAsSomeoneElsesChange() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay.checkOut = "2026-12-14"
        p.server.loseNext()
        #expect(await p.save() == .failed)
        #expect(await p.save() == .done)
        #expect(p.server.done == ["patch"] && p.edits.itemConflict == nil && p.said == "已保存")
    }

    /// 丢了回答之后别人又改过：那就真的要问。
    @Test func aLostAnswerFollowedByTheirChangeStillAsks() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay.checkOut = "2026-12-14"
        p.server.loseNext()
        #expect(await p.save() == .failed)
        p.server.theirs(["note": .string("小禾写的")])
        #expect(await p.save() == .conflict)
    }

    @Test func aLostMoveIsSentAgainWithTheSameKeyAndHappensOnce() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.stay.checkOut = "2026-12-15"
        p.server.refuse(["move"])
        #expect(await p.save() == .failed)
        p.server.refuse([])
        p.server.loseNext()
        #expect(await p.save() == .failed)
        #expect(await p.save() == .done)
        #expect(p.server.done == ["patch", "move"], "挪了两次")
        #expect(p.moveKeys.count == 3 && Set(p.moveKeys).count == 1)
        let now4 = try p.server.item
        #expect(now4.date == "2026-12-12" && now4.stay?.checkOutDate == "2026-12-15")
    }

    @Test func anotherPersonLoggingInOnTheWayIsNotShownTheAnswer() async throws {
        let p = try await open(Self.inn()), gate = Gate(), model = p.model, env = p.env
        model.values.note = "带伞"
        p.t.onRequest = { op in if op == "patchItem" { await gate.pass() } }
        let tap = Task { await model.submit(env: env) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == .failed)
        #expect(p.edits.error == nil && p.said == nil)
    }

    /// 两步之间换了人：第二步不发。
    @Test func theSecondStepIsNotSentAsAnotherPerson() async throws {
        let p = try await open(Self.inn()), model = p.model, env = p.env
        model.values.note = "带伞"
        model.values.stay = ItemForm.changingCheckIn(model.values.stay, to: "2026-12-12")
        p.t.onRequest = { op in
            // 第二步之前要读那一天：读的时候换了人。
            if op == "getDay" { await MainActor.run { env.outbox.owner = { "u2" } } }
        }
        _ = await model.submit(env: env)
        #expect(p.server.done == ["patch"], "用新的人的身份挪了")
        #expect(p.said == nil && p.edits.error == nil)
    }

    /// 套着的那一层不会重新认一个人：外面开始时的人不在了，里面的也不发。
    @Test func aNestedWriteStillBelongsToWhoStartedIt() async {
        let env = LedgerSafetyTests().env(FakeTransport())
        let outer = await SendAs.me(env.outbox) {
            env.outbox.owner = { "u2" }
            return await SendAs.me(env.outbox) { await SendAs.isStillMe() }
        }
        #expect(!outer.stillMe && !outer.result.stillMe && !outer.result.result)
    }

    /// 「挪到另一天」要先读那一天：读的时候换了人，也不挪。
    @Test func movingToAnotherDayIsNotSentAsAnotherPerson() async throws {
        let p = try await open(Self.inn()), env = p.env
        p.t.onRequest = { op in if op == "getDay" { await MainActor.run { env.outbox.owner = { "u2" } } } }
        #expect(await p.edits.moveToDay(try p.server.item, date: "2026-12-12", env: env) == .failed)
        #expect(p.server.done.isEmpty && p.said == nil && p.edits.error == nil)
    }
}
