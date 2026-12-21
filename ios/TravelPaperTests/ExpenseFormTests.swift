import Foundation
import Testing
@testable import TravelPaper

/// 记一笔的表单（逐条对照网页 features/ledger/expenseForm.test.ts），加上换算、退税和待发的账的估算
/// （engine.test.ts 的 convert、estimateRefund，features/outbox/estimate.ts）。
@Suite @MainActor struct ExpenseFormTests {
    let ctx = ExpenseForm.Context(me: "a", people: ["a", "b", "c"], localCurrency: "JPY", settleCurrency: "CNY",
                                  today: "2026-12-28")

    func values(_ change: (inout ExpenseForm.Values) -> Void) -> ExpenseForm.Values {
        var v = ExpenseForm.blank(ctx)
        change(&v)
        return v
    }

    func issues(_ v: ExpenseForm.Values) -> [String] { ExpenseForm.issues(v).map(\.path) }

    func fields(_ v: ExpenseForm.Values, previous: ExpenseFields.TaxRefund? = nil) -> ExpenseFields {
        ExpenseForm.fields(v, ctx: ctx, itemID: nil, bookingID: nil, previous: previous)
    }

    @Test func defaultsToTheLocalCurrencyMeEveryoneToday() {
        let v = ExpenseForm.blank(ctx)
        #expect(v.currency == "JPY" && v.payer == "a" && v.mode == .equal && v.date == "2026-12-28" && !v.taxRefund)
        #expect(issues(v) == ["amount"])
        #expect(ExpenseForm.issues(v).first?.message == "写一下金额")
        #expect(issues(values { $0.amount = "3300" }) == [])
        // 日元写小数：「写一个整数」；人民币多一位：「最多 2 位小数」（网页 amountInvalid 的两个分支）。
        #expect(ExpenseForm.issues(values { $0.amount = "33.5" }).first?.message == "写一个整数，比如 3300")
        #expect(ExpenseForm.issues(values { $0.amount = "1.234"; $0.currency = "CNY" }).first?.message
            == "写一个金额，最多 2 位小数")
        #expect(issues(values { $0.amount = "0" }) == ["amount"])
    }

    @Test func prefillsAnItemItsTitleAndASubsetWhenOnlySomeGo() {
        let v = ExpenseForm.blank(ctx, prefill: .init(description: "手作工坊", participants: ["a", "c"], category: "shop"))
        #expect(v.description == "手作工坊" && v.mode == .subset && v.subset == ["a", "c"] && v.category == "shop")
        #expect(ExpenseForm.blank(ctx, prefill: .init(participants: [])).mode == .equal)
        #expect(ExpenseForm.blank(ctx, prefill: .init(participants: ["a", "b", "c"])).mode == .equal)
    }

    @Test func turnsEachSplitModeIntoTheContractShape() {
        func f(_ change: (inout ExpenseForm.Values) -> Void) -> ExpenseFields.Split {
            fields(values { $0.amount = "6000"; change(&$0) }).split
        }
        #expect(f { _ in } == .init(mode: .equal, parts: [.init(memberID: "a"), .init(memberID: "b"), .init(memberID: "c")]))
        #expect(f { $0.mode = .subset; $0.subset = ["c", "a"] }
            == .init(mode: .subset, parts: [.init(memberID: "a"), .init(memberID: "c")]))
        #expect(f { $0.mode = .shares; $0.shares = ["a": "2", "b": "0", "c": "1"] }
            == .init(mode: .shares, parts: [.init(memberID: "a", shares: 2), .init(memberID: "c", shares: 1)]))
        #expect(f { $0.mode = .exact; $0.exact = ["a": "1000", "b": "", "c": "5000"] }
            == .init(mode: .exact, parts: [.init(memberID: "a", amount: 1000), .init(memberID: "c", amount: 5000)]))
        #expect(f { $0.mode = .personal; $0.payer = "b" } == .init(mode: .personal, parts: [.init(memberID: "a")]))
        // 平分的一份只写 member_id（和网页发出去的一样）。
        let json = fields(values { $0.amount = "6000" }).json["split"]
        #expect(json == .object(["mode": .string("equal"), "parts": .array(["a", "b", "c"].map {
            .object(["member_id": .string($0)])
        })]))
    }

    @Test func checksExactAmountsAgainstTheTotalInMinorUnits() {
        let v = values { $0.amount = "100.50"; $0.currency = "CNY"; $0.mode = .exact
            $0.exact = ["a": "50.25", "b": "50.20", "c": ""] }
        #expect(ExpenseForm.exactGap(v) == 5)
        #expect(issues(v).contains("exact"))
        var even = v
        even.exact = ["a": "50.25", "b": "50.25", "c": ""]
        #expect(issues(even) == [])
    }

    @Test func splitsThePaymentBetweenTwoPayersAndPersonalIsAlwaysPaidByMe() {
        let two = fields(values { $0.amount = "300"; $0.currency = "CNY"; $0.secondPayer = "b"; $0.secondAmount = "100" })
        #expect(two.payers == [.init(memberID: "a", amount: 20000), .init(memberID: "b", amount: 10000)])
        #expect(issues(values { $0.amount = "300"; $0.secondPayer = "b"; $0.secondAmount = "300" }).contains("secondAmount"))
        #expect(issues(values { $0.amount = "300"; $0.secondPayer = "a"; $0.secondAmount = "10" }).contains("secondPayer"))
        let personal = fields(values { $0.amount = "300"; $0.mode = .personal; $0.payer = "b"; $0.secondPayer = "b"
            $0.secondAmount = "1" })
        #expect(personal.payers == [.init(memberID: "a", amount: 300)])
    }

    @Test func keepsChargedOnlyForAForeignCurrencyInTheSettleCurrency() {
        #expect(fields(values { $0.amount = "10000"; $0.charged = "500" }).charged == MoneyValue(amount: 50000, currency: "CNY"))
        #expect(fields(values { $0.amount = "100"; $0.currency = "CNY"; $0.charged = "500" }).charged == nil)
    }

    @Test func estimatesTheRefundFromTheTaxIncludedPriceAndTheRate() {
        #expect(ExpenseForm.computedRefund(values { $0.trIncluded = "22000" }) == MoneyValue(amount: 2000, currency: "JPY"))
        #expect(ExpenseForm.computedRefund(values { $0.trIncluded = "" }) == nil)
        #expect(LedgerMath.estimateRefund(.init(amount: 4620, currency: "JPY"), rate: "0.10")?.amount == 420)
        #expect(LedgerMath.estimateRefund(.init(amount: 1080, currency: "JPY"), rate: "0.08")?.amount == 80)
        #expect(LedgerMath.estimateRefund(.init(amount: 1000, currency: "JPY"), rate: "0.10")?.amount == 90)
    }

    @Test func taxRefundFieldsAreCheckedAndSentWhole() {
        var v = values { $0.amount = "4620"; $0.taxRefund = true; $0.trIncluded = "4620" }
        #expect(issues(v) == ["trStore"])
        v.trStore = "雾川药妆"
        let tr = fields(v).taxRefund
        #expect(tr?.estimatedRefund == MoneyValue(amount: 420, currency: "JPY"))
        #expect(tr?.status == "pending_customs" && tr?.refundMethod == nil && tr?.passportMemberID == "a")
        // 改一笔时状态和已到账的数跟着原来的走。
        let before = ExpenseFields.TaxRefund(status: "refunded", passportMemberID: "a", store: "x", purchaseDate: "2026-12-28",
                                             taxRate: "0.10", taxIncluded: .init(amount: 4620, currency: "JPY"),
                                             estimatedRefund: .init(amount: 420, currency: "JPY"),
                                             refunded: .init(amount: 400, currency: "JPY"), refundMethod: nil)
        #expect(fields(v, previous: before).taxRefund?.status == "refunded")
        #expect(fields(v, previous: before).taxRefund?.refunded?.amount == 400)
    }

    func dinner(split: String = #"{"mode":"subset","parts":[{"member_id":"a"},{"member_id":"c"}]}"#) throws -> Expense {
        try LedgerSample.expense("e1", amount: 12600, currency: "JPY", payers: #"[{"member_id":"c","amount":12600}]"#,
                                 split: split, description: "晚饭", date: "2026-12-28", version: 3)
    }

    @Test func roundTripsAnExpenseAndPatchesOnlyWhatChanged() throws {
        let e = try dinner()
        let stored = ExpenseFields(stored: e)
        let v = ExpenseForm.values(stored, ctx: ctx)
        let same = ExpenseForm.fields(v, ctx: ctx, itemID: nil, bookingID: nil, previous: stored.taxRefund)
        #expect(ExpenseForm.editPatch(stored, same) == [:])
        var renamed = v
        renamed.description = "河边晚饭"
        #expect(ExpenseForm.editPatch(stored, fields(renamed)) == ["description": .string("河边晚饭")])
        var more = v
        more.amount = "13000"
        #expect(ExpenseForm.editPatch(stored, fields(more)) == [
            "amount": .object(["amount": .int(13000), "currency": .string("JPY")]),
            "payers": .array([.object(["member_id": .string("c"), "amount": .int(13000)])]),
        ])
        // 清掉说明：发 null（合并补丁）。
        var cleared = v
        cleared.description = " "
        let patch = ExpenseForm.editPatch(stored, fields(cleared))
        #expect(patch == ["description": .null])
        #expect(String(decoding: JSONValue.data(patch), as: UTF8.self) == #"{"description":null}"#)
    }

    @Test func keepsTheStoredSplitWhenItWasNotTouched() throws {
        let e = try dinner(split: #"{"mode":"subset","parts":[{"member_id":"a"},{"member_id":"gone"}]}"#)
        let stored = ExpenseFields(stored: e)
        let initial = ExpenseForm.values(stored, ctx: ctx)
        var now = initial
        now.description = "河边晚饭"
        #expect(!ExpenseForm.splitTouched(initial, now))
        #expect(ExpenseForm.editPatch(stored, fields(now), keepSplit: true) == ["description": .string("河边晚饭")])
        var touched = now
        touched.subset = ["a"]
        #expect(ExpenseForm.splitTouched(initial, touched))
    }

    @Test func againKeepsWhoAndHowButNotTheAmount() {
        let v = values { $0.amount = "1200"; $0.description = "便当"; $0.category = "food"; $0.currency = "CNY"
            $0.payer = "b"; $0.mode = .subset; $0.subset = ["a", "b"] }
        let n = ExpenseForm.next(after: v, ctx: ctx)
        #expect(n.amount.isEmpty && n.description.isEmpty)
        #expect(n.category == "food" && n.currency == "CNY" && n.payer == "b" && n.mode == .subset && n.subset == ["a", "b"])
        #expect(!ExpenseForm.usesMore(v))
        #expect(ExpenseForm.usesMore(values { $0.mode = .shares }))
    }

    // MARK: - 换算和估算

    @Test func convertsWithTheAgreedRateRoundedOnce() {
        let rates = ["JPY": "0.0485", "USD": "7.1234"]
        #expect(LedgerMath.convert(.init(amount: 13200, currency: "JPY"), settle: "CNY", rates: rates)?.amount == 64020)
        #expect(LedgerMath.convert(.init(amount: 1, currency: "JPY"), settle: "CNY", rates: rates)?.amount == 5)
        #expect(LedgerMath.convert(.init(amount: 2500, currency: "USD"), settle: "CNY", rates: rates)?.amount == 17809)
        #expect(LedgerMath.convert(.init(amount: 100, currency: "EUR"), settle: "CNY", rates: rates) == nil)
        #expect(LedgerMath.parseDecimal("1e3") == nil && LedgerMath.parseDecimal("1.") == nil)
    }

    /// 契约允许的最大汇率（12 位整数、12 位小数）乘上最大的金额会超出 128 位：给 nil，不崩。
    @Test func hugeRatesAndAmountsGiveNoNumberInsteadOfCrashing() {
        let rates = ["JPY": "999999999999.999999999999"]
        let max = 9_007_199_254_740_991
        #expect(LedgerMath.convert(.init(amount: max, currency: "JPY"), settle: "CNY", rates: rates) == nil)
        #expect(LedgerMath.convert(.init(amount: -max, currency: "JPY"), settle: "CNY", rates: rates) == nil)
        #expect(LedgerMath.estimateRefund(.init(amount: max, currency: "JPY"), rate: "999999999999.999999999999") == nil)
        // 四舍五入远离零，正负对称；不先乘 2，接近上限也不溢出。
        #expect(LedgerMath.divRound(5, 2) == 3 && LedgerMath.divRound(-5, 2) == -3 && LedgerMath.divRound(4, 3) == 1)
        #expect(LedgerMath.divRound(Int128.max, 1) == Int128.max)
    }

    @Test func estimatesHowMyBalanceMovesWithThePendingOnes() throws {
        let members = try LedgerSample.four()
        let rate = Rate(currency: "JPY", rate: "0.05", version: 1, updatedByMemberId: "a", updatedAt: Date())
        func body(_ amount: Int, payer: String, mode: SplitMode = .equal, parts: [String] = ["a", "b", "c", "d"]) -> ExpenseFields {
            ExpenseFields(date: "2026-12-11", description: nil, category: "food", amount: .init(amount: amount, currency: "JPY"),
                          charged: nil, payers: [.init(memberID: payer, amount: amount)],
                          split: .init(mode: mode, parts: parts.map { .init(memberID: $0) }), itemID: nil, bookingID: nil,
                          taxRefund: nil)
        }
        // 我付了 ¥4,000（= ¥200 人民币），四人平分：我垫的 200 − 我的一份 50 = +150（分）。
        #expect(LedgerMath.pendingNetChange([body(4000, payer: "a")], me: "a", members: members, settle: "CNY",
                                            rates: [rate]) == 15000)
        // 小禾付的：我欠我的那一份。
        #expect(LedgerMath.pendingNetChange([body(4000, payer: "b")], me: "a", members: members, settle: "CNY",
                                            rates: [rate]) == -5000)
        // 个人花费不动余额；换算不了的给不出估算。
        #expect(LedgerMath.pendingNetChange([body(4000, payer: "a", mode: .personal, parts: ["a"])], me: "a",
                                            members: members, settle: "CNY", rates: [rate]) == 0)
        #expect(LedgerMath.pendingNetChange([body(4000, payer: "a")], me: "a", members: members, settle: "CNY",
                                            rates: []) == nil)
    }
}
