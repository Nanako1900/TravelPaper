// 契约里常用的类型的短名字。各段共用，放在一处，免得两段各写一个重名。
// （Book、BookOverview、Member 在 BookShell.swift，Me 在 AppEnvironment.swift，BookList 在 HomeView.swift。）

import SwiftUI

typealias Item = Components.Schemas.Item
typealias ItemTime = Components.Schemas.ItemTime
typealias Leg = Components.Schemas.Leg
typealias DaySummary = Components.Schemas.DaySummary
typealias DayDetail = Components.Schemas.DayDetail
typealias Booking = Components.Schemas.Booking
typealias BookingList = Components.Schemas.BookingList
typealias Attention = Components.Schemas.Attention
typealias AttentionList = Components.Schemas.AttentionList
typealias Attachment = Components.Schemas.Attachment
typealias InviteState = Components.Schemas.InviteState
typealias BalanceSummary = Components.Schemas.BalanceSummary
typealias Settlement = Components.Schemas.Settlement
typealias Expense = Components.Schemas.Expense
typealias ExpenseList = Components.Schemas.ExpenseList
typealias TaxRefundOverview = Components.Schemas.TaxRefundOverview

extension Booking: Identifiable {}
extension Item: Identifiable {}
extension Expense: Identifiable {}

extension ItemTime {
    /// 有钟点的开始时刻（exact、range）；时段和没写时间的为 nil。
    var start: String? {
        switch self {
        case .case1(let t): t.start
        case .case2(let t): t.start
        case .case3, .case4, .UnknownVariant: nil
        }
    }

    /// 时段的结束时刻（只有 range 有）。
    var end: String? {
        if case .case2(let t) = self { return t.end }
        return nil
    }

    /// 时间线左边那一列怎么写（网页 TimelineRow 的 time）。
    var timelineTime: TimelineRow<EmptyView>.Time {
        switch self {
        case .case1(let t): .clock(t.start)
        case .case2(let t): .clock(t.start, end: t.end)
        case .case3(let t): .period(t.label)
        case .case4, .UnknownVariant: .none
        }
    }
}

typealias Page = Components.Schemas.Page
typealias PageList = Components.Schemas.PageList
typealias Journal = Components.Schemas.Journal
typealias DayJournal = Components.Schemas.DayJournal
typealias ShareSettings = Components.Schemas.ShareSettings

extension Components.Schemas.Money {
    var value: MoneyValue { MoneyValue(amount: amount, currency: currency) }
}

extension Components.Schemas.NonNegativeMoney {
    var value: MoneyValue { MoneyValue(amount: amount, currency: currency) }
}

extension Components.Schemas.PositiveMoney {
    var value: MoneyValue { MoneyValue(amount: amount, currency: currency) }
}
