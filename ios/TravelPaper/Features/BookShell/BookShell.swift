import Observation
import SwiftUI

typealias Book = Components.Schemas.Book
typealias BookOverview = Components.Schemas.BookOverview
typealias Member = Components.Schemas.Member

/// 一本书里各个标签共用的东西：书的概览（`GET /books/{id}`，含同行人和每天的摘要）。
/// 对照网页 layouts/BookLayout：读一次，各页共用；书打不开时回到我的旅书。
@MainActor
@Observable
final class BookStore {
    let bookID: String
    let overview: Resource<BookOverview>
    /// 预订清单和它上面的写入（今天、行程、日程详情、这一天怎么走、预订清单共用）。
    let bookings: BookingsStore
    /// 行程和日程详情的数据（各天、缺口、预订、配图），行程标签和推入的详情共用。
    let itinerary: ItineraryStore
    /// 这本书的账（余额、结算、汇率、预算、明细、退税）和账上的写入；账本、退税、今天页共用。
    let ledger: LedgerStore
    /// 图册的照片、计数（和行程共用一份）和上面的写入；图册标签和从日程项推入的图册共用。
    let album: AlbumStore
    /// 手动编辑行程的写入（加一项、改、删、挪，改这一天，路段）。面板收起后撤回提示还要能撤回，所以放在书上。
    let edits: ItineraryEdits
    /// 我的待整理（只有我看得到）和上面的写入；待整理页和路上的「拍一张」共用。
    let inbox: InboxStore
    /// 动态（改动组、等确认、回收站）和上面的写入。
    let activity: ActivityStore
    /// 历史（各版、对比、恢复、存一版）和上面的写入。
    let history: HistoryStore
    /// 这本书的设置（书名、同行人、邀请链接、归档、删除、退出）和上面的写入。
    let settings: SettingsStore
    /// 旅书的阅读页：把概览、各天、自由页面、手记合成一本书（都用上面和下面各自的那一份，不另存）。
    let reader: ReaderStore
    /// 自由页面、手记和上面的写入；阅读页读同一份，写完它就是新的。
    let pages: BookPagesStore
    let journal: JournalStore
    /// 只读链接的设置（不存手机）。
    let share: ShareStore

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        let bookings = BookingsStore(bookID: bookID, env: env)
        self.bookings = bookings
        itinerary = ItineraryStore(bookID: bookID, env: env, bookings: bookings.list)
        let api = env.api
        let overview = Resource(key: .book(bookID), cache: env.cache) { () async throws(APIError) -> BookOverview in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getBook(path: .init(bookId: bookID)).ok.body.json }
        }
        self.overview = overview
        ledger = LedgerStore(bookID: bookID, env: env, overview: overview, bookings: bookings.list)
        album = AlbumStore(bookID: bookID, env: env, summary: itinerary.album)
        edits = ItineraryEdits(bookID: bookID, env: env, itinerary: itinerary, overview: overview)
        inbox = InboxStore(bookID: bookID, env: env)
        activity = ActivityStore(bookID: bookID, env: env)
        history = HistoryStore(bookID: bookID, env: env)
        settings = SettingsStore(bookID: bookID, env: env)
        let pages = BookPagesStore(bookID: bookID, env: env)
        let journal = JournalStore(bookID: bookID, env: env)
        self.pages = pages
        self.journal = journal
        reader = ReaderStore(bookID: bookID, overview: overview, itinerary: itinerary, pages: pages, journal: journal)
        share = ShareStore(bookID: bookID, env: env)
        pages.refresh = { [weak self] in await self?.refreshAfterChange() }
        pages.overviewChanged = { [weak self] in await self?.overview.load() }
        journal.refresh = { [weak self] in await self?.refreshAfterChange() }
        journal.overviewChanged = { [weak self] in await self?.overview.load() }
        settings.refresh = { [weak self] in
            guard let self else { return }
            await self.refreshAfterChange()
            await self.ledger.members.load()
        }
        inbox.refresh = { [weak self] in await self?.refreshAfterAttachments() }
        activity.refresh = { [weak self] in await self?.refreshAfterChange() }
        history.refresh = { [weak self] in await self?.refreshAfterChange() }
        bookings.expenseChanged = { [weak self] in
            guard let ledger = self?.ledger, ledger.expenses.value != nil else { return }
            await ledger.reload()
        }
    }

    /// 附件、配图写完之后（网页 refreshAttachments 的 wide：这本书的查询都重新取）：概览、预订清单、读过的每一天、
    /// 读过的账、待整理。
    func refreshAfterAttachments() async {
        async let o: Void = overview.load()
        async let b: Void = bookings.list.load()
        async let d: Void = itinerary.reloadLoadedDays()
        _ = await (o, b, d)
        if ledger.expenses.value != nil { await ledger.reload() }
        if inbox.list.value != nil { await inbox.reload() }
    }

    /// 撤回、恢复、生效一组改动之后（网页 invalidate keys.book：这本书的查询都重新取）：概览、预订清单、读过的每一天
    /// 和它的缺口、读过的账、图册、待整理、动态、历史、自由页面、手记。改动可能落在书里的任何地方。
    func refreshAfterChange() async {
        async let o: Void = overview.load()
        async let b: Void = bookings.list.load()
        async let d: Void = itinerary.reloadLoaded()
        async let a: Void = activity.reload()
        _ = await (o, b, d, a)
        if ledger.balances.value != nil || ledger.expenses.value != nil { await ledger.reload() }
        if album.summary.value != nil { await album.reloadAll() }
        if inbox.list.value != nil { await inbox.reload() }
        if history.snapshots.value != nil { await history.reload() }
        if pages.list.value != nil { await pages.list.load() }
        await journal.reloadLoaded()
        await reader.reload()
        if share.settings.value != nil { await share.settings.load() }
    }

    var book: Book? { overview.value?.book }
    var members: [Member] { overview.value?.members ?? [] }
    var moneyBook: MoneyBook? { book.map { MoneyBook(localCurrency: $0.localCurrency, settleCurrency: $0.settleCurrency) } }
    var archived: Bool { book?.archived ?? false }

    /// 把这本书的凭证存到手机上（网页 warmBook 的 keepBookVouchers）：预订清单上的、看过的每一天里各项的，
    /// 不在了的删掉。只在联网、刚读到新的预订清单时做；失败就算了，下次打开这本书接着来。
    /// `fetch`：取文件字节（测试里换成假的），默认带凭据从网络取。
    func keepVouchers(env: AppEnvironment, fetch: ((String) async -> Data?)? = nil) async {
        await bookings.list.load()
        guard let api = env.api, let owner = env.cache.owner, let list = bookings.list.value,
              !bookings.list.showsStale, bookings.list.error == nil else { return }
        let days: [DayDetail] = env.cache.values(under: .book(bookID, "day"))
        let wanted = list.items.flatMap { $0.attachmentIds ?? [] } + days.flatMap { $0.items.flatMap(\.attachmentIds) }
        let bookID = bookID, images = env.images
        await env.vouchers.keep(bookID: bookID, owner: owner, wanted: wanted) { id in
            try? await api.call {
                try await $0.getAttachment(path: .init(bookId: bookID, attachmentId: id)).ok.body.json
            }
        } fetch: { path in
            if let fetch { return await fetch(path) }
            return await images.data(path)
        }
    }

    /// 看到的几张凭证存到手机上：已经存全的、太大不存的不再取。只在拿到新的描述时（在线）做，失败就停下。
    func keep(vouchers ids: [String], env: AppEnvironment, fetch: ((String) async -> Data?)? = nil) async {
        guard let owner = env.cache.owner else { return }
        let images = env.images, saved = env.vouchers.saved(owner: owner)
        for id in ids where !saved.contains(id) {
            if let meta = env.vouchers.meta(owner: owner, id: id), meta.value.size > Vouchers.maxFileBytes { continue }
            let resource = itinerary.attachment(id)
            await resource.load()
            guard let attachment = resource.value, !resource.showsStale else { continue }
            guard await env.vouchers.keepOne(attachment, bookID: bookID, owner: owner, fetch: { path in
                if let fetch { return await fetch(path) }
                return await images.data(path)
            }) else { return }
        }
    }

    /// 今天在目的地是哪天，书处在哪个阶段（网页 lib/phase.ts 的 bookToday）。
    func today(now: Date) -> (date: String, phase: BookPhase)? {
        guard let book else { return nil }
        let today = DateText.today(in: book.timezone, now: now)
        return (today, BookPhase.on(start: book.startDate, end: book.endDate, today: today))
    }
}

/// 书内的五个标签：`TabView`，每个标签一个 `NavigationStack`（设计文档 §4）。
/// 归档的书顶部有一条说明（ui.md §7）；旅行期间「记一笔」悬浮在各页之上（设计文档 §4）。
struct BookShell: View {
    let bookID: String
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router
    @Environment(Foreground.self) private var foreground: Foreground?
    @State private var store: BookStore?

    var body: some View {
        @Bindable var router = router
        Group {
            if let store {
                TabView(selection: $router.tab) {
                    ForEach(BookTab.allCases, id: \.self) { tab in
                        NavigationStack(path: router.path(tab)) {
                            BookTabRoot(tab: tab)
                                .archivedBanner(underStatusBar: true)
                                .toastRoom()
                                .onTheRoadRoom()
                                .bookDestinations()
                        }
                        .onTheRoadActions()
                        // 名字写在提示里面：写在外面会盖掉提示自己的名字「toast」。
                        .accessibilityIdentifier("tab.\(tab.rawValue)")
                        .toastHost()
                        .tabItem { Label(tab.title, systemImage: tab.systemImage) }
                        .tag(tab)
                    }
                }
                .tint(.tp(.accent))
                .turnSheet(item: $router.edit, closed: { store.edits.reset() }) { request, _ in
                    // 加一项、改这一条、改这一天、这一段怎么走（网页各页里的 BottomSheet）。归档的书没有入口。
                    EditSheet(request: request).environment(store)
                }
                .environment(store)
                .sheet(item: Bindable(store.ledger).expenseSheet) { request in
                    // 记一笔、改一笔的面板。在各个标签之上（网页 BookLayout 里的 ExpenseSheet）。
                    ExpenseSheet(request: request).environment(store)
                }
                // 发件箱把这本书的一笔发出去了：账和预订清单重新读（网页 onSynced 的 invalidate）。
                .onChange(of: env.outbox.synced[bookID]) { Task { await store.ledger.reloadAfterExpenseWrite() } }
                // 隔夜回到前台：行程停在昨天（那时的今天）就换到今天。
                .onChange(of: foreground?.lastAway) { _, away in
                    guard let away, let old = store.today(now: away.left), let new = store.today(now: away.back) else { return }
                    router.dayMoved(from: old.date, to: new.date)
                }
                // 重读时才知道书打不开了（离开期间被移除、书删掉了）：同样回到我的旅书。
                .onChange(of: store.overview.error?.isNoAccess == true) { _, gone in
                    if gone, let error = store.overview.error { router.leaveBook(because: error) }
                }
                .task {
                    await store.overview.load()
                    // 书不存在、删掉了或者我已经不在里面：回到我的旅书（网页 BookLayout）。
                    if let error = store.overview.error, error.isNoAccess {
                        router.leaveBook(because: error)
                        return
                    }
                    await store.keepVouchers(env: env)
                }
            } else {
                // 空的 Group 上 .task 不会运行，所以先放一块底色。
                Color.tp(.ground).ignoresSafeArea()
            }
        }
        .task(id: bookID) { store = BookStore(bookID: bookID, env: env) }
    }
}

/// 每个标签的第一页。各段把自己的页面放进来。
struct BookTabRoot: View {
    let tab: BookTab

    var body: some View {
        switch tab {
        case .today: TodayPage()
        case .itinerary: ItineraryTab()
        case .ledger: LedgerTab()
        case .album: AlbumTab()
        case .book: BookReaderTab()
        }
    }
}

extension View {
    /// 书内各标签共用的推入页面。各段在 `BookDestination` 里加自己的页面。
    func bookDestinations() -> some View {
        navigationDestination(for: BookDestination.self) { $0.view.archivedBanner(underStatusBar: false).toastRoom().onTheRoadRoom() }
    }

    /// 归档的书每一页顶上一条说明。放在每一页上（不放在标签外面）：放在外面时推入的页面的导航栏不让开，
    /// 横幅盖住「返回」。标签的根页没有导航栏，底色一直画到状态栏后面；推入的页面在导航栏下面。
    func archivedBanner(underStatusBar: Bool) -> some View {
        modifier(ArchivedInset(underStatusBar: underStatusBar))
    }
}

private struct ArchivedInset: ViewModifier {
    let underStatusBar: Bool
    @Environment(BookStore.self) private var store

    func body(content: Content) -> some View {
        content.safeAreaInset(edge: .top, spacing: 0) {
            if store.archived { ArchivedBanner(underStatusBar: underStatusBar) }
        }
    }
}

/// 书内可以推入的页面。
enum BookDestination: Hashable {
    /// 日程详情（行程标签里推入）。
    case item(date: String, id: String)
    /// 只知道项的标识（提醒里的链接）：先读出它在哪一天，再显示详情。
    case itemByID(String)
    /// 这一天怎么走（行程标签里推入）。
    case route(String)
    /// 预订清单。
    case bookings
    /// 看凭证：一张，或者同一项的几张。
    case vouchers([String])
    /// 退税清单（账本标签里推入）。
    case taxRefunds
    /// 只看一个景点的图册（从日程详情的「这里的照片」推入，返回回到这一项；网页的 backTo）。
    case album(AlbumScope)
    /// 我的待整理（今天页的提醒、待整理入口推入）。
    case inbox
    /// 动态（`held`：从「等确认」的提醒进来，滚到等确认的组）。
    case activity(held: Bool)
    /// 历史（带着对比条件进来时滚到对比）。
    case history(CompareParams?)
    /// 这本书的设置（书名、同行人、邀请、归档、删除、退出）。
    case settings
    /// 连接 AI（我的连接，不属于哪本书；书里的入口推在当前标签里）。
    case connectAI
    /// 自由页面（列表和编辑）。
    case pages
    /// 手记（看哪一天在 `AppRouter.journalDate`）。
    case journal
    /// 只读链接的设置。
    case share

    @MainActor @ViewBuilder var view: some View {
        switch self {
        case .item(let date, let id): ItemDetailPage(date: date, itemID: id)
        case .itemByID(let id): ItemByIDPage(itemID: id)
        case .route(let date): RoutePage(date: date)
        case .bookings: BookingsPage()
        case .vouchers(let ids): VouchersPage(ids: ids)
        case .taxRefunds: TaxRefundsPage()
        case .album(let scope): AlbumPage(pushed: scope)
        case .inbox: InboxPage()
        case .activity(let held): ActivityPage(scrollToHeld: held)
        case .history(let params): HistoryPage(initial: params)
        case .settings: SettingsPage()
        case .connectAI: ConnectAIPage()
        case .pages: PagesPage()
        case .journal: JournalPage()
        case .share: ShareSettingsPage()
        }
    }
}

/// 书里的页面先等这本书的概览：显示旧内容时页顶有说明，没读到时是骨架，读不到时是出错和重试
/// （ui.md §7；书打不开时 `BookShell` 已经回到我的旅书）。页面自己的数据另用自己的 `ResourceView`。
struct BookGate<Content: View>: View {
    @ViewBuilder var content: (BookOverview) -> Content
    @Environment(BookStore.self) private var store

    var body: some View {
        StaleNote(resource: store.overview).padding(.horizontal, TPSpace.page)
        ResourceView(resource: store.overview) {
            SkeletonPage {
                SkeletonBlock(width: 80, height: 13, radius: 999).padding(.top, 16)
                SkeletonBlock(width: 140, height: 28).padding(.top, 8)
                SkeletonBlock(height: 120, radius: TPRadius.card).padding(.top, 16)
            }
            .padding(.horizontal, TPSpace.page)
        } content: { overview in
            content(overview)
        }
        .padding(.horizontal, store.overview.value == nil && store.overview.error != nil ? TPSpace.page : 0)
        .padding(.top, store.overview.value == nil && store.overview.error != nil ? 16 : 0)
    }
}

/// 页面顶部的标题（reference/components/page-header.md）：可选的小字（12/17 墨 3），
/// 标题 24/32 粗，右边最多一个操作。上 16、左右 20。
struct PageTitle<Action: View>: View {
    var eyebrow: String?
    let title: String
    @ViewBuilder var action: Action

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                if let eyebrow { Text(eyebrow).tpFont(.label).foregroundStyle(.tp(.ink3)) }
                Text(title).tpFont(.title, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
            }
            Spacer(minLength: 0)
            action
        }
        .padding(.top, 16)
        .padding(.horizontal, TPSpace.page)
    }
}

extension PageTitle where Action == EmptyView {
    init(eyebrow: String? = nil, title: String) {
        self.init(eyebrow: eyebrow, title: title) { EmptyView() }
    }
}

// 各段的标签页。做完一段就把对应的换成真正的页面。
struct ItineraryTab: View { var body: some View { ItineraryPage() } }
struct LedgerTab: View { var body: some View { LedgerPage() } }
struct AlbumTab: View { var body: some View { AlbumPage() } }
struct BookReaderTab: View { var body: some View { ReaderPage() } }
