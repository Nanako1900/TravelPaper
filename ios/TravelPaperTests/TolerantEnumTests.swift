import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 服务端以后多出一个取值（契约里没有的）：只有那一处不认识，整页照常；不认识的值不发回去。
@Suite struct TolerantDecodingTests {
    @Test func anUnknownItemTypeAndTimeKeepTheWholeDay() throws {
        let odd = EditSample.museum
            .replacingOccurrences(of: #""type":"sight""#, with: #""type":"spa""#)
            .replacingOccurrences(of: Sample.exact("10:00"), with: #"{"kind":"sunrise","offset":-30}"#)
        let day: DayDetail = try decodeSchema(EditSample.day([odd, EditSample.lunch]))
        #expect(day.items.count == 2)
        #expect(day.items[0]._type == .unknownValue)
        #expect(day.items[0].title == "雾川博物馆")
        #expect(day.items[1]._type == .food)
        #expect(ItemTags.head(day.items[0], booking: nil, me: "me", members: [], bookingsKnown: false, today: nil)
            .first?.text == Copy.ios.unknown.value)
    }

    @Test func anUnknownTimeKindIsKeptAsItWas() throws {
        let time: ItemTime = try decodeSchema(#"{"kind":"sunrise","offset":-30}"#)
        guard case .UnknownVariant(let raw) = time else { Issue.record("不该认成别的时间写法"); return }
        #expect(raw.text("kind") == "sunrise")
        #expect(time.start == nil)
        #expect(time.formatted.primary.isEmpty)
        // 已知的几种照旧读成各自的，不落进「不认识」。
        #expect(try decodeSchema(Sample.exact("09:00"), as: ItemTime.self).start == "09:00")
        #expect(try decodeSchema(#"{"kind":"none"}"#, as: ItemTime.self).isNone)
    }

    /// 已知问题里的那一条：缺口多出一个代码。
    @Test func anUnknownCompletenessCodeBecomesOneMoreThingToFill() throws {
        let issues: [CompletenessIssue] = try decodeSchema("""
        [{"code":"missing_time","item_id":"a"},{"code":"missing_opening_hours","item_id":"a","hint":{"x":1}},
         {"code":"missing_day_weather"},{"code":"time_order_conflict","item_id":"b","previous_item_id":"a"}]
        """)
        let flat = issues.map(GapIssue.init)
        #expect(flat == [
            GapIssue(code: "missing_time", itemID: "a"),
            GapIssue(code: "missing_opening_hours", itemID: "a"),
            GapIssue(code: "missing_day_weather"),
            GapIssue(code: "time_order_conflict", itemID: "b", previousItemID: "a"),
        ])
        let lines = GapLines.lines(flat, items: [try Sample.item("a", Sample.exact("09:00")),
                                                 try Sample.item("b", Sample.exact("08:00"))])
        #expect(lines.count == 4)
        #expect(lines[1].text == Copy.completeness.unknown)
        #expect(lines[1].target == .item("a"))
        #expect(lines[2].target == .day)
    }

    @Test func bookingsAttentionAndChangesSurvive() throws {
        let booking = try Sample.booking("k", status: "waitlisted")
        #expect(booking.status == .unknownValue)
        #expect(BookingsLogic.group(of: booking, me: "me") == .closed)

        let attention = try Sample.attention("visa_due", type: "visa")
        #expect(TodayLogic.attentionText(attention) { _ in nil } == Copy.ios.unknown.attention("雾川到星原的特急"))
        #expect(TodayLogic.attentionLink(attention) == .activity(held: false))

        let sets: [ChangeSetEntry] = try ChangeSample.decode("[" + [
            ChangeSample.set("a", status: "archived", ops: [ChangeSample.op(entity: "visa", action: "merge")]),
            ChangeSample.set("b"),
        ].joined(separator: ",") + "]")
        #expect(sets.map(\.id) == ["a", "b"])
        #expect(sets[0].status == .unknownValue)
        #expect(!ChangeDescribe.canUndo(sets[0].status))
        #expect(DiffKind(action: sets[0].ops[0].action) == .modify)
    }

    @Test func anUnknownHistoryEntityIsShownButNotRestorable() throws {
        let odd = try ChangeSample.compareEntry(ChangeSample.entry(entity: "visa"))
        #expect(HistoryLogic.entity(odd.entity) == "visa")
        #expect(!HistoryLogic.restorable(odd))
        #expect(!HistoryLogic.restorable(try ChangeSample.compareEntry(ChangeSample.entry(kind: "merge"))))
        #expect(HistoryLogic.restorable(try ChangeSample.compareEntry(ChangeSample.entry())))
        let day = try ChangeSample.compareEntry(ChangeSample.entry(entity: "day", id: nil, date: "2026-12-10"))
        #expect(HistoryLogic.entity(day.entity) == "day")
        #expect(HistoryLogic.restorable(day))
    }

    @Test func anUnknownTransferShowsWhoAndHowMuchWithoutButtons() throws {
        let all: [Components.Schemas.Transfer] = try decodeSchema("""
        [{"id":"t1","from_member_id":"a","to_member_id":"b","amount":{"amount":500,"currency":"CNY"},"status":"disputed"},
         {"from_member_id":"a","to_member_id":"b","amount":{"amount":100,"currency":"CNY"},"status":"suggested"},
         {"status":"void"}]
        """)
        let shown = all.compactMap(LedgerTransfer.init)
        #expect(shown.map(\.status) == [.unknown, .suggested])
        #expect(shown[0].amount == MoneyValue(amount: 500, currency: "CNY"))
        #expect(TransferLogic.row(shown[0], me: "a", members: try LedgerSample.four(), archived: false) == .init())
    }

    @Test func anUnknownPhotoOriginIsNotCalledMine() throws {
        let source: Components.Schemas.PhotoSource = try decodeSchema(
            #"{"origin":"partner","source_name":"示例图库","source_url":"https://example.org/a"}"#)
        #expect(PhotoCredit.Origin(source.origin) == .external)
    }

    /// 不是取值的问题（少了字段、类型不对）照样是错误，不当成「不认识」吞掉。
    @Test func otherDamageStillFails() {
        #expect(throws: (any Error).self) { try decodeSchema(#"{"id":"k","status":"todo"}"#, as: Booking.self) }
        #expect(throws: (any Error).self) { try decodeSchema("[3]", as: [ItemType].self) }
    }
}

/// 不认识的值不发回服务端；没改的时候，表单不会把它换成别的值。
@Suite @MainActor struct UnknownValuesAreNotSentTests {
    @Test func encodingARequestRefusesIt() throws {
        #expect(throws: EncodingError.self) { try JSONEncoder().encode([ItemType.unknownValue]) }
        #expect(String(decoding: try JSONEncoder().encode([ItemType.food]), as: UTF8.self) == #"["food"]"#)
        #expect(!ItemType.knownCases.contains(.unknownValue))
        #expect(ItemType.knownCases.count == ItemType.allCases.count - 1)
    }

    @Test func aHandMadePatchWithItIsNotSent() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        let api = try #require(env.api)
        let body = JSONValue.data(["type": .string(ItemType.unknownValue.rawValue)])
        await #expect(throws: APIError.self) {
            try await MergePatchBodyMiddleware.$body.withValue(body) { () async throws -> Void in
                _ = try await api.call {
                    try await $0.patchItem(path: .init(bookId: "b", itemId: "a"),
                                           headers: .init(xTpCsrf: "x", ifMatch: APIClient.ifMatch(1)),
                                           body: .json(.init())).ok
                }
            }
        }
        #expect(t.requests.isEmpty)
    }

    @Test func editingTheTitleLeavesTheUnknownTypeAndTimeAlone() throws {
        let item = try EditSample.item(EditSample.museum
            .replacingOccurrences(of: #""type":"sight""#, with: #""type":"spa""#)
            .replacingOccurrences(of: Sample.exact("10:00"), with: #"{"kind":"sunrise","offset":-30}"#))
        var values = ItemForm.values(item, activeIDs: EditSample.ids)
        values.title = "换个名字"
        let patch = ItemForm.diff(item, ItemForm.fields(values, activeIDs: EditSample.ids))
        #expect(patch == ["title": .string("换个名字")])
        // 人选了一种时间，就按选的发。
        values.unknownTime = nil
        values.timeKind = .exact
        values.start = "9:00"
        let chosen = ItemForm.diff(item, ItemForm.fields(values, activeIDs: EditSample.ids))
        #expect(chosen["time"] == .object(["kind": .string("exact"), "start": .string("09:00")]))
    }

    /// 离线副本里留得住：断网重开时那一页还在。
    @Test func theOfflineCopyKeepsThePage() throws {
        let day: DayDetail = try decodeSchema(EditSample.day([
            EditSample.museum.replacingOccurrences(of: #""type":"sight""#, with: #""type":"spa""#),
        ]))
        let data = try CacheCoding.encode(day)
        let back = try CacheCoding.decoder.decode(DayDetail.self, from: data)
        #expect(back.items.first?._type == .unknownValue)
        #expect(back.items.first?.title == "雾川博物馆")
    }
}

/// 账本里的不认识：改别的字段不换掉它，不拿它算钱，不当作筛选条件发出去。
@Suite struct UnknownValuesInTheLedgerTests {
    private let ctx = ExpenseForm.Context(me: "a", people: ["a", "b", "c", "d"], localCurrency: "JPY",
                                          settleCurrency: "CNY", today: "2026-12-11")

    private func shopping(status: String = "pending_customs", rate: String = "0.12") throws -> Expense {
        try LedgerSample.expense("e", amount: 4620, currency: "JPY",
                                 payers: #"[{"member_id":"a","amount":4620}]"#,
                                 refund: LedgerSample.refund(status: status)
                                     .replacingOccurrences(of: #""tax_rate":"0.10""#, with: #""tax_rate":"\#(rate)""#),
                                 description: "药妆")
    }

    private func patch(_ e: Expense, _ change: (inout ExpenseForm.Values) -> Void) -> [String: JSONValue] {
        let stored = ExpenseFields(stored: e)
        var v = ExpenseForm.values(stored, ctx: ctx)
        change(&v)
        return ExpenseForm.editPatch(stored, ExpenseForm.fields(v, ctx: ctx, itemID: nil, bookingID: nil,
                                                                previous: stored.taxRefund), keepSplit: true)
    }

    /// 税率多出一种：改说明时不能悄悄写成 10%。
    @Test func editingTheDescriptionKeepsAnUnknownTaxRate() throws {
        #expect(patch(try shopping()) { $0.description = "面膜" } == ["description": .string("面膜")])
    }

    /// 改退税里别的一格：不认识的状态和税率不写进补丁（不写的字段不变），改得成。
    @Test func editingTheStoreLeavesTheUnknownStatusAndRateOut() throws {
        let p = patch(try shopping(status: "posted")) { $0.trStore = "星原药妆" }
        guard case .object(let refund)? = p["tax_refund"] else { Issue.record("没有退税"); return }
        #expect(p.count == 1)
        #expect(refund["store"] == .string("星原药妆"))
        #expect(refund["status"] == nil && refund["tax_rate"] == nil)
        #expect(throws: Never.self) { try TolerantValue.assertSendable(JSONValue.data(p)) }
        // 人选了一种税率，就按选的发。
        guard case .object(let chosen)? = patch(try shopping(), { $0.trRate = "0.08" })["tax_refund"] else {
            Issue.record("没有退税"); return
        }
        #expect(chosen["tax_rate"] == .string("0.08"))
    }

    /// 不按猜的税率算；预计退税清空时留着原来的数，不写成 0。
    @Test func anUnknownTaxRateIsNotCalculatedWith() throws {
        let v = ExpenseForm.values(ExpenseFields(stored: try shopping()), ctx: ctx)
        #expect(ExpenseForm.computedRefund(v) == nil)
        #expect(patch(try shopping()) { $0.trEstimate = "" }.isEmpty)
    }

    @Test func recordingTheCostOfAnUnknownKindOfItemPicksNoCategory() throws {
        let item = try EditSample.item(EditSample.museum.replacingOccurrences(of: #""type":"sight""#, with: #""type":"spa""#))
        #expect(ExpensePrefill(item: item).category == nil)
        #expect(ExpensePrefill(item: try EditSample.item(EditSample.museum)).category == "sight")
    }

    /// 分法不认识：不写「0 元」，按人的合计也不写（少算了这一笔）。
    @Test func anUnknownSplitHasNoShareAndNoPersonTotal() throws {
        let members = try LedgerSample.four()
        let odd = try LedgerSample.expense("x", split: #"{"mode":"weighted","parts":[{"member_id":"a"}]}"#)
        let plain = try LedgerSample.expense("y")
        #expect(LedgerLogic.shareOf(odd, member: "a", members: members) == nil)
        #expect(LedgerLogic.listTotal([odd, plain], member: "a", members: members) == nil)
        #expect(LedgerLogic.listTotal([odd, plain], member: nil, members: members) == 12000)
        #expect(LedgerLogic.listTotal([plain], member: "a", members: members) == 1500)
    }

    /// 两种不认识的类别是两行，点了不拿「不认识」去筛。
    @Test func unknownBudgetCategoriesAreSeparateRowsThatDoNotFilter() throws {
        let row = { (c: String, n: Int) in
            #"{"category":"\#(c)","estimate":null,"actual":{"amount":\#(n),"currency":"CNY"}}"#
        }
        let budget: Budget = try decodeSchema("""
        {"total":{"estimate":null,"actual":{"amount":600,"currency":"CNY"}},"by_day":[],"by_member":[],"unconverted":[],
         "by_category":[\(row("food", 100)),\(row("spa", 200)),\(row("visa", 300))]}
        """)
        let rows = LedgerLogic.budgetRows(.category, budget: budget, startDate: "2026-12-10", me: "a",
                                          members: try LedgerSample.four())
        #expect(Set(rows.map(\.id)).count == 4)
        #expect(rows.map(\.actual.amount) == [600, 100, 200, 300])
        #expect(rows.map(\.canDrill) == [true, true, false, false])
        #expect(rows.allSatisfy { !$0.filters.query.values.contains(TolerantValue.unknownRaw) })
    }

    /// AI 的权限多出一种：不能说成「只读」（它可能能改）。
    @Test func anUnknownAIAccessIsNotCalledReadOnly() {
        #expect(AILogic.accessText(.unknownValue) == Copy.ios.unknown.value)
    }
}
