import Foundation

/// 日期和时刻一律按书所在地读（architecture.md §4.8），不按手机的时区。
/// `YYYY-MM-DD` 本身没有时区，加减在 UTC 里做。逐条对照网页 lib/time.ts 与 lib/phase.ts。
enum DateText {
    static let weekdays = ["日", "一", "二", "三", "四", "五", "六"]

    private static var utc: Calendar {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }

    static func parse(_ date: String) -> (y: Int, m: Int, d: Int)? {
        let parts = date.split(separator: "-")
        guard parts.count == 3, parts[0].count == 4, let y = Int(parts[0]), let m = Int(parts[1]), let d = Int(parts[2])
        else { return nil }
        return (y, m, d)
    }

    static func utcDate(_ date: String) -> Date? {
        guard let p = parse(date) else { return nil }
        return utc.date(from: DateComponents(year: p.y, month: p.m, day: p.d))
    }

    static func string(fromUTC date: Date) -> String {
        let c = utc.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", c.year ?? 0, c.month ?? 0, c.day ?? 0)
    }

    /// 某地今天的日期。「现在」来自 `AppClock`，测试可以固定。
    static func today(in timeZone: String, now: Date) -> String {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: timeZone) ?? .current
        let comps = c.dateComponents([.year, .month, .day], from: now)
        return String(format: "%04d-%02d-%02d", comps.year ?? 0, comps.month ?? 0, comps.day ?? 0)
    }

    /// 某地的钟点，`HH:MM`（24 小时）。
    static func clock(in timeZone: String, now: Date) -> String {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: timeZone) ?? .current
        let comps = c.dateComponents([.hour, .minute], from: now)
        return String(format: "%02d:%02d", comps.hour ?? 0, comps.minute ?? 0)
    }

    static func daysBetween(_ from: String, _ to: String) -> Int {
        guard let a = utcDate(from), let b = utcDate(to) else { return 0 }
        return Int((b.timeIntervalSince(a) / 86_400).rounded())
    }

    static func addDays(_ date: String, _ n: Int) -> String {
        guard let d = utcDate(date) else { return date }
        return string(fromUTC: d.addingTimeInterval(Double(n) * 86_400))
    }

    static func range(_ start: String, _ end: String) -> [String] {
        let n = daysBetween(start, end)
        guard n >= 0 else { return [] }
        return (0...n).map { addDays(start, $0) }
    }

    /// "三"
    static func weekdayShort(_ date: String) -> String {
        guard let d = utcDate(date) else { return "" }
        return weekdays[utc.component(.weekday, from: d) - 1]
    }

    /// "周三"
    static func weekday(_ date: String) -> String { "周" + weekdayShort(date) }

    /// "10"
    static func dayOfMonth(_ date: String) -> String { parse(date).map { String($0.d) } ?? "" }

    /// "3/4"
    static func monthDay(_ date: String) -> String { parse(date).map { "\($0.m)/\($0.d)" } ?? date }

    /// "3/4 周一"
    static func dayLabel(_ date: String) -> String { "\(monthDay(date)) \(weekday(date))" }

    /// "3/4 – 3/8"
    static func span(_ start: String, _ end: String) -> String { "\(monthDay(start)) – \(monthDay(end))" }

    /// 读屏用："2026年12月10日 周四"（网页 ui.dateFull）。
    static func full(_ date: String) -> String {
        guard let p = parse(date) else { return date }
        return Copy.ui.dateFull(p.y, p.m, p.d, weekday(date))
    }

    /// "09:05" → "9:05"
    static func clockText(_ time: String) -> String {
        if time.count >= 2, time.hasPrefix("0"), time.dropFirst().first?.isNumber == true,
           time.dropFirst(2).first == ":" {
            return String(time.dropFirst())
        }
        return time
    }

    /// UTC 时间戳在书所在地显示成 "12/18 22:30"。
    static func timestamp(_ date: Date, timeZone: String) -> String {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: timeZone) ?? .current
        let p = c.dateComponents([.month, .day, .hour, .minute], from: date)
        return String(format: "%d/%d %02d:%02d", p.month ?? 0, p.day ?? 0, p.hour ?? 0, p.minute ?? 0)
    }

    /// 时间戳在书所在地是哪一天。
    static func date(of timestamp: Date, timeZone: String) -> String { today(in: timeZone, now: timestamp) }
}

/// 一本书的三个阶段（产品设计 §2）：出发前、路上（含首末两天）、回来后。服务端的 `Book.phase` 同样算。
enum BookPhase: String, Sendable {
    case before, during, after

    static func on(start: String, end: String, today: String) -> BookPhase {
        if DateText.daysBetween(today, start) > 0 { return .before }
        if DateText.daysBetween(end, today) > 0 { return .after }
        return .during
    }

    var label: String { Copy.phase[rawValue] }
}
