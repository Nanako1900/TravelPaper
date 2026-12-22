import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 账本的示例数据：同行人和账，字段只写契约要求的（其余按宽松读取为空）。
enum LedgerSample {
    static func member(_ id: String, _ name: String, order: Int, claimed: Bool = true,
                       status: String = "active") -> String {
        #"{"id":"\#(id)",\#(Sample.stamp),"name":"\#(name)","color":\#(order - 1),"claimed":\#(claimed),"status":"\#(status)","order":\#(order),"avatar_url":null,"pending_removal":null}"#
    }

    static func members(_ list: String...) throws -> [Member] { try decodeSchema("[\(list.joined(separator: ","))]") }

    /// 阿树（我，a）、小禾（b）、团团（c，还没登录）、阿德（d）。
    static func four() throws -> [Member] {
        try members(member("a", "阿树", order: 1), member("b", "小禾", order: 2),
                    member("c", "团团", order: 3, claimed: false), member("d", "阿德", order: 4))
    }

    static func expense(_ id: String, amount: Int = 6000, currency: String = "CNY", effective: Int? = 6000,
                        payers: String = #"[{"member_id":"a","amount":6000}]"#,
                        split: String = #"{"mode":"equal","parts":[]}"#, refund: String = "null",
                        description: String? = nil, date: String = "2026-12-11", version: Int = 1) throws -> Expense {
        try decodeSchema(expenseJSON(id, amount: amount, currency: currency, effective: effective, payers: payers,
                                     split: split, refund: refund, description: description, date: date, version: version))
    }

    static func expenseJSON(_ id: String, amount: Int = 6000, currency: String = "CNY", effective: Int? = 6000,
                            payers: String = #"[{"member_id":"a","amount":6000}]"#,
                            split: String = #"{"mode":"equal","parts":[]}"#, refund: String = "null",
                            description: String? = nil, date: String = "2026-12-11", version: Int = 1) -> String {
        let eff = effective.map { #"{"amount":\#($0),"currency":"CNY"}"# } ?? "null"
        let desc = description.map { "\"\($0)\"" } ?? "null"
        let stamp = Sample.stamp.replacingOccurrences(of: #""version":1"#, with: #""version":\#(version)"#)
        return """
        {"id":"\(id)",\(stamp),"date":"\(date)","description":\(desc),"category":"food",
         "amount":{"amount":\(amount),"currency":"\(currency)"},"charged":null,"payers":\(payers),"split":\(split),
         "item_id":null,"booking_id":null,"tax_refund":\(refund),"effective":\(eff),"attachment_ids":[]}
        """
    }

    static func refund(status: String = "pending_customs", hints: String = "[]", refunded: String = "null") -> String {
        #"{"status":"\#(status)","passport_member_id":"a","store":"雾川药妆","purchase_date":"2026-12-11","tax_rate":"0.10","tax_included":{"amount":4620,"currency":"JPY"},"estimated_refund":{"amount":420,"currency":"JPY"},"refunded":\#(refunded),"refund_method":null,"hints":\#(hints)}"#
    }
}

/// features/ledger/engine/engine.test.ts 的 allocate 和分摊（只拿来显示份额，余额和结算用服务端的）。
@Suite struct LedgerSharesTests {
    /// 和网页同一个种子的生成器：每次跑都是同样的「随机」数。
    struct Rng {
        var s: UInt32
        mutating func next() -> Double {
            s = s &* 1_664_525 &+ 1_013_904_223
            return Double(s) / 4_294_967_296
        }
        mutating func int(_ lo: Int, _ hi: Int) -> Int { lo + Int(next() * Double(hi - lo + 1)) }
    }

    @Test func partsAlwaysAddUpAndTheSameInputGivesTheSameParts() {
        var r = Rng(s: 7)
        for _ in 0..<500 {
            let total = r.int(-1_000_000, 1_000_000)
            var weights = (0..<r.int(1, 6)).map { _ in r.int(0, 9) }
            if weights.reduce(0, +) == 0 { weights[0] = 1 }
            let parts = LedgerShares.allocate(total, weights)
            #expect(parts.reduce(0, +) == total)
            #expect(LedgerShares.allocate(total, weights) == parts)
            for (k, p) in parts.enumerated() where weights[k] == 0 { #expect(p == 0) }
        }
    }

    @Test func givesTheLeftoverUnitsOneByOneInJoinOrder() {
        #expect(LedgerShares.allocate(100, [1, 1, 1]) == [34, 33, 33])
        #expect(LedgerShares.allocate(101, [1, 1, 1]) == [34, 34, 33])
        #expect(LedgerShares.allocate(4, [2, 1, 1]) == [2, 1, 1])
        #expect(LedgerShares.allocate(5, [2, 1, 1]) == [3, 1, 1])
        #expect(LedgerShares.allocate(-100, [1, 1, 1]) == [-34, -33, -33])
    }

    @Test func handlesAmountsNearTheSafeIntegerLimitWithoutOverflow() {
        let big = 9_007_199_254_740_991
        #expect(LedgerShares.allocate(big, [big, big]).reduce(0, +) == big)
    }

    @Test func splitsExactAmountsExactlyAndInProportionAfterConversion() throws {
        let members = try LedgerSample.four()
        let split = #"{"mode":"exact","parts":[{"member_id":"a","amount":2000},{"member_id":"b","amount":2500},{"member_id":"c","amount":1500}]}"#
        let e = try LedgerSample.expense("e", split: split)
        let everyone = members.map(\.id)
        #expect(LedgerShares.owedShares(e, total: 6000, members: members, everyone: everyone) == ["a": 2000, "b": 2500, "c": 1500])
        // 6,000 JPY → 291.00 CNY；2000:2500:1500 → 97.00、121.25、72.75
        #expect(LedgerShares.owedShares(e, total: 29100, members: members, everyone: everyone)
            == ["a": 9700, "b": 12125, "c": 7275])
    }

    @Test func creditsTwoPayersInProportionToWhatEachPutDown() throws {
        let members = try LedgerSample.four()
        let payers = #"[{"member_id":"a","amount":7000},{"member_id":"b","amount":3000}]"#
        let e = try LedgerSample.expense("e", amount: 10000, payers: payers)
        #expect(LedgerShares.paidShares(payers: e.payers, total: 10000, members: members) == ["a": 7000, "b": 3000])
    }

    @Test func anEqualSplitWithoutPartsIsEveryoneAndPersonalIsThePayerAlone() throws {
        let members = try LedgerSample.four()
        let everyone = members.map(\.id)
        let e = try LedgerSample.expense("e", amount: 100, effective: 100)
        #expect(LedgerShares.owedShares(e, total: 100, members: members, everyone: everyone)
            == ["a": 25, "b": 25, "c": 25, "d": 25])
        let mine = try LedgerSample.expense("p", split: #"{"mode":"personal","parts":[]}"#)
        #expect(LedgerShares.owedShares(mine, total: 6000, members: members, everyone: everyone) == ["a": 6000])
    }
}

/// pages/ledger/filters.ts、listMath.ts、ExpenseRow、BudgetSection，features/ledger/people.ts、useSettled.ts。
@Suite struct LedgerLogicTests {
    @Test func filtersBecomeTheSameQueryAndKeyAsTheWeb() {
        #expect(!LedgerFilters().isFiltered)
        #expect(LedgerFilters().query.isEmpty)
        #expect(LedgerFilters().keyPart == "{}")
        let f = LedgerFilters(date: "2026-12-10", category: "shop", member: "b", refund: "any")
        #expect(f.isFiltered)
        #expect(f.query == ["date": "2026-12-10", "category": "shop", "member_id": "b", "tax_refund": "any"])
        #expect(f.keyPart == #"{"category":"shop","date":"2026-12-10","member_id":"b","tax_refund":"any"}"#)
        // 不认识的退税状态不当条件（filtersFrom 只认那几个）。
        #expect(LedgerFilters(refund: "maybe").query.isEmpty)
    }

    @Test func offersEveryTripDayPlusDaysWithExpensesAndTheSelectedOne() throws {
        let e = try LedgerSample.expense("e", date: "2026-11-20")
        #expect(LedgerLogic.filterDates(start: "2026-12-10", end: "2026-12-12", expenses: [e], selected: "2026-12-20")
            == ["2026-11-20", "2026-12-10", "2026-12-11", "2026-12-12", "2026-12-20"])
        #expect(LedgerLogic.filterDates(start: "2026-12-10", end: "2026-12-10", expenses: [], selected: "") == ["2026-12-10"])
    }

    @Test func listTotalCountsSharedConvertedExpensesOrOnePersonsShare() throws {
        let members = try LedgerSample.four()
        let shared = try LedgerSample.expense("s", amount: 100, effective: 100)
        let mine = try LedgerSample.expense("p", effective: 500, split: #"{"mode":"personal","parts":[]}"#)
        let unconverted = try LedgerSample.expense("u", currency: "USD", effective: nil)
        let list = [shared, mine, unconverted]
        #expect(LedgerLogic.listTotal(list, member: nil, members: members) == 100)
        #expect(LedgerLogic.listTotal(list, member: "b", members: members) == 25)
        #expect(LedgerLogic.shareOf(shared, member: "b", members: members) == 25)
        #expect(LedgerLogic.shareOf(mine, member: "a", members: members) == nil)
        #expect(LedgerLogic.shareOf(unconverted, member: "a", members: members) == nil)
        // 不在这一笔里的人份额是 0。
        let ab = try LedgerSample.expense("ab", amount: 100, effective: 100,
                                          split: #"{"mode":"subset","parts":[{"member_id":"a"},{"member_id":"b"}]}"#)
        #expect(LedgerLogic.shareOf(ab, member: "c", members: members) == 0)
    }

    @Test func namesPeopleIncludingThoseWhoLeft() throws {
        let active = try LedgerSample.members(LedgerSample.member("a", "阿树", order: 1))
        let all = try LedgerSample.members(LedgerSample.member("a", "阿树", order: 1),
                                           LedgerSample.member("b", "小禾", order: 2, status: "left"))
        let named = LedgerLogic.named(active: active, all: all)
        #expect(named.map(\.id) == ["a", "b"])
        #expect(LedgerLogic.named(active: active, all: nil).map(\.id) == ["a"])
        #expect(LedgerLogic.nameOf("a", me: "a", members: named) == "你")
        #expect(LedgerLogic.nameOf("b", me: "a", members: named) == "小禾")
        #expect(LedgerLogic.nameOf("x", me: "a", members: named) == "有人")
        #expect(LedgerLogic.listName(named[0], me: "a") == "阿树（你）")
    }

    @Test func neverSettledWhileASharedExpenseCouldNotBeConverted() throws {
        let ok = try LedgerSample.expense("ok")
        let unconverted = try LedgerSample.expense("u", currency: "USD", effective: nil)
        let personal = try LedgerSample.expense("p", effective: nil, split: #"{"mode":"personal","parts":[]}"#)
        #expect(LedgerLogic.settled(server: true, expenses: [ok, personal]))
        #expect(!LedgerLogic.settled(server: true, expenses: [ok, unconverted]))
        #expect(!LedgerLogic.settled(server: false, expenses: [ok]))
        #expect(!LedgerLogic.settled(server: true, expenses: nil), "还没读到明细时不说结清")
    }

    @Test func rowSaysWhatItWasWhoPaidAndWhetherItWasConverted() throws {
        let members = try LedgerSample.four()
        let plain = try LedgerSample.expense("e", description: "市场午饭")
        #expect(LedgerLogic.title(plain) == "市场午饭")
        #expect(LedgerLogic.title(try LedgerSample.expense("n")) == "吃")
        #expect(LedgerLogic.paidBy(plain, me: "a", members: members) == "你付的")
        let two = try LedgerSample.expense("t", payers: #"[{"member_id":"b","amount":1},{"member_id":"a","amount":5999}]"#)
        #expect(LedgerLogic.paidBy(two, me: "a", members: members) == "小禾和你付的")
        #expect(!LedgerLogic.isConverted(plain, settle: "CNY"))
        #expect(LedgerLogic.isConverted(try LedgerSample.expense("y", currency: "JPY"), settle: "CNY"))
        #expect(LedgerLogic.refundTone(.refunded) == .done)
        #expect(LedgerLogic.refundTone(.failed) == .neutral)
        #expect(LedgerLogic.refundTone(.pendingCustoms) == .attention)
    }

    @Test func budgetRowsStartWithTheTotalAndLinkEachActualToItsFilter() throws {
        let budget: Budget = try decodeSchema("""
        {"total":{"estimate":{"min":100,"max":200,"currency":"CNY"},"actual":{"amount":300,"currency":"CNY"}},
         "by_day":[{"date":"2026-11-20","estimate":null,"actual":{"amount":100,"currency":"CNY"}},
                   {"date":"2026-12-10","estimate":null,"actual":{"amount":200,"currency":"CNY"}}],
         "by_category":[{"category":"shop","estimate":null,"actual":{"amount":300,"currency":"CNY"}}],
         "by_member":[{"member_id":"b","estimate":null,"actual":{"amount":150,"currency":"CNY"}}]}
        """)
        let members = try LedgerSample.four()
        let days = LedgerLogic.budgetRows(.day, budget: budget, startDate: "2026-12-10", me: "a", members: members)
        #expect(days.map(\.label) == ["合计", "出发前 11/20 周五", "12/10 周四"])
        #expect(days[0].isTotal && !days[0].filters.isFiltered)
        #expect(days[2].filters == LedgerFilters(date: "2026-12-10"))
        let cats = LedgerLogic.budgetRows(.category, budget: budget, startDate: "2026-12-10", me: "a", members: members)
        #expect(cats[1].label == "买" && cats[1].filters == LedgerFilters(category: "shop"))
        let people = LedgerLogic.budgetRows(.member, budget: budget, startDate: "2026-12-10", me: "a", members: members)
        #expect(people[1].label == "小禾" && people[1].filters == LedgerFilters(member: "b"))
    }

    @Test func aRateIsAPositiveDecimalWithAtMostTenDecimals() {
        for ok in ["0.0485", "7.1234", "1", "123456789", "0.0000000001"] { #expect(LedgerLogic.isValidRate(ok), "\(ok)") }
        for bad in ["", "0", "0.00", "-1", "1.", ".5", "1,5", "1234567890", "0.00000000001", "1e3", "１"] {
            #expect(!LedgerLogic.isValidRate(bad), "\(bad)")
        }
    }
}

/// pages/ledger/SettleSection 的 RowAction、MarkAction 和 useTransferActions 的 doneMessage（LedgerSettle.test.tsx）。
@Suite struct TransferLogicTests {
    let money = MoneyValue(amount: 114_202, currency: "CNY")

    func suggested(_ from: String, _ to: String) -> LedgerTransfer {
        LedgerTransfer(id: nil, from: from, to: to, amount: money, status: .suggested, version: nil, updatedBy: nil)
    }

    func sent(_ from: String, _ to: String, by: String, version: Int = 1, status: LedgerTransfer.Status = .sent)
        -> LedgerTransfer {
        LedgerTransfer(id: "t1", from: from, to: to, amount: money, status: status, version: version, updatedBy: by)
    }

    func members(left: String? = nil) throws -> [Member] {
        try LedgerSample.members(
            LedgerSample.member("a", "阿树", order: 1), LedgerSample.member("b", "小禾", order: 2, status: left == "b" ? "left" : "active"),
            LedgerSample.member("c", "团团", order: 3, claimed: false), LedgerSample.member("d", "阿德", order: 4))
    }

    @Test func onlyThePayerMarksASuggestedTransfer() throws {
        let m = try members()
        let mine = TransferLogic.row(suggested("a", "b"), me: "a", members: m, archived: false)
        #expect(mine.actions.map(\.title) == ["标为已转"])
        #expect(mine.actions.first?.write == .mark(suggested("a", "b"), onBehalfOf: nil))
        let theirs = TransferLogic.row(suggested("d", "b"), me: "a", members: m, archived: false)
        #expect(theirs.actions.isEmpty)
        #expect(theirs.waiting == "等阿德标为已转")
    }

    @Test func anyoneMarksForAPayerNobodyHasClaimed() throws {
        let row = TransferLogic.row(suggested("c", "b"), me: "a", members: try members(), archived: false)
        #expect(row.hints == ["团团还没登录。团团转了的话，你可以替TA标。"])
        #expect(row.actions.map(\.title) == ["替团团标为已转"])
        #expect(row.actions.first?.write.onBehalfOf == "团团")
    }

    @Test func payingANameNobodyClaimedOrSomeoneWhoLeftSettlesInOneStep() throws {
        let toUnclaimed = TransferLogic.row(suggested("a", "c"), me: "a", members: try members(), archived: false)
        #expect(toUnclaimed.hints == ["团团还没登录，标为已转就算结清。"])
        let toLeft = TransferLogic.row(suggested("a", "b"), me: "a", members: try members(left: "b"), archived: false)
        #expect(toLeft.hints == ["小禾已经退出了，标为已转就算结清。"])
        let forLeft = TransferLogic.row(suggested("b", "d"), me: "a", members: try members(left: "b"), archived: false)
        #expect(forLeft.hints == ["小禾已经退出了。小禾转了的话，你可以替TA标。"])
        #expect(forLeft.actions.map(\.title) == ["替小禾标为已转"])
    }

    @Test func theRecipientConfirmsAndThePayerOrWhoeverMarkedTakesItBack() throws {
        let m = try members()
        let toMe = TransferLogic.row(sent("b", "a", by: "b"), me: "a", members: m, archived: false)
        #expect(toMe.actions.map(\.title) == ["确认收到"])
        let fromMe = TransferLogic.row(sent("a", "b", by: "a"), me: "a", members: m, archived: false)
        #expect(fromMe.actions.map(\.title) == ["撤回已转"])
        #expect(fromMe.actions.first?.style == .secondary)
        let markedByMe = TransferLogic.row(sent("c", "b", by: "a"), me: "a", members: m, archived: false)
        #expect(markedByMe.actions.map(\.title) == ["撤回已转"])
        let bystander = TransferLogic.row(sent("d", "b", by: "d"), me: "a", members: m, archived: false)
        #expect(bystander.actions.isEmpty && bystander.hints.isEmpty)
    }

    @Test func anyoneStillInTheBookConfirmsForOrTakesBackForSomeoneWhoLeft() throws {
        let m = try members(left: "b")
        let toLeft = TransferLogic.row(sent("d", "b", by: "d"), me: "a", members: m, archived: false)
        #expect(toLeft.hints == ["小禾已经不在书里了。确实收到了的话，你可以替TA确认。"])
        #expect(toLeft.actions.map(\.title) == ["替小禾确认收到"])
        let fromLeft = TransferLogic.row(sent("b", "d", by: "b"), me: "a", members: m, archived: false)
        #expect(fromLeft.hints == ["小禾已经不在书里了。这笔要是没转成，你可以替TA撤回。"])
        #expect(fromLeft.actions.map(\.title) == ["替小禾撤回已转"])
        let toUnclaimed = TransferLogic.row(sent("d", "c", by: "d"), me: "a", members: try members(), archived: false)
        #expect(toUnclaimed.hints == ["团团还没登录。确实收到了的话，你可以替TA确认。"])
    }

    @Test func onlyWhoeverMarkedAOneStepConfirmationTakesItBackWhileUnchanged() throws {
        let m = try members()
        let mine = TransferLogic.row(sent("a", "c", by: "a", status: .confirmed), me: "a", members: m, archived: false)
        #expect(mine.hints == ["这笔是你标的，标完就算结清。标错了可以撤回。"])
        #expect(mine.actions.map(\.title) == ["撤回已转"])
        let changed = TransferLogic.row(sent("a", "c", by: "a", version: 2, status: .confirmed), me: "a", members: m,
                                        archived: false)
        #expect(changed.actions.isEmpty)
        let theirs = TransferLogic.row(sent("d", "c", by: "d", status: .confirmed), me: "a", members: m, archived: false)
        #expect(theirs.actions.isEmpty)
    }

    @Test func anArchivedBookOffersNothing() throws {
        let row = TransferLogic.row(suggested("a", "b"), me: "a", members: try members(), archived: true)
        #expect(row == TransferLogic.Row())
    }

    @Test func saysWhatWasDone() {
        let x = suggested("a", "b")
        #expect(TransferLogic.doneMessage(.mark(x, onBehalfOf: nil), done: false) == "已标为已转")
        #expect(TransferLogic.doneMessage(.mark(x, onBehalfOf: nil), done: true) == "已标为已转，这笔结清了")
        #expect(TransferLogic.doneMessage(.mark(x, onBehalfOf: "团团"), done: false) == "已替团团标为已转")
        #expect(TransferLogic.doneMessage(.confirm(x, onBehalfOf: nil), done: true) == "已确认收到")
        #expect(TransferLogic.doneMessage(.confirm(x, onBehalfOf: "小禾"), done: true) == "已替小禾确认收到")
        #expect(TransferLogic.doneMessage(.cancel(x, onBehalfOf: nil), done: false) == "已撤回已转")
        #expect(TransferLogic.doneMessage(.cancel(x, onBehalfOf: "小禾"), done: false) == "已替小禾撤回已转")
    }
}

/// pages/tax-refunds 的 hints.ts、PassportGroup、ReceivedSheet、RulesSection（TaxRefundsPage.test.tsx）。
@Suite struct TaxRefundLogicTests {
    let money = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")

    @Test func saysTheHintsInWords() throws {
        let hints: [Components.Schemas.TaxRefundHint] = try decodeSchema("""
        [{"kind":"below_threshold","store_day_total":{"amount":4200,"currency":"JPY"},"shortfall":{"amount":800,"currency":"JPY"}},
         {"kind":"leave_by","date":"2027-03-11"},{"kind":"consumable"}]
        """)
        #expect(hints.map { TaxRefundLogic.hintText($0, book: money) } == [
            "这家店这天不含税合计 JP¥4,200，还差 JP¥800。满 JP¥5,000 才能退。",
            "要在 3/11 前出境。",
            "吃掉、用掉的不能退。",
        ])
    }

    @Test func belowTheThresholdTheEstimateIsOnlyWhatItWouldBe() throws {
        let below = #"[{"kind":"below_threshold","store_day_total":{"amount":4200,"currency":"JPY"},"shortfall":{"amount":800,"currency":"JPY"}}]"#
        let e = try LedgerSample.expense("e", refund: LedgerSample.refund(hints: below))
        #expect(TaxRefundLogic.expectText(try #require(e.taxRefund), book: money) == "够门槛的话预计退 JP¥420")
        let plain = try LedgerSample.expense("p", refund: LedgerSample.refund())
        #expect(TaxRefundLogic.expectText(try #require(plain.taxRefund), book: money) == "预计退 JP¥420")
        let got = try LedgerSample.expense("g", refund: LedgerSample.refund(
            status: "refunded", refunded: #"{"amount":400,"currency":"JPY"}"#))
        #expect(TaxRefundLogic.expectText(try #require(got.taxRefund), book: money) == "到账 JP¥400")
    }

    @Test func groupAsideAddsWhatArrivedOnlyWhenSomethingDid() {
        let est = MoneyValue(amount: 2500, currency: "JPY")
        #expect(TaxRefundLogic.groupAside(estimated: est, refunded: .init(amount: 950, currency: "JPY"), book: money)
            == "预计 JP¥2,500 · 已到账 JP¥950")
        #expect(TaxRefundLogic.groupAside(estimated: est, refunded: .init(amount: 0, currency: "JPY"), book: money)
            == "预计 JP¥2,500")
    }

    @Test func onlyWaitingRefundsMoveOn() {
        #expect(TaxRefundLogic.canStep(.pendingCustoms))
        #expect(TaxRefundLogic.canStep(.customsConfirmed))
        #expect(!TaxRefundLogic.canStep(.refunded))
        #expect(!TaxRefundLogic.canStep(.failed))
        #expect(TaxRefundLogic.toast(.customsConfirmed) == "已标为海关已确认")
        #expect(TaxRefundLogic.toast(.pendingCustoms) == "已保存")
    }

    @Test func asksHowMuchArrivedAndRefusesMoreThanTheTaxIncludedPrice() throws {
        let e = try LedgerSample.expense("e", refund: LedgerSample.refund(status: "customs_confirmed"))
        #expect(TaxRefundLogic.receivedDefault(e) == "420")
        #expect(TaxRefundLogic.received("400", expense: e) == .success(MoneyValue(amount: 400, currency: "JPY")))
        #expect(TaxRefundLogic.received(" ", expense: e) == .failure(.init(message: "写一下到账多少")))
        #expect(TaxRefundLogic.received("4.5", expense: e) == .failure(.init(message: "写一个金额")))
        #expect(TaxRefundLogic.received("5000", expense: e)
            == .failure(.init(message: "到账的不会比含税价 4620 JPY 还多，核对一下。")))
    }

    @Test func statesJapansRulesWithTheThreshold() {
        let rules = TaxRefundLogic.rules(book: money)
        #expect(rules.count == 5)
        #expect(rules[1] == "同一家店同一天不含税满 JP¥5,000 才能退。")
        #expect(rules[2] == "要在购买后 90 天内出境。")
        #expect(Copy.taxRefunds.rules.checked(TaxRefundLogic.rulesCheckedOn) == "核实于 2026-12-19。规则会变，以官方页面为准。")
    }

    @Test func csvFileNameDropsCharactersFileSystemsRefuse() {
        #expect(ExportCSVButton.fileName("示例之旅") == "示例之旅-账本.csv")
        #expect(ExportCSVButton.fileName("a/b:c") == "a b c-账本.csv")
        #expect(ExportCSVButton.fileName("//") == "旅书-账本.csv")
    }

    @Test func theExportedCSVAndItsFolderAreRemoved() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "csv-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let url = dir.appending(path: "示例之旅-账本.csv")
        try Data("a,b".utf8).write(to: url)
        ExportCSVButton.remove(url)
        #expect(!FileManager.default.fileExists(atPath: dir.path(percentEncoded: false)))
        ExportCSVButton.remove(nil)
    }
}
