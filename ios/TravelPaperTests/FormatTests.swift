import Foundation
import Testing
@testable import TravelPaper

/// 对照网页 lib/money.test.ts、lib/time.test.ts、lib/names.test.ts。
@Suite struct MoneyFormatTests {
    let jpyOnly = MoneyBook(localCurrency: "JPY", settleCurrency: "JPY")
    let both = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")

    @Test func decimals() {
        #expect(MoneyFormat.decimals("JPY") == 0)
        #expect(MoneyFormat.decimals("CNY") == 2)
        #expect(MoneyFormat.decimals("KRW") == 0)
    }

    @Test func decimalString() {
        #expect(MoneyFormat.decimalString(13200, "JPY") == "13200")
        #expect(MoneyFormat.decimalString(123_450, "CNY") == "1234.50")
        #expect(MoneyFormat.decimalString(-5, "CNY") == "-0.05")
        #expect(MoneyFormat.decimalString(0, "CNY") == "0.00")
    }

    @Test func parse() {
        #expect(MoneyFormat.parse("36,000", currency: "JPY") == 36000)
        #expect(MoneyFormat.parse("128.5", currency: "CNY") == 12850)
        #expect(MoneyFormat.parse("1，234", currency: "JPY") == 1234)
        #expect(MoneyFormat.parse("12.5", currency: "JPY") == nil)
        #expect(MoneyFormat.parse("1.234", currency: "CNY") == nil)
        #expect(MoneyFormat.parse("", currency: "CNY") == nil)
        #expect(MoneyFormat.parse("-3", currency: "CNY") == nil)
        #expect(MoneyFormat.parse("abc", currency: "CNY") == nil)
        #expect(MoneyFormat.parse("1.", currency: "CNY") == nil)
        #expect(MoneyFormat.parse("３６０００", currency: "JPY") == nil, "全角数字不认（和网页一样），会让人改")
    }

    /// 地区的小数点是「,」时（德国、法国…的数字键盘），「12,50」是 12.50：不能悄悄变成 1250。
    @Test func parseTakesTheKeyboardsDecimalSeparator() {
        #expect(MoneyFormat.parse("12,50", currency: "EUR", decimalSeparator: ",") == 1250)
        #expect(MoneyFormat.parse("12,5", currency: "CNY", decimalSeparator: ",") == 1250)
        #expect(MoneyFormat.parse("36,000", currency: "JPY", decimalSeparator: ",") == nil, "说不清的就让人改，不猜")
        #expect(MoneyFormat.parse("36,000", currency: "JPY", decimalSeparator: ".") == 36000)
        #expect(MoneyFormat.parse("12.50", currency: "EUR", decimalSeparator: ",") == 1250)
        #expect(MoneyFormat.typed("0,0485", decimalSeparator: ",") == "0.0485")
        #expect(MoneyFormat.typed("0.0485", decimalSeparator: ".") == "0.0485")
    }

    @Test func yenSymbols() {
        #expect(MoneyFormat.format(.init(amount: 13200, currency: "JPY"), book: jpyOnly) == "¥13,200")
        #expect(MoneyFormat.format(.init(amount: 13200, currency: "JPY"), book: both) == "JP¥13,200")
        #expect(MoneyFormat.format(.init(amount: 80025, currency: "CNY"), book: both) == "CN¥800.25")
        #expect(MoneyFormat.format(.init(amount: 80025, currency: "CNY"),
                                   book: .init(localCurrency: "USD", settleCurrency: "CNY")) == "¥800.25")
    }

    @Test func otherCurrencies() {
        #expect(MoneyFormat.format(.init(amount: 1999, currency: "USD"), book: both) == "US$19.99")
        #expect(MoneyFormat.format(.init(amount: 1999, currency: "EUR"), book: both) == "€19.99")
    }

    @Test func signed() {
        #expect(MoneyFormat.formatSigned(.init(amount: 194_258, currency: "CNY"), book: both) == "+CN¥1,942.58")
        #expect(MoneyFormat.formatSigned(.init(amount: -114_202, currency: "CNY"), book: both) == "-CN¥1,142.02")
        #expect(MoneyFormat.formatSigned(.init(amount: 0, currency: "CNY"), book: both) == "CN¥0.00")
    }

    @Test func range() {
        #expect(MoneyFormat.formatRange(min: 210_000, max: 250_000, currency: "JPY", book: jpyOnly) == "¥210,000–250,000")
        #expect(MoneyFormat.formatRange(min: 5, max: 5, currency: "JPY", book: jpyOnly) == "¥5")
    }
}

@Suite struct DateTextTests {
    @Test func arithmetic() {
        #expect(DateText.addDays("2026-12-31", 1) == "2027-01-01")
        #expect(DateText.daysBetween("2026-12-10", "2026-12-14") == 4)
        #expect(DateText.range("2026-12-10", "2026-12-12") == ["2026-12-10", "2026-12-11", "2026-12-12"])
        #expect(DateText.range("2026-12-12", "2026-12-10").isEmpty)
    }

    @Test func labels() {
        #expect(DateText.weekday("2026-12-10") == "周四")
        #expect(DateText.weekdayShort("2026-12-13") == "日")
        #expect(DateText.dayLabel("2026-03-04") == "3/4 周三")
        #expect(DateText.span("2026-12-10", "2026-12-14") == "12/10 – 12/14")
        #expect(DateText.clockText("09:05") == "9:05")
        #expect(DateText.clockText("19:05") == "19:05")
    }

    @Test func todayFollowsTheBooksZone() throws {
        let now = try #require(ISO8601DateFormatter().date(from: "2026-12-01T16:30:00Z"))
        #expect(DateText.today(in: "Asia/Tokyo", now: now) == "2026-12-02")
        #expect(DateText.today(in: "America/Los_Angeles", now: now) == "2026-12-01")
        #expect(DateText.clock(in: "Asia/Tokyo", now: now) == "01:30")
    }

    @Test func phases() {
        #expect(BookPhase.on(start: "2026-12-10", end: "2026-12-14", today: "2026-12-09") == .before)
        #expect(BookPhase.on(start: "2026-12-10", end: "2026-12-14", today: "2026-12-10") == .during)
        #expect(BookPhase.on(start: "2026-12-10", end: "2026-12-14", today: "2026-12-14") == .during)
        #expect(BookPhase.on(start: "2026-12-10", end: "2026-12-14", today: "2026-12-15") == .after)
    }
}

@Suite struct NamesTests {
    @Test func trimsOnlyEdgeSpaces() {
        #expect(Names.trim("\u{3000} 阿树 \u{A0}") == "阿树")
        #expect(Names.trim("\u{FEFF}阿树") == "\u{FEFF}阿树")
    }

    @Test func problems() {
        #expect(Names.problem("  ") == .required)
        #expect(Names.problem(String(repeating: "字", count: 21)) == .tooLong)
        #expect(Names.problem(String(repeating: "字", count: 20)) == nil)
        #expect(Names.problem("阿\n树") == .invalid)
        #expect(Names.problem("阿\u{200B}树") == .invalid)
        #expect(Names.problem("👨‍👩‍👧") == nil)
    }
}
