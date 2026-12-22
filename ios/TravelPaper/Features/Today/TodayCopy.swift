import Foundation

/// 网页 copy/today.ts、attention.ts、inbox.ts 里带判断的文案函数。导出脚本只拿到了它们的一个分支
/// （或者整个没导出，见 `CopyNotExported`），这里照网页的判断拼回来；其他分支在 copy-ios.json，逐字照抄网页。
enum TodayCopy {
    /// today.countdown：0 今天出发，1 明天出发，其余「还有 N 天出发」。
    static func countdown(_ n: Int) -> String {
        switch n {
        case 0: Copy.ios.today.countdownToday
        case 1: Copy.ios.today.countdownTomorrow
        default: Copy.today.countdown(n)
        }
    }

    /// today.bookings.left：0 是「都订好了」。
    static func bookingsLeft(_ n: Int) -> String {
        n == 0 ? Copy.ios.today.allBooked : Copy.today.bookings.left(n)
    }

    /// today.compare.changed（没导出）。
    static func compareChanged(total: Int, ai: Int) -> String {
        ai > 0 ? Copy.ios.today.compareChangedAi(total, ai) : Copy.ios.today.compareChanged(total)
    }

    /// today.compare.manual（没导出）。
    static func compareManual(_ n: Int) -> String {
        n > 0 ? Copy.ios.today.compareManual(n) : Copy.ios.today.compareAllAi
    }

    /// today.during.heading（没导出）：有城市写「今天在雾川」，否则这一天的标题，再没有就是「今天」。
    static func duringHeading(city: String?, title: String?) -> String {
        if let city { return Copy.ios.today.duringHeadingCity(city) }
        return title ?? Copy.ios.today.duringHeadingPlain
    }

    /// today.departure.checks：分钟数是 nil 或 0 时用不带数的说法。
    static func check(_ check: Components.Schemas.DayCheck) -> String {
        let minutes = check.minutes.flatMap { $0 == 0 ? nil : $0 }
        switch check.kind {
        case .tightConnection:
            return minutes.map { Copy.today.departure.checks.tight_connection($0) } ?? Copy.ios.today.tightConnectionPlain
        case .longTransit:
            return minutes.map { Copy.today.departure.checks.long_transit($0) } ?? Copy.ios.today.longTransitPlain
        case .lateReturn:
            return Copy.today.departure.checks.late_return
        case .unknownValue:
            return Copy.ios.unknown.notice
        }
    }

    /// inbox.attention（没导出）：一个文件和多个文件说法不同。
    static func inboxAttention(_ n: Int) -> String {
        n > 1 ? Copy.ios.inbox.attentionMany(n) : Copy.ios.inbox.attentionOne
    }
}
