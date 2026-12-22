import SwiftUI

/// 旅书标签（网页 `/b/:bookId/book`，产品设计 §7）：一趟旅行排成一本能从头读到尾的书。封面、目录、总览、每一天
/// （挂在这一天的页面和手记）、自由页面。数据在 `ReaderStore`，读过一次离线也能看。
struct ReaderPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router
    @Environment(BookStore.self) private var store
    @State private var exporting = false
    @State private var printing = false
    @AccessibilityFocusState private var focus: ReaderAnchor?

    var body: some View {
        let reader = store.reader
        ScrollViewReader { proxy in
            ScrollView {
                if let error = reader.error {
                    failure(error).padding(.horizontal, TPSpace.page).padding(.top, 24)
                } else if let book = reader.book, let overview = store.overview.value {
                    content(book, overview, proxy)
                } else {
                    ReaderSkeleton().padding(.horizontal, TPSpace.page)
                }
            }
            .refreshable { await reader.load(force: true) }
        }
        .background(Color.tp(.ground))
        .toolbar(.hidden, for: .navigationBar)
        .task { await reader.load() }
        .environment(\.openURL, OpenURLAction(handler: open))
        .sheet(isPresented: $exporting) { ExportSheet(bookID: store.bookID) }
    }

    /// 正文里指向自己站点的链接在 App 里打开（和通用链接同一个入口），只读分享页和别的地址交给系统浏览器。
    private func open(_ url: URL) -> OpenURLAction.Result {
        guard let link = DeepLink.parse(url, hosts: env.config.linkHosts) else { return .systemAction }
        if case .share = link { return .systemAction }
        router.handle(link, loggedIn: true)
        return .handled
    }

    @ViewBuilder private func failure(_ error: APIError) -> some View {
        // 书本身打不开、或者没有权限：回到我的旅书；某一天、某一份读不到：说明和重试。
        let scope: ResourceScope = store.overview.value == nil ? .book : .part
        if scope.leavesBook(on: error) {
            Color.clear.onAppear { router.leaveBook(because: error) }
        } else {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.reader.retry() } }
        }
    }

    // MARK: - 内容

    /// 一章一章懒加载；标识就是目录要跳到的地方。
    private enum Chapter: Identifiable {
        case cover, contents, overview
        case day(Int, ReaderBook.Day)
        case pages
        case page(ReaderBook.Page)

        var id: AnyHashable {
            switch self {
            case .cover: "cover"
            case .contents: "contents"
            case .overview: ReaderAnchor.overview
            case .day(_, let day): ReaderAnchor.day(day.date)
            case .pages: "pages"
            case .page(let page): ReaderAnchor.page(page.id)
            }
        }
    }

    @ViewBuilder private func content(_ book: ReaderBook, _ overview: BookOverview, _ proxy: ScrollViewProxy) -> some View {
        let split = ReaderLogic.splitPages(book.pages, dates: book.days.map(\.date))
        VStack(alignment: .leading, spacing: 0) {
            StaleNote(resources: store.reader.stale)
            if ReaderLogic.isEmpty(book) {
                empty(book, overview)
            } else {
                let chapters: [Chapter] = [.cover, .contents, .overview]
                    + book.days.enumerated().map { .day($0.offset + 1, $0.element) }
                    + [.pages] + split.free.map { .page($0) }
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(chapters) { chapter in
                        view(chapter, book: book, overview: overview, split: split, proxy: proxy)
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.bottom, 40)
    }

    @ViewBuilder private func view(_ chapter: Chapter, book: ReaderBook, overview: BookOverview,
                                   split: (byDate: [String: [ReaderBook.Page]], free: [ReaderBook.Page]),
                                   proxy: ScrollViewProxy) -> some View {
        switch chapter {
        case .cover:
            ReaderCover(book: book) { extra(book, overview) }.padding(.top, 24).padding(.bottom, 32)
        case .contents:
            ReaderContents(book: book, freePages: split.free) { jump(to: $0, proxy) }.padding(.bottom, 16)
        case .overview:
            // 跳过来的几章上面留 16（网页 scroll-mt-4）。
            ReaderOverview(book: book).padding(.top, 16).padding(.bottom, 32)
                .accessibilityFocused($focus, equals: .overview)
        case .day(let n, let day):
            ReaderDayView(day: day, number: n, book: book, pages: split.byDate[day.date] ?? [], me: overview.book.me,
                          archived: overview.book.archived)
                .padding(.bottom, 32)
                .accessibilityFocused($focus, equals: .day(day.date))
        case .pages:
            pagesHeading(none: split.free.isEmpty).padding(.bottom, 8)
        case .page(let page):
            ReaderPageBody(page: page).padding(.top, 16).padding(.bottom, 8)
                .accessibilityFocused($focus, equals: .page(page.id))
        }
    }

    private func pagesHeading(none: Bool) -> some View {
        VStack(alignment: .leading, spacing: 24) {
            AdaptiveStack(alignment: .firstTextBaseline, spacing: 12, verticalSpacing: 0) {
                Text(Copy.book.reader.pages).readerFont(.dayTitle).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityHeading(.h2)
                    .accessibilityIdentifier("reader.pages")
                Spacer(minLength: 0)
                Button(Copy.book.reader.editPages) { router.follow(.pages) }
                    .buttonStyle(.tp(.link))
                    .accessibilityIdentifier("reader.editPages")
            }
            if none { Text(Copy.book.reader.pagesEmpty).readerFont(.lead).foregroundStyle(.tp(.ink3)) }
        }
        .padding(.top, 24)
        .overlay(alignment: .top) { Rectangle().fill(Color.tp(.line)).frame(height: 1) }
    }

    /// 什么都还没有的书：名字、那几个按钮、空状态。归档的书只有一句话（不能再加）。
    private func empty(_ book: ReaderBook, _ overview: BookOverview) -> some View {
        VStack(alignment: .leading, spacing: 24) {
            Text(book.title).readerFont(.bookTitle).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("reader.title")
            extra(book, overview)
            if overview.book.archived {
                EmptyState(message: Copy.ios.reader.emptyArchived)
            } else {
                EmptyState(message: Copy.book.reader.empty) { router.follow(.connectAI) } onAdd: { router.follow(.itinerary) }
            }
        }
        .padding(.top, 24)
    }

    // MARK: - 封面下面

    private func extra(_ book: ReaderBook, _ overview: BookOverview) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            versionLine(overview.book)
            FlowRow(spacing: 8, lineSpacing: 8) {
                let r = Copy.book.reader.self
                Button(r.share) { router.follow(.share) }.accessibilityIdentifier("reader.share")
                Button(r.exportLabel) { exporting = true }.accessibilityIdentifier("reader.export")
                Button(r.print) { Task { await printBook(book) } }
                    .disabled(printing)
                    .accessibilityIdentifier("reader.print")
                Button(r.managePages) { router.follow(.pages) }.accessibilityIdentifier("reader.managePages")
            }
            .buttonStyle(.tp(.secondary))
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Copy.book.reader.actionsLabel)
        }
    }

    /// 「按 11/29 的定稿，之后改了 6 处。 看改了什么」。
    @ViewBuilder private func versionLine(_ book: Book) -> some View {
        let r = Copy.book.reader.self
        if let base = book.baseline {
            let date = DateText.monthDay(DateText.date(of: base.setAt, timeZone: book.timezone))
            FlowRow(spacing: 4, lineSpacing: 4) {
                Text(ReaderCopy.versionFinal(date, changes: base.changesSince)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                if base.changesSince > 0 {
                    Button { router.follow(.compare(from: base.snapshotId)) } label: {
                        Text(r.versionCompare).tpFont(.secondary).foregroundStyle(.tp(.accent)).expandedTapTarget()
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("reader.compare")
                }
            }
        } else {
            Text(r.versionLive).tpFont(.secondary).foregroundStyle(.tp(.ink3))
        }
    }

    private func printBook(_ book: ReaderBook) async {
        guard !printing else { return }
        printing = true
        defer { printing = false }
        await ReaderPrinter.present(book, images: env.images)
    }

    /// 跳到一章。懒加载的一章第一次只能按估计的高度跳，排好之后再对准一次；读屏的焦点也跟过去。
    private func jump(to anchor: ReaderAnchor, _ proxy: ScrollViewProxy) {
        proxy.scrollTo(AnyHashable(anchor), anchor: .top)
        Task {
            for _ in 0..<2 {
                try? await Task.sleep(for: .milliseconds(60))
                proxy.scrollTo(AnyHashable(anchor), anchor: .top)
            }
            focus = anchor
        }
    }
}
