import Foundation
import Testing
@testable import TravelPaper

/// 路上的今天页（iOS 03 第二部分 A）：下一站、要出示的、今晚住哪、到期的提醒。
enum PlanSample {
    static let today = "2026-12-13"

    static func period(_ label: String) -> String { #"{"kind":"period","label":"\#(label)"}"# }

    static func item(_ id: String, _ time: String = #"{"kind":"none"}"#, who: [String] = [], vouchers: [String] = [],
                     date: String = today, type: String = "sight", extra: String = "") throws -> Item {
        func list(_ ids: [String]) -> String { ids.map { "\"\($0)\"" }.joined(separator: ",") }
        return try decodeSchema("""
        {"id":"\(id)",\(Sample.stamp),"date":"\(date)","sort":"a","title":"\(id)","type":"\(type)","time":\(time),
         "links":[],"estimate_per_person":false,"participant_ids":[\(list(who))],"needs_booking":false,
         "highlight":false,"attachment_ids":[\(list(vouchers))]\(extra)}
        """)
    }

    static func stay(_ id: String, from: String, to: String, who: [String] = [], vouchers: [String] = []) throws -> Item {
        try item(id, Sample.exact("15:00"), who: who, vouchers: vouchers, date: from, type: "stay",
                 extra: #","stay":{"check_in_date":"\#(from)","check_out_date":"\#(to)"}"#)
    }

    static func day(_ items: [Item], legs: [Leg] = [], stay: String? = nil, date: String = today) throws -> DayDetail {
        var detail: DayDetail = try decodeSchema("""
        {"day":{"date":"\(date)","version":0,"drift":0,"item_count":0,"stay_item_id":\(stay.map { "\"\($0)\"" } ?? "null"),
          "stay_title":\(stay.map { "\"\($0)\"" } ?? "null")},"items":[],"legs":[],"checks":[]}
        """)
        detail.items = items
        detail.legs = legs
        return detail
    }

    static func booking(_ id: String, item: String, status: String = "booked", vouchers: [String] = [],
                        no: String? = nil) throws -> Booking {
        var b = try Sample.booking(id, item: item, status: status)
        b.attachmentIds = vouchers
        b.confirmationNo = no
        return b
    }

    static func plan(_ detail: DayDetail, earlier: [DayDetail] = [], bookings: [Booking] = [], me: String = "me",
                     clock: String = "12:00") -> TodayPlan {
        TodayPlan(detail: detail, earlier: earlier, bookings: bookings, me: me, clock: clock)
    }
}

@Suite struct PeriodNextStopTests {
    private func next(_ items: [Item], _ clock: String) -> [String?] {
        let p = TodayLogic.nowAndNext(items, clock: clock)
        return [p.currentID, p.nextID]
    }

    /// 上午、傍晚没有准点：过完之前都算下一站；后面写了钟点的不到半小时了，让给它。
    @Test func aPeriodIsTheNextStopUntilItIsOver() throws {
        let day = [
            try PlanSample.item("museum", PlanSample.period("上午")),
            try PlanSample.item("lunch", #"{"kind":"range","start":"12:00","end":"13:00"}"#),
            try PlanSample.item("walk", PlanSample.period("傍晚")),
            try PlanSample.item("bath", Sample.exact("21:00")),
        ]
        #expect(next(day, "07:00") == [nil, "museum"])
        #expect(next(day, "09:30") == [nil, "museum"])
        #expect(next(day, "11:29") == [nil, "museum"])
        #expect(next(day, "11:30") == ["museum", "lunch"])
        #expect(next(day, "12:00") == ["lunch", "walk"])
        #expect(next(day, "19:59") == [nil, "walk"])
        #expect(next(day, "20:00") == [nil, "bath"])
        #expect(next(day, "21:00") == ["bath", nil])
    }

    @Test func aPeriodPlacedBeforeSomethingUnderWayIsPast() throws {
        let day = [try PlanSample.item("a", PlanSample.period("下午")), try PlanSample.item("b", Sample.exact("15:00"))]
        #expect(next(day, "15:10") == ["b", nil])
    }

    /// 自己起的时段名、英文名也算；没写时间的不算。
    @Test(arguments: [("午饭后", "13:00", true), ("午饭后", "14:00", false), ("随便什么时候", "23:00", true),
                      ("Morning", "11:00", true), ("morning", "12:00", false), ("dinner", "22:00", true)])
    func namesOfTheDay(_ label: String, _ clock: String, _ isNext: Bool) throws {
        #expect(next([try PlanSample.item("x", PlanSample.period(label))], clock) == [nil, isNext ? "x" : nil])
        #expect(next([try PlanSample.item("x")], clock) == [nil, nil])
    }

    @Test func saysWhyThereIsNoNextStop() throws {
        let done = try PlanSample.item("a", Sample.exact("09:00")), loose = try PlanSample.item("b")
        let theirs = try PlanSample.item("c", who: ["he"])
        #expect(PlanSample.plan(try PlanSample.day([])).rest == .empty)
        #expect(PlanSample.plan(try PlanSample.day([theirs])).rest == .notMine)
        #expect(PlanSample.plan(try PlanSample.day([done, loose])).rest == .untimed)
        #expect(PlanSample.plan(try PlanSample.day([loose, done])).rest == .done)
        // 写了结束的最后一项也结束了：一样是走完了。
        let over = try PlanSample.item("r", #"{"kind":"range","start":"10:00","end":"11:00"}"#)
        #expect(PlanSample.plan(try PlanSample.day([over])).rest == .done)
    }
}

@Suite struct SplitDayTests {
    /// 下午分头：阿树和团团去工坊，小禾去看展；晚上一起吃饭。
    func split() throws -> DayDetail {
        try PlanSample.day([
            try PlanSample.item("lunch", Sample.exact("12:00")),
            try PlanSample.item("workshop", PlanSample.period("下午"), who: ["me", "tt"], vouchers: ["w"]),
            try PlanSample.item("gallery", Sample.exact("15:00"), who: ["he"], vouchers: ["g"]),
            try PlanSample.item("dinner", Sample.exact("19:00")),
        ], legs: [
            try Sample.leg("to-gallery", from: "workshop", to: "gallery"),
            try Sample.leg("gallery-dinner", from: "gallery", to: "dinner"),
        ])
    }

    @Test func eachOfThemSeesTheirOwnNextStop() throws {
        let day = try split()
        let mine = PlanSample.plan(day, me: "me", clock: "13:00"), his = PlanSample.plan(day, me: "he", clock: "13:00")
        #expect(mine.next?.id == "workshop" && his.next?.id == "gallery")
        #expect(mine.mine.map(\.id) == ["lunch", "workshop", "dinner"])
        #expect(his.mine.map(\.id) == ["lunch", "gallery", "dinner"])
        #expect(mine.isSplit && his.isSplit)
        // 要出示的也只有自己的。
        #expect(mine.toShow.map(\.vouchers) == [["w"]] && his.toShow.map(\.vouchers) == [["g"]])
    }

    /// 从我没去的地方出发的那一段，不是我要走的。
    @Test func aLegFromSomewhereIDidNotGoIsNotMine() throws {
        let day = try split()
        #expect(PlanSample.plan(day, me: "he", clock: "16:00").leg?.id == "gallery-dinner")
        let mine = PlanSample.plan(day, me: "me", clock: "18:30")
        #expect(mine.next?.id == "dinner" && mine.leg == nil)
        #expect(PlanSample.plan(day, me: "he", clock: "13:00").leg == nil)
    }

    @Test func nobodyWrittenMeansEverybody() throws {
        let day = try PlanSample.day([try PlanSample.item("a", Sample.exact("13:00"))])
        for person in ["me", "he", "tt"] {
            let plan = PlanSample.plan(day, me: person)
            #expect(plan.next?.id == "a" && !plan.isSplit)
        }
    }
}

@Suite struct ToShowTests {
    @Test func tapsLeadToTheVouchersOrTheItem() throws {
        let day = try PlanSample.day([
            try PlanSample.item("museum", Sample.exact("10:00"), vouchers: ["i1", "b1"]),
            try PlanSample.item("train", Sample.exact("11:00"), vouchers: ["ticket"]),
            try PlanSample.item("plain", Sample.exact("12:00")),
            try PlanSample.item("table", Sample.exact("19:00")),
            try PlanSample.item("gone", Sample.exact("20:00"), vouchers: ["old"]),
        ])
        let plan = PlanSample.plan(day, bookings: [
            try PlanSample.booking("table-booking", item: "table", status: "todo"),
            try PlanSample.booking("museum-booking", item: "museum", vouchers: ["b1"], no: "N-1"),
            try PlanSample.booking("gone-booking", item: "gone", status: "dropped"),
        ])
        // 按这一天的次序；没有预订但挂着凭证的也在；不用了的和什么都没有的不在。
        #expect(plan.toShow.map(\.id) == ["museum-booking", "train", "table-booking"])
        #expect(plan.toShow.map(\.link) == [.vouchers(["b1", "i1"]), .vouchers(["ticket"]),
                                            .item(date: PlanSample.today, id: "table")])
        #expect(plan.toShow.first?.confirmation == "N-1")
    }

    /// 昨天住进来的：那一项不在今天里，凭证照样点得开，也不在「今天要出示的」里重复。
    @Test func tonightsStayCheckedInEarlier() throws {
        let inn = try PlanSample.stay("inn", from: "2026-12-12", to: "2026-12-14", vouchers: ["v"])
        let today = try PlanSample.day([], stay: "inn")
        let first = try PlanSample.day([inn], stay: "inn", date: "2026-12-12")
        let days = [try Sample.day("2026-12-11", city: nil), try stayDay("2026-12-12"), try stayDay("2026-12-13")]
        #expect(TodayPlan.daysForStay(today, days: days, loaded: [], me: "me") == ["2026-12-12"])
        #expect(TodayPlan.daysForStay(today, days: days, loaded: [first], me: "me") == [])

        let booked = try PlanSample.booking("b", item: "inn", vouchers: ["bv"], no: "S-1")
        let known = PlanSample.plan(today, earlier: [first], bookings: [booked]).stay
        #expect(known?.link == .vouchers(["bv", "v"]) && known?.confirmation == "S-1")
        // 入住那天还没读到（或者没存过）：有预订的凭证就开，没有就按标识去找那一项。
        #expect(PlanSample.plan(today, bookings: [booked]).stay?.link == .vouchers(["bv"]))
        #expect(PlanSample.plan(today).stay?.link == .itemByID("inn"))
        // 没有凭证：进到入住那天的那一项。
        let bare = try PlanSample.day([try PlanSample.stay("inn", from: "2026-12-12", to: "2026-12-14")], date: "2026-12-12")
        #expect(PlanSample.plan(today, earlier: [bare]).stay?.link == .item(date: "2026-12-12", id: "inn"))
    }

    private func stayDay(_ date: String) throws -> DaySummary {
        var day = try Sample.day(date, city: nil)
        day.stayItemId = "inn"
        return day
    }

    /// 分开住：服务端只给一个「当晚的住处」，不是我的就找我的。
    @Test func eachOfThemSeesWhereTheySleep() throws {
        let mine = try PlanSample.stay("mine", from: PlanSample.today, to: "2026-12-14", who: ["me"])
        let his = try PlanSample.stay("his", from: "2026-12-12", to: "2026-12-14", who: ["he"])
        let left = try PlanSample.stay("left", from: "2026-12-11", to: PlanSample.today, who: ["tt"])
        let today = try PlanSample.day([mine], stay: "mine")
        let earlier = [try PlanSample.day([left], date: "2026-12-11"), try PlanSample.day([his], date: "2026-12-12")]
        #expect(PlanSample.plan(today, earlier: earlier, me: "me").stay?.id == "mine")
        #expect(PlanSample.plan(today, earlier: earlier, me: "he").stay?.id == "his")
        #expect(PlanSample.plan(today, earlier: earlier, me: "tt").stay == nil)
        let days = try ["2026-12-11", "2026-12-12", "2026-12-13"].map { try Sample.day($0, city: nil) }
        #expect(TodayPlan.daysForStay(today, days: days, loaded: [], me: "he") == ["2026-12-11", "2026-12-12"])
    }

    /// 只有今天到期、要人去办的几种。
    @Test func onlyWhatIsDueTodayGoesAboveTheNextStop() throws {
        let day = "2026-12-13"
        let all = [
            try Sample.attention("booking_due", id: "a", date: day), try Sample.attention("booking_due", id: "b", date: "2026-12-14"),
            try Sample.attention("booking_due", id: "late", date: "2026-12-12"),
            try Sample.attention("decision_due", type: "item", id: "c", date: day),
            try Sample.attention("free_cancel_due", id: "d", date: day), try Sample.attention("sale_opens", id: "e", date: day),
            try Sample.attention("transfer_to_confirm", type: "transfer", id: "f", date: nil),
        ]
        #expect(DueToday.items(all, today: day).map(\.target.id) == ["a", "c", "d"])
    }
}

/// 「导航」：人贴的链接优先；服务端按名字生成的搜索不算。今天页和「这一天怎么走」用同一个函数。
@Suite struct PastedMapLinkTests {
    func place(_ url: String?) throws -> Components.Schemas.Place {
        try decodeSchema(#"{"name":"雾川","address":"河畔 1","maps_url":\#(url.map { "\"\($0)\"" } ?? "null")}"#)
    }

    @Test(arguments: ["https://maps.app.goo.gl/abc", "https://www.google.com/maps/place/x/@1,2,3z",
                      "https://www.google.com/maps/search/?api=1&query=%E9%9B%BE%E5%B7%9D&query_place_id=abc"])
    func thePastedLinkWins(_ url: String) throws {
        #expect(Maps.navigateURL(try place(url))?.absoluteString == url)
    }

    @Test(arguments: [nil, "https://www.google.com/maps/search/?api=1&query=%E9%9B%BE%E5%B7%9D", "javascript:alert(1)",
                      "https://www.google.com/maps/search/?api=1&query="])
    func otherwiseDirectionsToThePlace(_ url: String?) throws {
        #expect(Maps.navigateURL(try place(url)) == Maps.navigateURL(PlaceLike(name: "雾川", address: "河畔 1")))
    }
}
