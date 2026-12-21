import SwiftUI

/// 书里的页面之间的链接（网页 app/paths.ts 的 routes.*）。今天页的每一个入口都走这里；
/// 还没做的页面先推入占位页，后面的段做好一页就在 `AppRouter.follow` 里换成真正的去处。
enum BookLink: Hashable {
    case settings
    case inbox
    case connectAI
    case history
    case compare(from: String)
    case bookings
    case itinerary
    case day(String)
    case item(date: String, id: String)
    case itemByID(String)
    case route(String)
    case ledger
    case taxRefunds
    case reader
    case activity(held: Bool)
    /// 路上悬浮的「记一笔」：第 3 段的面板。
    case newExpense
    /// 路上悬浮的「拍一张」：拍照进待整理。
    case capture
    /// 今天页的「加封面」「换封面」「封面来源」：封面的面板。
    case coverSheet
}

extension AppRouter {
    /// 跟着一个链接走：本身是标签的换标签，其余推入当前标签（行程里的某一天推进行程标签）。
    func follow(_ link: BookLink) {
        switch link {
        case .itinerary: tab = .itinerary
        case .ledger: tab = .ledger
        case .reader: tab = .book
        // TODO(第 2 段 B)：换成某一天的页面。
        case .day(let date): push(BookDestination.placeholder(DateText.dayLabel(date)), in: .itinerary)
        default: push(BookDestination.placeholder(link.placeholderTitle))
        }
    }
}

private extension BookLink {
    /// 占位页的标题：网页那一页的标题。
    var placeholderTitle: String {
        switch self {
        case .settings: Copy.settings.title
        case .inbox: Copy.inbox.title
        case .connectAI: Copy.ai.title
        case .history: Copy.history.title
        case .compare: Copy.history.compare.heading
        case .bookings: Copy.bookings.title
        case .itinerary, .day: Copy.itinerary.title
        case .item, .itemByID: Copy.itinerary.title
        case .route: Copy.route.title
        case .ledger: Copy.ledger.title
        case .taxRefunds: Copy.taxRefunds.title
        case .reader: Copy.book.reader.title
        case .activity: Copy.activity.title
        case .newExpense: Copy.today.actions.expense
        case .capture: Copy.today.actions.photo
        case .coverSheet: Copy.photos.sheet.titleCover
        }
    }
}
