import SwiftUI

/// 退税清单（网页 pages/tax-refunds/TaxRefundsPage，产品设计 §6.8）：从账本推入。回程当天和前一天顶上是
/// 「出境前先办退税」；三个合计；按护照分组，每一笔点一下往前推一步；最后是日本的退税规则。合计是服务端算的。
struct TaxRefundsPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let ledger = bookStore.ledger
        let overview = bookStore.overview
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(eyebrow: overview.value?.book.title, title: Copy.taxRefunds.title)
                Text(Copy.taxRefunds.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 4)
                StaleNote(resources: [overview, ledger.taxRefunds, ledger.members])
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 8)
                if let value = overview.value, let data = ledger.taxRefunds.value {
                    TaxRefundsContent(overview: value, data: data)
                } else if let failed = overview.value == nil ? overview.error : ledger.taxRefunds.error {
                    if !failed.isNoAccess || overview.value != nil {
                        ErrorState(error: failed, offline: !env.network.isOnline) { Task { await load() } }
                            .padding(.horizontal, TPSpace.page)
                            .padding(.top, 16)
                    }
                } else {
                    SkeletonPage {
                        SkeletonBlock(height: 62, radius: TPRadius.card)
                        SkeletonBlock(width: 80, height: 24).padding(.top, 16)
                        SkeletonBlock(height: 420, radius: TPRadius.card).padding(.top, 16)
                    }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 16)
                    .accessibilityIdentifier("taxRefunds.loading")
                }
            }
            .padding(.bottom, 28)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh { await load() }
        .task { await load() }
        .accessibilityIdentifier("taxRefunds.page")
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let r: Void = bookStore.ledger.taxRefunds.load()
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, r, m)
    }
}

private struct TaxRefundsContent: View {
    let overview: BookOverview
    let data: TaxRefundOverview
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var receiving: Expense?

    var body: some View {
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let members = bookStore.ledger.named(overview.members)
        let today = DateText.today(in: book.timezone, now: env.clock.now())
        // 网页里简介和这一块之间是 20（DepartureBlock 自己上面留 16）。
        DepartureBlock(overview: overview, data: data, today: today, members: members)
            .padding(.top, 4)
        if data.groups.isEmpty {
            EmptyState(message: Copy.taxRefunds.empty,
                       onAdd: book.archived ? nil : { bookStore.ledger.presentAddExpense(.init(taxRefund: true)) })
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 16)
        } else {
            RefundTotals(totals: data.totals, money: money)
            if !RefundEstimate.list(data.refundSummary).isEmpty {
                VStack(alignment: .leading, spacing: 12) {
                    SectionHeader(title: Copy.ios.refunds.heading)
                    Card { RefundEstimates(summary: data.refundSummary, money: money) }
                }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 28)
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("taxRefunds.estimates")
            }
            ForEach(data.groups, id: \.passportMemberId) { g in
                PassportGroup(group: g, book: book, money: money, members: members) { receiving = $0 }
            }
        }
        RulesSection(money: money)
            .turnSheet(item: $receiving) { expense, turn in
                ReceivedSheet(expense: expense, close: turn.close)
                    .presentationDetents([.medium])
            }
    }
}

/// 三个合计：待出境确认、等退款、已到账，和它们算了什么（网页 Totals）。
private struct RefundTotals: View {
    let totals: TaxRefundOverview.TotalsPayload
    let money: MoneyBook

    var body: some View {
        let t = Copy.taxRefunds.totals.self
        VStack(alignment: .leading, spacing: 8) {
            AdaptiveStack(spacing: 8) {
                cell(t.pending_customs, totals.pendingCustoms.value)
                cell(t.customs_confirmed, totals.customsConfirmed.value)
                cell(t.refunded, totals.refunded.value, done: true)
            }
            Text(t.note).tpFont(.label).foregroundStyle(.tp(.ink3))
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 20)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(t.label)
    }

    private func cell(_ label: String, _ value: MoneyValue, done: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label).tpFont(.label).foregroundStyle(.tp(.ink3))
            Text(MoneyFormat.format(value, book: money)).tpFont(.body, .bold, digits: true)
                .foregroundStyle(.tp(done ? .done : .ink))
                .lineLimit(1).minimumScaleFactor(0.7)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay { RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous).strokeBorder(Color.tp(.line)) }
        .accessibilityElement(children: .combine)
    }
}

/// 日本的退税规则（网页 RulesSection），写明哪天核实的，附官方来源。
private struct RulesSection: View {
    let money: MoneyBook
    @Environment(\.openURL) private var openURL

    var body: some View {
        let t = Copy.taxRefunds.rules.self
        VStack(alignment: .leading, spacing: 8) {
            SectionHeader(title: t.heading)
            VStack(alignment: .leading, spacing: 6) {
                ForEach(TaxRefundLogic.rules(book: money), id: \.self) { line in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(verbatim: "•").accessibilityHidden(true)
                        Text(line)
                    }
                    .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                }
            }
            .padding(.leading, 6)
            Text(t.checked(TaxRefundLogic.rulesCheckedOn)).tpFont(.label).foregroundStyle(.tp(.ink3))
            FlowRow(spacing: 12) {
                Text(t.sources).tpFont(.label).foregroundStyle(.tp(.ink3))
                    .frame(minHeight: TPSpace.target)
                link(t.links._0.label, t.links._0.url)
                link(t.links._1.label, t.links._1.url)
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 28)
        .accessibilityIdentifier("taxRefunds.rules")
    }

    private func link(_ label: String, _ url: String) -> some View {
        Button(label) { if let u = URL(string: url) { openURL(u) } }
            .tpFont(.label).foregroundStyle(.tp(.accent))
            .buttonStyle(.tapTarget)
            .accessibilityAddTraits(.isLink)
    }
}
