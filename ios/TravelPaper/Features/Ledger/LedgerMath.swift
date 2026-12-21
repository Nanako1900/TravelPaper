import Foundation

/// 账本里少数几处要在手机上算的钱（网页 features/ledger/engine 的 decimal.ts、convert.ts、taxRefund.ts 和
/// features/outbox/estimate.ts）：汇率和税率按精确的分数算（128 位整数，不经过浮点数），只舍入一次。
///
/// 只用在三处：记一笔时按税率算出的预计退税、等分的预览，以及还没发出去的账对我的余额的**估算**。
/// 余额和怎么结清一律用服务端的回答（AGENTS.md 红线 8，任务书第 3 段）。
enum LedgerMath {
    struct Fraction: Equatable {
        let num: Int128
        let den: Int128
    }

    /// "0.0485" → 485/10000。不是普通的非负小数时为 nil。
    static func parseDecimal(_ text: String) -> Fraction? {
        let s = text.trimmingCharacters(in: .whitespaces)
        let parts = s.split(separator: ".", omittingEmptySubsequences: false)
        guard (1...2).contains(parts.count), let whole = parts.first, !whole.isEmpty,
              whole.allSatisfy(\.isASCIINumber) else { return nil }
        let frac = parts.count == 2 ? String(parts[1]) : ""
        if parts.count == 2, frac.isEmpty || !frac.allSatisfy(\.isASCIINumber) { return nil }
        // 128 位整数放得下 38 位十进制数。
        guard whole.count + frac.count <= 30, let num = Int128(String(whole) + frac) else { return nil }
        return Fraction(num: num, den: pow10(frac.count))
    }

    static func pow10(_ n: Int) -> Int128 {
        var v: Int128 = 1
        for _ in 0..<max(0, n) { v *= 10 }
        return v
    }

    /// num / den 四舍五入（远离零）。den > 0。不先乘 2，num 再大也不会溢出。
    static func divRound(_ num: Int128, _ den: Int128) -> Int128 {
        let neg = num < 0
        let abs = num.magnitude
        let d = UInt128(den)
        var q = abs / d
        if abs % d >= d - abs % d { q += 1 }
        let r = Int128(q)
        return neg ? -r : r
    }

    /// 几个数相乘；超出 128 位时为 nil（服务端的数据再怪也不让 App 崩掉）。
    static func product(_ factors: Int128...) -> Int128? {
        var v: Int128 = 1
        for f in factors {
            let (r, overflow) = v.multipliedReportingOverflow(by: f)
            if overflow { return nil }
            v = r
        }
        return v
    }

    /// 一个币种的一个单位有多少个最小单位：JPY 1，CNY 100。
    static func unitScale(_ currency: String) -> Int128 { pow10(MoneyFormat.decimals(currency)) }

    /// 超出 JavaScript 安全整数（2^53 − 1）的为 nil，和网页一样不给出错的数（中间的乘积超出 128 位时也是 nil）。
    static func safe(_ v: Int128) -> Int? {
        let limit: Int128 = 9_007_199_254_740_991
        guard v <= limit, v >= -limit else { return nil }
        return Int(v)
    }

    /// 按约定的汇率换成结算货币，按结算货币的最小单位四舍五入一次（architecture.md §4.7）。同币种不变；
    /// 没有能用的汇率时为 nil（不猜）。`rates`：币种 → 汇率的小数文字。
    static func convert(_ money: MoneyValue, settle: String, rates: [String: String]) -> MoneyValue? {
        if money.currency == settle { return MoneyValue(amount: money.amount, currency: settle) }
        guard let text = rates[money.currency], let rate = parseDecimal(text), rate.num != 0 else { return nil }
        guard let num = product(Int128(money.amount), rate.num, unitScale(settle)),
              let den = product(rate.den, unitScale(money.currency)) else { return nil }
        return safe(divRound(num, den)).map { MoneyValue(amount: $0, currency: settle) }
    }

    /// 一笔账在结算货币里花了多少（退税之前）：填了实际扣款就用它，否则按汇率换算。
    static func convertedTotal(amount: MoneyValue, charged: MoneyValue?, settle: String,
                               rates: [String: String]) -> MoneyValue? {
        if let charged, charged.currency == settle { return charged }
        return convert(amount, settle: settle, rates: rates)
    }

    /// 含税价能退多少：价 × r / (1 + r)，向下取整（网页 estimateRefund）。
    static func estimateRefund(_ taxIncluded: MoneyValue, rate: String) -> MoneyValue? {
        guard let r = parseDecimal(rate), let num = product(Int128(taxIncluded.amount), r.num) else { return nil }
        let den = r.den + r.num
        return safe(num / den).map { MoneyValue(amount: $0, currency: taxIncluded.currency) }
    }

    /// 汇率表 → 币种到汇率文字。
    static func rateMap(_ rates: [Rate]) -> [String: String] {
        Dictionary(rates.map { ($0.currency, $0.rate) }, uniquingKeysWith: { a, _ in a })
    }

    /// 还没发出去的账都记上之后，我的余额会动多少（网页 features/outbox/estimate.ts 的 pendingNetChange）：
    /// 照服务端的规则换算、按加入次序分。只是估算（服务端可能还会拒收，汇率也可能先变），界面上标成估算。
    /// 个人花费不影响余额；有一笔换算不了（还没有汇率）时为 nil。
    static func pendingNetChange(_ pending: [ExpenseFields], me: String, members: [Member], settle: String,
                                 rates: [Rate]) -> Int? {
        let map = rateMap(rates)
        let everyone = members.filter { $0.status == .active }.map(\.id)
        var change = 0
        for e in pending where e.split.mode != .personal {
            guard let total = convertedTotal(amount: e.amount, charged: e.charged, settle: settle, rates: map) else {
                return nil
            }
            change += LedgerShares.paidShares(payers: e.contractPayers, total: total.amount, members: members)[me] ?? 0
            change -= LedgerShares.owedShares(split: e.contractSplit, payers: e.contractPayers, total: total.amount,
                                              members: members, everyone: everyone)[me] ?? 0
        }
        return change
    }
}

private extension Character {
    var isASCIINumber: Bool { isASCII && isNumber }
}
