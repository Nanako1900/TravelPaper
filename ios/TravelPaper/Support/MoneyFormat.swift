import Foundation

/// 金额：最小货币单位的整数加币种（data-model.md「Money」）。全程不经过浮点数。
struct MoneyValue: Hashable, Sendable, Codable {
    let amount: Int
    let currency: String
}

/// 一本书里决定日元、人民币写法的两个币种。
struct MoneyBook: Hashable, Sendable {
    let localCurrency: String
    let settleCurrency: String
}

/// 金额的格式化和解析，逐条对照网页 lib/money.ts。
///
/// 符号（ui.md §6 金额）：一本书的当地货币和结算货币里，日元和人民币只出现一种时写 `¥`；
/// 两种都出现时日元写 `JP¥`、人民币写 `CN¥`。其他币种用 zh-CN 的写法（`US$`、`£`、`€`…）。
enum MoneyFormat {
    static let locale = Locale(identifier: "zh_CN")

    /// 币种的小数位数（JPY 0、CNY 2、KWD 3），取自系统的 ISO 4217 数据。
    static func decimals(_ currency: String) -> Int {
        let f = NumberFormatter()
        f.numberStyle = .currency
        f.locale = locale
        f.currencyCode = currency
        return f.maximumFractionDigits
    }

    /// 13200 JPY → "13200"；123450 CNY → "1234.50"；-5 CNY → "-0.05"。
    static func decimalString(_ amount: Int, _ currency: String) -> String {
        let digits = decimals(currency)
        let sign = amount < 0 ? "-" : ""
        let abs = String(amount.magnitude)
        guard digits > 0 else { return sign + abs }
        let padded = String(repeating: "0", count: max(0, digits + 1 - abs.count)) + abs
        return "\(sign)\(padded.dropLast(digits)).\(padded.suffix(digits))"
    }

    /// 输入的文字 → 最小单位：「36,000」JPY → 36000，「128.5」CNY → 12850。不合法时为 nil。
    /// `decimalSeparator`：数字键盘上的小数点（跟着手机的地区）。德国、法国这些地区是「,」，那里的「12,50」是
    /// 12.50，不是 1250（不然金额悄悄大了 100 倍）；那里的「36,000」就成了不合法的小数位，会让人改，不会记错。
    static func parse(_ text: String, currency: String,
                      decimalSeparator: String? = Locale.current.decimalSeparator) -> Int? {
        let cleaned = typed(text, decimalSeparator: decimalSeparator)
            .filter { $0 != "," && $0 != "，" && !$0.isWhitespace }
        let parts = cleaned.split(separator: ".", omittingEmptySubsequences: false)
        guard (1...2).contains(parts.count), let whole = parts.first, !whole.isEmpty,
              whole.allSatisfy(\.isASCIIDigit) else { return nil }
        let frac = parts.count == 2 ? String(parts[1]) : ""
        if parts.count == 2, frac.isEmpty || !frac.allSatisfy(\.isASCIIDigit) { return nil }
        let digits = decimals(currency)
        guard frac.count <= digits else { return nil }
        let text = String(whole) + frac.padding(toLength: digits, withPad: "0", startingAt: 0)
        guard let minor = Int(text), minor <= 9_007_199_254_740_991 else { return nil }
        return minor
    }

    /// 数字键盘按地区打出的小数点换成「.」（地区的小数点本来就是「.」时原样）。汇率这类小数也用它。
    static func typed(_ text: String, decimalSeparator: String? = Locale.current.decimalSeparator) -> String {
        guard let sep = decimalSeparator, !sep.isEmpty, sep != "." else { return text }
        return text.replacingOccurrences(of: sep, with: ".")
    }

    /// 反过来，填到输入框里：12850 CNY → "128.50"。
    static func inputText(_ money: MoneyValue?) -> String {
        money.map { decimalString($0.amount, $0.currency) } ?? ""
    }

    /// `¥`、`JP¥`、`CN¥`；nil 表示用系统自己的符号。
    static func symbol(_ currency: String, book: MoneyBook) -> String? {
        guard currency == "JPY" || currency == "CNY" else { return nil }
        let other = currency == "JPY" ? "CNY" : "JPY"
        let otherInBook = book.localCurrency == other || book.settleCurrency == other
        if !otherInBook { return "¥" }
        return currency == "JPY" ? "JP¥" : "CN¥"
    }

    /// {13200, JPY} → "¥13,200"（只有日元的书）或 "JP¥13,200"（日元和人民币都有的书）。
    static func format(_ money: MoneyValue, book: MoneyBook) -> String {
        render(money, book: book, signed: false)
    }

    /// 总带正负号："+¥12.00" / "-¥12.00" / "¥0.00"。配合「应收」「应付」的字用。
    static func formatSigned(_ money: MoneyValue, book: MoneyBook) -> String {
        render(money, book: book, signed: true)
    }

    /// "¥210,000–250,000"，相等时只写一个数。
    static func formatRange(min: Int, max: Int, currency: String, book: MoneyBook) -> String {
        let low = format(MoneyValue(amount: min, currency: currency), book: book)
        if min == max { return low }
        return "\(low)–\(grouped(decimalString(max, currency)))"
    }

    private static func render(_ money: MoneyValue, book: MoneyBook, signed: Bool) -> String {
        let number = grouped(decimalString(abs(money.amount), money.currency))
        let symbol = symbol(money.currency, book: book) ?? systemSymbol(money.currency)
        let sign: String
        if money.amount < 0 { sign = "-" } else if signed && money.amount > 0 { sign = "+" } else { sign = "" }
        return "\(sign)\(symbol)\(number)"
    }

    /// "1234567.50" → "1,234,567.50"
    static func grouped(_ decimal: String) -> String {
        let negative = decimal.hasPrefix("-")
        let body = negative ? String(decimal.dropFirst()) : decimal
        let parts = body.split(separator: ".", maxSplits: 1)
        let whole = String(parts[0])
        var out = ""
        for (i, ch) in whole.reversed().enumerated() {
            if i > 0, i % 3 == 0 { out.append(",") }
            out.append(ch)
        }
        let groupedWhole = String(out.reversed())
        return (negative ? "-" : "") + groupedWhole + (parts.count == 2 ? ".\(parts[1])" : "")
    }

    /// zh-CN 的货币符号，例如 USD → "US$"、EUR → "€"、GBP → "£"。
    static func systemSymbol(_ currency: String) -> String {
        let f = NumberFormatter()
        f.numberStyle = .currency
        f.locale = locale
        f.currencyCode = currency
        return f.currencySymbol ?? currency
    }
}

extension Character {
    /// 0–9（全角数字、别的文字里的数字不算）。金额、钟点、分钟数的输入都只认它。
    var isASCIIDigit: Bool { ("0"..."9").contains(self) }
}
