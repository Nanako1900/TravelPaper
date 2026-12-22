import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 第 6 段 A 的样本：改动组、操作、对比的条目、版本。都是虚构的示例之旅。
enum ChangeSample {
    static let people = People(me: "me", names: ["me": "阿树", "he": "小禾"],
                               book: MoneyBook(localCurrency: "JPY", settleCurrency: "CNY"))
    static let names = NameContext(me: "m1", names: ["m1": "阿树", "m2": "小禾"], timeZone: "Asia/Tokyo")

    static func decode<T: Decodable>(_ json: String, as: T.Type = T.self) throws -> T {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { d in
            try FlexibleISO8601().decode(try d.singleValueContainer().decode(String.self))
        }
        return try decoder.decode(T.self, from: Data(json.utf8))
    }

    static func actor(_ member: String = "he", mcp: Bool = false, client: String? = nil) -> String {
        #"{"member_id":"\#(member)","via":"\#(mcp ? "mcp" : "web")","ai_connection_id":\#(mcp ? "\"c1\"" : "null"),"client_name":\#(client.map { "\"\($0)\"" } ?? "null")}"#
    }

    static func op(_ id: String = "o1", entity: String = "item", action: String = "update", title: String? = "竹林步道",
                   fields: String = "[]", reverted: Bool = false, date: String? = nil) -> String {
        let t = title.map { "\"\($0)\"" } ?? "null"
        let d = date.map { #","date":"\#($0)""# } ?? ""
        return #"{"id":"\#(id)","entity":"\#(entity)","entity_id":"e-\#(id)","action":"\#(action)","title":\#(t),"fields":\#(fields),"reverted":\#(reverted)\#(d)}"#
    }

    static func set(_ id: String = "cs1", actor: String = actor("me"), summary: String? = nil, status: String = "applied",
                    opCount: Int = 1, ops: [String] = [op()]) -> String {
        let s = summary.map { "\"\($0)\"" } ?? "null"
        return #"{"id":"\#(id)","book_id":"b","created_at":"2026-11-30T21:00:00Z","actor":\#(actor),"summary":\#(s),"status":"\#(status)","op_count":\#(opCount),"pre_snapshot_id":null,"ops":[\#(ops.joined(separator: ","))]}"#
    }

    static func list(_ sets: [String], next: String? = nil) -> String {
        #"{"items":[\#(sets.joined(separator: ","))],"next_cursor":\#(next.map { "\"\($0)\"" } ?? "null")}"#
    }

    static func changeOp(_ json: String) throws -> ChangeOp { try decode(json) }

    static func entry(entity: String = "item", id: String? = "1", date: String? = nil, kind: String = "modify",
                      title: String? = "竹林步道", fields: String = #"[{"name":"note","before":"a","after":"b"}]"#,
                      changeSet: String? = nil, actor: String? = nil, version: Int = 3,
                      effects: String? = nil) -> String {
        let idPart = id.map { "\"\($0)\"" } ?? "null"
        let datePart = date.map { #","date":"\#($0)""# } ?? ""
        let t = title.map { "\"\($0)\"" } ?? "null"
        let cs = changeSet.map { "\"\($0)\"" } ?? "null"
        let e = effects.map { #","balance_effects":\#($0)"# } ?? ""
        return #"{"entity":"\#(entity)","entity_id":\#(idPart)\#(datePart),"kind":"\#(kind)","title":\#(t),"fields":\#(fields),"count":1,"change_set_id":\#(cs),"actor":\#(actor ?? "null"),"version":\#(version)\#(e)}"#
    }

    static func compareEntry(_ json: String) throws -> CompareEntry { try decode(json) }

    static func snapshot(_ id: String = "s1", kind: String = "manual", name: String? = nil, by: String? = nil,
                         at: String = "2026-12-18T13:30:00Z", final: Bool = false, changeSet: String? = nil,
                         diff: Int = 0) -> String {
        let n = name.map { "\"\($0)\"" } ?? "null"
        let b = by.map { "\"\($0)\"" } ?? "null"
        let c = changeSet.map { "\"\($0)\"" } ?? "null"
        return #"{"id":"\#(id)","book_id":"b","created_at":"\#(at)","kind":"\#(kind)","name":\#(n),"created_by_member_id":\#(b),"change_set_id":\#(c),"is_current_final":\#(final),"diff_to_now":\#(diff)}"#
    }

    static func snap(_ id: String = "s1", kind: String = "manual", name: String? = nil, by: String? = nil,
                     final: Bool = false, changeSet: String? = nil) throws -> Snapshot {
        try decode(snapshot(id, kind: kind, name: name, by: by, final: final, changeSet: changeSet))
    }
}

// MARK: - features/changes/describe.test.ts

@Suite struct DescribeChangesTests {
    let people = ChangeSample.people

    @Test func namesPeopleAndAnAIAsSomeonesAINeverAsAMember() {
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "he"), people) == "小禾")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "me"), people) == "你")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "he", viaAI: true, client: "Claude"), people) == "小禾的 AI（Claude）")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "he", viaAI: true), people) == "小禾的 AI")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "me", viaAI: true), people) == "你的 AI")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "me", viaAI: true, client: "Claude"), people) == "你的 AI（Claude）")
        #expect(ChangeDescribe.actorLabel(ChangeBy(memberID: "gone"), people) == "有人")
        #expect(ChangeDescribe.ownerName("he", people) == "小禾")
    }

    @Test func wordsEveryKindOfValueNeverRawJSON() {
        let f = { (field: String, v: ChangeJSON) in ChangeDescribe.formatValue(field, v, people) }
        #expect(f("note", .null) == "空")
        #expect(f("note", .string("")) == "空")
        #expect(f("assignee_member_id", .string("he")) == "小禾")
        #expect(f("assignee_member_id", .string("gone")) == "有人")
        #expect(f("status", .string("dropped")) == "不用了")
        #expect(f("status", .string("brand_new")) == "brand_new")
        #expect(f("due_date", .string("2027-01-08")) == "1/8")
        #expect(f("time", .object(["kind": .string("range"), "start": .string("09:00"), "end": .string("10:30")])) == "9:00–10:30")
        #expect(f("time", .object(["kind": .string("none")])) == "不定时")
        #expect(f("time", .object(["kind": .string("exact"), "start": .string("08:30")])) == "8:30")
        #expect(f("time", .object(["kind": .string("period"), "label": .string("下午")])) == "下午")
        #expect(f("paid", .object(["amount": .int(14400), "currency": .string("JPY")]))
                == MoneyFormat.format(MoneyValue(amount: 14400, currency: "JPY"), book: people.book))
        #expect(f("highlight", .bool(true)) == "是")
        #expect(f("highlight", .bool(false)) == "否")
        #expect(f("minutes", .int(35)) == "35 分钟")
        #expect(f("links", .array([.object([:]), .object([:])])) == "2 项")
        #expect(f("transport", .object(["from": .string("a")])) == "有改动")
        #expect(f("place", .object(["name": .string("星原早市"), "address": .null])) == "星原早市")
        #expect(f("rate", .string("0.0485")) == "0.0485")
        #expect(f("sort", .int(3)) == "3")
    }

    @Test func labelsFieldsInChineseWithAFallback() {
        #expect(ChangeDescribe.fieldLabel("due_date") == "最晚哪天订")
        #expect(ChangeDescribe.fieldLabel("some_new_field") == "其他内容")
        #expect(ChangeDescribe.fieldLine(ChangedField(name: "time", before: .object(["kind": .string("exact"), "start": .string("08:30")]),
                                                      after: .object(["kind": .string("exact"), "start": .string("09:00")])),
                                         people) == "时间：8:30 → 9:00")
    }

    @Test func namesAnUntitledOperationByItsEntity() {
        #expect(ChangeDescribe.opTitle(OpLike(entity: "leg", title: nil)) == "一条路段")
        #expect(ChangeDescribe.opTitle(OpLike(entity: "item", title: "早市")) == "早市")
        #expect(ChangeDescribe.opTitle(OpLike(entity: "spaceship", title: nil)) == "一条内容")
    }

    @Test func phrasesOneOperationWithItsKindTitleAndChangedFields() throws {
        let p = { (json: String) throws in ChangeDescribe.phraseOp(try ChangeSample.changeOp(json)) }
        #expect(try p(ChangeSample.op(fields: #"[{"name":"time","before":null,"after":null}]"#)) == "改了日程「竹林步道」的时间")
        #expect(try p(ChangeSample.op(entity: "booking", action: "delete", title: "办电话卡")) == "删了预订「办电话卡」")
        #expect(try p(ChangeSample.op(entity: "leg", action: "create", title: nil)) == "加了一条路段")
        #expect(try p(ChangeSample.op(action: "move")) == "挪了日程「竹林步道」")
        let city = #"[{"name":"city","before":"雾川","after":"星原"}]"#
        #expect(try p(ChangeSample.op(entity: "day", title: "到雾川", fields: city, date: "2030-12-29")) == "改了 12/29 的城市")
        #expect(try p(ChangeSample.op(entity: "day", title: "到雾川", date: "2030-12-29")) == "改了 12/29 这一天")
        #expect(ChangeDescribe.opTitle(OpLike(entity: "day", title: "到雾川", date: "2030-12-29")) == "12/29 这一天")
        #expect(try p(ChangeSample.op(entity: "journal", title: nil, date: "2030-12-30")) == "改了 12/30 的手记")
        #expect(try p(ChangeSample.op(entity: "journal", action: "create", title: nil, date: "2030-12-30")) == "加了 12/30 的手记")
        #expect(ChangeDescribe.opTitle(OpLike(entity: "journal", title: nil, date: "2030-12-30")) == "12/30 的手记")
        // 排序键不算一个字段；最多说三个。
        let many = #"[{"name":"sort","before":1,"after":2},{"name":"time","before":null,"after":null},{"name":"note","before":null,"after":"x"},{"name":"place","before":null,"after":null},{"name":"type","before":null,"after":null}]"#
        #expect(try p(ChangeSample.op(fields: many)) == "改了日程「竹林步道」的时间、备注、地点")
    }

    @Test func hasAProperWordForEveryEntityAndForTheFieldsOfPagesJournalsAttachmentsAndTransfers() {
        for entity in ["page", "journal", "attachment", "transfer", "rate", "day"] {
            #expect(ChangeDescribe.entityWord(entity) != "内容")
        }
        for field in ["body_md", "pinned_date", "filename", "target", "visibility", "from_member_id", "to_member_id"] {
            #expect(ChangeDescribe.fieldLabel(field) != "其他内容")
        }
    }

    @Test func phrasesSeveralOperationsAsACountWithAFewTitles() throws {
        let ops = try ["a", "b", "c"].map { try ChangeSample.changeOp(ChangeSample.op($0, title: $0)) }
        #expect(ChangeDescribe.phraseOps(ops) == "改了 3 处：「a」、「b」等")
        #expect(ChangeDescribe.phraseOps(Array(ops.prefix(2))) == "改了 2 处：「a」、「b」")
        #expect(ChangeDescribe.phraseOps([]) == "改了 0 处")
        // 列表只带了前几处：按 op_count 说。
        #expect(ChangeDescribe.phraseOps(Array(ops.prefix(2)), total: 25) == "改了 25 处：「a」、「b」等")
        // 一处：照那一处说。
        #expect(ChangeDescribe.phraseOps(Array(ops.prefix(1)), total: 1) == "改了日程「a」")
        // 没有标题的几处：只说几处。
        let legs = try ["x", "y"].map { try ChangeSample.changeOp(ChangeSample.op($0, entity: "leg", action: "create", title: nil)) }
        #expect(ChangeDescribe.phraseOps(legs) == "改了 2 处")
    }

    @Test func showsOnlyAnAIsOwnSentenceNeverAServerSentenceOnAWebSave() {
        #expect(ChangeDescribe.aiSummary(viaAI: false, summary: "update item") == nil)
        #expect(ChangeDescribe.aiSummary(viaAI: true, summary: "排好了第 3 天") == "排好了第 3 天")
        #expect(ChangeDescribe.aiSummary(viaAI: true, summary: nil) == nil)
    }

    @Test func namesTransfersAndRates() {
        #expect(ChangeDescribe.phraseOp(OpLike(entity: "transfer", title: nil), action: "create", fields: []) == "加了一条转账")
        #expect(ChangeDescribe.phraseOp(OpLike(entity: "rate", title: "JPY"), action: "update", fields: ["rate"])
                == "改了汇率「JPY」的数值")
    }

    @Test func onlyAppliedOrPartlyRevertedGroupsCanBeUndone() {
        #expect(ChangeDescribe.canUndo(.applied))
        #expect(ChangeDescribe.canUndo(.partiallyReverted))
        #expect(!ChangeDescribe.canUndo(.held))
        #expect(!ChangeDescribe.canUndo(.reverted))
        #expect(!ChangeDescribe.canUndo(.discarded))
    }

    /// 契约的 ChangeValue 可以是任何 JSON：null、数组里的 null、对象里为 null 的键都要读得出来（生成器以前读不出来，整个列表失败）。
    @Test func readsAnyJSONValueIncludingNulls() throws {
        let fields = #"[{"name":"place","before":null,"after":{"name":"星原早市","address":null,"maps_url":null}},{"name":"links","before":[null,{"url":"https://example.org"}],"after":[]},{"name":"amount","before":1.5,"after":2}]"#
        let list: ChangeSetList = try ChangeSample.decode(ChangeSample.list([ChangeSample.set(ops: [ChangeSample.op(fields: fields)])]))
        let f = list.items[0].ops[0].fields.map(ChangedField.init)
        #expect(f[0].before == .null)
        #expect(f[0].after == .object(["name": .string("星原早市"), "address": .null, "maps_url": .null]))
        #expect(f[1].before == .array([.null, .object(["url": .string("https://example.org")])]))
        #expect(f[2].before == .double(1.5))
        #expect(f[2].after == .int(2))
        #expect(ChangeDescribe.fieldLine(f[0], people) == "地点：空 → 星原早市")
    }
}

// MARK: - features/history/snapshotName.test.ts、pages/history/compareView.test.ts

@Suite struct HistoryLogicTests {
    let names = ChangeSample.names

    @Test func keepsAGivenName() throws {
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "manual", name: "订完酒店"), names) == "订完酒店")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "final", name: "大家都同意了"), names) == "大家都同意了")
    }

    /// 2026-12-18 13:30 UTC 是东京的 12/18 22:30。
    @Test func namesAutomaticVersionsFromTheirCauseAndTimeInTheBooksZone() throws {
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "auto_ai", by: "m2"), names) == "小禾的 AI 改动前 · 12/18 22:30")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "auto_ai", by: "m1"), names) == "你的 AI 改动前 · 12/18 22:30")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "auto_daily"), names) == "12/18 当天第一次改动前")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "auto_restore"), names) == "恢复前 · 12/18 22:30")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "auto_import"), names) == "导入前 · 12/18 22:30")
        #expect(HistoryLogic.snapshotName(try ChangeSample.snap(kind: "final"), names) == "定稿 · 12/18")
    }

    @Test func marksADefinitiveVersionInThePickers() throws {
        #expect(HistoryLogic.pickerLabel(try ChangeSample.snap(kind: "final", name: "出发前定稿", final: true), names)
                == "出发前定稿（定稿）")
        #expect(HistoryLogic.pickerLabel(try ChangeSample.snap(kind: "manual", name: "订完酒店"), names) == "订完酒店")
    }

    @Test func wordsFieldsOldToNewAndLeavesTheSortKeyOutFlaggingAReorderInstead() throws {
        let e = try ChangeSample.compareEntry(ChangeSample.entry(
            fields: #"[{"name":"date","before":"2027-01-01","after":"2027-01-02"},{"name":"sort","before":"a001","after":"a009"}]"#))
        #expect(HistoryLogic.entryFields(e).map { ChangeDescribe.fieldLine($0, ChangeSample.people) } == ["日期：1/1 → 1/2"])
        #expect(HistoryLogic.reordered(e))
        #expect(!HistoryLogic.reordered(try ChangeSample.compareEntry(ChangeSample.entry())))
        #expect(!HistoryLogic.reordered(try ChangeSample.compareEntry(ChangeSample.entry(
            kind: "remove", fields: #"[{"name":"sort","before":"a","after":null}]"#))))
    }

    @Test func showsAModifyOfOnlyTheDateOrTheOrderAsAMove() throws {
        #expect(HistoryLogic.displayKind(try ChangeSample.compareEntry(ChangeSample.entry(
            fields: #"[{"name":"sort","before":"a","after":"b"}]"#))) == .move)
        #expect(HistoryLogic.displayKind(try ChangeSample.compareEntry(ChangeSample.entry())) == .modify)
        #expect(HistoryLogic.displayKind(try ChangeSample.compareEntry(ChangeSample.entry(
            kind: "add", fields: #"[{"name":"date","before":null,"after":"2027-01-01"}]"#))) == .add)
    }

    @Test func keysAnEntryByEntityAndIdAndADayByItsDate() throws {
        #expect(HistoryLogic.entryKey(try ChangeSample.compareEntry(ChangeSample.entry())) == "item:1")
        #expect(HistoryLogic.entryKey(try ChangeSample.compareEntry(ChangeSample.entry(entity: "day", id: nil, date: "2027-01-02")))
                == "day:2027-01-02")
    }

    @Test func breaksTheDifferencesDown() throws {
        let sort = #"[{"name":"sort","before":"a","after":"b"}]"#
        let list = try [
            ChangeSample.entry(kind: "add"), ChangeSample.entry(entity: "leg", kind: "add"), ChangeSample.entry(kind: "remove"),
            ChangeSample.entry(fields: sort), ChangeSample.entry(entity: "booking"), ChangeSample.entry(entity: "expense"),
            ChangeSample.entry(entity: "transfer", kind: "add"), ChangeSample.entry(entity: "journal"),
            ChangeSample.entry(entity: "attachment"),
        ].map(ChangeSample.compareEntry)
        #expect(HistoryLogic.breakdown(list) == "行程 新增 2 · 删除 1 · 挪动 1 · 预订 1 处 · 账本 2 处 · 页面 1 处 · 文件 1 处")
        #expect(HistoryLogic.breakdown([]) == "")
    }

    @Test func groupsDifferencesByTheComparisonsChangeSetsInItsOrder() throws {
        let web = ChangeSample.actor("m2")
        let ai = ChangeSample.actor("m3", mcp: true, client: "Claude")
        let a = try ChangeSample.compareEntry(ChangeSample.entry(id: "1", changeSet: "cs1", actor: web))
        let b = try ChangeSample.compareEntry(ChangeSample.entry(entity: "leg", id: "2", changeSet: "cs1", actor: web))
        let c = try ChangeSample.compareEntry(ChangeSample.entry(id: "3"))
        let d = try ChangeSample.compareEntry(ChangeSample.entry(id: "4", changeSet: "cs2", actor: ai))
        let sets: [CompareChangeSet] = try ChangeSample.decode(#"""
        [{"id":"cs2","actor":\#(ai),"via_ai":true,"summary":"排了第二天","created_at":"2026-12-29T03:40:00Z"},
         {"id":"cs1","actor":\#(web),"via_ai":false,"summary":null,"created_at":"2026-12-29T03:41:00Z"},
         {"id":"cs3","actor":\#(web),"via_ai":false,"summary":null,"created_at":"2026-12-29T03:42:00Z"}]
        """#)
        let groups = HistoryLogic.groupBySet(sets, [a, b, c, d])
        #expect(groups.map(\.changeSetID) == ["cs2", "cs1"])
        #expect(groups[0].entries == [d])
        #expect(groups[0].summary == "排了第二天")
        #expect(groups[0].by == ChangeBy(memberID: "m3", viaAI: true, client: "Claude"))
        #expect(groups[1].entries == [a, b])
        // 谁、什么时候、经 AI。
        let map = Dictionary(uniqueKeysWithValues: sets.map { ($0.id, $0) })
        let people = People(me: "m1", names: ["m2": "小禾", "m3": "团团"], book: ChangeSample.people.book)
        #expect(HistoryLogic.byLine(d, sets: map, people: people, timeZone: "Asia/Tokyo") == "团团的 AI（Claude） · 12/29 12:40 · 经 AI")
        #expect(HistoryLogic.byLine(a, sets: map, people: people, timeZone: "Asia/Tokyo") == "小禾 · 12/29 12:41")
        #expect(HistoryLogic.byLine(c, sets: map, people: people, timeZone: "Asia/Tokyo") == "说不清是哪一次改的")
    }

    @Test func saysWhyEachSkippedRestoreWasSkipped() throws {
        let skipped: [RestoreSkipped] = try ChangeSample.decode(#"""
        [{"entity":"item","entity_id":"1","date":null,"reason":"conflict"},
         {"entity":"leg","entity_id":"2","date":null,"reason":"referenced"},
         {"entity":"expense","entity_id":"3","date":null,"reason":"settled"}]
        """#)
        let titles = ["item:1": "竹林步道", "leg:2": "一条路段", "expense:3": "晚饭"]
        #expect(HistoryLogic.skippedLine(skipped) { titles[HistoryLogic.entryKey($0)] ?? "" }
                == "「竹林步道」之后又被改过；「一条路段」还有别的内容在用它；「晚饭」账已经结清")
    }

    @Test func defaultsFromToTheFinalElseTheEarliestVersion() throws {
        let new = try ChangeSample.snap("new"), old = try ChangeSample.snap("old")
        let final = try ChangeSample.snap("final", kind: "final", name: "x", final: true)
        #expect(HistoryLogic.defaultFrom([new, final, old])?.id == "final")
        #expect(HistoryLogic.defaultFrom([new, old])?.id == "old")
        #expect(HistoryLogic.defaultFrom([]) == nil)
    }

    @Test func findsTheSnapshotAWholeVersionRestoreSavedFirstAndTellsAPastFinal() throws {
        let list = try [ChangeSample.snap("a", kind: "auto_restore", changeSet: "cs2"),
                        ChangeSample.snap("b", kind: "auto_restore", changeSet: "cs1")]
        #expect(HistoryLogic.preRestoreSnapshot(list, changeSet: "cs1")?.id == "b")
        #expect(HistoryLogic.preRestoreSnapshot(list, changeSet: nil) == nil)
        #expect(HistoryLogic.pastFinal(try ChangeSample.snap(kind: "final", name: "x")))
        #expect(!HistoryLogic.pastFinal(try ChangeSample.snap(kind: "final", name: "x", final: true)))
        #expect(!HistoryLogic.pastFinal(try ChangeSample.snap(kind: "manual")))
    }

    @Test func sumsEachPersonsBalanceEffectOverTheLedgerDifferences() throws {
        let one = try ChangeSample.compareEntry(ChangeSample.entry(entity: "expense", effects:
            #"[{"member_id":"m1","delta":{"amount":1000,"currency":"CNY"}},{"member_id":"m2","delta":{"amount":-1000,"currency":"CNY"}}]"#))
        let two = try ChangeSample.compareEntry(ChangeSample.entry(entity: "expense", id: "2", effects:
            #"[{"member_id":"m1","delta":{"amount":-1000,"currency":"CNY"}},{"member_id":"m2","delta":{"amount":-500,"currency":"CNY"}}]"#))
        let effects = HistoryLogic.balanceEffects([one, two])
        #expect(effects.map(\.memberID) == ["m2"])
        #expect(effects.first?.delta == MoneyValue(amount: -1500, currency: "CNY"))
    }

    @Test func wordsTheBranchesTheWebComposes() throws {
        #expect(HistoryLogic.changedSince(total: 6, ai: 5) == "之后改了 6 处，其中 5 处经 AI")
        #expect(HistoryLogic.changedSince(total: 2, ai: 0) == "之后改了 2 处，都是手动改的")
        #expect(HistoryLogic.summary(total: 7, ai: 6) == "一共 7 处，其中 6 处经 AI")
        #expect(HistoryLogic.summary(total: 1, ai: 0) == "一共 1 处")
        #expect(HistoryLogic.diffToNow(0) == "和现在一样")
        #expect(HistoryLogic.diffToNow(6) == "和现在差 6 处")
        #expect(HistoryLogic.restored(2) == "恢复了 2 处。")
        #expect(HistoryLogic.restored(0) == "一处都没有恢复。")
        let base: Components.Schemas.Baseline = try ChangeSample.decode(#"{"snapshot_id":"s","set_at":"2026-11-29T01:00:00Z","set_by_member_id":"m2","changes_since":6,"ai_changes_since":5,"highlights":[]}"#)
        #expect(HistoryLogic.finalOn(base, names) == "小禾定稿于 11/29")
        var nobody = base
        nobody.setByMemberId = nil
        #expect(HistoryLogic.finalOn(nobody, names) == "定稿于 11/29")
    }

    @Test func checksTheNameOfAVersion() {
        #expect(SaveVersionForm.error("") == "写个名字，之后好找。")
        #expect(SaveVersionForm.error("   ") == "写个名字，之后好找。")
        #expect(SaveVersionForm.error(String(repeating: "长", count: 40)) == nil)
        #expect(SaveVersionForm.error(String(repeating: "长", count: 41)) == "名字太长了，最多 40 个字。")
        #expect(SaveVersionForm.error("  订完酒店  ") == nil)
        // 按码点数：一家人的表情是 7 个码点，6 个就过了 40。
        #expect(SaveVersionForm.error(String(repeating: "👨‍👩‍👧‍👦", count: 6)) == "名字太长了，最多 40 个字。")
        #expect(SaveVersionForm.error(String(repeating: "👨‍👩‍👧‍👦", count: 5)) == nil)
    }
}

// MARK: - 写入（假接口）

@Suite @MainActor struct ActivityWriteTests {
    static let revertedHeader = ["X-Change-Set": "cs9"]

    static func revertReply(_ results: String, changeSet: Bool = true) -> FakeTransport.Reply {
        let cs = changeSet ? ChangeSample.set("cs9", ops: [ChangeSample.op("o9")]) : "null"
        return .init(status: 200, body: #"{"change_set":\#(cs),"results":\#(results)}"#,
                     headers: changeSet ? revertedHeader : [:])
    }

    func header(_ t: FakeTransport, _ i: Int, _ name: String) -> String? { EditBSample.header(t.requests[i].0, name) }

    @Test func undoesAWholeGroupWithItsHeadersAndTheUndoCanBeUndone() async throws {
        let t = FakeTransport()
        t.reply("revertChangeSet", Self.revertReply(#"[{"op_id":"o1","outcome":"reverted","reason":null},{"op_id":"o2","outcome":"reverted","reason":null}]"#))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        let result = try #require(await store.revert("cs1"))
        #expect(result.revertedCount == 2)
        #expect(result.changeSet == "cs9")
        let (request, body) = t.requests[0]
        #expect(request.method == .post)
        #expect(request.path == "/api/v1/books/b/changes/cs1/revert")
        #expect(header(t, 0, "X-TP-CSRF") == "session")
        #expect(header(t, 0, "Idempotency-Key")?.isEmpty == false)
        #expect(try EditBSample.json(body).isEmpty)
        #expect(env.toasts.current?.message == "已撤回 2 处")
        #expect(env.toasts.current?.undo != nil)
        #expect(store.outcomes["cs1"] == result)
        // 撤回本身也能撤回：整组撤回 cs9。
        t.reply("revertChangeSet", Self.revertReply(#"[{"op_id":"o9","outcome":"reverted","reason":null}]"#))
        await env.toasts.current?.undo?()
        #expect(t.requests[1].0.path == "/api/v1/books/b/changes/cs9/revert")
        #expect(env.toasts.current?.message == "已撤回")
    }

    @Test func undoesSelectedOperationsAndReportsTheSkippedOnes() async throws {
        let t = FakeTransport()
        t.reply("revertChangeSet", Self.revertReply(#"[{"op_id":"o1","outcome":"reverted","reason":null},{"op_id":"o2","outcome":"skipped","reason":"changed_since"}]"#))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        let result = try #require(await store.revert("cs1", opIDs: ["o1", "o2"]))
        #expect(try EditBSample.json(t.requests[0].1)["op_ids"] as? [String] == ["o1", "o2"])
        #expect(result.skippedIDs == ["o2"])
        #expect(env.toasts.current?.message == "已撤回 1 处")
    }

    @Test func saysNothingWasUndoneWhenEverythingWasChangedSince() async throws {
        let t = FakeTransport()
        t.reply("revertChangeSet", Self.revertReply(#"[{"op_id":"o1","outcome":"skipped","reason":"changed_since"}]"#,
                                                    changeSet: false))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        let result = try #require(await store.revert("cs1"))
        #expect(result.changeSet == nil)
        #expect(env.toasts.current?.message == "没能撤回：之后又被改过")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func aFailedUndoSaysWhyInChinese() async {
        let t = FakeTransport()
        t.reply("revertChangeSet", .init(status: 409, body: #"{"error":{"code":"book_archived","message":"archived","details":{}}}"#))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        #expect(await store.revert("cs1") == nil)
        #expect(env.toasts.current?.message == ErrorText.text(for: APIError(status: 409, code: .bookArchived, message: "")))
        #expect(env.toasts.current?.message.contains("archived") == false)
    }

    @Test func offlineAnUndoNeedsTheNetwork() async {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        #expect(await store.revert("cs1") == nil)
        #expect(env.toasts.current?.message.isEmpty == false)
    }

    @Test func confirmsMyHeldGroupAndKeepsWhatWasSkipped() async throws {
        let t = FakeTransport()
        let held = ChangeSample.set("h1", actor: ChangeSample.actor("me", mcp: true, client: "Claude"),
                                    summary: "早市改到 9 点", status: "held", opCount: 2,
                                    ops: [ChangeSample.op("o1", title: "早市"), ChangeSample.op("o2", action: "delete", title: "买点心")])
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([held])))
        let confirmed = ChangeSample.set("h1", actor: ChangeSample.actor("me", mcp: true), status: "applied", opCount: 1,
                                         ops: [ChangeSample.op("o1", title: "早市")])
            .replacingOccurrences(of: #""ops":"#, with: #""skipped":[{"op_id":"o2","outcome":"skipped","reason":"changed_since"}],"ops":"#)
        t.reply("confirmChangeSet", .init(status: 200, body: confirmed, headers: ["X-Change-Set": "h1"]))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        await store.held.load()
        let cs = try #require(store.heldItems.first)
        #expect(t.requests[0].0.path?.contains("status=held") == true)
        await store.confirm(cs, text: "早市改到 9 点", ops: cs.ops)
        let request = t.requests[1].0
        #expect(request.path == "/api/v1/books/b/changes/h1/confirm")
        #expect(EditBSample.header(request, "X-TP-CSRF") == "session")
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(env.toasts.current?.message == "生效了 1 处，跳过了 1 处")
        #expect(env.toasts.current?.undo != nil)
        #expect(store.confirmed?.applied == 1)
        #expect(store.confirmed?.skipped.map(\.opId) == ["o2"])
    }

    @Test func confirmingWhenNothingTookEffectOffersNoUndo() async throws {
        let t = FakeTransport()
        let discarded = ChangeSample.set("h1", actor: ChangeSample.actor("me", mcp: true), status: "discarded", opCount: 1)
            .replacingOccurrences(of: #""ops":"#, with: #""skipped":[{"op_id":"o1","outcome":"skipped","reason":"settled"}],"ops":"#)
        t.reply("confirmChangeSet", .init(status: 200, body: discarded))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        let cs: ChangeSetEntry = try ChangeSample.decode(ChangeSample.set("h1", status: "held"))
        await store.confirm(cs, text: "x", ops: cs.ops)
        #expect(env.toasts.current?.message == "一处都没生效：这期间都有人改过")
        #expect(env.toasts.current?.undo == nil)
        #expect(store.confirmed?.applied == 0)
    }

    @Test func aForbiddenDecisionStopsOfferingTheButtons() async throws {
        let t = FakeTransport()
        t.reply("discardChangeSet", .init(status: 403, body: #"{"error":{"code":"forbidden","message":"x","details":{}}}"#))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        let cs: ChangeSetEntry = try ChangeSample.decode(ChangeSample.set("h2", status: "held"))
        await store.discard(cs)
        #expect(t.requests[0].0.path == "/api/v1/books/b/changes/h2/discard")
        #expect(store.forbidden.contains("h2"))
        #expect(env.toasts.current == nil)
    }

    @Test func discardsMyHeldGroup() async throws {
        let t = FakeTransport()
        t.reply("discardChangeSet", .init(status: 200, body: ChangeSample.set("h1", status: "discarded")))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        let cs: ChangeSetEntry = try ChangeSample.decode(ChangeSample.set("h1", status: "held"))
        await store.discard(cs)
        #expect(env.toasts.current?.message == "已丢弃")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func restoresOneDeletionFromTheTrashAndTheRestoreCanBeUndone() async throws {
        let t = FakeTransport()
        t.reply("listTrash", .init(status: 200, body: #"{"items":[{"entity":"item","id":"t1","entity_id":"i7","title":"竹林步道","deleted_at":"2026-12-01T00:00:00Z","expires_at":"2026-12-31T00:00:00Z","deleted_by_member_id":"he"}],"next_cursor":null}"#))
        t.reply("restoreTrashEntry", .init(status: 200, body: EditSample.itemJSON("i7", title: "竹林步道", sort: "a1"), headers: ["X-Change-Set": "cs7"]))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        store.refresh = {}
        await store.trash.load()
        let entry = try #require(store.trash.value?.items.first)
        await store.restore(entry)
        let request = t.requests[1].0
        #expect(request.path == "/api/v1/books/b/trash/t1/restore")
        #expect(EditBSample.header(request, "X-TP-CSRF") == "session")
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(env.toasts.current?.message == "已恢复")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func aFailedRestoreRereadsTheTrash() async throws {
        let t = FakeTransport()
        t.reply("restoreTrashEntry", .init(status: 404, body: #"{"error":{"code":"not_found","message":"x","details":{}}}"#))
        t.reply("listTrash", .init(status: 200, body: #"{"items":[],"next_cursor":null}"#))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        let entry: TrashEntry = try ChangeSample.decode(#"{"entity":"item","id":"t1","entity_id":"i7","title":null,"deleted_at":"2026-12-01T00:00:00Z","expires_at":"2026-12-31T00:00:00Z","deleted_by_member_id":null}"#)
        await store.restore(entry)
        #expect(t.requests.last?.0.path?.hasPrefix("/api/v1/books/b/trash") == true)
        #expect(store.trash.value?.items.isEmpty == true)
    }

    @Test func readsTheFeedPageByPageAndLeavesHeldGroupsOut() async throws {
        let t = FakeTransport()
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([ChangeSample.set("a"), ChangeSample.set("h", status: "held")],
                                                                         next: "a")))
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([ChangeSample.set("b")])))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        await store.feed.load()
        #expect(store.items.map(\.id) == ["a"])
        #expect(store.hasMore)
        await store.loadMore()
        #expect(t.requests[1].0.path?.contains("cursor=a") == true)
        #expect(t.requests[1].0.path?.contains("limit=20") == true)
        #expect(store.items.map(\.id) == ["a", "b"])
        #expect(!store.hasMore)
        #expect(store.reachedEnd)
    }

    /// 改动组按新的在前、两组一页回答的服务端；游标是上一页最后一组的 id。
    final class PagedChanges: @unchecked Sendable {
        private let lock = NSLock()
        private var ids: [String]
        init(_ ids: [String]) { self.ids = ids }
        func insertNewest(_ id: String) { lock.withLock { ids.insert(id, at: 0) } }

        func reply(_ request: HTTPRequest, _ operation: String) -> FakeTransport.Reply? {
            let path = request.path ?? ""
            if operation == "listTrash" { return .init(status: 200, body: #"{"items":[],"next_cursor":null}"#) }
            guard operation == "listChanges" else { return nil }
            if path.contains("status=held") { return .init(status: 200, body: ChangeSample.list([])) }
            let cursor = URLComponents(string: path)?.queryItems?.first { $0.name == "cursor" }?.value
            let all = lock.withLock { ids }
            let start = cursor.flatMap { c in all.firstIndex(of: c).map { $0 + 1 } } ?? 0
            let slice = Array(all[start..<min(start + 2, all.count)])
            let next = start + 2 < all.count ? slice.last : nil
            return .init(status: 200, body: ChangeSample.list(slice.map { ChangeSample.set($0) }, next: next))
        }
    }

    /// 翻过页之后重读（下拉、写完、回到这一页）：往后的页从新的第一页接着重读，新来的组不会把中间的挤丢。
    @Test func aRefreshAfterPagingReadsTheLaterPagesAgainWithoutAGap() async throws {
        let server = PagedChanges(["a", "b", "c", "d", "e"])
        let t = FakeTransport()
        t.respond = { server.reply($0, $1) }
        let store = ActivityStore(bookID: "b", env: EditBSample.env(t))
        await store.load()
        await store.loadMore()
        #expect(store.items.map(\.id) == ["a", "b", "c", "d"])
        server.insertNewest("n")
        await store.load()
        #expect(store.items.map(\.id) == ["n", "a", "b", "c"])
        #expect(store.hasMore)
        await store.loadMore()
        #expect(store.items.map(\.id) == ["n", "a", "b", "c", "d", "e"])
        #expect(store.reachedEnd)
        // 写完之后（reload）也一样，往后翻过的页不丢。
        await store.reload()
        #expect(store.items.map(\.id) == ["n", "a", "b", "c", "d", "e"])
    }

    @Test func loadsEveryOperationOfAGroupOnlyWhenAsked() async throws {
        let t = FakeTransport()
        t.reply("getChangeSet", .init(status: 200, body: ChangeSample.set("cs1", opCount: 2,
                                                                         ops: [ChangeSample.op("o1"), ChangeSample.op("o2")])))
        let env = EditBSample.env(t)
        let store = ActivityStore(bookID: "b", env: env)
        await store.loadDetail("cs1")
        #expect(t.requests[0].0.path == "/api/v1/books/b/changes/cs1")
        #expect(store.details["cs1"]?.ops.count == 2)
    }
}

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
