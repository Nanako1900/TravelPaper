import SwiftUI

/// 账本标签（网页 pages/ledger/LedgerPage，产品设计 §6）：我的余额、每个人、怎么结清、汇率、预算和实际、明细。
/// 余额、结算、预算都是服务端算好的（`BookStore.ledger`），这里只显示。「记一笔」是这一页的主要按钮：
/// 旅行期间由各页之上的「拍一张 · 记一笔」代替（`OnTheRoadActions`），归档的书没有。
struct LedgerPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var filters = LedgerFilters()

    var body: some View {
        let ledger = bookStore.ledger
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    content { id in
                        withAnimation(.tpScroll) { proxy.scrollTo(id, anchor: .top) }
                    }
                }
                .padding(.bottom, 28)
            }
            .refreshable { await load() }
        }
        .background(Color.tp(.ground))
        .toolbar(.hidden, for: .navigationBar)
        // 第一页不显示导航栏；这个标题只给推入的退税清单当返回按钮的名字。
        .navigationTitle(Copy.ledger.title)
        .safeAreaInset(edge: .bottom, spacing: 0) { addButton }
        .task(id: bookStore.bookID) { await load() }
        .onChange(of: filters) { _, next in Task { await ledger.pages(next).reload() } }
        .accessibilityIdentifier("ledger.page")
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let l: Void = bookStore.ledger.loadPage(filters: filters)
        _ = await (o, l)
    }

    @ViewBuilder private func content(scrollTo: @escaping (String) -> Void) -> some View {
        let ledger = bookStore.ledger
        let overview = bookStore.overview
        StaleNote(resources: [overview, ledger.balances, ledger.settlement, ledger.rates, ledger.budget, ledger.expenses,
                              ledger.members])
            .padding(.horizontal, TPSpace.page)
        if let value = overview.value, let balances = ledger.balances.value, let settlement = ledger.settlement.value,
           let rates = ledger.rates.value, let budget = ledger.budget.value, firstLoadDone {
            LedgerContent(overview: value, balances: balances, settlement: settlement, rates: rates, budget: budget,
                          filters: $filters, scrollTo: scrollTo)
        } else if let failed {
            PageTitle(eyebrow: overview.value?.book.title, title: Copy.ledger.title)
            ErrorState(error: failed, offline: !env.network.isOnline) { Task { await load() } }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 16)
        } else {
            LedgerSkeleton(bookTitle: overview.value?.book.title)
        }
    }

    /// 我的一句话要看全部明细，名字要看全部同行人：第一次读完之前也算在加载（网页 LedgerPage 的 alsoShown）。
    /// 它们读不到时页面照样出来，各自那一块再说。
    private var firstLoadDone: Bool {
        let ledger = bookStore.ledger
        return (ledger.expenses.value != nil || ledger.expenses.error != nil)
            && (ledger.members.value != nil || ledger.members.error != nil)
    }

    /// 读不到的第一份（书打不开了由 `BookShell` 回到我的旅书，这里不显示）。
    private var failed: APIError? {
        let ledger = bookStore.ledger
        if bookStore.overview.value == nil, let e = bookStore.overview.error { return e.isNoAccess ? nil : e }
        let parts: [(Bool, APIError?)] = [
            (ledger.balances.value == nil, ledger.balances.error), (ledger.settlement.value == nil, ledger.settlement.error),
            (ledger.rates.value == nil, ledger.rates.error), (ledger.budget.value == nil, ledger.budget.error),
        ]
        return parts.first { $0.0 && $0.1 != nil }?.1
    }

    /// 「记一笔」：账本右下，拇指够得着的地方（网页 AddExpenseButton）。路上由各页之上的那一组代替。
    @ViewBuilder private var addButton: some View {
        let during = bookStore.today(now: env.clock.now())?.phase == .during
        if let book = bookStore.book, !book.archived, !during, bookStore.ledger.balances.value != nil {
            OnTheRoadBar { bookStore.ledger.presentAddExpense() }
                .padding(.bottom, 8)
                .accessibilityIdentifier("ledger.add")
        }
    }
}

/// 读到之后的整页。
private struct LedgerContent: View {
    let overview: BookOverview
    let balances: BalanceSummary
    let settlement: Settlement
    let rates: RateTable
    let budget: Budget
    @Binding var filters: LedgerFilters
    let scrollTo: (String) -> Void
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let members = bookStore.ledger.named(overview.members)
        PageTitle(eyebrow: book.title, title: Copy.ledger.title)
        MySummary(book: book, money: money, summary: balances) { scrollTo(LedgerAnchor.rates) }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 20)
        MembersSection(book: book, money: money, members: members, summary: balances)
        SettleSection(book: book, money: money, members: members, settlement: settlement)
        RatesSection(book: book, members: members, table: rates)
            .id(LedgerAnchor.rates)
        BudgetSection(book: book, money: money, members: members, budget: budget) { f in
            filters = f
            scrollTo(LedgerAnchor.list)
        }
        // 第 3 段 B：还没发出去的账（网页 PendingExpenses）放在这里，明细上面。
        ExpenseListSection(book: book, money: money, members: members, filters: $filters)
            .id(LedgerAnchor.list)
    }
}

enum LedgerAnchor {
    static let rates = "ledger.rates"
    static let list = "ledger.list"
}

/// 账本里的一块：小节标题和内容，上面空 28（网页 gap-1 加 pt-6），标题和内容之间 12。
struct LedgerSection<Content: View>: View {
    let title: String
    var aside: String?
    var identifier: String?
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: title, aside: aside)
            content
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 28)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(identifier ?? "")
    }
}

/// 加载骨架（网页 LedgerSkeleton）：和页面一块一块对得上，标题是真的（书名知道了也是真的），高度照真实的块。
struct LedgerSkeleton: View {
    let bookTitle: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            if let bookTitle {
                Text(bookTitle).tpFont(.label).foregroundStyle(.tp(.ink3))
            } else {
                SkeletonBlock(width: 80, height: 14).padding(.vertical, 2)
            }
            Text(Copy.ledger.title).tpFont(.title, .bold).foregroundStyle(.tp(.ink))
        }
        .padding(.top, 16)
        .padding(.horizontal, TPSpace.page)
        SkeletonPage {
            SkeletonBlock(height: 212, radius: TPRadius.card).padding(.top, 20)
            SkeletonBlock(width: 64, height: 24).padding(.top, 24)
            SkeletonBlock(height: 253, radius: TPRadius.card).padding(.top, 12)
            SkeletonBlock(width: 80, height: 24).padding(.top, 24)
            SkeletonBlock(height: 218, radius: TPRadius.card).padding(.top, 12)
        }
        .padding(.horizontal, TPSpace.page)
        .accessibilityIdentifier("ledger.loading")
    }
}

/// 记一笔、改一笔的面板（第 3 段 B 部分做）。现在只有标题，让入口先能点。
struct ExpenseSheetHost: View {
    let request: ExpenseSheetRequest

    var body: some View {
        SheetContainer(title: title) {
            if case .edit(let e) = request {
                Text(LedgerLogic.title(e)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
            }
        }
        .presentationDetents([.medium, .large])
        .accessibilityIdentifier("expenseSheet")
    }

    private var title: String {
        switch request {
        case .create, .queued: Copy.ledger.sheet.addTitle
        case .edit: Copy.ledger.sheet.editTitle
        }
    }
}

extension Animation {
    /// 页面内跳到某一块：「减弱动态效果」时不滚动动画。
    @MainActor static var tpScroll: Animation? {
        UIAccessibility.isReduceMotionEnabled ? nil : .easeOut(duration: 0.3)
    }
}
