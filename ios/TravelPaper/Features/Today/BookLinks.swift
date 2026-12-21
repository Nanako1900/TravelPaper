import SwiftUI

/// 书里的页面之间的链接（网页 app/paths.ts 的 routes.*）。今天页、行程的每一个入口都走这里；
/// 还没做的页面先推入占位页，后面的段做好一页就在 `AppRouter.follow` 里换成真正的去处。
enum BookLink: Hashable {
    case settings
    case inbox
    case connectAI
    case history
    case compare(from: String)
    /// 某一天和定稿比（网页 routes.compare(book, { day })）。
    case compareDay(String)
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
    /// 路上悬浮的「记一笔」：第 3 段的面板。行程里的「记这一项的花费」也先到这里。
    case newExpense
    /// 路上悬浮的「拍一张」：拍照进待整理。
    case capture
    /// 今天页的「加封面」「换封面」「封面来源」：封面的面板。
    case coverSheet
    /// 图册，只看某一天或某一项（`upload`：直接传照片）。第 4 段。
    case album(date: String?, itemID: String?, upload: Bool)
    /// 加一项（第 5 段的编辑面板）。
    case newItem(date: String)
    /// 改这一天（城市、标题）。第 5 段。
    case editDay(String)
    /// 详情右上的「编辑」。第 5 段。
    case editItem(date: String, id: String)
    /// 加配图、再加一张配图（这一天的）。第 5 段。
    case addDayPhoto(String)
    /// 打开一张凭证（第 2 段 C：离线凭证）。
    case voucher(String)
    /// 拍一张、选文件，放进这一项（或它的预订）的凭证。第 2 段 C。
    case addVoucher(itemID: String)
}

extension AppRouter {
    /// 跟着一个链接走：本身是标签的换标签；某一天、某一项进行程标签（网页 /days/… 在行程标签下）；其余推入当前标签。
    func follow(_ link: BookLink) {
        switch link {
        case .itinerary: tab = .itinerary
        case .ledger: tab = .ledger
        case .reader: tab = .book
        case .day(let date):
            itineraryDate = date
            paths[.itinerary] = NavigationPath()
            tab = .itinerary
        case .item(let date, let id):
            // 已经在行程标签里：推在当前这一页上面。从别的标签来：行程换到那一天，再推入详情。
            if tab == .itinerary {
                push(BookDestination.item(date: date, id: id), in: .itinerary)
            } else {
                itineraryDate = date
                var path = NavigationPath()
                path.append(BookDestination.item(date: date, id: id))
                paths[.itinerary] = path
                tab = .itinerary
            }
        case .itemByID(let id):
            var path = NavigationPath()
            path.append(BookDestination.itemByID(id))
            paths[.itinerary] = path
            tab = .itinerary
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
        case .compare, .compareDay: Copy.history.compare.heading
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
        case .album: Copy.album.title
        case .newItem: Copy.itinerary.editor.newTitle
        case .editDay: Copy.itinerary.dayEditor.title
        case .editItem: Copy.itemDetail.editTitle
        case .addDayPhoto: Copy.photos.sheet.titleAdd
        case .voucher: Copy.attachments.viewer.title
        case .addVoucher: Copy.itemDetail.vouchers.heading
        }
    }
}
