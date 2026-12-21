import SwiftUI

/// 一本护照的退税（网页 PassportGroup）：退税跟着护照走（产品设计 §6.8）。别人的个人花费服务端不给，这里也就没有。
struct PassportGroup: View {
    let group: TaxRefundOverview.GroupsPayloadPayload
    let book: Book
    let money: MoneyBook
    let members: [Member]
    /// 「已到账」先问到账了多少。
    let receive: (Expense) -> Void

    var body: some View {
        let t = Copy.taxRefunds.group.self
        let name = LedgerLogic.nameOf(group.passportMemberId, me: book.me, members: members)
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: t.heading(name),
                          aside: TaxRefundLogic.groupAside(estimated: group.estimated.value,
                                                           refunded: group.refunded.value, book: money))
            Card.list {
                let rows = group.expenses.filter { $0.taxRefund != nil }
                ForEach(Array(rows.enumerated()), id: \.element.id) { i, e in
                    RefundRow(expense: e, book: book, money: money, members: members, receive: receive)
                    if i < rows.count - 1 { TPDivider() }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 28)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("taxRefunds.group.\(group.passportMemberId)")
    }
}

/// 一笔退税：说明、店和日期、含税价和税率、退回方式；右边状态和预计退多少；提示；往前推一步的按钮；冲突。
private struct RefundRow: View {
    let expense: Expense
    let book: Book
    let money: MoneyBook
    let members: [Member]
    let receive: (Expense) -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        if let tr = expense.taxRefund {
            let row = Copy.taxRefunds.row.self
            let title = expense.description ?? row.noDescription
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .top, spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        Text(row.bought(tr.store, DateText.monthDay(tr.purchaseDate)))
                            .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        Text(row.taxIncluded(MoneyFormat.format(tr.taxIncluded.value, book: money),
                                             LIfPresent("ledger.sheet.taxRates.\(tr.taxRate.rawValue)") ?? tr.taxRate.rawValue))
                            .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                        if let method = tr.refundMethod {
                            Text(row.method(method)).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    status(tr)
                }
                .accessibilityElement(children: .combine)
                if !tr.hints.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        ForEach(Array(tr.hints.enumerated()), id: \.offset) { _, h in
                            Text(TaxRefundLogic.hintText(h, book: money))
                        }
                    }
                    .tpFont(.secondary).foregroundStyle(.tp(.attention))
                    .padding(8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.tp(.attentionFaint),
                                in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                }
                if !book.archived, TaxRefundLogic.canStep(tr.status) { steps(tr, title: title) }
                conflict
            }
            .padding(.vertical, 12)
            .padding(.horizontal, 16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .contain)
        }
    }

    private func status(_ tr: Components.Schemas.TaxRefund) -> some View {
        VStack(alignment: .trailing, spacing: 4) {
            StatusTag(text: Copy.taxRefunds.status[tr.status.rawValue], tone: TaxRefundLogic.tone(tr.status))
            Text(TaxRefundLogic.expectText(tr, book: money))
                .tpFont(.secondary, tr.status == .refunded && tr.refunded != nil ? .semibold : .regular, digits: true)
                .foregroundStyle(.tp(tr.status == .refunded && tr.refunded != nil ? .done : .ink))
                .multilineTextAlignment(.trailing)
            if expense.split.mode == .personal {
                StatusTag(text: Copy.taxRefunds.row.personal, tone: .neutral)
            }
        }
        // 右边一栏先按自己的宽度排（网页里这一栏不缩），左边的说明在剩下的宽度里换行。
        .layoutPriority(1)
    }

    /// 待出境确认时「海关已确认」，等退款时「已到账」，都可以「没退成」。
    private func steps(_ tr: Components.Schemas.TaxRefund, title: String) -> some View {
        let row = Copy.taxRefunds.row.self
        let ledger = bookStore.ledger
        let busy = ledger.pendingKey == expense.id
        return HStack(spacing: 8) {
            if tr.status == .pendingCustoms {
                Button(row.customs) {
                    Task { await ledger.refundStep(expense, .init(status: .customsConfirmed), env: env) }
                }
                .buttonStyle(.tp(.accent))
            } else {
                Button(row.received) { receive(expense) }.buttonStyle(.tp(.accent))
            }
            Button(row.failed) { Task { await ledger.refundStep(expense, .init(status: .failed), env: env) } }
                .buttonStyle(.tp(.secondary))
        }
        .disabled(busy)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(row.actionsFor(title))
    }

    @ViewBuilder private var conflict: some View {
        let ledger = bookStore.ledger
        if let c = ledger.refundConflict, c.expenseID == expense.id, let theirs = c.theirs.taxRefund {
            ConflictNotice(by: LedgerLogic.nameOf(c.theirs.updatedByMemberId, me: book.me, members: members),
                           theirs: Copy.taxRefunds.theirs(Copy.taxRefunds.status[theirs.status.rawValue]),
                           keepMineTitle: Copy.taxRefunds.anyway,
                           useTheirs: { Task { await ledger.useTheirsRefund() } },
                           keepMine: { Task { await ledger.useMineRefund(env: env) } })
                .disabled(ledger.pendingKey != nil)
        }
    }
}

/// 「已到账」：到账了多少（网页 ReceivedSheet）。有的店会扣手续费，按到账的数填；不会比含税价还多。
struct ReceivedSheet: View {
    let expense: Expense
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var text = ""
    @State private var error: String?
    @State private var started = false
    @FocusState private var focused: Bool

    var body: some View {
        let t = Copy.taxRefunds.received.self
        let busy = bookStore.ledger.pendingKey == expense.id
        SheetContainer(title: t.title) {
            TPField(label: t.field(TaxRefundLogic.receivedCurrency(expense)), error: error, hint: t.hint) {
                TextField("", text: $text)
                    .keyboardType(.decimalPad)
                    .focused($focused)
                    .accessibilityIdentifier("received.amount")
            }
        } footer: {
            SheetSubmit(title: t.save, busy: busy, identifier: "received.save") { Task { await submit() } }
        }
        .onAppear {
            if !started {
                started = true
                text = TaxRefundLogic.receivedDefault(expense)
            }
            focused = true
        }
    }

    private func submit() async {
        switch TaxRefundLogic.received(text, expense: expense) {
        case .failure(let e):
            error = e.message
            focused = true
        case .success(let amount):
            error = nil
            // 写完（成功、冲突、出错）都收起：冲突留在那一行上，错误在撤回提示里说（网页 useRefundActions）。
            await bookStore.ledger.refundStep(expense, .init(status: .refunded, refunded: amount), env: env)
            close()
        }
    }
}
