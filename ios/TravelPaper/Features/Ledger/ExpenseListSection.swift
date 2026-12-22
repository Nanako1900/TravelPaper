import SwiftUI

/// 明细（网页 ExpenseList、ExpenseFiltersBar、ExpenseRow）：最新的在上面，按日期、类别、谁的、退税筛选；
/// 点一行打开改这笔账的面板（第 3 段 B）。个人花费只有本人看得到（服务端不给别人），标成「只算你自己的」。
struct ExpenseListSection: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    @Binding var filters: LedgerFilters
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.ledger.list.self
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 12) {
                Text(t.heading).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 0)
                ExportCSVButton(book: book)
            }
            ExpenseFiltersBar(book: book, members: members, filters: $filters,
                              all: bookStore.ledger.expenses.value?.items ?? [])
            if filters.isFiltered {
                Button(t.clear) { filters = LedgerFilters() }
                    .buttonStyle(.tp(.link))
                    .accessibilityIdentifier("ledger.clearFilters")
            }
            ExpenseListBody(book: book, money: money, members: members, filters: filters,
                            pages: bookStore.ledger.pages(filters))
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 28)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ledger.list")
    }
}

/// 四个选择框，两列一样宽（网页 ExpenseFiltersBar）。
private struct ExpenseFiltersBar: View {
    let book: Book
    let members: [Member]
    @Binding var filters: LedgerFilters
    let all: [Expense]

    var body: some View {
        let t = Copy.ledger.list.self
        let dates = LedgerLogic.filterDates(start: book.startDate, end: book.endDate, expenses: all, selected: filters.date)
        let refunds = ["pending_customs", "customs_confirmed", "refunded", "failed"]
        VStack(spacing: 8) {
            HStack(alignment: .top, spacing: 8) {
                TPSelect(label: t.day, options: [("", t.allDays)] + dates.map { ($0, DateText.dayLabel($0)) },
                         selection: $filters.date, identifier: "ledger.filter.date")
                TPSelect(label: t.category,
                         options: [("", t.allCategories)] + LedgerLogic.categories.map {
                             ($0.rawValue, Copy.ledger.categories[$0.rawValue])
                         },
                         selection: $filters.category, identifier: "ledger.filter.category")
            }
            HStack(alignment: .top, spacing: 8) {
                TPSelect(label: t.person,
                         options: [("", t.allPeople)] + members.map { ($0.id, LedgerLogic.listName($0, me: book.me)) },
                         selection: $filters.member, identifier: "ledger.filter.member")
                TPSelect(label: t.refund,
                         options: [("", t.anyRefund), ("any", t.refundAny)] + refunds.map {
                             ($0, Copy.taxRefunds.status[$0])
                         },
                         selection: $filters.refund, identifier: "ledger.filter.refund")
            }
        }
    }
}

/// 列表本身：加载、出错、空、合计和一行一行。
private struct ExpenseListBody: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let filters: LedgerFilters
    let pages: ExpensePages
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.ledger.list.self
        let items = pages.items
        if pages.first.value == nil, let error = pages.first.error {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await pages.reload() } }
        } else if pages.first.value == nil {
            SkeletonPage { SkeletonBlock(height: 128, radius: TPRadius.card) }
        } else if items.isEmpty {
            if filters.isFiltered {
                Text(t.emptyFiltered).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            } else {
                EmptyState(message: t.empty,
                           onAskAI: book.archived ? nil : { router.follow(.connectAI) },
                           onAdd: book.archived ? nil : { bookStore.ledger.presentAddExpense() })
            }
        } else {
            let member = filters.member.isEmpty ? nil : filters.member
            Text(countLine(items, member: member)).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                .accessibilityIdentifier("ledger.count")
            Card.list {
                ForEach(Array(items.enumerated()), id: \.element.id) { i, e in
                    ExpenseRow(expense: e, book: book, money: money, members: members, member: member) {
                        bookStore.ledger.presentEdit(e)
                    }
                    if i < items.count - 1 { TPDivider() }
                }
            }
            if pages.hasMore {
                Button(pages.loadingMore ? t.loadingMore : t.more) { Task { await pages.loadMore() } }
                    .buttonStyle(.tp(.secondary))
                    .disabled(pages.loadingMore)
                    .frame(maxWidth: .infinity)
            }
            if let error = pages.moreError {
                Text(ErrorText.text(for: error, offline: !env.network.isOnline))
                    .tpFont(.secondary).foregroundStyle(.tp(.payable))
            }
        }
    }

    /// 「11 笔 · 分摊的合计 ¥…」；按人筛选时是那个人的份额合计；还有下一页时只说先显示了几笔。
    private func countLine(_ items: [Expense], member: String?) -> String {
        let t = Copy.ledger.list.self
        if pages.hasMore { return t.countShown(items.count) }
        guard let amount = LedgerLogic.listTotal(items, member: member, members: members) else { return t.count(items.count) }
        let total = MoneyFormat.format(MoneyValue(amount: amount, currency: book.settleCurrency), book: money)
        let sum = member.map { t.memberTotal(LedgerLogic.nameOf($0, me: book.me, members: members), total) } ?? t.total(total)
        return "\(t.count(items.count)) · \(sum)"
    }
}

/// 明细的一行（网页 ExpenseRow）：说明、日期 · 类别 · 谁付的、标签；右边原币金额和折算。
struct ExpenseRow: View {
    let expense: Expense
    let book: Book
    let money: MoneyBook
    let members: [Member]
    /// 按人筛选时：显示这个人的份额。
    let member: String?
    let open: () -> Void

    var body: some View {
        let e = expense
        let t = Copy.ledger.list.self
        let title = LedgerLogic.title(e)
        Button(action: open) {
            AdaptiveStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).tpFont(.body, e.description == nil ? .regular : .semibold)
                        .foregroundStyle(.tp(e.description == nil ? .ink3 : .ink))
                    Text(verbatim: [DateText.monthDay(e.date), Copy.ledger.categories[e.category.rawValue],
                                    LedgerLogic.paidBy(e, me: book.me, members: members)].joined(separator: " · "))
                        .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    tags
                    if let member, let share = LedgerLogic.shareOf(e, member: member, members: members) {
                        Text(t.share(LedgerLogic.nameOf(member, me: book.me, members: members),
                                     MoneyFormat.format(MoneyValue(amount: share, currency: book.settleCurrency), book: money)))
                            .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                VStack(alignment: .trailing, spacing: 2) {
                    MoneyText(value: e.amount.value, book: money)
                    if e.effective == nil {
                        Text(t.cannotConvert).tpFont(.label).foregroundStyle(.tp(.attention))
                    } else if let effective = e.effective, LedgerLogic.isConverted(e, settle: book.settleCurrency) {
                        Text(t.approx(MoneyFormat.format(effective.value, book: money)))
                            .tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
                    }
                }
            }
            .padding(.vertical, 12)
            .padding(.horizontal, 16)
            .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityHint(t.open(title))
        .accessibilityIdentifier("ledger.expense.\(title)")
    }

    @ViewBuilder private var tags: some View {
        let personal = expense.split.mode == .personal
        if personal || expense.taxRefund != nil {
            FlowRow(spacing: 6) {
                if personal { StatusTag(text: Copy.ledger.list.personal, tone: .neutral) }
                if let refund = expense.taxRefund {
                    StatusTag(text: Copy.taxRefunds.status[refund.status.rawValue], tone: LedgerLogic.refundTone(refund.status))
                }
            }
        }
    }
}
