import Foundation
import Observation
import os
import SwiftData
import SwiftUI
import Testing
@testable import TravelPaper

/// iOS 03 第 8 条：时间往前走、回到前台。真实的时间都是传进去的，不等。
@Suite @MainActor struct ForegroundTests {
    let start = Date(timeIntervalSince1970: 1_797_000_000)

    /// 读了 `now()` 的视图在时间往前走、从后台回来时会重新画。
    @Test func whoeverReadsTheClockIsToldWhenTimeMovesOn() {
        var now = start
        let clock = AppClock(system: { now })
        let told = Flag()
        withObservationTracking { _ = clock.now() } onChange: { told.set() }
        now = start.addingTimeInterval(60)
        clock.tick()
        #expect(told.value && clock.now() == now)
        let again = Flag()
        withObservationTracking { _ = clock.now() } onChange: { again.set() }
        clock.returned()
        #expect(again.value)
    }

    @Test func waitsForTheNextWholeMinute() {
        let whole = Date(timeIntervalSince1970: 1_797_000_000)
        #expect(AppClock.untilNextMinute(from: whole) == 60)
        #expect(AppClock.untilNextMinute(from: whole.addingTimeInterval(59.5)) == 0.5)
        #expect(AppClock.untilNextMinute(from: Date(timeIntervalSince1970: -10)) == 10)
    }

    /// 界面测试的时钟是固定的：不走，截图每次一样。
    @Test func aFixedClockNeverRuns() async {
        let clock = AppClock(fixed: start)
        await clock.run()
        #expect(clock.now() == start)
        clock.returned()
        #expect(clock.now() == start)
    }

    @Test func controlCentreIsNotLeaving() {
        let f = Foreground(now: start)
        f.phaseChanged(to: .inactive, clock: AppClock(fixed: start), now: start.addingTimeInterval(1000))
        f.phaseChanged(to: .active, clock: AppClock(fixed: start), now: start.addingTimeInterval(2000))
        #expect(f.refreshes == 0 && f.lastAway == nil)
    }

    @Test func refreshesOnceAfterHalfAMinuteAway() {
        let f = Foreground(now: start), clock = AppClock(fixed: start)
        func trip(_ left: TimeInterval, _ back: TimeInterval) {
            f.phaseChanged(to: .inactive, clock: clock, now: start.addingTimeInterval(left))
            f.phaseChanged(to: .background, clock: clock, now: start.addingTimeInterval(left))
            f.phaseChanged(to: .inactive, clock: clock, now: start.addingTimeInterval(back))
            f.phaseChanged(to: .active, clock: clock, now: start.addingTimeInterval(back))
        }
        trip(10, 39)
        #expect(f.refreshes == 0 && f.lastAway != nil)
        trip(50, 80)
        #expect(f.refreshes == 1)
        // 一直只离开几秒：五分钟之内不重读，满五分钟重读一次。
        trip(100, 105)
        trip(370, 379)
        #expect(f.refreshes == 1)
        trip(380, 385)
        #expect(f.refreshes == 2)
        trip(390, 395)
        #expect(f.refreshes == 2)
        // 手机的时间被往回调了。
        trip(500, 400)
        #expect(f.refreshes == 3)
    }

    /// 隔夜：离开和回来各是哪一刻都记着，行程停在「那时的今天」就换到现在的今天，人选的别的日子不动。
    @Test func overnightTheItineraryMovesToTheNewDay() {
        let night = ISO8601DateFormatter().date(from: "2026-12-11T23:00:00+09:00")!
        let morning = ISO8601DateFormatter().date(from: "2026-12-12T08:00:00+09:00")!
        let clock = AppClock(fixed: night, onReturn: morning)
        let f = Foreground(now: night)
        f.phaseChanged(to: .background, clock: clock, now: night)
        f.phaseChanged(to: .active, clock: clock, now: morning)
        #expect(f.lastAway == .init(left: night, back: morning))
        #expect(clock.now() == morning)
        let router = AppRouter()
        router.itineraryDate = "2026-12-11"
        router.dayMoved(from: "2026-12-11", to: "2026-12-12")
        #expect(router.itineraryDate == nil)
        router.itineraryDate = "2026-12-13"
        router.dayMoved(from: "2026-12-11", to: "2026-12-12")
        #expect(router.itineraryDate == "2026-12-13")
        router.itineraryDate = "2026-12-12"
        router.dayMoved(from: "2026-12-12", to: "2026-12-12")
        #expect(router.itineraryDate == "2026-12-12")
    }

    @Test func rereadingKeepsAsManyPagesAsWereOpen() async {
        var asked: [String] = []
        let read = await PagedReload.more(count: 3, from: "p2") { c throws(APIError) -> ([Int], String?) in
            asked.append(c)
            return c == "p2" ? ([1, 2], "p3") : ([3, 4], "p4")
        }
        #expect(asked == ["p2", "p3"] && read?.items == [1, 2, 3, 4] && read?.cursor == "p4")
        let short = await PagedReload.more(count: 3, from: "p2") { _ throws(APIError) -> ([Int], String?) in ([1], nil) }
        #expect(short?.items == [1] && short?.cursor == nil)
        let failed = await PagedReload.more(count: 3, from: "p2") { _ throws(APIError) -> ([Int], String?) in throw APIError.network }
        #expect(failed == nil)
    }

    /// `onChange` 可能在任何线程上叫，所以上锁。
    final class Flag: Sendable {
        private let on = OSAllocatedUnfairLock(initialState: false)
        func set() { on.withLock { $0 = true } }
        var value: Bool { on.withLock { $0 } }
    }
}

/// iOS 03 第 13 条：离线缓存不进 iCloud 备份。
@Suite @MainActor struct LocalCacheBackupTests {
    struct Value: Codable, Equatable, Sendable { var id: String }

    func base() throws -> URL {
        let url = FileManager.default.temporaryDirectory.appending(path: "cache-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    @Test func everythingTheDatabaseWritesSitsInAnExcludedFolder() throws {
        let base = try base()
        defer { try? FileManager.default.removeItem(at: base) }
        let cache = LocalCache.make(inMemory: false, base: base)
        cache.put(Value(id: "p"), for: .me)
        let folder = base.appending(path: "LocalCache", directoryHint: .isDirectory)
        #expect(try folder.resourceValues(forKeys: [.isExcludedFromBackupKey]).isExcludedFromBackup == true)
        // 数据库和旁边的 -wal、-shm 都在里面，外面什么也没有。
        let names = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(names.contains("LocalCache.store") && names.contains("LocalCache.store-wal"))
        #expect(try FileManager.default.contentsOfDirectory(atPath: base.path) == ["LocalCache"])
    }

    /// 以前的版本把数据库直接放在 Application Support 下：升级后读过的还在，旧的位置不留东西。
    @Test func movesTheStoreOfThePreviousVersion() throws {
        #expect(ModelConfiguration("LocalCache", isStoredInMemoryOnly: false).url
                == URL.applicationSupportDirectory.appending(path: "LocalCache.store"))
        let base = try base()
        defer { try? FileManager.default.removeItem(at: base) }
        try Self.writeOldStore(in: base)
        let old = try FileManager.default.contentsOfDirectory(atPath: base.path)
        #expect(old.contains("LocalCache.store"))
        let cache = LocalCache.make(inMemory: false, base: base)
        #expect(cache.owner == "p")
        let saved: Cached<Value>? = cache.get(.books)
        #expect(saved?.value == Value(id: "books"))
        #expect(try FileManager.default.contentsOfDirectory(atPath: base.path) == ["LocalCache"])
    }

    private static func writeOldStore(in base: URL) throws {
        let config = ModelConfiguration("LocalCache", url: base.appending(path: "LocalCache.store"))
        let cache = LocalCache(container: try ModelContainer(for: CachedAnswer.self, configurations: config))
        cache.put(Value(id: "p"), for: .me)
        cache.put(Value(id: "books"), for: .books)
    }
}

/// iOS 03 第 9 条：服务端按名字自动生成的地图链接。
@Suite struct AutomaticMapLinkTests {
    let ids = EditSample.ids
    static let prefix = "https://www.google.com/maps/search/?api=1&query="

    @Test(arguments: [
        (prefix + "%E9%9B%BE%E5%B7%9D", "雾川"),
        // Go 的 url.QueryEscape：空格是 +，+ 是 %2B，& 是 %26。
        (prefix + "Hotel+A%2BB+%26+C", "Hotel A+B & C"),
        (prefix + "Hotel%20A", "Hotel A"),
        (prefix + "%e9%9b%be%e5%b7%9d", "雾川"),
        ("https://www.google.com/maps/search?query=%E9%9B%BE%E5%B7%9D&api=1", "雾川"),
    ]) func recognisesTheServersOwnLink(_ url: String, _ name: String) {
        #expect(Maps.isAutomaticSearch(url, name: name))
    }

    @Test(arguments: [
        prefix + "%E9%9B%BE%E5%B7%9D+%E8%A5%BF%E5%8F%A3", prefix + "%E9%9B%BE%E5%B7%9D&query_place_id=abc", prefix,
        "https://www.google.com/maps/search/?api=2&query=%E9%9B%BE%E5%B7%9D",
        "https://www.google.co.jp/maps/search/?api=1&query=%E9%9B%BE%E5%B7%9D",
        "https://maps.app.goo.gl/abc", "https://www.google.com/maps/place/%E9%9B%BE%E5%B7%9D", "",
    ]) func keepsEveryOtherLink(_ url: String) {
        #expect(!Maps.isAutomaticSearch(url, name: "雾川"))
    }

    func item(link: String) throws -> Item {
        try EditSample.item(EditSample.itemJSON("a", title: "x", sort: "a1", extra:
            #","place":{"name":"雾川","address":null,"maps_url":"\#(link)"}"#))
    }

    @Test func renamingThePlaceDropsTheAutomaticLink() throws {
        let item = try item(link: Self.prefix + "%E9%9B%BE%E5%B7%9D")
        var v = ItemForm.values(item, activeIDs: ids)
        #expect(v.placeURL == "")
        // 什么都没改就没有改动。
        #expect(ItemForm.diff(item, ItemForm.fields(v, activeIDs: ids)).isEmpty)
        v.placeName = "星原"
        #expect(ItemForm.diff(item, ItemForm.fields(v, activeIDs: ids))
                == ["place": .object(["name": .string("星原"), "address": .null, "maps_url": .null])])
    }

    @Test func renamingThePlaceKeepsAPastedLink() throws {
        let pasted = Self.prefix + "%E9%9B%BE%E5%B7%9D+%E8%A5%BF%E5%8F%A3"
        var v = ItemForm.values(try item(link: pasted), activeIDs: ids)
        #expect(v.placeURL == pasted)
        v.placeName = "星原"
        guard case .object(let place) = ItemForm.fields(v, activeIDs: ids)["place"] else { Issue.record("no place"); return }
        #expect(place["maps_url"] == .string(pasted))
    }
}

/// iOS 03 第 10 条：冲突说明列出双方不同的每一栏。
@Suite struct ConflictDifferenceTests {
    let money = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")

    @Test func aLegListsLineCostAndNote() throws {
        let theirs: Leg = try decodeSchema(EditSample.legJSON(from: "a", to: "b"))
        let same = LegForm.values(theirs)
        #expect(LegForm.differences(theirs, mine: same, currency: "JPY").isEmpty)
        var mine = same
        mine.cost = "500"
        mine.note = "坐巴士"
        mine.line = "3 号线"
        #expect(ConflictText.text(LegForm.theirs(theirs), LegForm.differences(theirs, mine: mine, currency: "JPY"))
                == "步行 · 约 10 分钟\n线路或车次：没写\n多少钱（JPY）：230 每人\n备注：沿河往北")
        // 只有「每人」还是「合计」不同也算。
        mine = same
        mine.costScope = .total
        #expect(LegForm.differences(theirs, mine: mine, currency: "JPY").map(\.label) == ["多少钱（JPY）"])
        // 对方清掉了花费和几分钟。
        var cleared = theirs
        cleared.cost = nil
        cleared.minutes = nil
        #expect(LegForm.differences(cleared, mine: same, currency: "JPY")
                == [.init(label: "大约几分钟", theirs: nil), .init(label: "多少钱（JPY）", theirs: nil)])
    }

    @Test func anItemListsEveryFieldIncludingCostAndNote() throws {
        let base = try EditSample.item(EditSample.museum)
        let members = try ItinerarySample.members().filter { $0.status == .active }
        let ids = members.map(\.id)
        let mine = ItemForm.values(base, activeIDs: ids)
        #expect(ItemForm.differences(base, mine: mine, base: base, members: members, book: money).isEmpty)
        var theirs = base
        theirs.note = "十点开门"
        theirs._type = .food
        theirs.place?.name = "雾川美术馆"
        theirs.place?.address = nil
        theirs.participantIds = ["he"]
        theirs.needsBooking = true
        theirs.highlight = true
        theirs.estimate = .init(min: 1000, max: 1000, currency: "JPY")
        theirs.estimatePerPerson = true
        theirs.date = "2026-12-11"
        theirs.time = .case4(.init(kind: .none))
        let d = ItemForm.differences(theirs, mine: mine, base: base, members: members, book: money)
        #expect(d == [
            .init(label: "日期", theirs: "12/11 周五"), .init(label: "时间", theirs: "不写"), .init(label: "类型", theirs: "吃"),
            .init(label: "备注", theirs: "十点开门"), .init(label: "地点名字", theirs: "雾川美术馆"), .init(label: "地址", theirs: ""),
            .init(label: "谁去", theirs: "小禾"), .init(label: "要预订", theirs: "是"), .init(label: "重点", theirs: "是"),
            .init(label: "预估花费", theirs: "JP¥1,000 每人"),
        ])
        #expect(ConflictText.text(ItemForm.theirs(theirs), d).contains("\n地址：没写\n"))
    }

    /// 我改了、对方没动的一栏也是不同。对方改了交通的，写出改成了什么。
    @Test func whatOnlyIChangedAndTransportAreListedToo() throws {
        let base = try EditSample.item(EditSample.train)
        var mine = ItemForm.values(base, activeIDs: EditSample.ids)
        mine.note = "带伞"
        var theirs = base
        theirs.transport?.seats = "3 车 5A"
        let members = try ItinerarySample.members().filter { $0.status == .active }
        mine.participants = members.map(\.id)
        let d = ItemForm.differences(theirs, mine: mine, base: base, members: members, book: money)
        #expect(d == [.init(label: "备注", theirs: ""), .init(label: Copy.itemDetail.transport.seats, theirs: "3 车 5A")])
    }

    @Test func aBookingListsDatesPaidAndConfirmation() throws {
        let mine = try BookingSample.booking("山庄", #","status":"booked""#)
        let theirs = try BookingSample.booking("山庄", #"""
        ,"status":"booked","due_date":"2026-12-04","free_cancel_until":"2026-12-05","confirmation_no":"SAMPLE-1",
         "paid":{"amount":36000,"currency":"JPY"}
        """#)
        let edit = BookingsStore.Write.edit(["note": .string("带护照")])
        let d = BookingsLogic.differences(theirs, mine: mine, write: edit, book: money)
        #expect(d == [
            .init(label: Copy.bookings.form.due, theirs: "12/4 周五"), .init(label: Copy.bookings.form.freeCancel, theirs: "12/5 周六"),
            .init(label: Copy.bookings.form.paid, theirs: "JP¥36,000"), .init(label: Copy.bookings.form.confirmationNo, theirs: "SAMPLE-1"),
            .init(label: Copy.bookings.form.note, theirs: nil),
        ])
        // 两边写的一样就不列。
        let agreed = BookingsStore.Write.edit(["paid": .object(["amount": .int(36000), "currency": .string("JPY")]),
                                               "confirmation_no": .string("SAMPLE-1")])
        #expect(BookingsLogic.differences(theirs, mine: mine, write: agreed, book: money).map(\.label)
                == [Copy.bookings.form.due, Copy.bookings.form.freeCancel])
    }
}
