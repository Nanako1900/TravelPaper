import Foundation

/// 退税页上不碰网络的部分（网页 pages/tax-refunds/hints.ts、rules.ts、PassportGroup、ReceivedSheet、
/// useRefundActions）。谁带哪几样去海关在 `TodayLogic.whoBrings`（features/ledger/taxRefund/departure.ts）。
enum TaxRefundLogic {
    typealias Status = Components.Schemas.TaxRefund.StatusPayload

    /// 规则核实的日子（产品设计 §6.8、§15）。
    static let rulesCheckedOn = "2026-12-19"
    /// 日本：同一家店同一天不含税满 5,000 日元。
    static let jpThreshold = MoneyValue(amount: 5000, currency: "JPY")

    /// 往前推一步：海关已确认、已到账（带到账金额）、没退成。
    struct Step: Hashable, Sendable {
        let status: Status
        var refunded: MoneyValue?
    }

    /// 提示的代码换成话（data-model.md：提示是代码加数据，文字在前端）。
    static func hintText(_ hint: Components.Schemas.TaxRefundHint, book: MoneyBook) -> String {
        let t = Copy.taxRefunds.hints.self
        switch hint {
        case .case1(let h):
            let threshold = MoneyValue(amount: h.storeDayTotal.amount + h.shortfall.amount, currency: h.shortfall.currency)
            return t.below_threshold(MoneyFormat.format(h.storeDayTotal.value, book: book),
                                     MoneyFormat.format(h.shortfall.value, book: book),
                                     MoneyFormat.format(threshold, book: book))
        case .case2(let h): return t.leave_by(DateText.monthDay(h.date))
        case .case3: return t.consumable
        case .UnknownVariant: return Copy.ios.unknown.notice
        }
    }

    static func isBelowThreshold(_ refund: Components.Schemas.TaxRefund) -> Bool {
        refund.hints.contains { if case .case1 = $0 { true } else { false } }
    }

    static func tone(_ status: Status) -> StatusTag.Tone { LedgerLogic.refundTone(status) }

    /// 「预计退 ¥420」，没到门槛的「够门槛的话预计退 ¥420」，到账了「到账 ¥950」。
    static func expectText(_ refund: Components.Schemas.TaxRefund, book: MoneyBook) -> String {
        let row = Copy.taxRefunds.row.self
        if refund.status == .refunded, let got = refund.refunded { return row.got(MoneyFormat.format(got.value, book: book)) }
        let estimate = MoneyFormat.format(refund.estimatedRefund.value, book: book)
        return isBelowThreshold(refund) ? row.expectIfQualifies(estimate) : row.expect(estimate)
    }

    /// 一个护照的旁注：「预计 ¥2,500 · 已到账 ¥950」。
    static func groupAside(estimated: MoneyValue, refunded: MoneyValue, book: MoneyBook) -> String {
        let g = Copy.taxRefunds.group.self
        var parts = [g.estimated(MoneyFormat.format(estimated, book: book))]
        if refunded.amount > 0 { parts.append(g.refunded(MoneyFormat.format(refunded, book: book))) }
        return parts.joined(separator: " · ")
    }

    /// 这一笔还能往前推的两步：待出境确认时「海关已确认」，等退款时「已到账」；都可以「没退成」。
    static func canStep(_ status: Status) -> Bool { status == .pendingCustoms || status == .customsConfirmed }

    /// 写完之后说什么（taxRefunds.toast，没有的说「已保存」）。
    static func toast(_ status: Status) -> String {
        LIfPresent("taxRefunds.toast.\(status.rawValue)") ?? Copy.common.saved
    }

    /// 日本的退税规则，五条（网页 taxRefunds.rules.items 是返回数组的函数，没导出；文字在 copy-ios.json）。
    static func rules(book: MoneyBook) -> [String] {
        let threshold = MoneyFormat.format(jpThreshold, book: book)
        return [Copy.ios.taxRefunds.rules.item1, Copy.ios.taxRefunds.rules.item2(threshold),
                Copy.ios.taxRefunds.rules.item3, Copy.ios.taxRefunds.rules.item4, Copy.ios.taxRefunds.rules.item5]
    }

    // MARK: - 到账了多少（ReceivedSheet.tsx）

    /// 到账金额的币种：预估的币种，没有就是原币。
    static func receivedCurrency(_ e: Expense) -> String {
        e.taxRefund?.estimatedRefund.currency ?? e.amount.currency
    }

    /// 输入框里先填预估的数。
    static func receivedDefault(_ e: Expense) -> String {
        e.taxRefund.map { MoneyFormat.decimalString($0.estimatedRefund.amount, $0.estimatedRefund.currency) } ?? ""
    }

    /// 写了多少：必须是这个币种的金额，并且不比含税价多（服务端会拒绝：openapi TaxRefundInput）。
    static func received(_ text: String, expense e: Expense) -> Result<MoneyValue, ReceivedError> {
        let t = Copy.taxRefunds.received.self
        let currency = receivedCurrency(e)
        let trimmed = text.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return .failure(.init(message: t.required)) }
        guard let amount = MoneyFormat.parse(trimmed, currency: currency) else { return .failure(.init(message: t.invalid)) }
        if let included = e.taxRefund?.taxIncluded, included.currency == currency, amount > included.amount {
            return .failure(.init(message: t.tooMuch(MoneyFormat.decimalString(included.amount, currency), currency)))
        }
        return .success(MoneyValue(amount: amount, currency: currency))
    }

    struct ReceivedError: Error, Equatable {
        let message: String
    }
}

/// `refund_summary` 的一个口径（结算货币，服务端算好的）：我的（我付的共同账的那份加我的个人购买），或者全部共同账。
/// 两个口径有重叠，金额和笔数都不能相加，所以分开写。
struct RefundEstimate: Equatable, Identifiable {
    enum Scope: Equatable { case mine, shared }

    let id: Scope
    let inTransit: MoneyValue
    let below: MoneyValue
    let missingRate: Int
    let unknownThreshold: Int

    init(_ id: Scope, _ a: Components.Schemas.RefundAmounts) {
        self.id = id
        inTransit = a.inTransit.value
        below = a.belowThreshold.value
        missingRate = a.missingRateCount
        unknownThreshold = a.unknownThresholdCount
    }

    /// 我的在前；什么都没有的口径不写。
    static func list(_ s: Components.Schemas.RefundSummary) -> [RefundEstimate] {
        [RefundEstimate(.mine, s.mine), RefundEstimate(.shared, s.shared)].filter {
            $0.stillWaiting || $0.below.amount > 0
        }
    }

    /// 还有钱会退回来，或者说不准有没有。没到门槛的不算在等。
    var stillWaiting: Bool { inTransit.amount > 0 || missingRate > 0 || unknownThreshold > 0 }

    var title: String { id == .mine ? Copy.ios.refunds.mine : Copy.ios.refunds.shared }

    /// 「在路上 ¥97 · 没到门槛 ¥20」；都是 0 时为 nil。
    func amounts(_ book: MoneyBook) -> String? {
        let parts = [(inTransit, Copy.ios.refunds.inTransit), (below, Copy.ios.refunds.below)]
            .filter { $0.0.amount > 0 }
            .map { $0.1(MoneyFormat.format($0.0, book: book)) }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// 没算进来的，缺汇率和不知道门槛各说一句。
    var notes: [String] {
        [(missingRate, Copy.ios.refunds.missingRate), (unknownThreshold, Copy.ios.refunds.unknownThreshold)]
            .filter { $0.0 > 0 }.map { $0.1($0.0) }
    }
}
