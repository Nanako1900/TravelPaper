import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 行程的示例零件（虚构的示例之旅）。
enum ItinerarySample {
    static func q(_ s: String?) -> String { s.map { "\"\($0)\"" } ?? "null" }

    static func member(_ id: String, _ name: String, status: String = "active") -> String {
        """
        {"id":"\(id)",\(Sample.stamp),"name":"\(name)","color":1,"claimed":true,"status":"\(status)","order":1}
        """
    }

    static func members() throws -> [Member] {
        try decodeSchema("[\(member("me", "阿树")),\(member("he", "小禾")),\(member("tt", "团团")),\(member("gone", "旧友", status: "left"))]")
    }

    /// 一项，额外的字段用 JSON 片段补上（以逗号开头）。
    static func item(_ id: String, title: String = "雾川博物馆", type: String = "sight",
                     time: String = Sample.exact("10:00"), extra: String = "") throws -> Item {
        try decodeSchema("""
        {"id":"\(id)",\(Sample.stamp),"date":"2026-12-13","sort":"a","title":"\(title)","type":"\(type)","time":\(time),
         "links":[],"estimate_per_person":false,"participant_ids":[],"needs_booking":false,"highlight":false,
         "attachment_ids":[]\(extra)}
        """)
    }

    static let candidates = """
    ,"undecided":true,"decide_by":"2026-12-03","chosen_candidate_id":null,"candidates":[
     {"id":"c1","photo_ids":[],"name":"湖畔小木屋","place":{"name":"湖畔小木屋","address":"星原湖北岸 3 号"},
      "estimate":{"min":3000000,"max":3600000,"currency":"JPY"},"estimate_per_person":false,"links":[],"note":"能做饭"},
     {"id":"c2","photo_ids":[],"name":"星光旅店","place":null,"estimate":null,"estimate_per_person":true,"links":[],"note":null}]
    """

    static func day(_ items: [String]) -> String {
        """
        {"day":{"date":"2026-12-13","version":0,"drift":0,"item_count":\(items.count)},"items":[\(items.joined(separator: ","))],
         "legs":[],"checks":[]}
        """
    }
}

/// features/itinerary/timeOrder.test.ts
@Suite struct TimeOrderTests {
    func at(_ id: String, _ time: String) throws -> (id: String, time: ItemTime) {
        (id, try decodeSchema(time, as: ItemTime.self))
    }
    func period(_ label: String) -> String { #"{"kind":"period","label":"\#(label)"}"# }

    @Test func marksNoonListedAfterTheDinner() throws {
        let items = [try at("a", period("上午")), try at("b", Sample.exact("14:30")), try at("c", Sample.exact("18:00")),
                     try at("d", period("中午"))]
        #expect(TimeOrder.periodsOutOfOrder(items) == ["d": "18:00"])
    }

    @Test func leavesPeriodsThatStillFitAndLabelsItCannotPlace() throws {
        let items = [try at("a", Sample.exact("12:30")), try at("b", period("下午")), try at("c", Sample.exact("19:30")),
                     try at("d", period("晚上")), try at("e", period("随时")), try at("f", #"{"kind":"none"}"#)]
        #expect(TimeOrder.periodsOutOfOrder(items).isEmpty)
    }

    @Test func knowsTheUsualPeriodWords() {
        #expect(TimeOrder.periodEndHour("上午") == 12)
        #expect(TimeOrder.periodEndHour("中午") == 14)
        #expect(TimeOrder.periodEndHour("下午茶") == 18)
        #expect(TimeOrder.periodEndHour("雨天") == nil)
    }

    @Test func putsKnownPeriodsAtTheirReferenceTime() throws {
        #expect(TimeOrder.periodReference(" 中午 ") == "12:00")
        #expect(TimeOrder.periodReference("Lunch") == "12:00")
        #expect(TimeOrder.periodReference("下午茶") == "15:00")
        #expect(TimeOrder.periodReference("午饭后") == nil)
        let key = { (json: String) throws in TimeOrder.orderKey(try decodeSchema(json, as: ItemTime.self)) }
        #expect(try key(Sample.exact("11:30")) < key(period("中午")))
        #expect(try key(period("中午")) < key(#"{"kind":"range","start":"12:30","end":"13:00"}"#))
        let custom = try key(period("午饭后"))
        #expect(try key(Sample.exact("23:59")) < custom)
        #expect(try key(period("深夜")) < custom)
        #expect(try custom < key(#"{"kind":"none"}"#))
    }
}

/// pages/itinerary/DayGaps.test.tsx 的 gapLines
@Suite struct GapLinesTests {
    @Test func wordsEveryCodeAndLeadsEachToItsPlace() throws {
        let items = [try ItinerarySample.item("a", title: "早市"), try ItinerarySample.item("b", title: "退房")]
        let lines = GapLines.lines([
            GapIssue(code: "missing_day_photo"),
            GapIssue(code: "missing_address", itemID: "a"),
            GapIssue(code: "missing_leg", fromItemID: nil, toItemID: "a"),
            GapIssue(code: "time_order_conflict", itemID: "b", previousItemID: "a"),
            GapIssue(code: "something_new", itemID: "b"),
        ], items: items)
        #expect(lines.map(\.text) == [
            "这一天还没有配图",
            "「早市」缺地址",
            "住处到「早市」之间还没写怎么走",
            "「早市」和「退房」的时间先后对不上",
            "还有一处要补，打开看看",
        ])
        #expect(lines.map(\.target) == [.dayPhoto, .item("a"), .route, .item("b"), .item("b")])
    }

    @Test func daysUndecidedItemsAndOptions() throws {
        let stay = try ItinerarySample.item("s", title: "最后一晚住哪", type: "stay", extra: ItinerarySample.candidates)
        let lines = GapLines.lines([
            GapIssue(code: "missing_day_city"),
            GapIssue(code: "empty_day"),
            GapIssue(code: "undecided_item", itemID: "s", decideBy: "2026-12-03"),
            GapIssue(code: "undecided_item", itemID: "s"),
            GapIssue(code: "missing_candidate_link", itemID: "s", candidateID: "c2"),
            GapIssue(code: "missing_time", itemID: "gone"),
        ], items: [stay])
        #expect(lines.map(\.text) == [
            "这一天还没写城市",
            "这一天还没有安排",
            "「最后一晚住哪」还没定，12/3前要定",
            "「最后一晚住哪」还没定",
            "「最后一晚住哪」的备选「星光旅店」没有链接",
            "某一项没写时间",
        ])
        #expect(lines.map(\.target) == [.editDay, .addItem, .item("s"), .item("s"), .item("s"), .day])
    }

    @Test func flattensTheContractIssues() throws {
        let issues: [CompletenessIssue] = try decodeSchema("""
        [{"code":"missing_address","item_id":"a"},{"code":"missing_leg","from_item_id":"a","to_item_id":null},
         {"code":"undecided_item","item_id":"s","decide_by":"2026-12-03"}]
        """)
        #expect(issues.map(GapIssue.init) == [
            GapIssue(code: "missing_address", itemID: "a"),
            GapIssue(code: "missing_leg", fromItemID: "a", toItemID: nil),
            GapIssue(code: "undecided_item", itemID: "s", decideBy: "2026-12-03"),
        ])
    }
}

/// pages/itinerary/itemTags.ts（网页的测试在 ItineraryPage.test.tsx、ItemCandidates.test.tsx 里）
@Suite struct ItemTagsTests {
    let members: [Member]
    init() throws { members = try ItinerarySample.members() }

    @Test func bookingStatesInWords() throws {
        let item = try ItinerarySample.item("i")
        func tag(_ b: Booking?, needs: Bool = false) -> ItemTag? {
            var it = item
            it.needsBooking = needs
            return ItemTags.booking(it, b, me: "me", members: members)
        }
        #expect(tag(try Sample.booking("b", status: "booked")) == ItemTag(tone: .done, text: "已订"))
        #expect(tag(try Sample.booking("b", status: "dropped")) == ItemTag(tone: .neutral, text: "不用订了"))
        #expect(tag(try Sample.booking("b", status: "todo")) == ItemTag(tone: .attention, text: "待订 · 还没人认领"))
        #expect(tag(try Sample.booking("b", assignee: "me", status: "todo"))?.text == "待订 · 你负责")
        #expect(tag(try Sample.booking("b", assignee: "tt", status: "todo"))?.text == "待订 · 团团 负责")
        #expect(tag(try Sample.booking("b", assignee: "nobody", status: "todo"))?.text == "待订")
        #expect(tag(nil, needs: true) == ItemTag(tone: .attention, text: "待订"))
        #expect(tag(nil) == nil)
    }

    @Test func saysWhoGoesOnlyWhenNotEveryone() throws {
        var item = try ItinerarySample.item("i")
        #expect(ItemTags.who(item, members: members) == nil)
        item.participantIds = ["me", "he", "tt"]
        #expect(ItemTags.who(item, members: members) == nil, "everyone active goes; the one who left does not count")
        item.participantIds = ["me", "tt"]
        #expect(ItemTags.who(item, members: members)?.text == "只有 阿树、团团 去")
    }

    @Test func undecidedWithItsDeadline() throws {
        let item = try ItinerarySample.item("s", type: "stay", extra: ItinerarySample.candidates)
        #expect(ItemTags.undecided(item, today: "2026-12-01")?.text == "待定 · 2 个备选 · 12/3前决定")
        #expect(ItemTags.undecided(item, today: "2026-12-05")?.text == "待定 · 2 个备选 · 已过 12/3，还没定")
        var chosen = item
        chosen.undecided = false
        #expect(ItemTags.undecided(chosen, today: nil) == nil)
    }

    @Test func timelineOrderAndNoBookingTagWhileBookingsLoad() throws {
        var item = try ItinerarySample.item("s", type: "stay", extra: ItinerarySample.candidates)
        item.needsBooking = true
        item.highlight = true
        item.participantIds = ["me"]
        #expect(ItemTags.tags(item, booking: nil, me: "me", members: members, today: "2026-12-01").map(\.text)
                == ["待定 · 2 个备选 · 12/3前决定", "待订", "只有 阿树 去", "重点"])
        #expect(ItemTags.tags(item, booking: nil, me: "me", members: members, bookingsKnown: false).map(\.text)
                == ["待定 · 2 个备选 · 12/3前决定", "只有 阿树 去", "重点"])
        #expect(ItemTags.head(item, booking: nil, me: "me", members: members, bookingsKnown: true, today: nil)
            .map(\.text).first == "住")
    }
}

/// pages/itinerary/detailFacts.test.ts
@Suite struct DetailFactsTests {
    let book = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
    func labels(_ facts: [Fact]) -> [String] { facts.map(\.label) }

    @Test func noLinesWithoutStayOrTransport() {
        #expect(DetailFacts.stay(nil).isEmpty)
        #expect(DetailFacts.transport(nil, book: book).isEmpty)
    }

    @Test func leavesOutEveryMissingTransportField() throws {
        let bare: Components.Schemas.Transport = try decodeSchema("""
        {"from":"A","to":"B","service":"巴士","number":null,"depart_time":null,"arrive_time":"09:05","seat_class":null,
         "pax":0,"fare":null,"reservation_no":"  ","seats":null,"pickup":null}
        """)
        #expect(labels(DetailFacts.transport(bare, book: book)) == ["班次", "到达"])
        #expect(DetailFacts.transport(bare, book: book).last?.value == "9:05")
        let full: Components.Schemas.Transport = try decodeSchema("""
        {"from":"雾川","to":"星原","service":"特急","number":"星风 3 号","depart_time":"11:12","arrive_time":"13:20",
         "seat_class":"指定席","pax":3,"fare":{"amount":4800,"currency":"JPY"}}
        """)
        let facts = DetailFacts.transport(full, book: book)
        #expect(labels(facts) == ["班次", "出发", "到达", "座席", "人数", "票价"])
        #expect(facts.first?.value == "特急 星风 3 号")
        #expect(facts.last?.value == "每人 JP¥4,800")
    }

    @Test func confirmationIsCopyableAndRoomJoinsGuests() throws {
        let stay: Components.Schemas.Stay = try decodeSchema("""
        {"check_in_date":"2026-12-10","check_out_date":"2026-12-12","check_in_time":"15:00","check_out_time":"11:00",
         "room":"三人间","guests":3,"confirmation_no":"RS-2048"}
        """)
        let facts = DetailFacts.stay(stay)
        #expect(facts.map(\.value) == ["12/10 周四 15:00 起", "12/12 周六 11:00 前", "三人间 · 3 人", "RS-2048"])
        #expect(facts.last?.copyable == true)
        let other: Components.Schemas.Stay = try decodeSchema(#"{"check_in_date":"2026-12-12","check_out_date":"2026-12-14"}"#)
        #expect(labels(DetailFacts.stay(other)) == ["入住", "退房"])
    }

    @Test func namesWhoBooksOnlyWhileToDo() throws {
        let members = try ItinerarySample.members()
        let todo = try Sample.booking("train", assignee: "me", status: "todo", due: "2026-12-07")
        let facts = DetailFacts.booking(todo, me: "me", members: members, book: book)
        #expect(facts.first?.value == "你")
        #expect(labels(facts).contains("截止"))
        let done = try Sample.booking("train", assignee: "me", status: "booked", due: "2026-12-07")
        #expect(!labels(DetailFacts.booking(done, me: "me", members: members, book: book)).contains("负责"))
        #expect(!labels(DetailFacts.booking(done, me: "me", members: members, book: book)).contains("截止"))
        let unclaimed = try Sample.booking("train", status: "todo")
        #expect(DetailFacts.booking(unclaimed, me: "me", members: members, book: book).first?.value == "还没人认领")
    }

    @Test func findsTheBookingByEitherSide() throws {
        var item = try ItinerarySample.item("i")
        let byItem = try Sample.booking("b1", item: "i")
        #expect(DetailFacts.bookingOf(item, in: [byItem])?.id == "b1")
        item.bookingId = "b2"
        let own = try Sample.booking("b2")
        #expect(DetailFacts.bookingOf(item, in: [byItem, own])?.id == "b2")
        #expect(DetailFacts.bookingOf(try ItinerarySample.item("x"), in: [own]) == nil)
    }

    @Test func namesTheNextStopOrThatNightsStay() throws {
        let a = try ItinerarySample.item("a"), b = try ItinerarySample.item("b", title: "下一站")
        #expect(DetailFacts.nextLeg(a, dayItems: [a, b], legs: [try Sample.leg("l", from: "a", to: "b")])?.to == "下一站")
        #expect(DetailFacts.nextLeg(a, dayItems: [a, b], legs: [try Sample.leg("l", from: "a", to: nil)])?.to == "回住处")
        #expect(DetailFacts.nextLeg(a, dayItems: [a, b], legs: []) == nil)
        #expect(DetailFacts.nextLeg(a, dayItems: [a], legs: [try Sample.leg("l", from: "a", to: "gone")]) == nil)
    }

    @Test func vouchersOfTheBookingFirstWithoutRepeats() throws {
        var item = try ItinerarySample.item("i")
        item.attachmentIds = ["i1", "b1"]
        var booking = try Sample.booking("b")
        booking.attachmentIds = ["b1", "b2"]
        #expect(DetailFacts.voucherIDs(item, booking: booking) == ["b1", "b2", "i1"])
        #expect(DetailFacts.voucherIDs(item, booking: nil) == ["i1", "b1"])
    }

    @Test func mainPictureFirst() {
        #expect(DetailFacts.orderedPhotoIDs(["p1", "p2", "p3"], main: "p2") == ["p2", "p1", "p3"])
        #expect(DetailFacts.orderedPhotoIDs(nil, main: nil) == [])
        #expect(DetailFacts.orderedPhotoIDs(["p1"], main: "gone") == ["p1"])
    }

    @Test func opensOnlyThePlacesOwnCompleteHTTPMapLink() throws {
        func at(_ url: String?) throws -> Components.Schemas.Place {
            try decodeSchema(#"{"name":"某处","address":null,"maps_url":\#(ItinerarySample.q(url))}"#)
        }
        #expect(DetailFacts.placeMapURL(try at("https://maps.app.goo.gl/abc"))?.absoluteString == "https://maps.app.goo.gl/abc")
        #expect(DetailFacts.placeMapURL(try at(nil)) == nil)
        #expect(DetailFacts.placeMapURL(try at("javascript:alert(1)")) == nil)
        #expect(DetailFacts.placeMapURL(try at("https://www.google.com/maps/search/?api=1")) == nil)
        #expect(DetailFacts.placeMapURL(try at("https://www.google.com/maps/search/?api=1&query=%E9%9B%BE")) != nil)
        #expect(DetailFacts.placeMapURL(nil) == nil)
        let leg = "https://www.google.com/maps/dir/?api=1&destination=B"
        #expect(DetailFacts.isCompleteMapsURL(leg))
        #expect(!DetailFacts.isCompleteMapsURL(leg, needsOrigin: true))
        #expect(DetailFacts.isCompleteMapsURL(leg + "&origin=A", needsOrigin: true))
    }

    @Test func linksOnlyHTTPAndNameBareOnes() throws {
        let links: [Components.Schemas.Link] = try decodeSchema("""
        [{"label":"旅舍主页","url":"https://example.org/inn"},{"label":"  ","url":"https://example.org/x"},
         {"label":"坏的","url":"ftp://example.org"}]
        """)
        #expect(DetailFacts.links(links).map(\.label) == ["旅舍主页", "https://example.org/x"])
    }
}

/// 带判断的文案、默认的一天、定下之后马上的样子。
@Suite struct ItineraryCopyAndLogicTests {
    @Test func branchesOfConditionalCopy() throws {
        let check = { (json: String) throws in ItineraryCopy.check(try decodeSchema(json, as: DayCheck.self)) }
        #expect(try check(#"{"kind":"tight_connection","minutes":15}"#) == "前一项结束加上路上的时间，比这一项晚了约 15 分钟。")
        #expect(try check(#"{"kind":"tight_connection","minutes":0}"#) == "和前一项排得太紧，路上的时间不够。")
        #expect(try check(#"{"kind":"long_transit"}"#) == "这天花在路上的时间比较长。")
        #expect(try check(#"{"kind":"late_return"}"#) == "最后一段回住处比较晚，确认一下末班车。")
        #expect(ItineraryCopy.dayHeading("2026-12-10", title: "到雾川") == "12/10 周四 · 到雾川")
        #expect(ItineraryCopy.dayHeading("2026-12-19", title: nil) == "12/19 周六")
        #expect(ItineraryCopy.time(try decodeSchema(#"{"kind":"range","start":"09:30","end":"11:00"}"#)) == "9:30–11:00")
        #expect(ItineraryCopy.time(try decodeSchema(#"{"kind":"period","label":"晚上"}"#)) == "晚上")
        #expect(ItineraryCopy.choose(.stay) == "定下这家")
        #expect(ItineraryCopy.choose(.sight) == "定下这个")
        #expect(ItineraryCopy.openPhoto(1, of: 1) == "看大图")
        #expect(ItineraryCopy.openPhoto(2, of: 3) == "看大图（第 2 张，共 3 张）")
        #expect(ItineraryCopy.albumThisDay(0) == "这一天的照片")
        #expect(ItineraryCopy.albumThisDay(6) == "这一天的照片 6 张")
        #expect(ItineraryCopy.albumHere(2) == "这里的照片 2 张")
    }

    @Test func opensOnTodayDuringTheTripElseTheFirstDay() {
        let dates = ["2026-12-10", "2026-12-11", "2026-12-12"]
        #expect(ItineraryLogic.defaultDate(dates: dates, requested: nil, today: "2026-12-01", during: false) == "2026-12-10")
        #expect(ItineraryLogic.defaultDate(dates: dates, requested: nil, today: "2026-12-11", during: true) == "2026-12-11")
        #expect(ItineraryLogic.defaultDate(dates: dates, requested: "2026-12-12", today: "2026-12-11", during: true)
                == "2026-12-12")
        #expect(ItineraryLogic.defaultDate(dates: dates, requested: "2027-01-01", today: nil, during: false) == "2026-12-10")
        #expect(ItineraryLogic.defaultDate(dates: [], requested: nil, today: nil, during: false) == nil)
    }

    /// 一天不在了（日期改了）只是这一天读不到；书本身读不到才回到我的旅书（那时还会清掉这本书存下的凭证）。
    @Test func aMissingDayDoesNotCloseTheBook() {
        let notFound = APIError(status: 404, code: .notFound, message: "x")
        let forbidden = APIError(status: 403, code: .forbidden, message: "x")
        let network = APIError.network
        #expect(ResourceScope.book.leavesBook(on: notFound))
        #expect(ResourceScope.book.leavesBook(on: forbidden))
        #expect(!ResourceScope.book.leavesBook(on: network))
        #expect(!ResourceScope.part.leavesBook(on: notFound))
        #expect(ResourceScope.part.leavesBook(on: forbidden))
        #expect(!ResourceScope.part.leavesBook(on: network))
    }

    @Test func aChoiceReadsAsTheOptionAtOnce() throws {
        let item = try ItinerarySample.item("s", title: "最后一晚住哪", type: "stay", extra: ItinerarySample.candidates)
        let chosen = ItineraryLogic.optimisticChoice(item, item.candidates?.first)
        #expect(chosen.title == "湖畔小木屋")
        #expect(chosen.place?.address == "星原湖北岸 3 号")
        #expect(chosen.estimate?.min == 3_000_000)
        #expect(chosen.undecided == false)
        #expect(chosen.chosenCandidateId == "c1")
        let back = ItineraryLogic.optimisticChoice(chosen, nil)
        #expect(back.undecided == true)
        #expect(back.chosenCandidateId == nil)
        #expect(back.candidates?.count == 2)
    }
}

/// 定下、撤回：带对头，先画出来；版本冲突时换上最新的这一项并说是谁改的；其他错误放回原来的（网页 useChoice）。
@Suite @MainActor struct ChoiceWriteTests {
    static let itemJSON = """
    {"id":"s","book_id":"b","version":3,"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z",
     "updated_by_member_id":"me","date":"2026-12-13","sort":"a","title":"最后一晚住哪","type":"stay",
     "time":{"kind":"period","label":"晚上"},"links":[],"estimate_per_person":false,"participant_ids":[],
     "needs_booking":false,"highlight":false,"attachment_ids":[]\(ItinerarySample.candidates)}
    """

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true))
    }

    func overview() throws -> Resource<BookOverview> {
        Resource(key: nil, cache: nil) { () async throws(APIError) -> BookOverview in throw APIError.network }
    }

    func store(_ t: FakeTransport) async throws -> (ItineraryStore, AppEnvironment, Item) {
        t.reply("getDay", .init(status: 200, body: ItinerarySample.day([Self.itemJSON])))
        let env = env(t)
        let store = ItineraryStore(bookID: "b", env: env)
        await store.day("2026-12-13").load()
        let item = try #require(store.day("2026-12-13").value?.items.first)
        return (store, env, item)
    }

    @Test func chooseSendsTheVersionSeenAndShowsTheServersItem() async throws {
        let t = FakeTransport()
        let (store, env, item) = try await store(t)
        let saved = Self.itemJSON
            .replacingOccurrences(of: #""version":3"#, with: #""version":4"#)
            .replacingOccurrences(of: #""title":"最后一晚住哪""#, with: #""title":"湖畔小木屋""#)
            .replacingOccurrences(of: #""undecided":true"#, with: #""undecided":false"#)
            .replacingOccurrences(of: #""chosen_candidate_id":null"#, with: #""chosen_candidate_id":"c1""#)
        t.reply("chooseCandidate", .init(status: 200, body: saved, headers: ["X-Change-Set": "cs-1"]))
        let ok = await store.choose(item, item.candidates?.first, env: env, overview: try overview())
        #expect(ok)
        let now = try #require(store.day("2026-12-13").value?.items.first)
        #expect(now.title == "湖畔小木屋")
        #expect(now.version == 4)
        #expect(store.pending.isEmpty)
        #expect(env.toasts.current?.message == "已定下：湖畔小木屋")
        #expect(env.toasts.current?.undo != nil)
        let (request, body) = try #require(t.requests.first { $0.0.path?.hasSuffix("/items/s/choice") == true })
        #expect(request.method == .put)
        #expect(request.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(request.headerFields[HTTPField.Name("X-TP-CSRF")!] == APIClient.csrfFromSession)
        #expect(body?.contains(#""candidate_id""#) == true && body?.contains("c1") == true)
        // 之后读了缺口和预订。
        #expect(t.requests.contains { $0.0.path?.contains("/completeness") == true })
        #expect(t.requests.contains { $0.0.path?.contains("/bookings") == true })
    }

    @Test func withdrawIsADeleteWithIfMatch() async throws {
        let t = FakeTransport()
        let (store, env, item) = try await store(t)
        t.reply("cancelChoice", .init(status: 200, body: Self.itemJSON))
        await store.choose(item, nil, env: env, overview: try overview())
        let request = try #require(t.requests.first { $0.0.path?.hasSuffix("/choice") == true }?.0)
        #expect(request.method == .delete)
        #expect(request.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(env.toasts.current?.message == "已撤回决定")
    }

    @Test func aConflictShowsTheLatestItemAndWhoChangedIt() async throws {
        let t = FakeTransport()
        let (store, env, item) = try await store(t)
        let theirs = Self.itemJSON
            .replacingOccurrences(of: #""version":3"#, with: #""version":5"#)
            .replacingOccurrences(of: #""updated_by_member_id":"me""#, with: #""updated_by_member_id":"he""#)
            .replacingOccurrences(of: #""title":"最后一晚住哪""#, with: #""title":"最后一晚住哪呢""#)
        t.reply("chooseCandidate", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(theirs)}}}"#))
        let ok = await store.choose(item, item.candidates?.last, env: env, overview: try overview())
        #expect(!ok)
        let now = try #require(store.day("2026-12-13").value?.items.first)
        #expect(now.title == "最后一晚住哪呢")
        #expect(now.version == 5)
        #expect(now.undecided == true)
        // 书的概览没读到时不知道是谁：说「有人」。
        #expect(store.notices["s"] == "有人刚改过这一项，已换成最新的内容，看一眼再定。")
        #expect(env.toasts.current == nil)
    }

    @Test func anotherErrorPutsTheItemBackAndSaysWhy() async throws {
        let t = FakeTransport()
        let (store, env, item) = try await store(t)
        t.reply("chooseCandidate", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"candidate_limit"}}}"#))
        let ok = await store.choose(item, item.candidates?.first, env: env, overview: try overview())
        #expect(!ok)
        let now = try #require(store.day("2026-12-13").value?.items.first)
        #expect(now.title == "最后一晚住哪")
        #expect(now.undecided == true)
        #expect(store.notices.isEmpty)
        #expect(env.toasts.current?.message.isEmpty == false)
        #expect(env.toasts.current?.undo == nil)
    }
}
