import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 存的途中关掉面板、马上打开另一项（E-7）：前一项晚到的冲突和错误不落到后来的面板上，另说一句。
/// 关掉、打开面板都是 `reset()`（`EditSheet`、`ItemEditorSheet.start`）。
@Suite(.timeLimit(.minutes(1))) @MainActor struct LateAnswerTests {
    typealias Setup = EditWriteTests.Setup
    let gate = Gate()

    /// 扣住 `op`，关掉这个面板、打开下一个，再放行；`write` 是前一个面板里点的那一下。
    func late<T: Sendable>(_ s: Setup, _ op: String, _ write: @escaping @MainActor () async -> T) async -> T {
        s.t.onRequest = { [gate] name in if name == op { await gate.pass() } }
        let running = Task { await write() }
        await gate.arrived()
        s.edits.reset()
        s.edits.reset()
        await gate.release()
        return await running.value
    }

    func expectOnlyToast(_ s: Setup, _ text: String = Copy.errorCopy.conflictLate) {
        #expect(s.edits.itemConflict == nil && s.edits.dayConflict == nil && s.edits.legConflict == nil, "冲突落到了后来的面板上")
        #expect(s.edits.error == nil, "错误落到了后来的面板上")
        #expect(s.env.toasts.current?.message == text)
    }

    // MARK: - 日程

    /// 最重的一种：后来那一项填的被写到前一项上。
    @Test func whatIWriteInTheNextItemNeverGoesToTheFirst() async throws {
        let s = await EditWriteTests().setup()
        let first = s.editor(try #require(s.item("a"))), next = s.editor(try #require(s.item("b")))
        first.values.note = "带伞"
        s.t.reply("patchItem", EditWriteTests.conflict(EditSample.itemJSON("a", title: "雾川美术馆", sort: "a1", version: 2, extra: EditSample.place)))
        _ = await late(s, "patchItem") { await first.submit(env: s.env) }
        expectOnlyToast(s)
        next.values.title = "晚一点的午饭"
        _ = await next.keepMine(env: s.env)
        let onFirst = s.t.requests.filter { $0.0.method == .patch && $0.0.path?.hasSuffix("/items/a") == true }
        #expect(onFirst.count == 1, "后一项填的写到了前一项上")
        #expect(!onFirst.contains { $0.1?.contains("晚一点的午饭") == true })
    }

    @Test func aLateFailureIsSaidAndNotShownInTheNextSheet() async throws {
        let s = await EditWriteTests().setup()
        let first = s.editor(try #require(s.item("a")))
        first.values.note = "带伞"
        s.t.reply("patchItem", PagesSample.error(503, "unavailable"))
        _ = await late(s, "patchItem") { await first.submit(env: s.env) }
        expectOnlyToast(s, Copy.errorMessages["unavailable"])
        #expect(s.item("a")?.note == nil, "没存上的还画着")
    }

    @Test(arguments: ["deleteItem", "moveItem"]) func aLateDeleteOrMoveToo(_ op: String) async throws {
        let s = await EditWriteTests().setup()
        let item = try #require(s.item("a"))
        s.t.reply(op, EditWriteTests.conflict(EditSample.itemJSON("a", title: "雾川美术馆", sort: "a1", version: 2)))
        _ = await late(s, op) {
            op == "deleteItem" ? await s.edits.remove(item, env: s.env)
                : await s.edits.move(item, to: Moves.neighbour(item, in: s.day.value?.items ?? [], .down)!, env: s.env)
        }
        expectOnlyToast(s)
    }

    /// 又改入住日又改备注，两步之间关掉了：还是同一组改动，一次撤回两步都撤。
    @Test func bothStepsStayInOneGroupWhenTheSheetClosesBetweenThem() async throws {
        let p = try await EditCompleteTests().open(EditCompleteTests.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "带伞"
        // 备注存好了，正在读要挪去的那一天。
        p.t.onRequest = { [gate] op in if op == "getDay" { await gate.pass() } }
        let saving = Task { await p.save() }
        await gate.arrived()
        p.edits.reset()
        await gate.release()
        #expect(await saving.value == .done)
        #expect(p.server.done == ["patch", "move"] && p.server.groups.last == "cs-1", "第二步另起了一组，撤回只撤一半")
        #expect(p.said == "已保存，这一项在 12/12 周六")
    }

    /// 只存好了一半：说清哪一半，不叫人再点已经关掉的「保存」。
    @Test func aHalfSavedItemIsSaidWithoutTheSheet() async throws {
        let p = try await EditCompleteTests().open(EditCompleteTests.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "带伞"
        p.server.refuse(["move"])
        p.t.onRequest = { [gate] op in if op == "patchItem" { await gate.pass() } }
        let saving = Task { await p.save() }
        await gate.arrived()
        p.edits.reset()
        await gate.release()
        _ = await saving.value
        #expect(p.edits.error == nil && p.edits.half == nil)
        let said = try #require(p.said)
        #expect(said.contains("入住日没有改成") && !said.contains("再点"), "\(said)")
    }

    // MARK: - 这一天、路段

    @Test func aLateDayConflictIsAToast() async throws {
        let s = await EditWriteTests().setup()
        let day = try #require(s.day.value?.day)
        s.t.reply("patchDay", EditWriteTests.conflict(
            #"{"date":"2026-12-10","version":2,"drift":0,"item_count":3,"city":"星原","title":"改了","updated_by_member_id":"m2"}"#))
        _ = await late(s, "patchDay") { await s.edits.saveDay(day, patch: ["title": .string("雾川第一天")], env: s.env) }
        expectOnlyToast(s)
        // 后来那一天的「还是用我的」没有东西可写。
        #expect(await s.edits.useMineDay(env: s.env) == .failed)
    }

    @Test(arguments: ["upsertLeg", "deleteLeg"]) func aLateLegConflictIsAToast(_ op: String) async throws {
        let s = await EditWriteTests().setup(legs: [EditSample.legJSON(from: "a", to: "b")])
        let leg = try #require(s.day.value?.legs.first)
        s.t.reply(op, EditWriteTests.conflict(EditSample.legJSON(from: "a", to: "b", version: 5, minutes: "35")))
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: leg)
        let body = try #require(LegForm.upsertBody(LegForm.values(leg), target: target, currency: "JPY"))
        _ = await late(s, op) {
            op == "deleteLeg" ? await s.edits.removeLeg(leg, env: s.env)
                : await s.edits.saveLeg(body, existing: leg, date: "2026-12-10", env: s.env)
        }
        expectOnlyToast(s)
    }

    /// 两个人同时新加同一段（400 If-Match）也一样。
    @Test func aLateNewLegThatAlreadyExistsIsAToast() async throws {
        let s = await EditWriteTests().setup()
        let target = LegTarget(date: "2026-12-10", fromItemID: "a", toItemID: "b", leg: nil)
        s.t.reply("upsertLeg", .init(
            status: 400, body: #"{"error":{"code":"invalid_request","message":"x","details":{"fields":["If-Match"]}}}"#))
        s.t.reply("getDay", .init(status: 200, body: EditSample.day([EditSample.museum, EditSample.lunch],
                                                                    legs: [EditSample.legJSON(from: "a", to: "b", minutes: "35")])))
        let body = try #require(LegForm.upsertBody(LegFormValues(minutes: "16"), target: target, currency: "JPY"))
        _ = await late(s, "upsertLeg") { await s.edits.saveLeg(body, existing: nil, date: "2026-12-10", env: s.env) }
        expectOnlyToast(s)
    }

    // MARK: - 待整理

    /// 待整理的冲突也是整本书一份：落到后来那一张上，再点「删掉」删的是前一张。
    @Test(arguments: [true, false]) func theNextInboxPictureNeverActsOnTheFirst(_ deleting: Bool) async throws {
        let t = FakeTransport(), (store, env) = try await InboxStoreTests().loaded(t), first = store.items[0]
        let op = deleting ? "deleteAttachment" : "fileAttachment"
        t.reply(op, .init(status: 409, body: EditBSample.conflict(EditBSample.attachment("a1", version: 5))))
        t.onRequest = { [gate] name in if name == op { await gate.pass() } }
        let running = Task { deleting ? await store.remove(first) : await store.file(first, to: .init(_type: .booking, id: "k1")) }
        await gate.arrived()
        store.reset()
        store.reset()
        await gate.release()
        #expect(await running.value == false)
        #expect(store.shownConflict == nil && store.shownError == nil, "落到了后来那一张上")
        #expect(env.toasts.current?.message == Copy.errorCopy.conflictLate)
        #expect(await store.useMine() == false)
        #expect(t.requests.count { $0.0.path?.contains("/a1") == true } == 1)
    }
}
