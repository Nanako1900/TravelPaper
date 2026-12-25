import SwiftUI

/// 记一笔 / 改这笔账（网页 features/ledger/sheet/ExpenseSheet.tsx，产品设计 §6.1，reference/ledger/ledger--add-expense）：
/// 为单手、在柜台前、几秒钟记完而做。金额最大、一打开就有焦点（数字键盘）；我付的、大家平分、今天、上一次的类别
/// 都不用点；其余收在「更多」里。账本、退税、日程项、预订用的是同一个面板（`BookShell` 在各个标签之上打开它）。
struct ExpenseSheet: View {
    let request: ExpenseSheetRequest
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var model: ExpenseSheetModel?
    @State private var turn = 0

    var body: some View {
        Group {
            if let model {
                ExpenseSheetBody(model: model) { bookStore.ledger.closeExpenseSheet(turn) }
            } else {
                SheetContainer(title: Copy.ledger.sheet.addTitle) { EmptyView() }
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .onAppear {
            guard model == nil, let overview = bookStore.overview.value else { return }
            let book = overview.book, ledger = bookStore.ledger, turn = ledger.expenseSheetTurn
            self.turn = turn
            let model = ExpenseSheetModel(request: request, book: book, members: bookStore.ledger.named(overview.members),
                                      today: DateText.today(in: book.timezone, now: env.clock.now()),
                                      seen: ledger.listedExpenses)
            model.isOpen = { ledger.expenseSheetTurn == turn }
            self.model = model
        }
    }
}

private struct ExpenseSheetBody: View {
    @Bindable var model: ExpenseSheetModel
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @FocusState private var amountFocused: Bool

    var body: some View {
        let money = MoneyBook(localCurrency: model.book.localCurrency, settleCurrency: model.book.settleCurrency)
        SheetContainer(title: model.title) {
            if let saved = model.saved {
                SavedView(model: model, saved: saved, money: money)
            } else if let queued = model.queued {
                QueuedView(model: model, queued: queued, money: money)
            } else {
                form(money)
            }
        } footer: {
            if !model.readOnly { footer }
        }
        .interactiveDismissDisabled(model.busy)
        .task {
            // 新的一笔一打开就把焦点放在金额上（数字键盘）。
            if model.creating && !model.readOnly { amountFocused = true }
        }
        .onChange(of: model.focusAmount) { amountFocused = true }
    }

    @ViewBuilder private func form(_ money: MoneyBook) -> some View {
        let ledger = bookStore.ledger
        if model.readOnly {
            Text(Copy.ledger.sheet.readOnly).tpFont(.secondary).foregroundStyle(.tp(.ink3))
        }
        if let a = model.fromAttachment {
            // 从待整理记：那张图在最上面（网页 fromAttachment）。
            RemoteImage(path: a.urls.content, contentMode: .fit)
                .frame(height: 192)
                .frame(maxWidth: .infinity)
                .background(Color.tp(.muted))
                .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .accessibilityLabel(a.filename)
        }
        if let c = model.conflict {
            ConflictNotice(
                by: LedgerLogic.nameOf(c.theirs.updatedByMemberId, me: model.book.me, members: model.members),
                theirs: Copy.ledger.sheet.theirs(MoneyFormat.format(c.theirs.amount.value, book: money),
                                                 LedgerLogic.title(c.theirs)),
                keepMineTitle: c.kind == .delete ? Copy.ledger.sheet.deleteAnyway : Copy.errorCopy.useMine,
                useTheirs: { model.useTheirs() },
                keepMine: { Task { await model.useMine(ledger: ledger, env: env, close: close) } })
        }
        if model.noChange {
            Text(Copy.ledger.sheet.noChange).tpFont(.secondary).foregroundStyle(.tp(.ink2))
        }
        Group {
            AmountField(model: model, money: money, rates: ledger.rates.value?.rates, focused: $amountFocused)
            PayerRow(model: model)
            SharersRow(model: model, money: money)
            CategoryChips(model: model)
            DescriptionRow(model: model)
            MoreSection(model: model, money: money)
        }
        .disabled(model.readOnly)
        if let expense = model.expense {
            // 这笔账的小票（网页 ExpenseSheet 里的 Attachments）：看、加、删。
            AttachmentsSection(target: .init(_type: .expense, id: expense.id), ids: expense.attachmentIds,
                               readOnly: model.readOnly, personal: expense.split.mode == .personal)
        }
    }

    private var footer: some View {
        let t = Copy.ledger.sheet.self
        let ledger = bookStore.ledger
        let busy = model.busy || model.upload == .uploading
        return VStack(spacing: 8) {
            if model.done {
                HStack(spacing: 8) {
                    Button(t.saved.again) { model.again() }
                        .buttonStyle(.tp(.primary, fullWidth: true))
                        .accessibilityIdentifier("expense.again")
                    Button(t.saved.done) { model.finish(ledger: ledger, env: env, close: close) }
                        .buttonStyle(.tp(.secondary))
                        .accessibilityIdentifier("expense.done")
                }
            } else {
                if let text = model.error ?? (model.invalid ? t.quick.fixErrors : nil) {
                    Text(text).tpFont(.secondary).foregroundStyle(.tp(.payable))
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .accessibilityIdentifier("expense.error")
                }
                HStack(spacing: 8) {
                    Button {
                        Task { await model.submit(ledger: ledger, env: env, close: close) }
                    } label: {
                        Text(busy ? (model.creating ? t.adding : t.saving) : (model.creating ? t.add : t.save))
                    }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .disabled(busy)
                    .accessibilityIdentifier("expense.submit")
                    if !model.creating {
                        Button(t.delete) { Task { await model.delete(ledger: ledger, env: env, close: close) } }
                            .buttonStyle(.tp(.secondary))
                            .foregroundStyle(.tp(.removed))
                            .disabled(busy)
                            .accessibilityIdentifier("expense.delete")
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity)
        .background(Color.tp(.surface))
        .overlay(alignment: .top) { TPDivider() }
    }
}

/// 记下之后（网页 SavedView）：记了什么、撤回、小票怎么样了。下面是「再记一笔」和「完成」。
private struct SavedView: View {
    let model: ExpenseSheetModel
    let saved: ExpenseSheetModel.Saved
    let money: MoneyBook
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.ledger.sheet.saved.self
        let ledger = bookStore.ledger
        DoneCard(icon: "checkmark", tint: .done, background: .doneSoft, title: t.title, titleColor: .done,
                 line: t.line(MoneyFormat.format(saved.expense.amount.value, book: money), LedgerLogic.title(saved.expense))) {
            switch model.upload {
            case .uploading: Text(t.receiptUploading).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            case .done: Text(t.receiptDone).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            case .failed(let why):
                Text(t.receiptFailed(why)).tpFont(.secondary).foregroundStyle(.tp(.payable))
                Button(t.receiptRetry) { Task { await model.retryReceipt(ledger: ledger, env: env) } }
                    .buttonStyle(.tp(.link))
            case .none: EmptyView()
            }
            Button(t.undo) { Task { await model.undo(ledger: ledger, env: env) } }
                .buttonStyle(.tp(.link))
                .disabled(model.upload == .uploading)
                .accessibilityIdentifier("expense.undo")
        }
        .accessibilityIdentifier("expense.saved")
    }
}

/// 存进发件箱之后（网页 QueuedView）：账安全地存在手机上，会自己发出去。
private struct QueuedView: View {
    let model: ExpenseSheetModel
    let queued: ExpenseSheetModel.Queued
    let money: MoneyBook
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.offlineMore.outbox.self
        let what = queued.body.description ?? Copy.ledger.categories[queued.body.category]
        DoneCard(icon: "arrow.up", tint: .attention, background: .attentionFaint, title: t.queuedTitle, titleColor: .ink,
                 line: Copy.ledger.sheet.saved.line(MoneyFormat.format(queued.body.amount, book: money), what)) {
            Text(t.queuedBody).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            if let r = queued.receipt {
                if queued.receiptKept {
                    Text(t.receiptQueued).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                } else {
                    Text(Outbox.receiptFits(r) ? Copy.ios.outbox.receiptNotKept : t.receiptTooBig).tpFont(.secondary).foregroundStyle(.tp(.payable))
                }
            }
            Button(t.undo) { Task { await model.undoQueued(ledger: bookStore.ledger, env: env) } }
                .buttonStyle(.tp(.link))
                .accessibilityIdentifier("expense.undoQueued")
        }
        .accessibilityIdentifier("expense.queued")
    }
}

/// 「已记下」「已记下 · 待同步」的卡片：圆圈里一个记号、标题、记了什么，下面是各自的说明和按钮。
private struct DoneCard<Extra: View>: View {
    let icon: String
    let tint: TPColor
    let background: TPColor
    let title: String
    let titleColor: TPColor
    let line: String
    @ViewBuilder var extra: Extra

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Image(systemName: icon).font(.system(size: 12, weight: .bold)).foregroundStyle(.tp(.white))
                    .frame(width: 24, height: 24).background(Circle().fill(Color.tp(tint)))
                    .accessibilityHidden(true)
                Text(title).tpFont(.section, .bold).foregroundStyle(.tp(titleColor))
            }
            .accessibilityElement(children: .combine)
            Text(line).tpFont(.body, digits: true).foregroundStyle(.tp(.ink))
            extra
        }
        .padding(TPSpace.card)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(background), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .accessibilityElement(children: .contain)
    }
}
