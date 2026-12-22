import Foundation

typealias Rate = Components.Schemas.Rate
typealias RateTable = Components.Schemas.RateTable
typealias Budget = Components.Schemas.Budget
typealias MemberList = Components.Schemas.MemberList
typealias StoredTransfer = Components.Schemas.StoredTransfer
typealias MoneyRange = Components.Schemas.MoneyRange

/// 账本页上不碰网络的部分，逐条对照网页：pages/ledger/filters.ts、listMath.ts、ExpenseRow、BudgetSection，
/// features/ledger/people.ts、useSettled.ts。测试在 LedgerTests。
enum LedgerLogic {
    // MARK: - 同行人（features/ledger/people.ts、api/books.ts 的 withPastMembers）

    /// 「你」、名字，不认识时「有人」。
    static func nameOf(_ id: String?, me: String, members: [Member]) -> String {
        TodayLogic.nameOrSomeone(id, me: me, members: members)
    }

    /// 在书里的人，按加入次序：能付钱、能分摊的人。
    static func activeInOrder(_ members: [Member]) -> [Member] {
        members.filter { $0.status == .active }.sorted { $0.order < $1.order }
    }

    /// 页面要叫得出名字的所有人：书的概览里在书的人，加上 `GET /members` 里已经退出、被移除的。
    static func named(active: [Member], all: [Member]?) -> [Member] {
        guard let all else { return active }
        let known = Set(active.map(\.id))
        return active + all.filter { !known.contains($0.id) }
    }

    /// 列表里的名字：我自己是「阿树（你）」。
    static func listName(_ m: Member, me: String) -> String {
        m.id == me ? Copy.ledger.sheet.payerYou(m.name) : m.name
    }

    // MARK: - 结清（useSettled.ts）

    /// 真的结清了吗：服务端说结清了，并且没有一笔共同的账还没算进去（没有汇率也没有实际扣款）。
    /// 明细还没读到时算没结清。
    static func settled(server: Bool, expenses: [Expense]?) -> Bool {
        guard server, let expenses else { return false }
        return !expenses.contains { $0.split.mode != .personal && $0.effective == nil }
    }

    /// 缺汇率、没算进余额和结算的共同账。退税缺汇率另有笔数（`refund_summary`），两个数不是一回事。
    static func unconverted(_ expenses: [Expense]) -> Int {
        expenses.filter { $0.split.mode != .personal && $0.effective == nil }.count
    }

    // MARK: - 明细的合计（listMath.ts）

    /// `member` 在这一笔里的份额（结算货币）；换算不了或者是个人花费时为 nil。
    static func shareOf(_ e: Expense, member: String, members: [Member]) -> Int? {
        guard let effective = e.effective, e.split.mode != .personal, e.split.mode != .unknownValue else { return nil }
        let everyone = activeInOrder(members).map(\.id)
        return LedgerShares.owedShares(e, total: effective.amount, members: members, everyone: everyone)[member] ?? 0
    }

    /// 列表下面的合计，和它来自的那个预算数字对得上：共同账的实际金额，或者某个人在其中的份额。
    /// 按人看、又有一笔的分法这一版不认识时是 nil：少算一笔的合计不能写出来。
    static func listTotal(_ expenses: [Expense], member: String?, members: [Member]) -> Int? {
        var total = 0
        for e in expenses where e.split.mode != .personal {
            guard let effective = e.effective else { continue }
            guard let member else { total += effective.amount; continue }
            guard let share = shareOf(e, member: member, members: members) else { return nil }
            total += share
        }
        return total
    }

    // MARK: - 明细的一行（ExpenseRow.tsx）

    /// 没写说明时用类别（吃、交通…），再没有就「没写说明」。
    static func title(_ e: Expense) -> String {
        e.description ?? LIfPresent("ledger.categories.\(e.category.rawValue)") ?? Copy.ledger.list.noDescription
    }

    /// 「小禾付的」「你和小禾付的」。
    static func paidBy(_ e: Expense, me: String, members: [Member]) -> String {
        let names = e.payers.map { nameOf($0.memberId, me: me, members: members) }
        if names.count > 1 { return Copy.ledger.list.paidByTwo(names[0], names[1]) }
        return Copy.ledger.list.paidBy(names.first ?? "")
    }

    /// 要不要写「≈ 折算的金额」：原币不是结算货币，或者记了实际扣款。
    static func isConverted(_ e: Expense, settle: String) -> Bool {
        e.amount.currency != settle || e.charged != nil
    }

    static func refundTone(_ status: Components.Schemas.TaxRefund.StatusPayload) -> StatusTag.Tone {
        switch status {
        case .refunded: .done
        case .failed, .unknownValue: .neutral
        case .pendingCustoms, .customsConfirmed: .attention
        }
    }

    // MARK: - 筛选的选项（ExpenseFiltersBar.tsx）

    /// 日期：书里的每一天，加上有账的日子和正在筛选的那天，排好序。
    static func filterDates(start: String, end: String, expenses: [Expense], selected: String) -> [String] {
        let all = Set(DateText.range(start, end) + expenses.map(\.date) + [selected])
        return all.filter { !$0.isEmpty }.sorted()
    }

    /// 类别的次序（features/ledger/expenseForm.ts 的 CATEGORIES）。
    static let categories: [Components.Schemas.ItemType] = [.food, .stay, .transport, .sight, .shop, .other]

    // MARK: - 预算和实际（BudgetSection.tsx）

    enum BudgetView: String, CaseIterable, Sendable { case day, category, member }

    struct BudgetRow: Identifiable, Equatable {
        let id: String
        let label: String
        let estimate: MoneyRange?
        let actual: MoneyValue
        let filters: LedgerFilters
        var isTotal = false
        /// 点「实际」能筛出那几笔。类别是这一版不认识的，没法拿它去问服务端。
        var canDrill = true
    }

    /// 合计一行，加上按天、按类别或按人的各行；点「实际」筛出那几笔。
    static func budgetRows(_ view: BudgetView, budget: Budget, startDate: String, me: String,
                           members: [Member]) -> [BudgetRow] {
        let total = BudgetRow(id: "total", label: Copy.ledger.budget.total, estimate: budget.total.estimate,
                              actual: budget.total.actual.value, filters: LedgerFilters(), isTotal: true)
        let rows: [BudgetRow]
        switch view {
        case .day:
            rows = budget.byDay.map { d in
                let label = d.date < startDate ? "\(Copy.ledger.budget.beforeTrip) \(DateText.dayLabel(d.date))"
                    : DateText.dayLabel(d.date)
                return BudgetRow(id: d.date, label: label, estimate: d.estimate, actual: d.actual.value,
                                 filters: LedgerFilters(date: d.date))
            }
        case .category:
            rows = budget.byCategory.enumerated().map { i, c in
                let known = c.category != .unknownValue
                return BudgetRow(id: known ? c.category.rawValue : "unknown-\(i)",
                                 label: LIfPresent("ledger.categories.\(c.category.rawValue)") ?? c.category.rawValue,
                                 estimate: c.estimate, actual: c.actual.value,
                                 filters: known ? LedgerFilters(category: c.category.rawValue) : LedgerFilters(),
                                 canDrill: known)
            }
        case .member:
            rows = budget.byMember.map { m in
                BudgetRow(id: m.memberId, label: nameOf(m.memberId, me: me, members: members),
                          estimate: m.estimate, actual: m.actual.value, filters: LedgerFilters(member: m.memberId))
            }
        }
        return [total] + rows
    }

    // MARK: - 汇率（RateSheet.tsx）

    /// 汇率写成正的十进制数，整数最多 9 位、小数最多 10 位。
    static func isValidRate(_ text: String) -> Bool {
        let s = text.trimmingCharacters(in: .whitespaces)
        let parts = s.split(separator: ".", omittingEmptySubsequences: false)
        guard (1...2).contains(parts.count), let whole = parts.first, (1...9).contains(whole.count),
              whole.allSatisfy({ ("0"..."9").contains($0) }) else { return false }
        if parts.count == 2 {
            let frac = parts[1]
            guard (1...10).contains(frac.count), frac.allSatisfy({ ("0"..."9").contains($0) }) else { return false }
        }
        return s.contains { ("1"..."9").contains($0) }
    }
}

/// 明细的筛选（网页 filters.ts 的 ListFilters）：日期、类别、谁的、退税。空字符串是不筛。
struct LedgerFilters: Hashable, Sendable {
    var date = ""
    var category = ""
    var member = ""
    var refund = ""

    static let refunds = ["any", "pending_customs", "customs_confirmed", "refunded", "failed"]

    var isFiltered: Bool { !(date.isEmpty && category.isEmpty && member.isEmpty && refund.isEmpty) }

    /// 同样的条件，作为明细的查询（api.md：「用同样的条件去查账的列表」）。
    var query: [String: String] {
        var q: [String: String] = [:]
        if !date.isEmpty { q["date"] = date }
        if !category.isEmpty { q["category"] = category }
        if !member.isEmpty { q["member_id"] = member }
        if Self.refunds.contains(refund) { q["tax_refund"] = refund }
        return q
    }

    /// 缓存键里的一段，和网页 keys.expenses(bookId, query) 的对象一样：`{}`、`{"date":"2026-12-10"}`。
    var keyPart: String {
        let pairs = query.sorted { $0.key < $1.key }.map { "\"\($0.key)\":\"\($0.value)\"" }
        return "{" + pairs.joined(separator: ",") + "}"
    }
}
