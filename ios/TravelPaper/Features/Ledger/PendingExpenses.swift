import SwiftUI

/// 还没同步（网页 features/outbox/PendingExpenses.tsx）：我在这本书里还存在手机上的账，在明细上面，每一笔标着
/// 待同步 / 正在同步 / 没记上 / 请核对。点一笔说为什么、能做什么。没有就什么也不画。
struct PendingExpenses: View {
    let book: Book
    let money: MoneyBook
    let members: [Member]
    @Environment(AppEnvironment.self) private var env
    @State private var open: QueuedExpense?

    var body: some View {
        let t = Copy.offlineMore.outbox.self
        let items = env.outbox.mine(in: book.id)
        if !items.isEmpty || OutboxTrouble.shows(env.outbox) {
            LedgerSection(title: t.heading, identifier: "ledger.pending") {
                OutboxTrouble()
                if !items.isEmpty {
                    Card.list {
                        ForEach(Array(items.enumerated()), id: \.element.key) { i, item in
                            row(item)
                            if i < items.count - 1 { TPDivider() }
                        }
                    }
                }
            }
            .sheet(item: $open) { item in
                PendingSheet(key: item.key, book: book, money: money) { open = nil }
            }
        }
    }

    private func row(_ item: QueuedExpense) -> some View {
        let t = Copy.offlineMore.outbox.self
        let what = Self.what(item.body)
        let state = Self.shown(item, sending: env.outbox.isSending(item.key))
        let payer = item.body.payers.first?.memberID
        return Button { open = item } label: {
            AdaptiveStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(what).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    Text(verbatim: "\(DateText.monthDay(item.body.date)) · "
                         + Copy.ledger.list.paidBy(payer.map { LedgerLogic.nameOf($0, me: book.me, members: members) } ?? ""))
                        .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    StatusTag(text: t.tag[state.rawValue], tone: state.tone)
                        .accessibilityIdentifier("ledger.pending.tag")
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                MoneyText(value: item.body.amount, book: money, weight: .semibold)
            }
            .padding(.vertical, 12)
            .padding(.horizontal, 16)
            .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityHint(t.open(what))
        .accessibilityIdentifier("ledger.pending.\(what)")
    }

    enum Shown: String {
        case waiting, sending, failed, check

        var tone: StatusTag.Tone {
            switch self {
            case .waiting, .check: .attention
            case .sending: .neutral
            case .failed: .removed
            }
        }
    }

    static func shown(_ item: QueuedExpense, sending: Bool) -> Shown {
        if sending { return .sending }
        return Shown(rawValue: item.state.rawValue) ?? .waiting
    }

    static func what(_ body: ExpenseFields) -> String {
        body.description ?? LIfPresent("ledger.categories.\(body.category)") ?? ""
    }

    /// 服务端为什么没收下，一句中文（记下的状态码和错误码，加上规则名）。
    static func reason(_ e: QueuedExpense.Failure?) -> String {
        guard let e else { return ErrorText.text(for: APIError(status: 0, code: .unknown, message: "")) }
        let details = e.rule.map { Data(#"{"rule":"\#($0)"}"#.utf8) }
        let code = APIErrorCode(rawValue: e.code) ?? .unknown
        return ErrorText.text(for: APIError(status: e.status, code: code, message: "", details: details))
    }
}

/// 手机上存的账出了什么事：读不出来（没有当成空的）、有几笔坏了（另存了一份）、空间不够写不进去。
private struct OutboxTrouble: View {
    @Environment(AppEnvironment.self) private var env

    static func shows(_ outbox: Outbox) -> Bool { outbox.unreadable || outbox.cannotWrite || outbox.showsBroken }

    var body: some View {
        let t = Copy.ios.outbox.self
        let outbox = env.outbox
        if Self.shows(outbox) {
            VStack(alignment: .leading, spacing: 8) {
                if outbox.unreadable { line(t.unreadable) }
                if outbox.cannotWrite { line(t.cannotWrite) }
                if outbox.showsBroken {
                    line(t.broken)
                    Button(t.brokenSeen) { outbox.acknowledgeBroken() }
                        .buttonStyle(.tp(.link))
                        .accessibilityIdentifier("ledger.pending.brokenSeen")
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("ledger.pending.trouble")
        }
    }

    private func line(_ text: String) -> some View {
        Text(text).tpFont(.secondary).foregroundStyle(.tp(.attention)).frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 点开没同步的一笔（网页 PendingSheet）：为什么还没同步，能做什么。
private struct PendingSheet: View {
    let key: String
    let book: Book
    let money: MoneyBook
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.offlineMore.outbox.self
        let outbox = env.outbox
        SheetContainer(title: t.sheetTitle) {
            if let item = outbox.items.first(where: { $0.key == key }) {
                Text(Copy.ledger.sheet.saved.line(MoneyFormat.format(item.body.amount, book: money),
                                                  PendingExpenses.what(item.body)))
                    .tpFont(.body, .semibold, digits: true).foregroundStyle(.tp(.ink))
                Text(text(item)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                    .accessibilityIdentifier("pending.body")
                FlowRow(spacing: 8) { actions(item) }
            }
        }
        .presentationDetents([.medium])
        .onChange(of: outbox.items.contains { $0.key == key }) { _, still in if !still { close() } }
    }

    private func text(_ item: QueuedExpense) -> String {
        let t = Copy.offlineMore.outbox.self
        switch item.state {
        case .failed where item.created != nil: return t.receiptFailed(PendingExpenses.reason(item.error))
        case .failed: return t.failedBody(PendingExpenses.reason(item.error))
        case .check: return item.removed == true ? Copy.ios.outbox.removed : t.checkBody
        case .waiting: return t.waitingBody
        }
    }

    @ViewBuilder private func actions(_ item: QueuedExpense) -> some View {
        let t = Copy.offlineMore.outbox.self
        let outbox = env.outbox
        let sending = outbox.isSending(item.key)
        let discard = Button(t.discard) { if outbox.discard(item.key) { close() } }
            .buttonStyle(.tp(.secondary))
            .foregroundStyle(.tp(.removed))
            .disabled(sending)
            .accessibilityIdentifier("pending.discard")
        switch item.state {
        case .failed where item.created != nil:
            Button(t.discardReceipt) { outbox.dropReceipt(item.key); close() }.buttonStyle(.tp(.secondary))
        case .failed:
            Button(t.edit) {
                close()
                // 等这个面板收起再开记一笔（两个面板挨着开时系统会丢掉第二个）。
                let ledger = bookStore.ledger
                Task {
                    try? await Task.sleep(for: .milliseconds(450))
                    ledger.presentQueued(item)
                }
            }
            .buttonStyle(.tp(.primary))
            discard
        case .check:
            Button(item.removed == true ? Copy.ios.outbox.recordAgain : t.sendAnyway) { outbox.retry(item.key); close() }
                .buttonStyle(.tp(.secondary))
                .accessibilityIdentifier("pending.sendAnyway")
            discard
        case .waiting:
            Button(Copy.offlineMore.status.syncNow) {
                close()
                Task { await outbox.run(force: true) }
            }
            .buttonStyle(.tp(.primary))
            .disabled(sending)
            .accessibilityIdentifier("pending.syncNow")
            discard
        }
        Button(t.close, action: close).buttonStyle(.tp(.link))
    }
}

/// 我的余额下面，还有账在发件箱里时（网页 PendingBalanceNote）：服务端的数还没算上它们。说有几笔，
/// 再说（在手机上照同样的规则算的、标成估算）算上它们之后我大概在哪。
struct PendingBalanceNote: View {
    let book: Book
    let money: MoneyBook
    let summary: BalanceSummary
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        // 已经记上、只剩小票的，上面的数算过了。
        let items = env.outbox.mine(in: book.id).filter { $0.created == nil }
        if !items.isEmpty {
            let t = Copy.offlineMore.outbox.self
            let line = [t.summaryNote(items.count), estimate(items).map(t.summaryEstimate)].compactMap { $0 }
                .joined(separator: " ")
            Text(line).tpFont(.secondary, digits: true).foregroundStyle(.tp(.attention))
                .accessibilityIdentifier("ledger.pendingNote")
        }
    }

    /// 「你还欠大家 CN¥…」去掉句号；算不出来（缺汇率、同行人还没读到）或者不动余额时为 nil。
    private func estimate(_ items: [QueuedExpense]) -> String? {
        // 拒收的改好之前不算；已经记上、只剩小票的服务端已经算了。
        let counted = items.filter { $0.state != .failed && $0.created == nil }
        let ledger = bookStore.ledger
        guard !counted.isEmpty, let members = ledger.members.value?.items, let rates = ledger.rates.value?.rates,
              let change = LedgerMath.pendingNetChange(counted.map(\.body), me: book.me, members: members,
                                                       settle: book.settleCurrency, rates: rates),
              change != 0 else { return nil }
        let net = summary.myNet.amount + change
        let s = Copy.ledger.summary.self
        let abs = MoneyFormat.format(MoneyValue(amount: Swift.abs(net), currency: book.settleCurrency), book: money)
        let where_ = net == 0 ? s.even : net > 0 ? s.othersOweMe(abs) : s.iOwe(abs)
        return where_.hasSuffix("。") ? String(where_.dropLast()) : where_
    }
}
