import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 第 5 段 A 的样本：一天三项（10:00 博物馆带地点、12:00 午饭、一趟车带交通信息），一段路。
enum EditSample {
    static let ids = ["m1", "m2", "m3"]

    static func itemJSON(_ id: String, title: String, sort: String, time: String = Sample.exact("10:00"),
                         type: String = "sight", version: Int = 1, extra: String = "") -> String {
        """
        {"id":"\(id)","book_id":"b","version":\(version),"created_at":"2026-12-01T00:00:00Z",
         "updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"m1","date":"2026-12-10","sort":"\(sort)",
         "title":"\(title)","type":"\(type)","time":\(time),"note":null,"links":[],"estimate":null,
         "estimate_per_person":false,"participant_ids":[],"needs_booking":false,"highlight":false,
         "stay":null,"cover_photo_id":null,"booking_id":null,"attachment_ids":[]\(extra)}
        """
    }

    static let place = #","place":{"name":"雾川博物馆","address":"雾川 1-1","maps_url":null}"#
    static let transport = """
    ,"transport":{"from":"雾川","to":"星原","service":"特急","number":null,"depart_time":null,"arrive_time":null,
     "seat_class":null,"pax":3,"fare":null,"booking_rule":null,"reservation_no":null,"seats":null,"pickup":null}
    """

    static var museum: String { itemJSON("a", title: "雾川博物馆", sort: "a1", extra: place) }
    static var lunch: String { itemJSON("b", title: "午饭", sort: "a2", time: Sample.exact("12:00"), type: "food") }
    static var train: String {
        itemJSON("c", title: "去星原", sort: "a3", time: Sample.exact("15:00"), type: "transport", extra: transport)
    }

    static func legJSON(_ id: String = "l1", from: String?, to: String?, version: Int = 2, minutes: String = "10") -> String {
        let f = from.map { "\"\($0)\"" } ?? "null", t = to.map { "\"\($0)\"" } ?? "null"
        return """
        {"id":"\(id)","book_id":"b","version":\(version),"created_at":"2026-12-01T00:00:00Z",
         "updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"m2","date":"2026-12-10","from_item_id":\(f),
         "to_item_id":\(t),"mode":"walk","line":null,"minutes":\(minutes),"cost":{"amount":230,"currency":"JPY"},
         "cost_per_person":true,"note":"沿河往北","maps_url":null}
        """
    }

    static func day(_ items: [String], legs: [String] = [], date: String = "2026-12-10", version: Int = 0) -> String {
        """
        {"day":{"date":"\(date)","version":\(version),"drift":0,"item_count":\(items.count),"city":"雾川","title":"到雾川"},
         "items":[\(items.joined(separator: ","))],"legs":[\(legs.joined(separator: ","))],"checks":[]}
        """
    }

    static func item(_ json: String) throws -> Item { try decodeSchema(json) }
}

// MARK: - itemForm.test.ts

@Suite struct ItemFormTests {
    let ids = EditSample.ids

    @Test func roundTripsAnItemWithoutChanges() throws {
        let item = try EditSample.item(EditSample.museum)
        let fields = ItemForm.fields(ItemForm.values(item, activeIDs: ids), activeIDs: ids)
        #expect(ItemForm.diff(item, fields).isEmpty)
    }

    @Test func comparesByValueNotKeyOrderOrMissingNulls() throws {
        // 服务端换了键的次序、地点里没写 maps_url：都不算改动。
        let json = EditSample.museum.replacingOccurrences(
            of: #""place":{"name":"雾川博物馆","address":"雾川 1-1","maps_url":null}"#,
            with: #""place":{"address":"雾川 1-1","name":"雾川博物馆"}"#)
        let item = try EditSample.item(json)
        let fields = ItemForm.fields(ItemForm.values(item, activeIDs: ids), activeIDs: ids)
        #expect(ItemForm.diff(item, fields).isEmpty)
    }

    /// 面板开着时我换了主图（版本、配图变了）：面板管的字段没变，接着用新的版本。别人这期间改了名字：不换
    /// （换了的话表单里旧的名字会被当成我的改动发出去，悄悄盖掉别人的）。
    @Test func rebasesOnlyWhenTheFieldsInTheSheetAreUnchanged() throws {
        let opened = try EditSample.item(EditSample.museum)
        let myPhoto = try EditSample.item(EditSample.itemJSON("a", title: "雾川博物馆", sort: "a1", version: 2,
                                                             extra: EditSample.place)
            .replacingOccurrences(of: #""cover_photo_id":null"#, with: #""cover_photo_id":"p1""#))
        #expect(ItemForm.sameFormFields(opened, myPhoto, activeIDs: ids))
        let theirTitle = try EditSample.item(EditSample.itemJSON("a", title: "雾川美术馆", sort: "a1", version: 3,
                                                                extra: EditSample.place))
        #expect(!ItemForm.sameFormFields(opened, theirTitle, activeIDs: ids))
        var theirNote = opened
        theirNote.note = "十点开门"
        #expect(!ItemForm.sameFormFields(opened, theirNote, activeIDs: ids))
    }

    @Test func clearsTransportOrStayThatNoLongerMatchANewType() throws {
        let train = try EditSample.item(EditSample.train)
        var v = ItemForm.values(train, activeIDs: ids)
        v.type = .sight
        let patch = ItemForm.diff(train, ItemForm.fields(v, activeIDs: ids))
        #expect(patch["type"] == .string("sight"))
        #expect(patch["transport"] == .null)
        #expect(patch["stay"] == nil)
    }

    @Test func everyoneTickedIsEmptyAndASubsetIsInMemberOrder() {
        var v = ItemForm.values(nil, activeIDs: ids)
        #expect(ItemForm.fields(v, activeIDs: ids)["participant_ids"] == .array([]))
        v.participants = ["m3", "m1"]
        #expect(ItemForm.fields(v, activeIDs: ids)["participant_ids"] == .array([.string("m1"), .string("m3")]))
    }

    @Test func buildsEachTimeKindAndClearsAnEmptyPlace() {
        var v = ItemForm.values(nil, activeIDs: ids)
        v.title = "x"
        v.timeKind = .range; v.start = "09:00"; v.end = "10:30"
        #expect(ItemForm.fields(v, activeIDs: ids)["time"]
                == .object(["kind": .string("range"), "start": .string("09:00"), "end": .string("10:30")]))
        v.timeKind = .period; v.label = " 晚上 "
        #expect(ItemForm.fields(v, activeIDs: ids)["time"] == .object(["kind": .string("period"), "label": .string("晚上")]))
        v.timeKind = .none
        #expect(ItemForm.fields(v, activeIDs: ids)["time"] == .object(["kind": .string("none")]))
        #expect(ItemForm.fields(v, activeIDs: ids)["place"] == .null)
        #expect(ItemForm.fields(v, activeIDs: ids)["note"] == .null)
    }

    @Test func sendsOnlyChangedFields() throws {
        let item = try EditSample.item(EditSample.museum)
        var v = ItemForm.values(item, activeIDs: ids)
        v.note = "傍晚去"
        #expect(Array(ItemForm.diff(item, ItemForm.fields(v, activeIDs: ids)).keys) == ["note"])
    }

    @Test func clearingTheAddressSendsTheWholePlaceWithANull() throws {
        let item = try EditSample.item(EditSample.museum)
        var v = ItemForm.values(item, activeIDs: ids)
        v.placeAddress = "  "
        let patch = ItemForm.diff(item, ItemForm.fields(v, activeIDs: ids))
        #expect(patch == ["place": .object(["name": .string("雾川博物馆"), "address": .null, "maps_url": .null])])
    }

    @Test func reportsEveryProblemAtOnce() {
        var v = ItemForm.values(nil, activeIDs: ids)
        v.timeKind = .exact
        v.participants = []
        let errors = ItemForm.validate(v)
        #expect(errors[.title] == "写一下做什么")
        #expect(errors[.start] == "填一下时刻")
        #expect(errors[.participants] == "至少留一个人")
    }

    @Test func validatesPeriodsPlacesAndLinks() {
        var v = ItemForm.values(nil, activeIDs: ids)
        v.title = String(repeating: "长", count: 81)
        v.timeKind = .period
        v.label = "一个很长很长的时段名字呀"
        v.placeAddress = "雾川 1-2"
        v.placeURL = "https://evil.example/x"
        v.note = String(repeating: "字", count: 2001)
        let errors = ItemForm.validate(v)
        #expect(errors[.title] == "最多 80 个字")
        #expect(errors[.label] == "最多 10 个字")
        #expect(errors[.placeName] == "地点要有名字")
        #expect(errors[.placeURL] == "这不是 Google 地图的链接")
        #expect(errors[.note] == "备注最多 2000 字")
        v.timeKind = .range; v.start = "9:00"; v.end = "25:00"
        #expect(ItemForm.validate(v)[.start] == nil)
        #expect(ItemForm.validate(v)[.end] == "填一下结束时刻")
    }

    @Test func readsClockTimesTypedOnAPhone() {
        #expect(ItemForm.clock("09:30") == "09:30")
        #expect(ItemForm.clock("9:05") == "09:05")
        #expect(ItemForm.clock("0930") == "09:30")
        #expect(ItemForm.clock("930") == "09:30")
        #expect(ItemForm.clock("21") == "21:00")
        #expect(ItemForm.clock("21：00") == "21:00")
        #expect(ItemForm.clock("24:00") == nil)
        #expect(ItemForm.clock("12:60") == nil)
        #expect(ItemForm.clock("") == nil)
        #expect(ItemForm.clock("中午") == nil)
    }

    @Test func aNewItemStartsAsASightWithNoTimeForEveryone() {
        let v = ItemForm.values(nil, activeIDs: ids)
        #expect(v.type == .sight)
        #expect(v.timeKind == .none)
        #expect(v.participants == ids)
        #expect(ItemForm.createBody(v, activeIDs: ids, date: "2026-12-10")["date"] == .string("2026-12-10"))
    }

    @Test func showsTheEditAtOnce() throws {
        let item = try EditSample.item(EditSample.train)
        let next = ItemForm.applying(["title": .string("去星原站"), "type": .string("sight"), "transport": .null,
                                      "time": .object(["kind": .string("period"), "label": .string("下午")]),
                                      "place": .object(["name": .string("雾川站"), "address": .null, "maps_url": .null])],
                                     to: item)
        #expect(next.title == "去星原站")
        #expect(next._type == .sight)
        #expect(next.transport == nil)
        #expect(next.time.periodLabel == "下午")
        #expect(next.place?.name == "雾川站")
    }

    @Test func theirVersionReadsWithItsTime() throws {
        #expect(ItemForm.theirs(try EditSample.item(EditSample.lunch)) == "12:00 午饭")
        let none = try EditSample.item(EditSample.itemJSON("x", title: "散步", sort: "a", time: #"{"kind":"none"}"#))
        #expect(ItemForm.theirs(none) == "散步")
        let range = try EditSample.item(EditSample.itemJSON("x", title: "老街", sort: "a",
                                                          time: #"{"kind":"range","start":"17:00","end":"18:30"}"#))
        #expect(ItemForm.theirs(range) == "17:00–18:30 老街")
    }
}

/// lib/maps.test.ts 的 isGoogleMapsUrl。
@Suite struct GoogleMapsLinkTests {
    @Test(arguments: ["https://www.google.com/maps/place/Somewhere", "https://www.google.co.jp/maps/search/?api=1&query=x",
                      "https://maps.google.com/?q=x", "https://maps.app.goo.gl/AbCdEf123", "https://goo.gl/maps/AbC"])
    func accepts(_ url: String) { #expect(Maps.isGoogleMapsURL(url)) }

    @Test(arguments: ["https://evil.example/maps", "https://google.com.evil.example/maps", "https://www.google.com/search?q=maps",
                      "javascript:alert(1)//google.com/maps", "ftp://maps.google.com/", "https://goo.gl/xyz"])
    func rejects(_ url: String) { #expect(!Maps.isGoogleMapsURL(url)) }
}

// MARK: - moves.ts

@Suite struct MovesTests {
    func day() throws -> [Item] {
        try [EditSample.museum, EditSample.lunch, EditSample.train].map(EditSample.item)
    }

    @Test func movesUpAfterTheItemTwoAboveOrToTheTop() throws {
        let d = try day()
        #expect(Moves.neighbour(d[0], in: d, .up) == nil)
        #expect(Moves.neighbour(d[1], in: d, .up) == MoveTarget(date: "2026-12-10", afterItemId: nil))
        #expect(Moves.neighbour(d[2], in: d, .up)?.afterItemId == "a")
    }

    @Test func movesDownAfterTheNextItem() throws {
        let d = try day()
        #expect(Moves.neighbour(d[0], in: d, .down)?.afterItemId == "b")
        #expect(Moves.neighbour(d[2], in: d, .down) == nil)
    }

    @Test func aDropTakesThePlaceOfTheRowItLandsOn() throws {
        let d = try day()
        #expect(Moves.drop(d[0], on: d[2], in: d)?.afterItemId == "c")
        #expect(Moves.drop(d[2], on: d[0], in: d) == MoveTarget(date: "2026-12-10", afterItemId: nil))
        #expect(Moves.drop(d[2], on: d[1], in: d)?.afterItemId == "a")
        #expect(Moves.drop(d[1], on: d[1], in: d) == nil)
    }

    @Test func reordersAtOnceAndLeavesTheDayWhenMovedAway() throws {
        let d = try day()
        #expect(Moves.applying(MoveTarget(date: "2026-12-10", afterItemId: "b"), to: d[0], in: d).map(\.id) == ["b", "a", "c"])
        #expect(Moves.applying(MoveTarget(date: "2026-12-10", afterItemId: nil), to: d[2], in: d).map(\.id) == ["c", "a", "b"])
        #expect(Moves.applying(MoveTarget(date: "2026-12-11", afterItemId: nil), to: d[1], in: d).map(\.id) == ["a", "c"])
    }

    @Test func toAnotherDayGoesAfterItsLastItem() throws {
        let d = try day()
        #expect(Moves.toDay(d[0], date: "2026-12-11", targetItems: Array(d[1...])).afterItemId == "c")
        #expect(Moves.toDay(d[0], date: "2026-12-11", targetItems: []).afterItemId == nil)
    }

    @Test func aServerPlacedItemGoesByItsSort() throws {
        let d = try day()
        let new = try EditSample.item(EditSample.itemJSON("n", title: "放行李", sort: "a15", time: Sample.exact("11:00")))
        #expect(Moves.inserting(new, into: d).map(\.id) == ["a", "n", "b", "c"])
        let last = try EditSample.item(EditSample.itemJSON("z", title: "散步", sort: "a4", time: #"{"kind":"none"}"#))
        #expect(Moves.inserting(last, into: d).map(\.id) == ["a", "b", "c", "z"])
    }
}

// MARK: - legForm.ts、DayEditor

@Suite struct LegFormTests {
    func target(_ leg: Leg? = nil) -> LegTarget { LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: nil, leg: leg) }

    @Test func fillsFromALeg() throws {
        let leg: Leg = try decodeSchema(EditSample.legJSON(from: "a", to: "b"))
        let v = LegForm.values(leg)
        #expect(v.mode == .walk && v.minutes == "10" && v.cost == "230" && v.costScope == .person && v.note == "沿河往北")
        #expect(LegForm.values(nil) == LegFormValues())
        #expect(LegForm.values(nil).costScope == .total)
    }

    @Test func validates() {
        var v = LegFormValues()
        v.line = String(repeating: "线", count: 101)
        v.minutes = "1441"
        v.cost = "12.5"
        v.note = String(repeating: "字", count: 501)
        let errors = LegForm.validate(v, currency: "JPY")
        #expect(errors[.line] == "线路或车次最多 100 字")
        #expect(errors[.minutes] == "填 0 到 1440 之间的整数")
        #expect(errors[.cost] == "填一个金额，例如 230 或 12.50")
        #expect(errors[.note] == "备注最多 500 字")
        #expect(LegForm.validate(LegFormValues(minutes: "abc"), currency: "JPY")[.minutes] != nil)
        #expect(LegForm.validate(LegFormValues(minutes: "0", cost: "12.50"), currency: "CNY").isEmpty)
    }

    @Test func aNewLegWritesNullsAndNoID() throws {
        let body = try #require(LegForm.upsertBody(LegFormValues(mode: .bus, minutes: "35", cost: "600"), target: target(),
                                                   currency: "JPY"))
        #expect(body["from_item_id"] == .string("a"))
        #expect(body["to_item_id"] == .null)
        #expect(body["mode"] == .string("bus"))
        #expect(body["minutes"] == .int(35))
        #expect(body["cost"] == .object(["amount": .int(600), "currency": .string("JPY")]))
        #expect(body["cost_per_person"] == .bool(false))
        #expect(body["line"] == .null && body["note"] == .null)
        #expect(body["leg_id"] == nil)
    }

    @Test func anExistingLegCarriesItsIDAndClearsWithNull() throws {
        let leg: Leg = try decodeSchema(EditSample.legJSON(from: "a", to: nil))
        var v = LegForm.values(leg)
        v.cost = ""
        v.note = ""
        let body = try #require(LegForm.upsertBody(v, target: target(leg), currency: "JPY"))
        #expect(body["leg_id"] == .string("l1"))
        #expect(body["cost"] == .null)
        #expect(body["note"] == .null)
        #expect(LegForm.upsertBody(LegFormValues(cost: "abc"), target: target(), currency: "JPY") == nil)
        let cny = try #require(LegForm.upsertBody(LegFormValues(cost: "12.5"), target: target(), currency: "CNY"))
        #expect(cny["cost"] == .object(["amount": .int(1250), "currency": .string("CNY")]))
    }

    @Test func theirVersionSaysModeAndMinutes() throws {
        let leg: Leg = try decodeSchema(EditSample.legJSON(from: "a", to: "b"))
        #expect(LegForm.theirs(leg) == "步行 · 约 10 分钟")
        let none: Leg = try decodeSchema(EditSample.legJSON(from: "a", to: "b", minutes: "null"))
        #expect(LegForm.theirs(none) == "步行")
    }

    @Test func dayFormLimitsAndClears() throws {
        #expect(DayForm.validate(city: String(repeating: "城", count: 41), title: "")[.city] == "城市最多 40 个字")
        #expect(DayForm.validate(city: "", title: String(repeating: "题", count: 81))[.title] == "标题最多 80 个字")
        let had: DaySummary = try decodeSchema(#"{"date":"2026-12-10","version":1,"drift":0,"item_count":0,"city":"雾川"}"#)
        #expect(DayForm.patch(had, city: "雾川", title: "") == [:])
        #expect(DayForm.patch(had, city: " ", title: "雾川一日") == ["city": .null, "title": .string("雾川一日")])
        let day: DaySummary = try decodeSchema(#"{"date":"2026-12-10","version":0,"drift":0,"item_count":0}"#)
        #expect(DayForm.theirs(day) == "还没写城市 · 没有标题")
    }
}

// MARK: - 写入（假的接口）

@Suite @MainActor struct EditWriteTests {
    @MainActor struct Setup {
        let t: FakeTransport
        let env: AppEnvironment
        let edits: ItineraryEdits
        var day: Resource<DayDetail> { edits.itinerary.day("2026-12-10") }
        func item(_ id: String) -> Item? { day.value?.items.first { $0.id == id } }
        /// 打开这一项的编辑面板。
        func editor(_ item: Item) -> ItemEditorModel {
            ItemEditorModel(item: item, date: item.date, activeIDs: EditSample.ids, book: nil, edits: edits)
        }
        func request(_ suffix: String, _ method: HTTPRequest.Method) -> (HTTPRequest, String?)? {
            t.requests.last { $0.0.method == method && $0.0.path?.hasSuffix(suffix) == true }
        }
    }

    func setup(items: [String] = [EditSample.museum, EditSample.lunch, EditSample.train], legs: [String] = [])
        async -> Setup {
        let t = FakeTransport()
        let network = NetworkState(startMonitoring: false)
        let api = APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: NoAuth(), session: .shared,
                            network: network, transport: t)
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: network, api: api, cache: LocalCache.make(inMemory: true))
        let store = ItineraryStore(bookID: "b", env: env)
        let overview = Resource(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
        let edits = ItineraryEdits(bookID: "b", env: env, itinerary: store, overview: overview)
        t.reply("getDay", .init(status: 200, body: EditSample.day(items, legs: legs)))
        await store.day("2026-12-10").load()
        return Setup(t: t, env: env, edits: edits)
    }

    func header(_ r: HTTPRequest, _ name: String) -> String? { r.headerFields[HTTPField.Name(name)!] }

    /// 发出的请求体（生成的代码写的 JSON 带空格，按值比）。
    func json(_ body: String?) -> [String: JSONValue]? {
        guard let body, case .object(let o) = try? JSONDecoder().decode(JSONValue.self, from: Data(body.utf8)) else { return nil }
        return o
    }

    nonisolated static func conflict(_ current: String) -> FakeTransport.Reply {
        .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(current)}}}"#)
    }

    @Test func saveSendsOnlyTheChangeWithTheVersionSeenAndShowsItAtOnce() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        let saved = EditSample.itemJSON("a", title: "雾川美术馆", sort: "a1", version: 2, extra: EditSample.place)
        s.t.reply("patchItem", .init(status: 200, body: saved, headers: ["X-Change-Set": "cs-1"]))
        s.t.delay = .milliseconds(300)
        let editor = s.editor(item)
        editor.values.title = "雾川美术馆"
        let write = Task { await editor.submit(env: s.env) }
        try await Task.sleep(for: .milliseconds(100))
        // 先画出来：服务端还没回答，这一天里已经是新的名字。
        #expect(s.item("a")?.title == "雾川美术馆")
        #expect(s.edits.busy == .saving)
        #expect(await write.value == .done)
        s.t.delay = .zero
        #expect(s.item("a")?.version == 2)
        let (request, body) = try #require(s.request("/items/a", .patch))
        #expect(header(request, "If-Match") == "\"1\"")
        #expect(header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(body == #"{"title":"雾川美术馆"}"#)
        #expect(s.env.toasts.current?.message == "已保存")
        #expect(s.env.toasts.current?.undo != nil)
    }

    @Test func anotherErrorPutsItBackAndSaysWhyInTheSheet() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        s.t.reply("patchItem", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"item_type_details_mismatch"}}}"#))
        let editor = s.editor(item)
        editor.values.title = "改了"
        let outcome = await editor.submit(env: s.env)
        #expect(outcome == .failed)
        #expect(s.item("a")?.title == "雾川博物馆")
        #expect(s.edits.error?.isEmpty == false)
        #expect(s.edits.itemConflict == nil)
    }

    @Test func offlineSaysItNeedsTheNetworkAndKeepsTheDay() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        s.t.failWith = URLError(.notConnectedToInternet)
        let editor = s.editor(item)
        editor.values.note = "带伞"
        let outcome = await editor.submit(env: s.env)
        #expect(outcome == .failed)
        #expect(s.edits.error == Copy.offline.needsNetwork)
        #expect(s.item("a")?.note == nil)
    }

    @Test func aConflictKeepsTheirsUntilThePersonChooses() async throws {
        let s = await setup()
        let item = try #require(s.item("b"))
        let theirs = EditSample.itemJSON("b", title: "河边午饭", sort: "a2", time: Sample.exact("12:30"), type: "food", version: 3)
            .replacingOccurrences(of: #""updated_by_member_id":"m1""#, with: #""updated_by_member_id":"m2""#)
        s.t.reply("patchItem", Self.conflict(theirs))
        let editor = s.editor(item)
        editor.values.note = "带伞"
        let outcome = await editor.submit(env: s.env)
        #expect(outcome == .conflict)
        #expect(s.edits.itemConflict?.theirs.title == "河边午饭")
        #expect(s.edits.itemConflict?.mineTitle == "还是用我的")
        // 还没选：这一天放回原来的。
        #expect(s.item("b")?.title == "午饭")
        // 还是用我的：在对方的版本上只发我改的那一栏，带对方的版本。
        s.t.reply("patchItem", .init(status: 200, body: theirs.replacingOccurrences(of: #""note":null"#, with: #""note":"带伞""#)))
        #expect(await editor.keepMine(env: s.env) == .done)
        let (request, body) = try #require(s.request("/items/b", .patch))
        #expect(header(request, "If-Match") == "\"3\"")
        #expect(body == #"{"note":"带伞"}"#)
        #expect(s.item("b")?.title == "河边午饭")
    }

    @Test func useTheirsPutsTheirVersionInTheDay() async throws {
        let s = await setup()
        let item = try #require(s.item("b"))
        s.t.reply("deleteItem", Self.conflict(EditSample.itemJSON("b", title: "河边午饭", sort: "a2", type: "food", version: 3)))
        #expect(await s.edits.remove(item, env: s.env) == .conflict)
        #expect(s.edits.itemConflict?.mineTitle == "还是删掉")
        let theirs = s.edits.useTheirsItem()
        #expect(theirs?.version == 3)
        #expect(s.item("b")?.title == "河边午饭")
        #expect(s.edits.itemConflict == nil)
    }

    @Test func nothingChangedSendsNothing() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        #expect(await s.editor(item).submit(env: s.env) == .done)
        #expect(s.request("/items/a", .patch) == nil)
        #expect(s.env.toasts.current?.message == "没有改动")
    }

    @Test func addPostsWithAKeyAndPlacesTheItemWhereTheServerSays() async throws {
        let s = await setup()
        var v = ItemForm.values(nil, activeIDs: EditSample.ids)
        v.title = "放行李"; v.timeKind = .exact; v.start = "1100"
        let created = EditSample.itemJSON("n", title: "放行李", sort: "a15", time: Sample.exact("11:00"))
        s.t.reply("createItem", .init(status: 201, body: created, headers: ["X-Change-Set": "cs-2"]))
        let item = await s.edits.add(ItemForm.createBody(v, activeIDs: EditSample.ids, date: "2026-12-10"),
                                     date: "2026-12-10", key: "add-1", env: s.env)
        #expect(item?.id == "n")
        #expect(s.day.value?.items.map(\.id) == ["a", "n", "b", "c"])
        let (request, raw) = try #require(s.request("/books/b/items", .post))
        // 面板给的键：没加上、没改什么再点「加上」时还是它（服务端收到过就取回第一次的那一项）。
        #expect(header(request, "Idempotency-Key") == "add-1")
        let body = try #require(raw.flatMap { try? JSONDecoder().decode(JSONValue.self, from: Data($0.utf8)) })
        guard case .object(let o) = body else { Issue.record("not an object"); return }
        #expect(o["date"] == .string("2026-12-10"))
        #expect(o["title"] == .string("放行李"))
        #expect(o["time"] == .object(["kind": .string("exact"), "start": .string("11:00")]))
        #expect(o["participant_ids"] == .array([]))
        #expect(s.env.toasts.current?.message == "已加上")
    }

    @Test func deleteWaitsForTheServerThenUndoRevertsTheChangeSet() async throws {
        let s = await setup()
        let item = try #require(s.item("b"))
        s.t.reply("deleteItem", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-3"]))
        #expect(await s.edits.remove(item, env: s.env) == .done)
        #expect(s.day.value?.items.map(\.id) == ["a", "c"])
        let (request, _) = try #require(s.request("/items/b", .delete))
        #expect(header(request, "If-Match") == "\"1\"")
        #expect(s.env.toasts.current?.message == "已删掉")
        let albumReads = { s.t.requests.filter { $0.0.path?.hasSuffix("/album") == true }.count }
        for _ in 0..<500 where albumReads() == 0 { await Task.yield() }
        #expect(albumReads() == 1)
        s.t.reply("revertChangeSet", .init(status: 200, body: #"{"change_set":null,"results":[{"op_id":"o1","outcome":"reverted","reason":null}]}"#))
        s.t.reply("getDay", .init(status: 200, body: EditSample.day([EditSample.museum, EditSample.lunch, EditSample.train])))
        await s.env.toasts.current?.undo?()
        #expect(s.t.requests.contains { $0.0.path?.hasSuffix("/changes/cs-3/revert") == true })
        // 删的时候图册的计数重新读过，撤回之后也要再读（那一项又回来了）。
        #expect(albumReads() == 2)
    }

    @Test func movingReordersAtOnceAndSendsTheTarget() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        let moved = EditSample.itemJSON("a", title: "雾川博物馆", sort: "a25", version: 2, extra: EditSample.place)
        s.t.reply("moveItem", .init(status: 200, body: moved, headers: ["X-Change-Set": "cs-4"]))
        s.t.delay = .milliseconds(300)
        let target = try #require(Moves.neighbour(item, in: s.day.value?.items ?? [], .down))
        let write = Task { await s.edits.move(item, to: target, env: s.env) }
        try await Task.sleep(for: .milliseconds(100))
        #expect(s.day.value?.items.map(\.id) == ["b", "a", "c"])
        #expect(await write.value == .done)
        s.t.delay = .zero
        #expect(s.day.value?.items.map(\.id) == ["b", "a", "c"])
        #expect(s.item("a")?.version == 2)
        let (request, body) = try #require(s.request("/items/a/move", .post))
        #expect(header(request, "If-Match") == "\"1\"")
        #expect(header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(json(body)?["after_item_id"] == .string("b"))
        #expect(s.env.toasts.current?.message == "已挪动")
    }

    @Test func aSecondWriteWhileOneIsOnItsWayIsIgnoredQuietly() async throws {
        let s = await setup()
        let item = try #require(s.item("a"))
        let moved = EditSample.itemJSON("a", title: "雾川博物馆", sort: "a25", version: 2, extra: EditSample.place)
        s.t.reply("moveItem", .init(status: 200, body: moved))
        s.t.delay = .milliseconds(300)
        let first = Task { await s.edits.move(item, to: MoveTarget(date: "2026-12-10", afterItemId: "b"), inSheet: false, env: s.env) }
        try await Task.sleep(for: .milliseconds(100))
        let lunch = try #require(s.item("b"))
        let second = await s.edits.move(lunch, to: MoveTarget(date: "2026-12-10", afterItemId: nil), inSheet: false, env: s.env)
        #expect(second == .failed)
        #expect(s.edits.error == nil)
        #expect(s.env.toasts.current == nil)
        #expect(await first.value == .done)
        s.t.delay = .zero
        #expect(s.t.requests.filter { $0.0.path?.hasSuffix("/move") == true }.count == 1)
        #expect(s.day.value?.items.map(\.id) == ["b", "a", "c"])
    }

    @Test func aFailedMoveFromTheTimelinePutsTheOrderBackAndSaysWhy() async throws {
        let s = await setup()
        let item = try #require(s.item("c"))
        s.t.reply("moveItem", Self.conflict(EditSample.itemJSON("c", title: "去星原（改）", sort: "a3", type: "transport", version: 4,
                                                                extra: EditSample.transport)))
        let outcome = await s.edits.move(item, to: MoveTarget(date: "2026-12-10", afterItemId: nil), inSheet: false, env: s.env)
        #expect(outcome == .failed)
        #expect(s.day.value?.items.map(\.id) == ["a", "b", "c"])
        #expect(s.item("c")?.title == "去星原（改）")
        #expect(s.edits.itemConflict == nil)
        #expect(s.env.toasts.current?.message.isEmpty == false)
    }

    @Test func movingToAnotherDayReadsThatDayAndGoesLast() async throws {
        let s = await setup()
        let item = try #require(s.item("b"))
        let other = EditSample.itemJSON("x", title: "老街", sort: "b1").replacingOccurrences(of: "2026-12-10", with: "2026-12-11")
        s.t.reply("getDay", .init(status: 200, body: EditSample.day([other], date: "2026-12-11")))
        let moved = EditSample.itemJSON("b", title: "午饭", sort: "b2", type: "food", version: 2)
            .replacingOccurrences(of: "2026-12-10", with: "2026-12-11")
        s.t.reply("moveItem", .init(status: 200, body: moved))
        #expect(await s.edits.moveToDay(item, date: "2026-12-11", env: s.env) == .done)
        let (_, body) = try #require(s.request("/items/b/move", .post))
        #expect(json(body)?["after_item_id"] == .string("x"))
        #expect(json(body)?["date"] == .string("2026-12-11"))
        #expect(s.day.value?.items.map(\.id) == ["a", "c"])
        #expect(s.edits.itinerary.day("2026-12-11").value?.items.map(\.id) == ["x", "b"])
        #expect(s.env.toasts.current?.message == "已挪到 12/11 周五")
    }

    @Test func dayEditWritesNullsWithTheDayVersion() async throws {
        let s = await setup()
        let day = try #require(s.day.value?.day)
        let saved = #"{"date":"2026-12-10","version":1,"drift":0,"item_count":3,"city":null,"title":"雾川第一天"}"#
        s.t.reply("patchDay", .init(status: 200, body: saved, headers: ["X-Change-Set": "cs-5"]))
        #expect(await s.edits.saveDay(day, patch: DayForm.patch(day, city: "", title: "雾川第一天"), env: s.env) == .done)
        let (request, body) = try #require(s.request("/days/2026-12-10", .patch))
        #expect(header(request, "If-Match") == "\"0\"")
        #expect(body == #"{"city":null,"title":"雾川第一天"}"#)
        #expect(s.day.value?.day.title == "雾川第一天")
        #expect(s.day.value?.day.city == nil)
        #expect(s.env.toasts.current?.message == "已保存")
    }

    @Test func dayConflictKeepsTheirs() async throws {
        let s = await setup()
        let day = try #require(s.day.value?.day)
        let theirs = #"{"date":"2026-12-10","version":2,"drift":0,"item_count":3,"city":"星原","title":"改了","updated_by_member_id":"m2"}"#
        s.t.reply("patchDay", Self.conflict(theirs))
        #expect(await s.edits.saveDay(day, patch: DayForm.patch(day, city: "雾川", title: "x"), env: s.env) == .conflict)
        #expect(s.day.value?.day.title == "到雾川")
        #expect(s.edits.dayConflict.map { DayForm.theirs($0.theirs) } == "星原 · 改了")
        #expect(s.edits.useTheirsDay()?.version == 2)
        #expect(s.day.value?.day.city == "星原")
    }

    /// 「还是用我的」只带我改过的：对方同时改的另一栏不改回去（iOS 03，真后端走查发现）。
    @Test func useMineOnADaySendsOnlyMyChange() async throws {
        let s = await setup()
        let day = try #require(s.day.value?.day)
        let theirs = #"{"date":"2026-12-10","version":2,"drift":0,"item_count":3,"city":"星原","title":"到雾川","updated_by_member_id":"m2"}"#
        s.t.reply("patchDay", Self.conflict(theirs))
        let patch = DayForm.patch(day, city: day.city ?? "", title: "雾川第一天")
        #expect(await s.edits.saveDay(day, patch: patch, env: s.env) == .conflict)
        s.t.reply("patchDay", .init(status: 200, body: theirs.replacingOccurrences(of: "到雾川", with: "雾川第一天")))
        #expect(await s.edits.useMineDay(env: s.env) == .done)
        #expect(try #require(s.request("/days/2026-12-10", .patch)).1 == #"{"title":"雾川第一天"}"#)
        #expect(await s.edits.saveDay(day, patch: [:], env: s.env) == .done)
        #expect(s.env.toasts.current?.message == Copy.itinerary.editor.noChange)
    }

    @Test func useMineOnALegKeepsWhatTheyChanged() async throws {
        let s = await setup(legs: [EditSample.legJSON(from: "a", to: "b")])
        let leg = try #require(s.day.value?.legs.first)
        var v = LegForm.values(leg)
        v.note = "坐左边"
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: leg)
        let body = try #require(LegForm.upsertBody(v, target: target, currency: "JPY"))
        s.t.reply("upsertLeg", Self.conflict(EditSample.legJSON(from: "a", to: "b", version: 5, minutes: "35")))
        #expect(await s.edits.saveLeg(body, existing: leg, date: "2026-12-10", env: s.env) == .conflict)
        s.t.reply("upsertLeg", .init(status: 200, body: EditSample.legJSON(from: "a", to: "b", version: 6, minutes: "35")))
        #expect(await s.edits.useMineLeg(env: s.env) == .done)
        let sent = json(try #require(s.request("/books/b/legs", .put)).1)
        #expect(sent?["minutes"] == .int(35) && sent?["note"] == .string("坐左边"))
    }

    /// 新的一段其实已经有了：真的后端回 400 If-Match（不是 409），不能就停在「内容不对」。
    @Test func aNewLegThatAlreadyExistsBecomesAConflict() async throws {
        let s = await setup()
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: nil)
        let needsVersion = FakeTransport.Reply(
            status: 400, body: #"{"error":{"code":"invalid_request","message":"x","details":{"fields":["If-Match"]}}}"#)
        let now = EditSample.day([EditSample.museum, EditSample.lunch], legs: [EditSample.legJSON(from: "a", to: "b", minutes: "35")])
        s.t.reply("upsertLeg", needsVersion)
        s.t.reply("getDay", .init(status: 200, body: now))
        let mine = try #require(LegForm.upsertBody(LegFormValues(mode: .taxi), target: target, currency: "JPY"))
        #expect(await s.edits.saveLeg(mine, existing: nil, date: "2026-12-10", env: s.env) == .conflict)
        guard case .save(let theirs, let body) = s.edits.legConflict else { Issue.record("没有冲突"); return }
        #expect(theirs.minutes == 35)
        // 我空着的不清掉已经写着的。
        #expect(body["mode"] == .string("taxi") && body["minutes"] == .int(35))

        // 就是我上一次写的（没等到回答）：说已保存。
        s.edits.reset()
        s.t.reply("upsertLeg", needsVersion)
        s.t.reply("getDay", .init(status: 200, body: now))
        let same = try #require(LegForm.upsertBody(LegForm.values(theirs), target: target, currency: "JPY"))
        #expect(await s.edits.saveLeg(same, existing: nil, date: "2026-12-10", env: s.env) == .done)
        #expect(s.env.toasts.current?.message == "已保存")
    }

    /// 两个人同时新写同一段（NNK-47）：乙先存了巴士，甲的「还是用我的」只带甲填过的，没动过的方式是乙的。
    @Test(arguments: [
        // 甲填的，和存进去应该是什么（方式、分钟、备注）。乙存的是巴士、35 分钟、每人 230。
        (LegFormValues(minutes: "16"), LegMode.bus, 16, "沿河往北"),
        (LegFormValues(mode: .taxi, minutes: "16"), .taxi, 16, "沿河往北"),
        (LegFormValues(), .bus, 35, "沿河往北"),
        (LegFormValues(costScope: .person, note: "坐左边"), .bus, 35, "坐左边"),
        (LegFormValues(costScope: .total), .bus, 35, "沿河往北"),
    ]) func useMineOnALegWeBothAddedKeepsWhatIDidNotFillIn(_ mine: LegFormValues, _ mode: LegMode, _ minutes: Int,
                                                           _ note: String) async throws {
        let s = await setup()
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: nil)
        let theirs = EditSample.legJSON(from: "a", to: "b", minutes: "35").replacingOccurrences(of: #""walk""#, with: #""bus""#)
        s.t.reply("upsertLeg", .init(
            status: 400, body: #"{"error":{"code":"invalid_request","message":"x","details":{"fields":["If-Match"]}}}"#))
        s.t.reply("getDay", .init(status: 200, body: EditSample.day([EditSample.museum, EditSample.lunch], legs: [theirs])))
        let body = try #require(LegForm.upsertBody(mine, target: target, currency: "JPY"))
        #expect(await s.edits.saveLeg(body, existing: nil, date: "2026-12-10", env: s.env) == .conflict)
        s.t.reply("upsertLeg", .init(status: 200, body: theirs))
        #expect(await s.edits.useMineLeg(env: s.env) == .done)
        let raw = try #require(s.request("/books/b/legs", .put)).1
        let sent = try #require(json(raw))
        #expect(sent["mode"] == .string(mode.rawValue) && sent["minutes"] == .int(minutes) && sent["note"] == .string(note))
        // 没填多少钱：乙写的金额和「每人」都留着。
        #expect(sent["cost"] == .object(["amount": .int(230), "currency": .string("JPY")]))
        #expect(sent["cost_per_person"] == .bool(true))
    }

    @Test func aNewLegIsAPutWithoutIfMatch() async throws {
        let s = await setup()
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: nil)
        let body = try #require(LegForm.upsertBody(LegFormValues(mode: .metro, minutes: "15"), target: target, currency: "JPY"))
        s.t.reply("upsertLeg", .init(status: 201, body: EditSample.legJSON(from: "a", to: "b", version: 1)))
        #expect(await s.edits.saveLeg(body, existing: nil, date: "2026-12-10", env: s.env) == .done)
        let (request, raw) = try #require(s.request("/books/b/legs", .put))
        #expect(header(request, "If-Match") == nil)
        #expect(raw?.contains(#""line":null"#) == true)
        #expect(raw?.contains("leg_id") == false)
        #expect(s.day.value?.legs.map(\.id) == ["l1"])
        #expect(s.env.toasts.current?.message == "已保存")
    }

    @Test func editingALegShowsItAtOnceAndSendsItsVersion() async throws {
        let s = await setup(legs: [EditSample.legJSON(from: "a", to: "b")])
        let leg = try #require(s.day.value?.legs.first)
        var v = LegForm.values(leg)
        v.minutes = "20"
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: leg)
        let body = try #require(LegForm.upsertBody(v, target: target, currency: "JPY"))
        s.t.reply("upsertLeg", .init(status: 200, body: EditSample.legJSON(from: "a", to: "b", version: 3, minutes: "20")))
        s.t.delay = .milliseconds(300)
        let write = Task { await s.edits.saveLeg(body, existing: leg, date: "2026-12-10", env: s.env) }
        try await Task.sleep(for: .milliseconds(100))
        #expect(s.day.value?.legs.first?.minutes == 20)
        #expect(await write.value == .done)
        s.t.delay = .zero
        let (request, raw) = try #require(s.request("/books/b/legs", .put))
        #expect(header(request, "If-Match") == "\"2\"")
        #expect(raw?.contains(#""leg_id":"l1""#) == true)
        #expect(s.day.value?.legs.first?.version == 3)
    }

    @Test func deletingALegPutsItBackWhenRefused() async throws {
        let s = await setup(legs: [EditSample.legJSON(from: "a", to: "b")])
        let leg = try #require(s.day.value?.legs.first)
        s.t.reply("deleteLeg", Self.conflict(EditSample.legJSON(from: "a", to: "b", version: 5, minutes: "25")))
        #expect(await s.edits.removeLeg(leg, env: s.env) == .conflict)
        #expect(s.day.value?.legs.map(\.id) == ["l1"])
        #expect(s.edits.legConflict?.isDelete == true)
        #expect(s.edits.useTheirsLeg()?.minutes == 25)
        #expect(s.day.value?.legs.first?.minutes == 25)
        s.t.reply("deleteLeg", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-6"]))
        let (request, _) = try #require(s.request("/legs/l1", .delete))
        #expect(header(request, "If-Match") == "\"2\"")
        #expect(await s.edits.removeLeg(try #require(s.day.value?.legs.first), env: s.env) == .done)
        #expect(s.day.value?.legs.isEmpty == true)
        #expect(header(try #require(s.request("/legs/l1", .delete)).0, "If-Match") == "\"5\"")
    }
}
