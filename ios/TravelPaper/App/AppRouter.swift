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
        /// 邀请链接（`/join/:token`）打开的全屏流程：封面，或者登录回来后的「你是哪一位？」（设计文档 §4）。
        case invite(String, InviteStep)
    }

    enum InviteStep: Equatable { case cover, claim }

    private(set) var place: Place = .home
    var homePath = NavigationPath()
    var tab: BookTab = .today
    var paths: [BookTab: NavigationPath] = [:]
    /// 行程标签正在看哪一天（`nil`：按书的阶段选默认的一天）。书里的链接（某一天、某一项）在这里换天。
    var itineraryDate: String?
    /// 手记正在看哪一天（网页 /book/journal/:date 的日期）。先设它再 `follow(.journal)`；`nil`：今天，或者最近的一天。
    var journalDate: String?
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
    /// 没登录时在邀请的封面上点了「用 Nanako 登录并加入」：先显示登录页，登录后回到这个邀请的认领那一步。
    var wantsLogin = false
    /// 刚退出的那本书里我还能撤回的已转（网页 navigation state 的 leftBook），我的旅书显示一次。
    var leftBook: LeftBook?
    /// 没登录时打开的、要登录才能去的链接：登录后再去。
    var pendingLink: DeepLink?

    func open(book id: String, tab: BookTab = .today) {
        paths = [:]
        wantsLogin = false
        itineraryDate = nil
        journalDate = nil
        albumScope = AlbumScope()
        albumWantsUpload = false
        edit = nil
        self.tab = tab
        place = .book(id)
    }

    func goHome() {
        place = .home
        wantsLogin = false
        paths = [:]
        itineraryDate = nil
        journalDate = nil
        albumScope = AlbumScope()
        albumWantsUpload = false
        edit = nil
    }

    /// 离开前台期间目的地换了一天：行程里看着的是「那时的今天」就换成现在的今天。人自己选的别的日子不动。
    func dayMoved(from old: String, to new: String) {
        if old != new, itineraryDate == old { itineraryDate = nil }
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
    /// 我自己退出了一本书：清掉手机上存的这本书的一切（离线副本、凭证，`RootView` 接上）。
    @ObservationIgnored var onLeftBook: ((String) -> Void)?

    /// 我退出了这本书（设置页）：手机上存的这本书删掉，回到我的旅书；还能撤回的已转交给我的旅书。
    func left(book id: String, marks: LeftBook?) {
        onLeftBook?(id)
        leftBook = marks
        booksChanged += 1
        goHome()
    }

    /// 这本书删掉了（我同意了删除，或者只有我一个人）：回到我的旅书，列表重新读（最近删除里能恢复）。
    func bookGone() {
        booksChanged += 1
        goHome()
    }

    /// 登录过期、退出：书里的位置不要了；正在看的邀请留着（没登录也能看封面）。
    func loggedOut() {
        if case .invite(let token, _) = place {
            paths = [:]
            place = .invite(token, .cover)
        } else {
            goHome()
        }
        homePath = NavigationPath()
        leftBook = nil
    }

    /// 刚登录：从邀请的封面去登录的，回到认领那一步；没登录时打开的链接现在去。
    func loggedIn() {
        if wantsLogin, case .invite(let token, _) = place {
            wantsLogin = false
            place = .invite(token, .claim)
        }
        if let link = pendingLink {
            pendingLink = nil
            handle(link, loggedIn: true)
        }
    }

    /// 从 App 外面来的链接（通用链接、`onOpenURL`、调试版 `TP_OPEN_LINK`），照网页的路由去那一页。
    /// 没登录时邀请照样打开封面；要登录才能去的记下来，登录后再去。
    func handle(_ link: DeepLink, loggedIn: Bool) {
        if link.needsLogin && !loggedIn {
            pendingLink = link
            return
        }
        switch link {
        case .home: goHome()
        case .newBook:
            goHome()
            showNewBook = true
        case .join(let token): openInvite(token, step: .cover)
        // 从外面来的认领链接也先到封面：认领那一步在没有可认领的名字时会直接加入（网页 AutoJoin），
        // 加入要人在 App 里点过「加入」（产品设计 §4.1），不能因为别处的一个链接就进了一本书。
        case .claim(let token): openInvite(token, step: .cover)
        case .connectAI:
            goHome()
            homePath = NavigationPath([HomeRoute.connectAI])
        case .book(let id, let page):
            open(book: id, tab: page == .album ? .album : .today)
            go(to: page)
        case .share: break
        }
    }

    /// 接受了邀请（或者本来就在书里）：书的列表变了，进到那本书。
    func joined(book id: String) {
        booksChanged += 1
        open(book: id)
    }

    func openInvite(_ token: String, step: InviteStep) {
        paths = [:]
        edit = nil
        wantsLogin = false
        homePath = NavigationPath()
        place = .invite(token, step)
    }

    private func go(to page: DeepLink.BookPage) {
        switch page {
        case .today, .album: break
        case .itinerary: tab = .itinerary
        case .day(let d): follow(BookLink.day(d))
        case .route(let d): follow(BookLink.route(d))
        case .item(let d, let id): follow(BookLink.item(date: d, id: id))
        case .itemByID(let id): follow(BookLink.itemByID(id))
        case .bookings: follow(BookLink.bookings)
        case .activity: follow(BookLink.activity(held: false))
        case .ledger: follow(BookLink.ledger)
        case .taxRefunds: follow(BookLink.taxRefunds)
        case .history: follow(BookLink.history)
        case .inbox: follow(BookLink.inbox)
        case .reader: follow(BookLink.reader)
        case .settings: follow(BookLink.settings)
        case .bookPages: follow(BookLink.pages)
        case .journal(let d):
            journalDate = d
            follow(BookLink.journal)
        case .shareSettings: follow(BookLink.share)
        }
    }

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
