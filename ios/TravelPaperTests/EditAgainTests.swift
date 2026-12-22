import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 编辑面板：存好一半之后再冲突、没动过的栏、丢了回答的那一步怎么撤回、放了几个备选的换类型、换了人的撤回。
extension EditCompleteTests {
    // MARK: - 「还是用我的」：我改过的都是我的，没动过的都是对方的

    /// 备注先存好，挪动没成；对方把备注改掉。存好的那一栏也是我改过的。
    @Test func keepingMineAfterTheFirstStepWasSavedKeepsThatStepToo() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "我的备注"
        p.server.refuse(["move"])
        #expect(await p.save() == .failed)
        p.server.refuse([])
        p.server.theirs(["note": .string("对方的备注"), "title": .string("星原旅舍")])
        #expect(await p.save() == .conflict)
        #expect(p.conflict.contains("对方的备注"))
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.note == "我的备注" && now.title == "星原旅舍" && now.date == "2026-12-12")
    }

    /// 选了「还是用我的」又冲突一次：第一次换成对方的那几栏，还是没动过的。
    @Test func aSecondConflictStillKnowsWhatIChanged() async throws {
        let p = try await open(Self.inn())
        p.model.values.note = "我的备注"
        p.server.theirs(["title": .string("星原旅舍")])
        #expect(await p.save() == .conflict)
        p.server.theirs(["title": .string("雾川旅舍"), "note": .string("对方的备注")])
        #expect(await p.keepMine() == .conflict)
        p.server.theirs(["title": .string("山间小屋")])
        #expect(await p.keepMine() == .conflict)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.title == "山间小屋" && now.note == "我的备注")
    }

    /// 存好一半之后又改回打开时的样子：也是我改的。
    @Test func puttingItBackAfterHalfWasSavedIsAChangeToo() async throws {
        let p = try await open(Self.inn(extra: "").replacingOccurrences(of: #""note":null"#, with: #""note":"原来的""#))
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "写错了"
        p.server.refuse(["move"])
        #expect(await p.save() == .failed)
        p.server.refuse([])
        p.model.values.note = "原来的"
        p.server.theirs(["title": .string("星原旅舍")])
        #expect(await p.save() == .conflict)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.note == "原来的" && now.title == "星原旅舍")
    }

    /// 改过、存上了、回答丢了，又改回打开时的样子：也是我改的。
    @Test func puttingItBackAfterALostAnswerIsAChangeToo() async throws {
        let p = try await open(Self.inn().replacingOccurrences(of: #""note":null"#, with: #""note":"原来的""#))
        p.model.values.note = "写错了"
        p.server.loseNext()
        #expect(await p.save() == .failed)
        p.model.values.note = "原来的"
        p.model.values.title = "星原旅舍"
        #expect(await p.save() == .conflict)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.note == "原来的" && now.title == "星原旅舍")
    }

    /// 冲突了（确定没存上）、又改回打开时的样子：就是没改，对方的留着。
    @Test func puttingItBackAfterAConflictIsNotAChange() async throws {
        let p = try await open(Self.inn().replacingOccurrences(of: #""note":null"#, with: #""note":"原来的""#))
        p.model.values.note = "写错了"
        p.model.values.title = "星原旅舍"
        p.server.theirs(["note": .string("对方的备注")])
        #expect(await p.save() == .conflict)
        p.model.values.note = "原来的"
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.note == "对方的备注" && now.title == "星原旅舍")
    }

    /// 加了一行没填的链接、多打了空格、没写金额只选了「每人」、换了种钟点的写法：都不算改过，对方改的留着。
    @Test func whatWouldNotBeWrittenIsNotAChange() async throws {
        let p = try await open(Self.inn())
        p.server.theirs(["links": .array([.object(["label": .string("新主页"), "url": .string("https://example.org/new")])]),
                         "title": .string("星原旅舍"), "stay": .object(["check_in_time": .string("17:00")])])
        p.model.values.links.append(LinkValues())
        p.model.values.title += " "
        p.model.values.stay.checkInTime = "1500"
        p.model.values.note = "带伞"
        #expect(await p.save() == .conflict)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.links.map(\.label) == ["新主页"] && now.title == "星原旅舍" && now.stay?.checkInTime == "17:00" && now.note == "带伞")

        let bare = try await open(Self.item("散步").replacingOccurrences(of: #"{"min":1000,"max":2000,"currency":"JPY"}"#, with: "null"))
        bare.server.theirs(["estimate": Self.money(3000, 5000, "JPY")])
        bare.model.values.estimate.perPerson = true
        bare.model.values.note = "带伞"
        #expect(await bare.save() == .conflict)
        #expect(await bare.keepMine() == .done)
        #expect(try bare.server.item.estimate?.max == 5000 && bare.server.item.note == "带伞")
    }

    /// 我把「玩」改成「住」并填了退房日，没碰日期；对方把它挪到了另一天。
    @Test func changingTheTypeDoesNotDragItBackToTheOldDay() async throws {
        let p = try await open(Self.item("山庄"))
        p.server.theirs(["date": .string("2026-12-12")])
        p.model.values.type = .stay
        p.model.values.stay.checkOut = "2026-12-13"
        #expect(await p.save() == .conflict)
        #expect(await p.keepMine() == .done)
        let now = try p.server.item
        #expect(now.date == "2026-12-12" && now._type == .stay && now.stay?.checkOutDate == "2026-12-13")
        #expect(p.server.done == ["patch"], "我没改日期，却挪了")
    }

    // MARK: - 丢了回答的那一步

    /// 第一步存上了、回答丢了：再点时认出来，找回它的改动组，第二步加进去，一次撤回两步都撤。
    @Test func undoCoversTheStepWhoseAnswerWasLost() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "带伞"
        p.server.loseNext()
        #expect(await p.save() == .failed)
        #expect(await p.save() == .done)
        #expect(p.server.done == ["patch", "move"] && p.server.groups == ["cs-1", "cs-1"])
        #expect(p.said == "已保存，这一项在 12/12 周六")
        await p.env.toasts.current?.undo?()
        #expect(p.t.requests.compactMap(\.0.path).filter { $0.hasSuffix("/revert") } == ["/api/v1/books/b/changes/cs-1/revert"])
    }

    /// 找不回那一组：提示只说撤得掉的那一半。
    @Test func whenThatGroupCannotBeFoundOnlyWhatCanBeUndoneIsSaid() async throws {
        let p = try await open(Self.inn())
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-12")
        p.model.values.note = "带伞"
        p.server.hideChanges()
        p.server.loseNext()
        #expect(await p.save() == .failed)
        #expect(await p.save() == .done)
        #expect(p.server.groups == ["cs-1", "cs-2"])
        #expect(p.said == "已保存，这一项在 12/12 周六。「撤回」只会改回入住日，别的改动要自己改回去。")
        #expect(p.env.toasts.current?.undo != nil)
    }

    /// 只有一步、回答丢了：认出来之后也能撤回；找不回那一组就不给「撤回」。
    @Test(arguments: [true, false]) func aSingleLostStepOffersUndoOnlyWhenItsGroupIsKnown(_ found: Bool) async throws {
        let p = try await open(Self.inn())
        p.model.values.note = "带伞"
        if !found { p.server.hideChanges() }
        p.server.loseNext()
        #expect(await p.save() == .failed)
        #expect(await p.save() == .done)
        #expect(p.said == "已保存" && (p.env.toasts.current?.undo != nil) == found)
    }

    /// 对方刚好改成和我一样的：要问，不当成我丢了回答的那次（不然「撤回」撤掉的是对方的）。
    @Test func theSameEditBySomeoneElseIsNotMistakenForMine() async throws {
        let p = try await open(Self.inn())
        p.server.theirs(["note": .string("带伞")])
        p.model.values.note = "带伞"
        #expect(await p.save() == .conflict)
        #expect(p.env.toasts.current?.undo == nil && p.server.done.isEmpty)
    }

    /// 我在另一台手机上挪到了同一天，还多住了两晚：不是这一次挪的，要问。
    @Test func movingToTheSameDayOnAnotherPhoneIsNotMistakenForThisOne() async throws {
        let p = try await open(Self.inn(date: "2026-12-12", out: "2026-12-14"))
        p.server.theirs(["date": .string("2026-12-11"), "stay": .object(["check_in_date": .string("2026-12-11"),
                                                                           "check_out_date": .string("2026-12-15")])], by: "m1")
        p.model.values.stay = ItemForm.changingCheckIn(p.model.values.stay, to: "2026-12-11")
        p.model.values.note = "带伞"
        #expect(await p.save() == .conflict)
        #expect(p.server.done.isEmpty)
        #expect(try p.server.item.stay?.checkOutDate == "2026-12-15", "没问就盖掉了")
    }

    // MARK: - 放了几个备选的换类型

    nonisolated static func options(chosen: Bool, stay: Bool = true) -> String {
        let night = stay ? #"{"check_in_date":"2026-12-11","check_out_date":"2026-12-13"}"# : "null"
        func one(_ id: String) -> String {
            #"{"id":"\#(id)","photo_ids":[],"name":"备选\#(id)","place":null,"estimate":null,"estimate_per_person":false,"links":[],"note":null,"stay":\#(night)}"#
        }
        return #","undecided":\#(!chosen),"decide_by":null,"chosen_candidate_id":\#(chosen ? "\"c1\"" : "null"),"candidates":[\#(one("c1")),\#(one("c2"))]"#
    }

    /// 定没定下来都换不了：保存之前就说清怎么办，不发出去。
    @Test(arguments: [false, true]) func aStayWithOptionsCannotChangeItsTypeAndSaysWhatToDo(_ chosen: Bool) async throws {
        let json = chosen ? Self.inn(extra: Self.options(chosen: true)) : Self.item("住哪", type: "stay", extra: Self.options(chosen: false))
        let p = try await open(json)
        p.model.values.type = .food
        #expect(await p.save() == .failed)
        #expect(p.model.errors[.type]?.hasPrefix("这一项放了几个备选") == true && p.model.errors[.type]?.contains("另加一项") == true)
        #expect(p.server.done.isEmpty && p.t.requests.filter { $0.0.method != .get }.isEmpty)
        // 换回来就能存别的。
        p.model.values.type = .stay
        p.model.values.note = "带伞"
        #expect(await p.save() == .done)
    }

    /// 备选没有住宿和交通的，在能放备选的几种之间能换；换成「买」不行。
    @Test func optionsWithoutDetailsCanChangeAmongTheTypesThatAllowThem() throws {
        let item = try EditSample.item(Self.item("去哪吃", type: "food", extra: Self.options(chosen: false, stay: false)))
        #expect(ItemForm.typeBlocked(item, to: .sight) == nil && ItemForm.typeBlocked(item, to: .food) == nil)
        #expect(ItemForm.typeBlocked(item, to: .shop) != nil && ItemForm.typeBlocked(item, to: .other) != nil)
        #expect(ItemForm.typeBlocked(try EditSample.item(Self.inn()), to: .food) == nil)
    }

    // MARK: - 换了人的「撤回」

    /// 提示还在、换了人登录：点「撤回」不发；点下去之后才换的，结果不给新的人看。
    @Test(arguments: [true, false]) func undoIsNotSentOrShownToAnotherPerson(_ before: Bool) async throws {
        let p = try await open(Self.inn()), env = p.env
        p.model.values.note = "带伞"
        #expect(await p.save() == .done)
        try await expectUndoStaysMine(p.t, env, before: before)
    }

    /// 附件、页面、手记这些共用的「撤回」也一样。
    @Test(arguments: [true, false]) func theSharedUndoIsNotSentOrShownToAnotherPerson(_ before: Bool) async throws {
        let t = FakeTransport(), env = LedgerSafetyTests().env(t)
        var read = 0
        env.toasts.show("已保存", undo: ChangeSets.undoAction("cs-1", bookID: "b", env: env) { read += 1 })
        try await expectUndoStaysMine(t, env, before: before)
        #expect(read == 0, "替新的人重读了")
    }

    private func expectUndoStaysMine(_ t: FakeTransport, _ env: AppEnvironment, before: Bool) async throws {
        let undo = try #require(env.toasts.current?.undo), said = env.toasts.current?.message
        if before {
            env.outbox.owner = { "u2" }
        } else {
            t.onRequest = { op in if op == "revertChangeSet" { await MainActor.run { env.outbox.owner = { "u2" } } } }
        }
        await undo()
        #expect(t.requests.count { $0.0.path?.hasSuffix("/revert") == true } == (before ? 0 : 1))
        #expect(env.toasts.current?.message == said, "给新的人看了结果")
    }
}
