import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 改旅行日期（iOS 03 第二部分 B）：12/10 到 12/14 的一本书，服务端照后端 books/settings.go 的规矩拒绝。
@Suite @MainActor struct TripDatesTests {
    nonisolated static let conflictCode = #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"date_outside_book"}}}"#
    static let key = TripDatesSection.key

    nonisolated static func bookJSON(_ start: String = "2026-12-10", _ end: String = "2026-12-14", version: Int = 3, by who: String = "a") -> String {
        #"{"id":"b","book_id":"b","version":\#(version),"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"\#(who)","title":"示例之旅","start_date":"\#(start)","end_date":"\#(end)","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"a"}"#
    }

    static func stay(_ title: String, out: String, extra: String = "") -> String {
        EditCompleteTests.item(title, type: "stay", date: "2026-12-11",
                               stay: #"{"check_in_date":"2026-12-11","check_out_date":"\#(out)"}"#, extra: extra)
    }

    /// 一天的回答：`day` 里可以写城市、标题、配图。
    nonisolated static func day(_ date: String, items: [String] = [], legs: [String] = [], info: String = "") -> String {
        #"{"day":{"date":"\#(date)","version":0,"drift":0,"item_count":\#(items.count)\#(info)},"items":[\#(items.joined(separator: ","))],"legs":[\#(legs.joined(separator: ","))],"checks":[]}"#
    }

    nonisolated static let page = #"{"id":"p1",\#(Sample.stamp),"title":"带什么","body_md":"雨伞","pinned_date":"2026-12-14","sort":"a","kind":"page"}"#
    nonisolated static let journal = #"{"id":"j1",\#(Sample.stamp),"date":"2026-12-14","member_id":"a","body_md":"到了"}"#

    /// 服务端：改日期都拒绝，读的时候按 `days`、`journals` 给。
    static func refusing(_ t: FakeTransport, days: [String: String], journals: Set<String> = [], pages: String = "", fail: Set<String> = []) {
        t.respond = { r, op in
            let date = String((r.path ?? "").suffix(10))
            switch op {
            case "patchBook": return .init(status: 422, body: conflictCode)
            case "getDay":
                return fail.contains(date) ? .init(status: 503, body: nil) : .init(status: 200, body: days[date] ?? day(date))
            case "listJournals": return .init(status: 200, body: #"{"date":"\#(date)","entries":[\#(journals.contains(date) ? journal : "")]}"#)
            case "listPages": return .init(status: 200, body: #"{"items":[\#(pages)]}"#)
            default: return nil
            }
        }
    }

    func change(_ start: String, _ end: String) throws -> SettingsWrite {
        try #require(SettingsWrite.dates(try decodeSchema(Self.bookJSON()), start: start, end: end))
    }

    func store(_ t: FakeTransport) -> (SettingsStore, AppEnvironment) {
        let env = LedgerSafetyTests().env(t)
        return (SettingsStore(bookID: "b", env: env), env)
    }

    func bodies(_ t: FakeTransport) -> [JSONValue] {
        t.requests.filter { $0.0.method == .patch }.compactMap { r in
            r.1.flatMap { try? JSONDecoder().decode(JSONValue.self, from: Data($0.utf8)) }
        }
    }

    // MARK: - 只带改了的那一头

    @Test func onlyTheChangedEndIsSentWithTheVersionSeen() async throws {
        let t = FakeTransport(), (s, env) = store(t)
        t.reply("patchBook", .init(status: 200, body: Self.bookJSON("2026-12-10", "2026-12-16", version: 4), headers: ["X-Change-Set": "cs-1"]))
        #expect(try SettingsWrite.dates(decodeSchema(Self.bookJSON()), start: "2026-12-10", end: "2026-12-14") == nil)
        #expect(await s.run(try change("2026-12-10", "2026-12-16"), key: Self.key, done: Copy.ios.dates.saved, undoable: true) != nil)
        #expect(bodies(t) == [.object(["end_date": .string("2026-12-16")])])
        #expect(SettingsSample.header(t.requests[0].0, "If-Match") == "\"3\"")
        #expect(env.toasts.current?.message == "已改旅行日期" && env.toasts.current?.undo != nil)
    }

    @Test func theLengthAndOrderAreCheckedBeforeSending() {
        #expect(SettingsLogic.datesError("2026-12-14", "2026-12-10") != nil)
        #expect(SettingsLogic.datesError("2026-12-10", "2026-12-10") == nil)
        #expect(SettingsLogic.datesError("2026-01-01", "2027-01-01") == nil)
        #expect(SettingsLogic.datesError("2026-01-01", "2027-01-02") == "整趟最长 366 天")
    }

    // MARK: - 哪几天还有内容

    @Test func everyKindOfContentOutsideIsListedByDay() async throws {
        let t = FakeTransport(), (s, env) = store(t)
        let chosen = #","undecided":false,"decide_by":null,"chosen_candidate_id":"c1","candidates":[{"id":"c1","photo_ids":[],"name":"山庄","place":null,"estimate":null,"estimate_per_person":false,"links":[],"note":null,"stay":{"check_in_date":"2026-12-11","check_out_date":"2026-12-12"}},{"id":"c2","photo_ids":[],"name":"湖边小屋","place":null,"estimate":null,"estimate_per_person":false,"links":[],"note":null,"stay":{"check_in_date":"2026-12-11","check_out_date":"2026-12-14"}}]"#
        Self.refusing(t, days: [
            "2026-12-10": Self.day("2026-12-10", items: [EditCompleteTests.item("博物馆", date: "2026-12-10")],
                                   legs: [EditSample.legJSON(from: "x", to: nil)]),
            "2026-12-11": Self.day("2026-12-11", items: [Self.stay("山庄", out: "2026-12-12", extra: chosen), Self.stay("旅舍", out: "2026-12-13")]),
            "2026-12-13": Self.day("2026-12-13", info: #","city":"星原""#),
            "2026-12-14": Self.day("2026-12-14", info: #","photo_id":"ph1""#),
        ], journals: ["2026-12-14"], pages: Self.page)
        #expect(await s.run(try change("2026-12-11", "2026-12-12"), key: Self.key, done: "", undoable: true) == nil)
        let out = try #require(s.outside)
        #expect(out.days == [
            .init(date: "2026-12-10", what: ["1 项日程", "1 段路"]),
            .init(date: "2026-12-11", what: ["备选「湖边小屋」12/14 周一 才退房", "「旅舍」12/13 周日 才退房"]),
            .init(date: "2026-12-13", what: ["这一天的城市或标题"]),
            .init(date: "2026-12-14", what: ["配图", "1 篇手记", "页面「带什么」挂在这一天"]),
        ])
        #expect(!out.partly && out.hidden && out.start == "2026-12-11" && out.end == "2026-12-12")
        // 不替人删，也不另外弹一句「保存失败」。
        #expect(env.toasts.current == nil && t.requests.allSatisfy { $0.0.method == .get || $0.0.method == .patch })
    }

    /// 只把出发改早、回来不动：留下的日子不会有问题，不用全读一遍。
    @Test func onlyTheDaysThatMatterAreRead() async throws {
        let t = FakeTransport(), (s, _) = store(t)
        Self.refusing(t, days: ["2026-12-10": Self.day("2026-12-10", info: #","title":"到雾川""#)])
        #expect(await s.run(try change("2026-12-11", "2026-12-14"), key: Self.key, done: "") == nil)
        #expect(s.outside?.days.map(\.date) == ["2026-12-10"])
        #expect(t.requests.filter { $0.0.path?.contains("/days/") == true }.count == 1)
    }

    @Test func whatCouldNotBeReadIsSaid() async throws {
        let t = FakeTransport(), (s, _) = store(t)
        Self.refusing(t, days: ["2026-12-14": Self.day("2026-12-14", info: #","city":"星原""#)], fail: ["2026-12-13"])
        #expect(await s.run(try change("2026-12-10", "2026-12-12"), key: Self.key, done: "") == nil)
        #expect(s.outside?.days.map(\.date) == ["2026-12-14"] && s.outside?.partly == true)
    }

    /// 一处都没找到（别人刚加的又挪走了，或者看不到的那种）：还是有一句，不是空单子；再试时先清掉。
    @Test func findingNothingStillSaysSomething() async throws {
        let t = FakeTransport(), (s, _) = store(t)
        Self.refusing(t, days: [:])
        let write = try change("2026-12-10", "2026-12-12")
        #expect(await s.run(write, key: Self.key, done: "") == nil)
        let out = try #require(s.outside)
        #expect(out.days.isEmpty)
        #expect(out.headline == "没有改成 12/10 周四 到 12/12 周六：有内容在新的日期之外，但没找到是哪几天。去行程、手记和页面里看看，或者过一会儿再试。")
        t.reply("patchBook", .init(status: 200, body: Self.bookJSON("2026-12-10", "2026-12-12", version: 4)))
        #expect(await s.run(write, key: Self.key, done: "") != nil)
        #expect(s.outside == nil)
    }

    // MARK: - 两个人同时改、断网、换账号

    /// 出发和回来各一次：说明里有对方的和我的；「还是用我的」只改我改的那一头。
    @Test(arguments: [("2026-12-09", "2026-12-14", "2026-12-10", "2026-12-16", "start_date", "2026-12-09"),
                      ("2026-12-10", "2026-12-15", "2026-12-08", "2026-12-14", "end_date", "2026-12-15")])
    func aConflictShowsBothRangesAndKeepsTheirOtherEnd(_ start: String, _ end: String, _ theirStart: String, _ theirEnd: String,
                                                       _ field: String, _ mine: String) async throws {
        let t = FakeTransport(), (s, _) = store(t)
        t.reply("patchBook", .init(status: 409, body: SettingsSample.conflict(Self.bookJSON(theirStart, theirEnd, version: 5, by: "h"))))
        #expect(await s.run(try change(start, end), key: Self.key, done: "好") == nil)
        let c = try #require(s.conflict)
        let label = DateText.dayLabel
        let (s2, e2) = (field == "start_date" ? mine : theirStart, field == "end_date" ? mine : theirEnd)
        #expect(SettingsLogic.theirs(c) == "现在是 \(label(theirStart)) 到 \(label(theirEnd))\n你填的是 \(label(s2)) 到 \(label(e2))")
        t.reply("patchBook", .init(status: 200, body: Self.bookJSON(s2, e2, version: 6)))
        #expect(await s.useMine() != nil)
        #expect(bodies(t).last == .object([field: .string(mine)]))
        #expect(SettingsSample.header(t.requests.last { $0.0.method == .patch }!.0, "If-Match") == "\"5\"")
    }

    /// 「还是用我的」之后又落在外面：按对方的那一版列。
    @Test func keepingMineCanStillBeRefusedAndListed() async throws {
        let t = FakeTransport(), (s, _) = store(t)
        Self.refusing(t, days: ["2026-12-16": Self.day("2026-12-16", info: #","city":"星原""#)])
        t.reply("patchBook", .init(status: 409, body: SettingsSample.conflict(Self.bookJSON("2026-12-10", "2026-12-16", version: 5, by: "h"))))
        #expect(await s.run(try change("2026-12-10", "2026-12-13"), key: Self.key, done: "") == nil)
        #expect(await s.useMine() == nil)
        #expect(s.conflict == nil && s.outside?.days.map(\.date) == ["2026-12-16"])
    }

    @Test func aLostAnswerIsNotShownAsSomeoneElsesChange() async throws {
        let t = FakeTransport(), (s, env) = store(t), write = try change("2026-12-10", "2026-12-16")
        t.reply("patchBook", .init(status: 502, body: nil))
        #expect(await s.run(write, key: Self.key, done: "好") == nil)
        t.reply("patchBook", .init(status: 409, body: SettingsSample.conflict(Self.bookJSON("2026-12-10", "2026-12-16", version: 4))))
        #expect(await s.run(write, key: Self.key, done: "好") != nil)
        #expect(s.conflict == nil && env.toasts.current?.message == "好")
        // 对方改成了一样的、又改过别的：版本多走了，照样问。
        t.reply("patchBook", .init(status: 409, body: SettingsSample.conflict(Self.bookJSON("2026-12-10", "2026-12-16", version: 5, by: "h"))))
        #expect(await s.run(write, key: Self.key, done: "好") == nil)
        #expect(s.conflict != nil)
    }

    @Test func offlineSaysItNeedsTheNetwork() async throws {
        let t = FakeTransport(), (s, env) = store(t)
        t.failWith = URLError(.notConnectedToInternet)
        env.network.setSystemOffline(true)
        #expect(await s.run(try change("2026-12-10", "2026-12-16"), key: Self.key, done: "好") == nil)
        #expect(env.toasts.current?.message == Copy.offline.needsNetwork && s.outside == nil)
    }

    /// 路上换了人：找到的那几天不给新的人看。
    @Test func anotherPersonIsNotShownWhatWasOutside() async throws {
        let t = FakeTransport(), (s, env) = store(t), gate = Gate(), write = try change("2026-12-10", "2026-12-12")
        Self.refusing(t, days: ["2026-12-14": Self.day("2026-12-14", info: #","city":"星原""#)])
        t.onRequest = { op in if op == "listPages" { await gate.pass() } }
        let tap = Task { await s.run(write, key: Self.key, done: "好") }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == nil)
        #expect(s.outside == nil && s.conflict == nil && env.toasts.current == nil)
    }

    @Test func anotherPersonNeitherSendsNorSeesTheAnswer() async throws {
        let t = FakeTransport(), (s, env) = store(t), gate = Gate(), write = try change("2026-12-10", "2026-12-16")
        t.reply("patchBook", .init(status: 409, body: SettingsSample.conflict(Self.bookJSON(version: 9, by: "h"))))
        t.onRequest = { op in if op == "patchBook" { await gate.pass() } }
        let tap = Task { await s.run(write, key: Self.key, done: "好") }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == nil)
        #expect(s.conflict == nil && env.toasts.current == nil && s.pendingKey == nil)
    }
}
