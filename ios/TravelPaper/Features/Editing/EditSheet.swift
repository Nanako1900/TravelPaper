import SwiftUI

/// 打开哪一个编辑面板（`AppRouter.edit`）。`BookShell` 在各个标签之上用系统的面板打开它，
/// 行程、日程详情、这一天怎么走、「这一天还缺什么」的入口都走 `router.follow(BookLink…)` 到这里。
enum EditRequest: Identifiable, Hashable, Sendable {
    /// 加一项（网页 `?item=new`）。
    case newItem(date: String)
    /// 改这一条（详情右上的「编辑」，网页 `?edit=1`）。
    case item(date: String, id: String)
    /// 改这一天。
    case day(String)
    /// 这一段怎么走：两头（nil 是那晚的住处）。
    case leg(date: String, from: String?, to: String?)
    /// 封面（今天页的「加封面」「换封面」「封面来源」）。
    case cover

    var id: String {
        switch self {
        case .newItem(let date): "new-\(date)"
        case .item(_, let id): "item-\(id)"
        case .day(let date): "day-\(date)"
        case .leg(let date, let from, let to): "leg-\(date)-\(from ?? "stay")-\(to ?? "stay")"
        case .cover: "cover"
        }
    }
}

/// 编辑面板的外层：按请求换成加一项、改这一条、改这一天、这一段怎么走。收起时清掉冲突和错误。
struct EditSheet: View {
    let request: EditRequest
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        Group {
            switch request {
            case .newItem(let date): ItemEditorSheet(date: date, itemID: nil)
            case .item(let date, let id): ItemEditorSheet(date: date, itemID: id)
            case .day(let date): DayEditorSheet(date: date)
            case .leg(let date, let from, let to): LegEditorSheet(date: date, fromItemID: from, toItemID: to)
            case .cover: CoverSheet { router.edit = nil }
            }
        }
        .onDisappear { bookStore.edits.reset() }
    }
}
