import Observation
import SwiftUI

typealias BookListEntry = Components.Schemas.BookListEntry
typealias BookList = Components.Schemas.BookList

/// 我的旅书（ui.md §1 `/`）：自己加入过的书、开一本、连接 AI、退出登录。对照网页 pages/home/BookList.tsx。
@MainActor
@Observable
final class HomeStore {
    let books: Resource<BookList>

    init(env: AppEnvironment) {
        let api = env.api
        books = Resource(key: .books, cache: env.cache) { () async throws(APIError) -> BookList in
            guard let api else { throw APIError.network }
            return try await Self.allPages(api)
        }
    }

    /// 每页最多 100 本，接着取到末页（网页 getAllPages，最多 50 页）。
    static func allPages(_ api: APIClient) async throws(APIError) -> BookList {
        var items: [BookListEntry] = []
        var cursor: String?
        for _ in 0..<50 {
            let page = try await api.call { [cursor] in
                try await $0.listBooks(query: .init(cursor: cursor, limit: 100)).ok.body.json
            }
            items += page.items
            cursor = page.nextCursor
            if cursor == nil { break }
        }
        return BookList(items: items, nextCursor: cursor)
    }

    var live: [BookListEntry] { (books.value?.items ?? []).filter { $0.deletedAt == nil } }
    /// 书的列表是这一次在线读到的（不是手机上存着的旧的，那里可能少了刚加入的书）。
    var answeredNow: Bool { books.value != nil && !books.showsStale && books.error == nil }
    var deleted: [BookListEntry] { (books.value?.items ?? []).filter { $0.deletedAt != nil } }
}

struct HomeView: View {
    let account: Account
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router
    @Environment(SessionStore.self) private var session
    @State private var store: HomeStore?
    /// 退出登录前提醒：还有几笔没同步的账（退出后会丢失）。
    @State private var unsent = 0

    var body: some View {
        @Bindable var router = router
        NavigationStack(path: $router.homePath) {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    PageTitle(eyebrow: Copy.home.greeting(account.displayName), title: Copy.home.title) {
                        Button(Copy.home.newBook) { router.showNewBook = true }
                            .buttonStyle(.tp(.pillPrimary))
                            .accessibilityIdentifier("home.newBook")
                    }
                    if router.homeNotice == .notFound {
                        NotFoundNotice { router.homeNotice = nil }.padding(.horizontal, TPSpace.page)
                    }
                    if let store { BookListSection(store: store).padding(.horizontal, TPSpace.page) }
                    if let store, store.answeredNow {
                        UnreachableOutbox(store: store).padding(.horizontal, TPSpace.page)
                    }
                    ConnectAICard().padding(.horizontal, TPSpace.page)
                    if let store, !store.deleted.isEmpty {
                        DeletedBooksSection(books: store.deleted).padding(.horizontal, TPSpace.page)
                    }
                }
                .padding(.bottom, 16)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if unsent > 0 { logoutWarning }
                HStack {
                    Button(Copy.home.logout) { signOut() }
                        .buttonStyle(.tp(.link))
                        .accessibilityIdentifier("home.logout")
                    Spacer()
                    #if DEBUG
                    // 截图时（时钟固定）不出现，和网页参考图对得上。
                    if env.config.fixedNow == nil {
                        Button("组件总览") { router.homePath.append(HomeRoute.gallery) }
                            .buttonStyle(.tp(.link))
                    }
                    #endif
                }
                .padding(.horizontal, TPSpace.page)
                .padding(.bottom, 8)
                .background(Color.tp(.ground))
            }
            .refreshable { await store?.books.load() }
            .background(Color.tp(.ground))
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(for: HomeRoute.self) { route in
                switch route {
                case .connectAI: PendingHomePage(title: Copy.home.connectAi.title)
                #if DEBUG
                case .gallery: ComponentGallery()
                #endif
                }
            }
        }
        .task {
            if store == nil { store = HomeStore(env: env) }
            await store?.books.load()
        }
        .onDisappear { router.homeNotice = nil }
        .onChange(of: router.booksChanged) { Task { await store?.books.load() } }
    }

    /// 退出登录：手机上还有我没同步的账时先说一声（网页 BookList 的 signOut）。
    private func signOut() {
        let n = env.outbox.count(owner: account.id)
        if n > 0 { unsent = n } else { leave() }
    }

    /// 真的退出：没同步的账照提醒里说的丢掉。
    private func leave() {
        unsent = 0
        let me = account.id
        Task {
            await session.logout()
            env.outbox.discardOwner(me)
        }
    }

    private var logoutWarning: some View {
        let t = Copy.offline.logout.self
        return VStack(alignment: .leading, spacing: 8) {
            Text(t.warn(unsent)).tpFont(.body).foregroundStyle(.tp(.payable))
            HStack(spacing: 8) {
                Button(t.cancel) { unsent = 0 }.buttonStyle(.tp(.secondary))
                Button(t.confirm) { leave() }.buttonStyle(.tp(.link)).foregroundStyle(.tp(.removed))
                    .accessibilityIdentifier("home.logoutAnyway")
            }
        }
        .padding(TPSpace.card)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .padding(.horizontal, TPSpace.page)
        .padding(.bottom, 8)
        .accessibilityElement(children: .contain)
        .accessibilityAddTraits(.isModal)
        .accessibilityIdentifier("home.logoutWarning")
    }
}

/// 发不出去的账（网页 pages/home/UnreachableOutbox.tsx）：我没同步的账里，记在我现在打不开的书里的
/// （退出了、被移出、书删了）。服务端每次都回 404，会一直「没记上」：每一笔都能丢掉。
private struct UnreachableOutbox: View {
    let store: HomeStore
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let t = Copy.offlineMore.unreachable.self
        let openable = Set(store.live.map(\.id))
        let items = env.outbox.mine(outside: openable)
        // 没有书可以给出「JP¥ / CN¥」：日元和人民币都写清楚是哪一种。
        let money = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
        if !items.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text(t.heading).tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                Card.list {
                    ForEach(Array(items.enumerated()), id: \.element.key) { i, item in
                        let what = PendingExpenses.what(item.body)
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(what).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                                Text(t.line(DateText.monthDay(item.body.date), title(item.bookID)))
                                    .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            MoneyText(value: item.body.amount, book: money)
                            Button(t.discard) {
                                env.toasts.show(env.outbox.discard(item.key) ? t.discarded : t.busy)
                            }
                            .buttonStyle(.tp(.secondary))
                            .foregroundStyle(.tp(.removed))
                            .accessibilityLabel(t.discardOf(what))
                        }
                        .padding(.vertical, 12)
                        .padding(.horizontal, 16)
                        if i < items.count - 1 { TPDivider() }
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("home.unreachable")
        }
    }

    /// 还叫得出名字的书（删掉的书在最近删除里）；不认识就是「一本打不开的书」。
    private func title(_ bookID: String) -> String {
        store.books.value?.items.first { $0.id == bookID }?.title ?? Copy.offlineMore.unreachable.someBook
    }
}

private struct BookListSection: View {
    let store: HomeStore

    var body: some View {
        VStack(alignment: .leading, spacing: TPSpace.gap) {
            StaleNote(resource: store.books)
            ResourceView(resource: store.books) {
                SkeletonPage { SkeletonBlock(height: 123, radius: TPRadius.card) }
            } content: { _ in
                if store.live.isEmpty {
                    Card { Text(Copy.home.empty).tpFont(.control).foregroundStyle(.tp(.ink2)) }
                } else {
                    ForEach(store.live, id: \.id) { BookCard(book: $0) }
                }
            }
        }
    }
}

/// 一本书的卡片：书名（17/24 粗）、日期和天数（13/19 墨 3 等宽）、阶段标签、同行人头像。点进这本书的「今天」。
struct BookCard: View {
    let book: BookListEntry
    @Environment(AppRouter.self) private var router

    var body: some View {
        Button { router.open(book: book.id) } label: {
            Card {
                HStack(alignment: .top, spacing: 12) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(book.title).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                            .multilineTextAlignment(.leading)
                        Text("\(DateText.span(book.startDate, book.endDate)) · \(Copy.home.daysCount(days))")
                            .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                    }
                    Spacer(minLength: 0)
                    tag
                }
                MemberAvatarStack(people: book.members.map {
                    .init(id: $0.id, name: $0.name, color: $0.color, claimed: $0.claimed)
                }, ring: .surface)
                .padding(.top, 12)
            }
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("home.book.\(book.title)")
    }

    private var days: Int { DateText.daysBetween(book.startDate, book.endDate) + 1 }

    @ViewBuilder private var tag: some View {
        if book.pendingDeletion != nil {
            StatusTag(text: Copy.home.pendingDeletion, tone: .attention)
        } else if book.archived {
            StatusTag(text: Copy.home.archived, tone: .neutral)
        } else {
            StatusTag(text: Copy.phase[book.phase.rawValue], tone: .neutral)
        }
    }
}

/// 连接 AI 的入口卡片。
private struct ConnectAICard: View {
    @Environment(AppRouter.self) private var router

    var body: some View {
        Button { router.homePath.append(HomeRoute.connectAI) } label: {
            Card {
                Text(Copy.home.connectAi.title).tpFont(.body, .bold).foregroundStyle(.tp(.ink))
                Text(Copy.home.connectAi.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .multilineTextAlignment(.leading)
                    .padding(.top, 4)
            }
        }
        .buttonStyle(.plain)
    }
}

/// 最近删除的书（7 天内可以恢复）。恢复在第 6 段「书的设置」里接上。
private struct DeletedBooksSection: View {
    let books: [BookListEntry]

    var body: some View {
        VStack(alignment: .leading, spacing: TPSpace.gap) {
            SectionHeader(title: Copy.home.deleted.heading)
            ForEach(books, id: \.id) { book in
                Card {
                    Text(book.title).tpFont(.body, .semibold)
                    if let at = book.deletedAt {
                        Text(Copy.home.deleted.until(DateText.monthDay(DateText.addDays(
                            DateText.date(of: at, timeZone: book.timezone), 7))))
                            .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                }
            }
        }
    }
}

/// 从我的旅书推入、还没做到的页面。
struct PendingHomePage: View {
    let title: String

    var body: some View {
        ScrollView { PageTitle(title: title) }
            .background(Color.tp(.ground))
            .navigationBarTitleDisplayMode(.inline)
    }
}

/// 找不到这一页（reference/foundation/not-found--default）。原生里没有地址栏，所以放在我的旅书顶上。
struct NotFoundNotice: View {
    let dismiss: () -> Void

    var body: some View {
        let t = Copy.placeholder.notFound.self
        Card {
            HStack(alignment: .top) {
                Text(t.title).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                Spacer(minLength: 8)
                Button(action: dismiss) {
                    Image(systemName: "xmark").frame(width: 44, height: 44)
                }
                .foregroundStyle(.tp(.ink3))
                .padding(.top, -12).padding(.trailing, -12)
                .accessibilityLabel(Copy.common.close)
            }
            Text(t.body).tpFont(.body).foregroundStyle(.tp(.ink2)).padding(.top, 8)
            Text(t.restore).tpFont(.secondary).foregroundStyle(.tp(.ink3)).padding(.top, 8)
        }
        .accessibilityIdentifier("home.notFound")
    }
}
