import SwiftUI

/// 预算和实际（网页 BudgetSection，产品设计 §6.5）：预算保持区间；每个「实际」都是一个按钮，点了把明细筛到它是由哪几笔组成的。
/// 数字都是服务端算的（`GET /budget`）。
struct BudgetSection: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let budget: Budget
    /// 看某个数字背后的那几笔。
    let drill: (LedgerFilters) -> Void
    @State private var view: LedgerLogic.BudgetView = .day

    var body: some View {
        let t = Copy.ledger.budget.self
        let rows = LedgerLogic.budgetRows(view, budget: budget, startDate: book.startDate, me: book.me, members: members)
        LedgerSection(title: t.heading, identifier: "ledger.budget") {
            Text(t.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            VStack(alignment: .leading, spacing: 6) {
                Text(t.viewLabel).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                FlowRow(spacing: 8) {
                    ForEach(LedgerLogic.BudgetView.allCases, id: \.self) { v in
                        ChoiceChip(title: t.views[v.rawValue], selected: view == v, weight: .regular, radio: true) {
                            view = v
                        }
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(t.viewLabel)
            Card.list {
                ForEach(Array(rows.enumerated()), id: \.element.id) { i, row in
                    BudgetRowView(row: row, money: money, drill: drill)
                    if i < rows.count - 1 { TPDivider() }
                }
            }
        }
    }
}

private struct BudgetRowView: View {
    let row: LedgerLogic.BudgetRow
    let money: MoneyBook
    let drill: (LedgerFilters) -> Void

    var body: some View {
        let t = Copy.ledger.budget.self
        let actual = MoneyFormat.format(row.actual, book: money)
        let estimate = row.estimate.map {
            MoneyFormat.formatRange(min: $0.min, max: $0.max, currency: $0.currency, book: money)
        } ?? t.noEstimate
        AdaptiveStack {
            VStack(alignment: .leading, spacing: 0) {
                Text(row.label)
                    .tpFont(row.isTotal ? .body : .control, row.isTotal ? .bold : .medium)
                    .foregroundStyle(.tp(.ink))
                Text(verbatim: "\(t.estimate) \(estimate)").tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            Button { drill(row.filters) } label: {
                VStack(alignment: .trailing, spacing: 0) {
                    Text(t.actual).tpFont(.label).foregroundStyle(.tp(.ink3))
                    Text(actual).tpFont(.control, .semibold, digits: true).foregroundStyle(.tp(row.canDrill ? .accent : .ink))
                }
                .padding(.horizontal, 8)
                .frame(minHeight: TPSpace.target)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .allowsHitTesting(row.canDrill)
            .accessibilityRemoveTraits(row.canDrill ? [] : .isButton)
            .accessibilityLabel(row.canDrill ? t.seeItems(row.label, actual) : "\(t.actual) \(actual)")
            .accessibilityIdentifier("ledger.budget.\(row.id)")
        }
        .padding(.leading, 16)
        .padding(.trailing, 8)
        .padding(.vertical, 6)
    }
}
