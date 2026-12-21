import SwiftUI

/// 关于我的一句话（网页 MySummary，产品设计 §6.4）：谁欠谁、退税在路上、有几笔换算不了、我一共花了多少。
struct MySummary: View {
    let book: Book
    let money: MoneyBook
    let summary: BalanceSummary
    let toRates: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.ledger.summary.self
        let ledger = bookStore.ledger
        let all = ledger.expenses.value?.items
        let shared = (all ?? []).filter { $0.split.mode != .personal }
        let unconverted = shared.filter { $0.effective == nil }.count
        Card {
            VStack(alignment: .leading, spacing: 8) {
                if ledger.settled {
                    VStack(alignment: .leading, spacing: 4) {
                        StatusTag(text: t.settled, tone: .done)
                        Text(t.settledBody).tpFont(.body).foregroundStyle(.tp(.ink))
                    }
                } else if shared.isEmpty && all != nil {
                    Text(t.empty).tpFont(.body).foregroundStyle(.tp(.ink))
                } else {
                    MyNet(net: summary.myNet.value, money: money)
                }
                // 还没发出去的账：上面的数还没算上，估算算上之后大概在哪（网页 PendingBalanceNote）。
                PendingBalanceNote(book: book, money: money, summary: summary)
                if summary.pendingRefunds.amount > 0 {
                    Text(t.pending(MoneyFormat.format(summary.pendingRefunds.value, book: money)))
                        .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                }
                if unconverted > 0 {
                    FlowRow(spacing: 6) {
                        Text(t.unconverted(unconverted)).tpFont(.secondary).foregroundStyle(.tp(.attention))
                        Button(t.fixRates, action: toRates)
                            .tpFont(.secondary, .medium).foregroundStyle(.tp(.accent))
                            .expandedTapTarget()
                            .accessibilityIdentifier("ledger.fixRates")
                    }
                }
                if summary.mySpent.amount > 0 {
                    Text(t.spent(MoneyFormat.format(summary.mySpent.value, book: money)))
                        .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                }
                if all?.contains(where: { $0.taxRefund != nil }) == true {
                    Button(Copy.ledger.toTaxRefunds) { router.follow(.taxRefunds) }
                        .tpFont(.control, .medium).foregroundStyle(.tp(.accent))
                        .frame(minHeight: TPSpace.target)
                        .accessibilityIdentifier("ledger.toTaxRefunds")
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(t.label)
        .accessibilityIdentifier("ledger.summary")
    }
}

/// 我欠大家多少，或者大家欠我多少；两清时一句话。
private struct MyNet: View {
    let net: MoneyValue
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.summary.self
        let abs = MoneyFormat.format(MoneyValue(amount: Swift.abs(net.amount), currency: net.currency), book: money)
        if net.amount == 0 {
            Text(t.even).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
        } else {
            let receivable = net.amount > 0
            VStack(alignment: .leading, spacing: 2) {
                Text(receivable ? t.othersOweMe(abs) : t.iOwe(abs)).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                let label = receivable ? t.receivable : t.payable
                Text(verbatim: "\(label) \(MoneyFormat.formatSigned(net, book: money))")
                    .tpFont(.secondary, digits: true)
                    .foregroundStyle(.tp(receivable ? .accent : .payable))
                    // 读屏不念正负号：「应收」「应付」已经说了方向。
                    .accessibilityLabel(Text(verbatim: "\(label) \(abs)"))
            }
        }
    }
}

/// 每个人（网页 MembersSection）：垫了多少、该出多少、应收应付；下一笔建议谁来付。
struct MembersSection: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let summary: BalanceSummary

    var body: some View {
        let t = Copy.ledger.members.self
        let rows = summary.balances.compactMap { b in members.first { $0.id == b.memberId }.map { (b, $0) } }
            .sorted { $0.1.order < $1.1.order }
        LedgerSection(title: t.heading, identifier: "ledger.members") {
            Card.list {
                ForEach(Array(rows.enumerated()), id: \.element.1.id) { i, row in
                    MemberBalanceRow(balance: row.0, member: row.1, me: book.me, money: money)
                    if i < rows.count - 1 { TPDivider() }
                }
            }
            if let next = summary.suggestedPayerMemberId {
                Text(next == book.me ? t.nextMe : t.next(LedgerLogic.nameOf(next, me: book.me, members: members)))
                    .tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
        }
    }
}

private struct MemberBalanceRow: View {
    let balance: Components.Schemas.Balance
    let member: Member
    let me: String
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.members.self
        HStack(spacing: 12) {
            MemberAvatar(name: member.name, color: member.color, claimed: member.claimed)
            VStack(alignment: .leading, spacing: 0) {
                Text(LedgerLogic.listName(member, me: me)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                Text(t.paidOwed(MoneyFormat.format(balance.paid.value, book: money),
                                MoneyFormat.format(balance.owed.value, book: money)))
                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            NetTag(net: balance.net.value, money: money)
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
        .accessibilityElement(children: .combine)
    }
}

/// 应收（蓝，带「+」）、应付（橙，带「−」）、两清。颜色之外总有字和正负号。
struct NetTag: View {
    let net: MoneyValue
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.members.self
        if net.amount == 0 {
            Text(t.even).tpFont(.secondary).foregroundStyle(.tp(.ink3))
        } else {
            let receivable = net.amount > 0
            let label = receivable ? t.receivable : t.payable
            VStack(alignment: .trailing, spacing: 0) {
                Text(label).tpFont(.label, .semibold)
                MoneyText(value: net, book: money, signed: true, role: receivable ? .receivable : .payable,
                          style: .control, weight: .semibold)
            }
            .foregroundStyle(.tp(receivable ? .accent : .payable))
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(verbatim: "\(label) \(MoneyFormat.format(MoneyValue(amount: abs(net.amount), currency: net.currency), book: money))"))
        }
    }
}

extension View {
    /// 行内的小链接：样子不变，可点的范围上下各扩到 44（ui.md §6，reference/README「给原生实现的提示」）。
    func expandedTapTarget() -> some View {
        padding(.vertical, 14).contentShape(Rectangle()).padding(.vertical, -14)
    }
}
