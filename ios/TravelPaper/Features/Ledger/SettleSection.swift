import SwiftUI

/// 怎么结清（网页 SettleSection，产品设计 §6.4）：最少的几笔转账，再是已经标记的。付款人标「已转」，收款人确认收到，
/// 或者收款人直接点「已收到」；转给没人认领的名字时，付款人一标就算结清。谁能点什么在 `TransferLogic.row`。转账是服务端算的，这里不算。
struct SettleSection: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let settlement: Settlement
    let toRates: () -> Void
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.ledger.settle.self
        let all = settlement.transfers.compactMap(LedgerTransfer.init)
        let suggested = all.filter { $0.status == .suggested }
        let marked = all.filter { $0.status != .suggested }
        let settled = LedgerLogic.settled(server: settlement.settled, expenses: bookStore.ledger.expenses.value?.items)
        LedgerSection(title: t.heading, aside: settled ? t.settled : nil, identifier: "ledger.settle") {
            let missing = LedgerLogic.unconverted(bookStore.ledger.expenses.value?.items ?? [])
            if missing > 0 {
                FlowRow(spacing: 6) {
                    Text(Copy.ios.ledger.settleMissingRate(missing)).tpFont(.secondary).foregroundStyle(.tp(.attention))
                        .accessibilityIdentifier("ledger.settle.missingRate")
                    Button(Copy.ledger.summary.fixRates, action: toRates)
                        .tpFont(.secondary, .medium).foregroundStyle(.tp(.accent))
                        .buttonStyle(.inlineTapTarget)
                        .accessibilityIdentifier("ledger.settle.fixRates")
                }
            }
            // 点的那一行重读之后可能没有了，那时提示放在最上面。
            if let other = bookStore.ledger.otherReceipt, !suggested.contains(where: { $0.samePeople(other.asked) }) {
                OtherReceiptNotice(other: other, book: book, money: money, members: members)
            }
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
            if let other = ledger.otherReceipt, x.status == .suggested, x.samePeople(other.asked) {
                OtherReceiptNotice(other: other, book: book, money: money, members: members)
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

/// 点「已收到」时付款人那边等确认的是另一个金额：写出那笔多少，可以直接去确认它。
private struct OtherReceiptNotice: View {
    let other: LedgerStore.OtherReceipt
    let book: Book
    let money: MoneyBook
    let members: [Member]
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let ledger = bookStore.ledger
        let waiting = MoneyFormat.format(other.waiting.amount, book: money)
        let text = Copy.ios.ledger.otherAmount(LedgerLogic.nameOf(other.waiting.from, me: book.me, members: members),
                                               waiting, MoneyFormat.format(other.asked.amount, book: money))
        VStack(alignment: .leading, spacing: 8) {
            Text(text).tpFont(.secondary)
                .accessibilityIdentifier("ledger.otherReceipt")
            FlowRow(spacing: 8) {
                Button(Copy.ios.ledger.confirmOther(waiting)) { Task { await ledger.confirmOtherReceipt(env: env) } }
                    .buttonStyle(.tp(.secondary))
                Button(Copy.ios.ledger.otherLater) { ledger.otherReceipt = nil }
                    .buttonStyle(.tp(.secondary))
            }
            .disabled(ledger.pendingKey != nil)
        }
        .foregroundStyle(.tp(.attention))
        .padding(.vertical, 10)
        .padding(.horizontal, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .onAppear { UIAccessibility.post(notification: .announcement, argument: text) }
    }
}
