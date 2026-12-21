import SwiftUI

/// 回来后：还没结清的账、还在路上的退税、去翻旅书（产品设计 §2，网页 AfterTrip）。
struct AfterTrip: View {
    let overview: BookOverview
    let today: String
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let failed = store.balances.value == nil ? store.balances.error
            : store.settlement.value == nil ? store.settlement.error : nil
        PhaseHeading(line: Copy.today.after.phaseLine(DateText.dayLabel(today)), heading: Copy.today.after.heading)
            .phaseBlock()
        Group {
            if let balances = store.balances.value, let settlement = store.settlement.value {
                LeftToSettle(overview: overview, summary: balances, settlement: settlement)
            } else if let failed {
                ErrorState(error: failed, offline: !env.network.isOnline) {
                    Task {
                        await store.balances.load()
                        await store.settlement.load()
                    }
                }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 20)
            } else {
                SkeletonPage {
                    VStack(spacing: 12) {
                        SkeletonBlock(height: 110)
                        SkeletonBlock(height: 80)
                    }
                }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 20)
            }
        }
        .task {
            async let a: Void = store.balances.load()
            async let b: Void = store.settlement.load()
            _ = await (a, b)
            // 服务端说结清了，再看一遍明细（useSettled）。
            if store.balances.value?.settled == true { await store.expenses.load() }
        }
        TodaySection(title: Copy.today.after.bookHeading, identifier: "today.reader") {
            Card {
                VStack(alignment: .leading, spacing: 12) {
                    Text(Copy.today.after.bookBody).tpFont(.control).foregroundStyle(.tp(.ink2))
                    Button(Copy.today.after.toBook) { router.follow(.reader) }.buttonStyle(.tp(.primary))
                }
            }
        }
    }
}

/// 结清和退税两块；都了结了是一句绿字。
private struct LeftToSettle: View {
    let overview: BookOverview
    let summary: BalanceSummary
    let settlement: Settlement
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router

    var body: some View {
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let waiting = settlement.transfers.compactMap { t -> Components.Schemas.StoredTransfer? in
            guard case .StoredTransfer(let s) = t, s.status == .sent, s.toMemberId == book.me else { return nil }
            return s
        }
        let mine = summary.balances.first { $0.memberId == book.me }
        let refunds = (mine?.pendingRefunds.amount ?? 0) != 0 ? mine?.pendingRefunds : nil
        let net = summary.myNet.amount
        let settled = store.settled
        if settled && waiting.isEmpty && summary.pendingRefunds.amount == 0 {
            Text(Copy.today.after.allClear).tpFont(.body).foregroundStyle(.tp(.done))
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 16)
        } else {
            TodaySection(title: Copy.today.after.settleHeading, top: 20, identifier: "today.settle") {
                Card {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(settled ? Copy.ledger.summary.settled
                             : net > 0 ? Copy.ledger.summary.othersOweMe(MoneyFormat.format(summary.myNet.value, book: money))
                             : net < 0 ? Copy.ledger.summary.iOwe(MoneyFormat.format(
                                 MoneyValue(amount: -net, currency: summary.myNet.currency), book: money))
                             : Copy.ledger.summary.even)
                            .tpFont(.emphasis, .semibold).foregroundStyle(.tp(.ink))
                        ForEach(waiting, id: \.id) { t in
                            Text(Copy.today.after.toConfirm(
                                TodayLogic.nameOrSomeone(t.fromMemberId, me: book.me, members: overview.members),
                                MoneyFormat.format(t.amount.value, book: money)))
                                .tpFont(.secondary).foregroundStyle(.tp(.attention))
                        }
                        Text(Copy.ledger.summary.spent(MoneyFormat.format(summary.mySpent.value, book: money)))
                            .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        RowLink(title: waiting.isEmpty ? Copy.today.after.toLedger : Copy.today.after.confirmInLedger) {
                            router.follow(.ledger)
                        }
                    }
                }
            }
            if summary.pendingRefunds.amount > 0 {
                TodaySection(title: Copy.today.after.refundsHeading, identifier: "today.refunds") {
                    Card {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(refunds.map { Copy.today.after.refundsMine(MoneyFormat.format($0.value, book: money)) }
                                 ?? Copy.today.after.refundsBook(MoneyFormat.format(summary.pendingRefunds.value,
                                                                                    book: money)))
                                .tpFont(.body).foregroundStyle(.tp(.ink))
                            RowLink(title: Copy.today.after.toRefunds) { router.follow(.taxRefunds) }
                        }
                    }
                }
            }
        }
    }
}

/// 回程当天和前一天，今天页顶上钉着「出境前先办退税」（产品设计 §6.8，网页 TaxRefundPin）。
/// 只在这两天读退税清单。
struct TaxRefundPin: View {
    let overview: BookOverview
    let today: String
    @Environment(TodayStore.self) private var store

    var body: some View {
        if TodayLogic.departureCountdown(today: today, departure: overview.book.endDate) != nil {
            Group {
                if let data = store.taxRefunds.value { DepartureBlock(overview: overview, data: data, today: today) }
            }
            .task { await store.taxRefunds.load() }
        }
    }
}

/// 谁带哪几样去海关、预计退多少（网页 features/ledger/taxRefund/DepartureBlockView）。
private struct DepartureBlock: View {
    let overview: BookOverview
    let data: TaxRefundOverview
    let today: String

    var body: some View {
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let carry = TodayLogic.whoBrings(data)
        let t = Copy.taxRefunds.departure.self
        if let when = TodayLogic.departureCountdown(today: today, departure: data.departureDate), !carry.isEmpty {
            let date = DateText.dayLabel(data.departureDate)
            VStack(alignment: .leading, spacing: 12) {
                Text(t.heading).tpFont(.section, .bold).accessibilityAddTraits(.isHeader)
                Text(when == 0 ? t.today(date) : t.tomorrow(date)).tpFont(.secondary)
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(carry, id: \.passportMemberID) { c in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(t.bring(TodayLogic.nameOrSomeone(c.passportMemberID, me: book.me,
                                                                  members: overview.members), c.expenses.count))
                                .tpFont(.body, .semibold)
                            Text(c.expenses.map { $0.description ?? $0.taxRefund?.store ?? "" }
                                .joined(separator: Copy.itinerary.nameSep))
                                .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                            if c.expected > 0 {
                                Text(Self.expect(t.expect, MoneyFormat.format(MoneyValue(amount: c.expected,
                                                                                         currency: c.currency),
                                                                              book: money)))
                                    .tpFont(.secondary, digits: true)
                            }
                            if c.conditional > 0 {
                                Text(t.ifQualifies + MoneyFormat.format(MoneyValue(amount: c.conditional,
                                                                                   currency: c.currency), book: money))
                                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                            }
                        }
                        .foregroundStyle(.tp(.ink))
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control,
                                                                              style: .continuous))
                    }
                }
                Text(t.reminder).tpFont(.secondary)
            }
            .foregroundStyle(.tp(.attention))
            .padding(TPSpace.card)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionSoft), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 16)
            .accessibilityElement(children: .contain)
        }
    }

    /// 「预计退 」加粗的金额。
    private static func expect(_ lead: String, _ amount: String) -> AttributedString {
        var bold = AttributedString(amount)
        bold.inlinePresentationIntent = .stronglyEmphasized
        return AttributedString(lead) + bold
    }
}
