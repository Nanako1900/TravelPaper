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
    var deleted: [BookListEntry] { (books.value?.items ?? []).filter { $0.deletedAt != nil } }
}

struct HomeView: View {
    let account: Account
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router
    @Environment(SessionStore.self) private var session
    @State private var store: HomeStore?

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
                    ConnectAICard().padding(.horizontal, TPSpace.page)
                    if let store, !store.deleted.isEmpty {
                        DeletedBooksSection(books: store.deleted).padding(.horizontal, TPSpace.page)
                    }
                }
                .padding(.bottom, 16)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                HStack {
                    Button(Copy.home.logout) { Task { await session.logout() } }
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
