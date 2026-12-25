import SwiftUI

/// 汇率（网页 RatesSection，产品设计 §6.3）：每种外币一个约定的汇率，谁都可以改；账里用到了还没约定的单独标出来。
struct RatesSection: View {
    let book: Book
    let members: [Member]
    let table: RateTable
    @State private var editing: RateTarget?

    struct RateTarget: Identifiable {
        let currency: String
        let current: Rate?
        var id: String { currency }
    }

    var body: some View {
        let t = Copy.ledger.rates.self
        let settle = table.settleCurrency
        LedgerSection(title: t.heading, identifier: "ledger.rates") {
            Text(t.intro(settle)).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            if table.rates.isEmpty && table.missing.isEmpty {
                Text(t.none).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            } else {
                Card.list {
                    ForEach(Array(table.rates.enumerated()), id: \.element.currency) { i, r in
                        rateRow(r, settle: settle)
                        if i < table.rates.count - 1 || !table.missing.isEmpty { TPDivider() }
                    }
                    ForEach(Array(table.missing.enumerated()), id: \.element) { i, c in
                        missingRow(c)
                        if i < table.missing.count - 1 { TPDivider() }
                    }
                }
            }
        }
        .turnSheet(item: $editing) { target, turn in
            RateSheet(book: book, members: members, currency: target.currency, current: target.current, close: turn.close)
                .presentationDetents([.medium, .large])
        }
    }

    private func rateRow(_ r: Rate, settle: String) -> some View {
        let t = Copy.ledger.rates.self
        return AdaptiveStack {
            VStack(alignment: .leading, spacing: 0) {
                Text(t.line(r.currency, r.rate, settle)).tpFont(.body, .semibold, digits: true).foregroundStyle(.tp(.ink))
                Text(t.by(LedgerLogic.nameOf(r.updatedByMemberId, me: book.me, members: members),
                          DateText.timestamp(r.updatedAt, timeZone: book.timezone)))
                    .tpFont(.label).foregroundStyle(.tp(.ink3))
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            if !book.archived {
                Button(t.editShort) { editing = RateTarget(currency: r.currency, current: r) }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityLabel(t.edit(r.currency))
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
    }

    private func missingRow(_ currency: String) -> some View {
        let t = Copy.ledger.rates.self
        return VStack(alignment: .leading, spacing: 8) {
            Text(t.missing(currency)).tpFont(.secondary).foregroundStyle(.tp(.attention))
            if !book.archived {
                Button(t.add(currency)) { editing = RateTarget(currency: currency, current: nil) }
                    .buttonStyle(.tp(.secondary))
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint))
    }
}

/// 约定或者改一种外币的汇率（网页 RateSheet）：已有的带 If-Match；同时有人改了，显示对方的，让人选。
struct RateSheet: View {
    let book: Book
    let members: [Member]
    let currency: String
    let current: Rate?
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var text = ""
    @State private var base: Rate?
    @State private var theirs: Rate?
    @State private var invalid = false
    @State private var failure: String?
    @State private var busy = false
    @FocusState private var focused: Bool

    var body: some View {
        let t = Copy.ledger.rates.self
        SheetContainer(title: t.sheetTitle(currency)) {
            if let theirs {
                ConflictNotice(by: LedgerLogic.nameOf(theirs.updatedByMemberId, me: book.me, members: members),
                               theirs: t.line(currency, theirs.rate, book.settleCurrency),
                               useTheirs: useTheirs, keepMine: { Task { await send(on: theirs) } })
                    .disabled(busy)
            }
            if let failure {
                Text(failure).tpFont(.secondary).foregroundStyle(.tp(.payable))
                    .accessibilityIdentifier("rate.error")
            }
            TPField(label: t.field(currency, book.settleCurrency), error: invalid ? t.invalid : nil, hint: t.hint) {
                TextField("", text: $text)
                    .keyboardType(.decimalPad)
                    .focused($focused)
                    .accessibilityIdentifier("rate.field")
            }
        } footer: {
            SheetSubmit(title: t.save, busy: busy, identifier: "rate.save") {
                Task { await submit() }
            }
        }
        .onAppear {
            if base == nil {
                base = current
                text = current?.rate ?? ""
            }
            focused = true
        }
    }

    private func submit() async {
        let value = MoneyFormat.typed(text).trimmingCharacters(in: .whitespaces)
        guard LedgerLogic.isValidRate(value) else {
            invalid = true
            focused = true
            return
        }
        invalid = false
        await send(on: base)
    }

    private func send(on rate: Rate?) async {
        busy = true
        defer { busy = false }
        failure = nil
        theirs = nil
        let value = MoneyFormat.typed(text).trimmingCharacters(in: .whitespaces)
        switch await bookStore.ledger.setRate(currency, rate: value, current: rate, env: env) {
        case .saved: close()
        case .conflict(let now): if turn.isOpen { theirs = now } else { env.toasts.show(Copy.errorCopy.conflictLate) }
        case .failed(let message): turn.tell(message, env: env) { failure = $0 }
        }
    }

    /// 「用对方的」：输入框换成对方的数，之后在对方的版本上改。
    private func useTheirs() {
        guard let theirs else { return }
        base = theirs
        text = theirs.rate
        self.theirs = nil
    }
}

/// 面板底下的主要按钮：上面一条分隔线，整宽，写的时候转圈。
struct SheetSubmit: View {
    let title: String
    let busy: Bool
    var identifier: String?
    let action: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            TPDivider()
            Button(action: action) {
                Text(title).opacity(busy ? 0 : 1)
                    .overlay { if busy { ProgressView().controlSize(.small).tint(.white) } }
            }
            .buttonStyle(.tp(.primary, fullWidth: true))
            .disabled(busy)
            .padding(.horizontal, TPSpace.page)
            .padding(.vertical, 12)
            .accessibilityIdentifier(identifier ?? "")
        }
        .background(Color.tp(.surface))
    }
}
