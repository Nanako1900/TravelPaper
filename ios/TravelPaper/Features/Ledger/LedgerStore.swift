import Foundation
import Observation

/// 这本书的账（挂在 `BookStore.ledger` 上，账本、退税、今天页共用）：对照网页 api/ledger.ts、api/expenses.ts、
/// api/books.ts 的 useMembers。每个接口只有一个 `Resource`，键照网页 keys.ts，都在 `CachePolicy` 的白名单里
/// （`ledger`、`members` 是书里存到手机上的部分；个人花费只有本人读得到，存的也只是本人的）。
///
/// 余额、结算、预算、退税合计都是服务端算好的，这里只读不算。
/// 写入（转账、汇率、退税的一步）在 `LedgerWrites.swift`；记一笔、改一笔、删一笔在 `ExpenseWrites.swift`，
/// 面板的入口是 `presentAddExpense` / `presentEdit`（见下面），没网时记的账在 `AppEnvironment.outbox`。
@MainActor
@Observable
final class LedgerStore {
    let bookID: String
    /// `GET /books/{id}/balances`：每个人、我的余额。
    let balances: Resource<BalanceSummary>
    /// `GET /books/{id}/settlement`：怎么结清。
    let settlement: Resource<Settlement>
    /// `GET /books/{id}/rates`
    let rates: Resource<RateTable>
    /// `GET /books/{id}/budget`
    let budget: Resource<Budget>
    /// 全部明细（每一页都取；别人的个人花费服务端不给）。我的一句话、筛选的日期、真的结清了吗都看它。
    let expenses: Resource<ExpenseList>
    /// `GET /books/{id}/tax-refunds`
    let taxRefunds: Resource<TaxRefundOverview>
    /// `GET /books/{id}/members`：包括已经退出、被移除的（书的概览里没有他们），给名字用。
    let members: Resource<MemberList>

    // 下面三个只由写入（LedgerWrites.swift）改。
    /// 正在写的那一行（转账的行标识、退税的账的标识）。一次只写一行，和网页一样。
    var pendingKey: String?
    /// 转账的版本冲突：两边都留着，由用户选（网页 TransferConflict）。
    var transferConflict: TransferConflict?
    /// 点「已收到」时，付款人那边等确认的是另一个金额（422 `transfer_already_sent`）：让人去确认那一笔。
    var otherReceipt: OtherReceipt?
    /// 退税往前推一步时的版本冲突（网页 RefundConflict）。
    var refundConflict: RefundConflict?

    /// 记一笔、改一笔的面板。`BookShell` 用它弹出 `ExpenseSheet`（在各个标签之上）。
    var expenseSheet: ExpenseSheetRequest? { didSet { expenseSheetTurn += 1 } }
    /// 面板打开、收起过几次。存的途中关掉面板、又打开另一笔时，晚到的回答认得出现在开着的不是自己那一个。
    @ObservationIgnored private(set) var expenseSheetTurn = 0
    /// 从待整理记一笔时，记上之后要做的事（把那张图挂上去）。面板用一次就清掉。
    @ObservationIgnored var afterCreate: (@MainActor (Expense, String?) async -> Void)?

    struct TransferConflict: Equatable {
        let key: String
        let write: TransferWrite
        let theirs: LedgerTransfer
    }

    struct OtherReceipt: Equatable {
        /// 点的那一笔。
        let asked: LedgerTransfer
        /// 在等确认的那一笔（`details.current`）。
        let waiting: LedgerTransfer
    }

    struct RefundConflict: Equatable {
        let expenseID: String
        let step: TaxRefundLogic.Step
        let theirs: Expense
    }

    @ObservationIgnored let api: APIClient?
    @ObservationIgnored let cache: LocalCache
    /// 书的概览和预订清单：撤回、写账之后跟着重新读（网页 invalidate 整本书的账，以及预订清单）。
    @ObservationIgnored let overview: Resource<BookOverview>?
    @ObservationIgnored let bookings: Resource<BookingList>?
    @ObservationIgnored private var pages: [LedgerFilters: ExpensePages] = [:]

    init(bookID: String, env: AppEnvironment, overview: Resource<BookOverview>? = nil,
         bookings: Resource<BookingList>? = nil) {
        self.bookID = bookID
        let api = env.api
        self.api = api
        cache = env.cache
        self.overview = overview
        self.bookings = bookings
        balances = Self.resource(.balances(bookID), env) { try await $0.listBalances(path: .init(bookId: bookID)).ok.body.json }
        settlement = Self.resource(.settlement(bookID), env) {
            try await $0.getSettlement(path: .init(bookId: bookID)).ok.body.json
        }
        rates = Self.resource(.rates(bookID), env) { try await $0.listRates(path: .init(bookId: bookID)).ok.body.json }
        budget = Self.resource(.budget(bookID), env) { try await $0.getBudget(path: .init(bookId: bookID)).ok.body.json }
        taxRefunds = Self.resource(.taxRefunds(bookID), env) {
            try await $0.listTaxRefunds(path: .init(bookId: bookID)).ok.body.json
        }
        expenses = Resource(key: .expenses(bookID), cache: env.cache) { () async throws(APIError) -> ExpenseList in
            guard let api else { throw APIError.network }
            let items: [Expense] = try await TodayStore.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listExpenses(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return ExpenseList(items: items, nextCursor: nil)
        }
        members = Resource(key: .members(bookID), cache: env.cache) { () async throws(APIError) -> MemberList in
            guard let api else { throw APIError.network }
            let items: [Member] = try await TodayStore.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listMembers(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return MemberList(items: items, nextCursor: nil)
        }
    }

    private static func resource<T: Codable & Sendable>(
        _ key: CacheKey, _ env: AppEnvironment, _ get: @escaping @Sendable (Client) async throws -> T
    ) -> Resource<T> {
        let api = env.api
        return Resource(key: key, cache: env.cache) { () async throws(APIError) -> T in
            guard let api else { throw APIError.network }
            return try await api.call(get)
        }
    }

    /// 现在明细里看得到的账。
    var listedExpenses: Set<String> {
        Set((expenses.value?.items ?? []).map(\.id) + pages.values.flatMap { $0.items.map(\.id) })
    }

    /// 明细（按筛选条件，一页 30 条，「再看更多」接着取）。同样的条件只建一个。
    func pages(_ filters: LedgerFilters) -> ExpensePages {
        if let p = pages[filters] { return p }
        let p = ExpensePages(bookID: bookID, filters: filters, api: api, cache: cache)
        pages[filters] = p
        return p
    }

    /// 账本页要的全部（网页 LedgerPage 的几个查询）。
    func loadPage(filters: LedgerFilters, onReturn: Bool = false) async {
        async let a: Void = balances.load()
        async let b: Void = settlement.load()
        async let c: Void = rates.load()
        async let d: Void = budget.load()
        async let e: Void = expenses.load()
        async let f: Void = members.load()
        async let g: Void = onReturn ? pages(filters).reloadOnReturn() : pages(filters).reload()
        _ = await (a, b, c, d, e, f, g)
    }

    /// 写了账之后：账本的每一份都重新读（网页 invalidate keys.ledger），读过的退税清单和明细也是。
    func reload() async {
        async let a: Void = balances.load()
        async let b: Void = settlement.load()
        async let c: Void = rates.load()
        async let d: Void = budget.load()
        async let e: Void = expenses.load()
        _ = await (a, b, c, d, e)
        if taxRefunds.value != nil || taxRefunds.error != nil { await taxRefunds.load() }
        for p in pages.values { await p.reload() }
    }

    /// 页面要叫得出名字的所有人（书的概览里的，加上已经离开的）。
    func named(_ active: [Member]) -> [Member] { LedgerLogic.named(active: active, all: members.value?.items) }

    /// 真的结清了吗（useSettled）。
    var settled: Bool { LedgerLogic.settled(server: balances.value?.settled == true, expenses: expenses.value?.items) }

    // MARK: - 第 3 段 B 部分的入口

    /// 收起第 `turn` 次的那个面板；已经不是它了就不动。
    func closeExpenseSheet(_ turn: Int) {
        if turn == expenseSheetTurn { expenseSheet = nil }
    }

    /// 记一笔（账本的按钮、路上悬浮的「记一笔」、日程详情的「记这一项的花费」、退税清单空时的「加一项」）。
    func presentAddExpense(_ prefill: ExpensePrefill = ExpensePrefill()) { expenseSheet = .create(prefill) }

    /// 点明细的一行、标为已订时记到账本的那一笔：改这笔账（编辑、删除、冲突）。
    func presentEdit(_ expense: Expense) { expenseSheet = .edit(expense) }

    /// 「还没同步」里的一笔「改一改」：从它开始记，记下（或者又存起来）之后原来那笔丢掉。
    func presentQueued(_ item: QueuedExpense) { expenseSheet = .queued(key: item.key, body: item.body) }

    /// 待整理里的一张「记成一笔账」（第 5 段）：图放在表单上面；记上之后 `onCreated` 把这张图挂到这笔账上
    /// （加进同一组改动）。没网存进发件箱时不挂（网页一样）。
    func presentFromAttachment(_ attachment: Attachment,
                               onCreated: @escaping @MainActor (Expense, String?) async -> Void) {
        afterCreate = onCreated
        expenseSheet = .fromAttachment(attachment)
    }
}

/// 要打开的记账面板。
enum ExpenseSheetRequest: Identifiable, Equatable {
    case create(ExpensePrefill)
    case edit(Expense)
    case queued(key: String, body: ExpenseFields)
    /// 从待整理的一张图记一笔（图在表单上面）。
    case fromAttachment(Attachment)

    var id: String {
        switch self {
        case .create: "create"
        case .edit(let e): "edit-\(e.id)"
        case .queued(let key, _): "queued-\(key)"
        case .fromAttachment(let a): "attachment-\(a.id)"
        }
    }
}

/// 明细的一种筛选：第一页走 `Resource`（存到手机上），「再看更多」往后接（网页 useExpensePages，一页 30 条）。
@MainActor
@Observable
final class ExpensePages {
    static let pageSize = 30

    let first: Resource<ExpenseList>
    private(set) var more: [Expense] = []
    private var moreCursor: String?
    /// 收回第一页几次了：在那之前发出、之后才读到的后面几页不接上去（中间会少几条）。
    @ObservationIgnored private var resets = 0
    private(set) var loadingMore = false
    private(set) var moreError: APIError?

    @ObservationIgnored private let fetch: @MainActor (String?) async throws(APIError) -> ExpenseList

    init(bookID: String, filters: LedgerFilters, api: APIClient?, cache: LocalCache) {
        let q = filters.query
        let fetch: @MainActor (String?) async throws(APIError) -> ExpenseList = { cursor throws(APIError) in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.listExpenses(path: .init(bookId: bookID), query: .init(
                    date: q["date"], category: q["category"].flatMap(Components.Schemas.ItemType.init(rawValue:)),
                    memberId: q["member_id"], taxRefund: q["tax_refund"].flatMap { Components.Parameters.ExpenseRefund(rawValue: $0) },
                    cursor: cursor, limit: Self.pageSize)).ok.body.json
            }
        }
        self.fetch = fetch
        first = Resource(key: .expensePages(bookID, filters.keyPart), cache: cache) { () async throws(APIError) in
            try await fetch(nil)
        }
    }

    var items: [Expense] { (first.value?.items ?? []) + more }
    private var cursor: String? { more.isEmpty ? first.value?.nextCursor : moreCursor }
    var hasMore: Bool { cursor != nil }

    /// 回到前台：第一页和往后翻过的都重读，翻过的不收起来。没读到就都不动。
    func reloadOnReturn() async {
        guard !more.isEmpty, !loadingMore else { return await reload() }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        await first.load()
        guard first.error == nil else { return }
        let again = await PagedReload.more(count: more.count, from: first.value?.nextCursor) { c throws(APIError) in
            let page = try await fetch(c)
            return (page.items, page.nextCursor)
        }
        guard before == resets else { return }
        more = again?.items ?? []
        moreCursor = again?.cursor
        moreError = nil
    }

    func reload() async {
        await first.load()
        resets += 1
        more = []
        moreCursor = nil
        moreError = nil
    }

    func loadMore() async {
        guard let cursor, !loadingMore else { return }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        do {
            let page = try await fetch(cursor)
            guard before == resets else { return }
            more += page.items
            moreCursor = page.nextCursor
            moreError = nil
        } catch {
            moreError = error
        }
    }
}
