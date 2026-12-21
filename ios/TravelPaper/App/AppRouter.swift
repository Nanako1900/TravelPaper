import Observation
import SwiftUI

/// 书内的五个标签（ui.md §1：底部导航）。
enum BookTab: String, CaseIterable, Hashable, Sendable {
    case today, itinerary, ledger, album, book

    var title: String { Copy.nav[rawValue] }

    var systemImage: String {
        switch self {
        case .today: "sun.max"
        case .itinerary: "calendar"
        case .ledger: "yensign.circle"
        case .album: "photo.on.rectangle"
        case .book: "book.closed"
        }
    }
}

/// 从「我的旅书」推入的页面。
enum HomeRoute: Hashable {
    #if DEBUG
    case gallery
    #endif
    case connectAI
}

/// 根上的导航状态：在「我的旅书」，还是在某一本书里（哪个标签、每个标签推到了哪）。
/// 深链接（通用链接 /join/:token、/b/:bookId/…）也落到这里。
@MainActor
@Observable
final class AppRouter {
    enum Place: Equatable {
        case home
        case book(String)
    }

    private(set) var place: Place = .home
    var homePath = NavigationPath()
    var tab: BookTab = .today
    var paths: [BookTab: NavigationPath] = [:]
    /// 行程标签正在看哪一天（`nil`：按书的阶段选默认的一天）。书里的链接（某一天、某一项）在这里换天。
    var itineraryDate: String?
    /// 图册标签在看哪些照片（网页图册的地址：哪一天、未归类、按天还是按景点）。书里的链接（「这一天的照片」）在这里换。
    var albumScope = AlbumScope()
    /// 「传照片」：图册打开后马上去选照片（网页 `?upload=1`）。图册页看到它就交给 `AlbumStore.presentPicker` 并清掉。
    var albumWantsUpload = false
    /// 正开着的编辑面板（加一项、改这一条、改这一天、这一段怎么走），`BookShell` 在各个标签之上打开它。
    var edit: EditRequest?
    /// 回到我的旅书时要说的一句话（例如书已经打不开了）。
    var homeNotice: HomeNotice?
    /// 开一本的面板。
    var showNewBook = false
    /// 书的列表变了（开了一本、删了、恢复了）：我的旅书看到它变就重新读。
    var booksChanged = 0

    func open(book id: String, tab: BookTab = .today) {
        paths = [:]
        itineraryDate = nil
        albumScope = AlbumScope()
        albumWantsUpload = false
        edit = nil
        self.tab = tab
        place = .book(id)
    }

    func goHome() {
        place = .home
        paths = [:]
        itineraryDate = nil
        albumScope = AlbumScope()
        albumWantsUpload = false
        edit = nil
    }

    /// 没有权限或不存在：回到我的旅书（ui.md §7）。登录过期另由会话处理。
    /// 书打不开（不存在、删掉了、我已经不在里面）：回到我的旅书，顶上说明为什么（网页的 not-found 页）。
    func leaveBook(because error: APIError) {
        if error.isNoAccess {
            homeNotice = .notFound
            if case .book(let id) = place { onLostBook?(id) }
        }
        goHome()
    }

    /// 书打不开了（不存在、删掉了、我已经不在里面）：清掉手机上存的这本书的凭证（`RootView` 接上）。
    @ObservationIgnored var onLostBook: ((String) -> Void)?

    func path(_ tab: BookTab) -> Binding<NavigationPath> {
        Binding(get: { self.paths[tab] ?? NavigationPath() }, set: { self.paths[tab] = $0 })
    }

    func push<V: Hashable>(_ value: V, in tab: BookTab? = nil) {
        let t = tab ?? self.tab
        var p = paths[t] ?? NavigationPath()
        p.append(value)
        paths[t] = p
        self.tab = t
    }
}

/// 我的旅书顶上的一次性说明。
enum HomeNotice: Equatable {
    /// 找不到这一页：链接不完整、书删掉了，或者我已经不在这本书里。
    case notFound
}
