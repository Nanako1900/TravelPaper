import SwiftUI

/// 怎么结清（网页 SettleSection，产品设计 §6.4）：最少的几笔转账，再是已经标记的。付款人标「已转」，收款人确认收到；
/// 转给没人认领的名字时，付款人一标就算结清。谁能点什么在 `TransferLogic.row`。转账是服务端算的，这里不算。
struct SettleSection: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let settlement: Settlement
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.ledger.settle.self
        let all = settlement.transfers.compactMap(LedgerTransfer.init)
        let suggested = all.filter { $0.status == .suggested }
        let marked = all.filter { $0.status != .suggested }
        let settled = LedgerLogic.settled(server: settlement.settled, expenses: bookStore.ledger.expenses.value?.items)
        LedgerSection(title: t.heading, aside: settled ? t.settled : nil, identifier: "ledger.settle") {
            if all.isEmpty {
                Text(t.none).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            if !suggested.isEmpty { rows(suggested) }
            if !marked.isEmpty {
                Text(t.marked).tpFont(.secondary, .semibold).foregroundStyle(.tp(.ink2))
                    .accessibilityAddTraits(.isHeader)
                rows(marked)
            }
        }
    }

    private func rows(_ list: [LedgerTransfer]) -> some View {
        Card.list {
            ForEach(Array(list.enumerated()), id: \.offset) { i, x in
                TransferRow(transfer: x, rowKey: x.key(i), book: book, money: money, members: members)
                if i < list.count - 1 { TPDivider() }
            }
        }
    }
}

/// 一笔转账：谁给谁多少、状态，下面是能做的事和版本冲突。
private struct TransferRow: View {
    let transfer: LedgerTransfer
    let rowKey: String
    let book: Book
    let money: MoneyBook
    let members: [Member]
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let ledger = bookStore.ledger
        let x = transfer
        let row = TransferLogic.row(x, me: book.me, members: members, archived: book.archived)
        let name = { (id: String) in LedgerLogic.nameOf(id, me: book.me, members: members) }
        VStack(alignment: .leading, spacing: 8) {
            AdaptiveStack(alignment: .top) {
                AdaptiveStack(alignment: .firstTextBaseline, spacing: 4, verticalSpacing: 0) {
                    Text(Copy.ledger.settle.line(name(x.from), name(x.to))).tpFont(.body)
                    Text(MoneyFormat.format(x.amount, book: money)).tpFont(.body, .semibold, digits: true)
                }
                .foregroundStyle(.tp(.ink))
                .accessibilityElement(children: .combine)
                Spacer(minLength: 0)
                TransferLogic.status(x, me: book.me, members: members)
            }
            if let waiting = row.waiting {
                Text(waiting).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            if !row.hints.isEmpty || !row.actions.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(row.hints, id: \.self) { Text($0).tpFont(.label).foregroundStyle(.tp(.ink3)) }
                    FlowRow(spacing: 8) {
                        ForEach(row.actions, id: \.self) { action in
                            Button(action.title) { Task { await ledger.transfer(rowKey, action.write, env: env) } }
                                .buttonStyle(.tp(action.style == .accent ? .accent : .secondary))
                                .disabled(ledger.pendingKey == rowKey)
                        }
                    }
                }
            }
            if let conflict = ledger.transferConflict, conflict.key == rowKey {
                let t = Copy.ledger.settle.self
                ConflictNotice(by: name(conflict.theirs.to),
                               theirs: t.theirs(conflict.theirs.status == .confirmed ? t.confirmed : t.sent),
                               keepMineTitle: conflict.write.isCancel ? t.cancelAnyway : t.confirmAnyway,
                               useTheirs: { Task { await ledger.useTheirsTransfer() } },
                               keepMine: { Task { await ledger.useMineTransfer(env: env) } })
                    .disabled(ledger.pendingKey != nil)
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
    }
}
