import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

@Suite @MainActor struct HistoryWriteTests {
    static func restored(_ n: Int, skipped: String = "[]", changeSet: String? = "cs5") -> FakeTransport.Reply {
        let cs = changeSet.map { "\"\($0)\"" } ?? "null"
        return .init(status: 200, body: #"{"change_set_id":\#(cs),"restored":\#(n),"skipped":\#(skipped)}"#,
                     headers: changeSet.map { ["X-Change-Set": $0] } ?? [:])
    }

    @Test func restoresOneDifferenceWithTheVersionSeenAndUndoesItFromTheToast() async throws {
        let t = FakeTransport()
        t.reply("restoreDifference", Self.restored(1))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        let entry = try ChangeSample.compareEntry(ChangeSample.entry(id: "i7", version: 3))
        await store.restoreOne(from: "s1", entry: entry)
        let (request, body) = t.requests[0]
        #expect(request.path == "/api/v1/books/b/compare/restore")
        #expect(EditBSample.header(request, "If-Match") == "\"3\"")
        #expect(EditBSample.header(request, "X-TP-CSRF") == "session")
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        let json = try EditBSample.json(body)
        #expect(json["from"] as? String == "s1")
        #expect(json["entity"] as? String == "item")
        #expect(json["entity_id"] as? String == "i7")
        #expect(env.toasts.current?.message == "已恢复 1 处")
        #expect(store.outcome?.kind == .one)
        #expect(store.outcome?.titles["item:i7"] == "竹林步道")
        t.reply("revertChangeSet", ActivityWriteTests.revertReply(#"[{"op_id":"o1","outcome":"reverted","reason":null}]"#))
        await env.toasts.current?.undo?()
        #expect(t.requests[1].0.path == "/api/v1/books/b/changes/cs5/revert")
    }

    @Test func restoresADayByItsDateAndAThingThatIsGoneWithIfMatchZero() async throws {
        let t = FakeTransport()
        t.reply("restoreDifference", Self.restored(1))
        t.reply("restoreDifference", Self.restored(1))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        await store.restoreOne(from: "s1", entry: try ChangeSample.compareEntry(
            ChangeSample.entry(entity: "day", id: nil, date: "2026-12-12", title: nil, version: 2)))
        let day = try EditBSample.json(t.requests[0].1)
        #expect(day["entity"] as? String == "day")
        #expect(day["date"] as? String == "2026-12-12")
        #expect(day["entity_id"] == nil)
        await store.restoreOne(from: "s1", entry: try ChangeSample.compareEntry(
            ChangeSample.entry(entity: "leg", id: "l4", kind: "remove", title: nil, version: 0)))
        #expect(EditBSample.header(t.requests[1].0, "If-Match") == "\"0\"")
    }

    @Test func whenSomeoneChangedItSinceSaysSoAndRereads() async throws {
        let t = FakeTransport()
        t.reply("restoreDifference", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{}}}"#))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        var reread = false
        store.refresh = { reread = true }
        await store.restoreOne(from: "s1", entry: try ChangeSample.compareEntry(ChangeSample.entry(id: "i7")))
        #expect(env.toasts.current?.message == "这一处刚被改过，对比已经更新，再看一眼。")
        #expect(reread)
        #expect(store.outcome == nil)
    }

    @Test func restoresAWholeGroupByItsChangeSetWithoutIfMatch() async throws {
        let t = FakeTransport()
        t.reply("restoreDifference", Self.restored(4, skipped: #"[{"entity":"item","entity_id":"i7","date":null,"reason":"conflict"}]"#))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        let entries = try [ChangeSample.entry(id: "i7"), ChangeSample.entry(entity: "leg", id: "l4", title: nil)]
            .map(ChangeSample.compareEntry)
        await store.restoreGroup("cs1", entries: entries)
        let (request, body) = t.requests[0]
        #expect(EditBSample.header(request, "If-Match") == nil)
        #expect(try EditBSample.json(body) as NSDictionary == ["change_set_id": "cs1"] as NSDictionary)
        #expect(store.outcome?.kind == .group)
        #expect(store.outcome?.restored == 4)
        #expect(store.outcome?.skipped.count == 1)
        #expect(store.outcome?.titles["leg:l4"] == "一条路段")
    }

    @Test func nothingRestoredOffersNoUndo() async throws {
        let t = FakeTransport()
        t.reply("restoreDifference", Self.restored(0, skipped: #"[{"entity":"expense","entity_id":"x","date":null,"reason":"settled"}]"#,
                                                   changeSet: nil))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        await store.restoreGroup("cs1", entries: [])
        #expect(env.toasts.current?.message == "没能恢复：都跳过了")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func restoresAWholeVersionInTheChosenScopes() async throws {
        let t = FakeTransport()
        t.reply("restoreSnapshot", Self.restored(3))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        let ok = await store.restoreVersion(try ChangeSample.snap("s4"), scopes: [.itinerary, .bookings, .pages])
        #expect(ok)
        let (request, body) = t.requests[0]
        #expect(request.path == "/api/v1/books/b/snapshots/s4/restore")
        #expect(EditBSample.header(request, "X-TP-CSRF") == "session")
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(try EditBSample.json(body)["scopes"] as? [String] == ["itinerary", "bookings", "pages"])
        #expect(store.outcome?.kind == .version)
        #expect(store.outcome?.changeSet == "cs5")
        #expect(env.toasts.current?.message == "已恢复 3 处")
    }

    @Test func savesAVersionWithANameAndFinalFalse() async throws {
        let t = FakeTransport()
        t.reply("createSnapshot", .init(status: 201, body: ChangeSample.snapshot("s9", name: "订完酒店"), headers: ["X-Change-Set": "cs9"]))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        #expect(await store.save(name: "订完酒店", final: false))
        let (request, body) = t.requests[0]
        #expect(request.path == "/api/v1/books/b/snapshots")
        #expect(EditBSample.header(request, "X-TP-CSRF") == "session")
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        let json = try EditBSample.json(body)
        #expect(json["name"] as? String == "订完酒店")
        #expect(json["final"] as? Bool == false)
        #expect(env.toasts.current?.message == "已存一版「订完酒店」")
        #expect(env.toasts.current?.undo == nil)
    }

    /// 写成之后不等整本书重读完：面板马上能收起、按钮马上能点（网页 onSuccess 收起面板，重读在后台）。
    @Test func aWriteIsDoneBeforeTheWholeBookIsReadAgain() async throws {
        let t = FakeTransport()
        t.reply("createSnapshot", .init(status: 201, body: ChangeSample.snapshot("s9", name: "订完酒店"), headers: ["X-Change-Set": "cs9"]))
        t.reply("restoreSnapshot", Self.restored(3))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        let gate = ResourceTests.Gate()
        store.refresh = { _ = await gate.next() }
        #expect(await store.save(name: "订完酒店", final: false))
        #expect(!store.busy)
        #expect(env.toasts.current?.message == "已存一版「订完酒店」")
        await gate.open()
        #expect(await store.restoreVersion(try ChangeSample.snap("s4"), scopes: [.itinerary]))
        #expect(!store.busy)
        await gate.open()
        #expect(gate.calls == 2)
    }

    /// 回到这一页、写完之后：只重读正在显示的那一次对比，看过的别的条件不一个一个重读。
    @Test func aReloadReadsOnlyTheComparisonOnScreen() async throws {
        let t = FakeTransport()
        let empty = #"{"from":"s1","to":"now","summary":{"total":0,"via_ai":0,"by_category":{"items":0,"legs":0,"bookings":0,"ledger":0,"attachments":0,"pages":0},"by_kind":{"add":0,"remove":0,"modify":0},"budget":{"before":{"estimate":null,"actual":{"amount":0,"currency":"CNY"}},"after":{"estimate":null,"actual":{"amount":0,"currency":"CNY"}}}},"sections":[],"change_sets":[]}"#
        t.respond = { _, op in
            switch op {
            case "compareVersions": .init(status: 200, body: empty)
            case "listSnapshots": .init(status: 200, body: #"{"items":[],"next_cursor":null}"#)
            default: nil
            }
        }
        let store = HistoryStore(bookID: "b", env: EditBSample.env(t))
        await store.compare(from: "s1", params: CompareParams(ai: true)).load()
        await store.compare(from: "s1", params: CompareParams()).load()
        let before = t.requests.count
        await store.reload()
        let paths = t.requests[before...].compactMap { $0.0.path }
        #expect(paths.filter { $0.contains("/compare") }.count == 1)
        #expect(paths.first { $0.contains("/compare") }?.contains("via_ai_only") == false)
        #expect(paths.contains { $0.contains("/snapshots") })
    }

    @Test func savesNowAsTheFinalInOneRequestAndTheUndoRevertsIt() async throws {
        let t = FakeTransport()
        t.reply("createSnapshot", .init(status: 201, body: ChangeSample.snapshot("s9", kind: "final", name: "出发前", final: true),
                                        headers: ["X-Change-Set": "cs9"]))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        #expect(await store.save(name: "出发前", final: true))
        #expect(try EditBSample.json(t.requests[0].1)["final"] as? Bool == true)
        #expect(t.requests.count == 1)
        #expect(env.toasts.current?.message == "已存为定稿")
        t.reply("revertChangeSet", ActivityWriteTests.revertReply(#"[{"op_id":"o1","outcome":"reverted","reason":null}]"#))
        await env.toasts.current?.undo?()
        #expect(t.requests[1].0.path == "/api/v1/books/b/changes/cs9/revert")
    }

    @Test func setsAnAutomaticVersionAsTheFinalWithItsWordedNameAndUndoesIt() async throws {
        let t = FakeTransport()
        t.reply("setFinalSnapshot", .init(status: 201, body: ChangeSample.snapshot("f2", kind: "final", name: "12/18 当天第一次改动前", final: true)))
        t.reply("setFinalSnapshot", .init(status: 201, body: ChangeSample.snapshot("f3", kind: "final", name: "出发前定稿", final: true)))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        store.refresh = {}
        let auto = try ChangeSample.snap("d1", kind: "auto_daily")
        let previous = try ChangeSample.snap("f1", kind: "final", name: "出发前定稿", final: true)
        await store.setFinal(auto, displayName: "12/18 当天第一次改动前", previous: previous)
        let (request, body) = t.requests[0]
        #expect(request.path == "/api/v1/books/b/snapshots/d1/set-final")
        #expect(try EditBSample.json(body)["name"] as? String == "12/18 当天第一次改动前")
        #expect(env.toasts.current?.message == "已设为定稿")
        await env.toasts.current?.undo?()
        #expect(t.requests[1].0.path == "/api/v1/books/b/snapshots/f1/set-final")
        #expect(try EditBSample.json(t.requests[1].1).isEmpty)
    }

    @Test func comparesWithNowByLeavingToOutAndAnotherVersionById() async throws {
        let t = FakeTransport()
        let empty = #"{"from":"s1","to":"now","summary":{"total":0,"via_ai":0,"by_category":{"items":0,"legs":0,"bookings":0,"ledger":0,"attachments":0,"pages":0},"by_kind":{"add":0,"remove":0,"modify":0},"budget":{"before":{"estimate":null,"actual":{"amount":0,"currency":"CNY"}},"after":{"estimate":null,"actual":{"amount":0,"currency":"CNY"}}}},"sections":[],"change_sets":[]}"#
        t.reply("compareVersions", .init(status: 200, body: empty))
        t.reply("compareVersions", .init(status: 200, body: empty.replacingOccurrences(of: #""to":"now""#, with: #""to":"s2""#)))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        await store.compare(from: "s1", params: CompareParams(ai: true)).load()
        let first = try #require(t.requests[0].0.path)
        #expect(first.contains("from=s1"))
        #expect(!first.contains("to="))
        #expect(first.contains("via_ai_only=true"))
        await store.compare(from: "s1", params: CompareParams(to: "s2")).load()
        let second = try #require(t.requests[1].0.path)
        #expect(second.contains("to=s2"))
        #expect(!second.contains("via_ai_only"))
        #expect(store.anyCompared)
        // 同样的条件只建一个。
        #expect(store.compare(from: "s1", params: CompareParams(to: "s2")) === store.compare(from: "s1", params: CompareParams(to: "s2")))
    }

    @Test func readsEveryVersionAHundredAPageFollowingTheCursor() async throws {
        let t = FakeTransport()
        t.reply("listSnapshots", .init(status: 200, body: #"{"items":[\#(ChangeSample.snapshot("a"))],"next_cursor":"a"}"#))
        t.reply("listSnapshots", .init(status: 200, body: #"{"items":[\#(ChangeSample.snapshot("b"))],"next_cursor":null}"#))
        let env = EditBSample.env(t)
        let store = HistoryStore(bookID: "b", env: env)
        await store.snapshots.load()
        #expect(store.snapshots.value?.items.map(\.id) == ["a", "b"])
        #expect(t.requests[0].0.path?.contains("limit=100") == true)
        #expect(t.requests[1].0.path?.contains("cursor=a") == true)
    }
}
