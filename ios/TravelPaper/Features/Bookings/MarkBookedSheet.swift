import SwiftUI

/// 「标为已订」（网页 MarkBookedSheet + PaidFields）：实付金额、币种、确认号都可以先不填；打开「记到账本」时
/// 服务端按实付金额同时记一笔（同一组改动），收起之后打开那一笔的记账面板核对分摊。写完（成功或者冲突，
/// 冲突在那一行上让人选）就收起；其他错误留在面板里说。
struct MarkBookedSheet: View {
    let booking: Booking
    /// 写之前把这一行钉在预订清单里原来的那一组。
    let pin: (Booking) -> Void
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var form: BookingsLogic.MarkForm?
    @State private var error: BookingsLogic.MarkError?
    @State private var failure: String?
    @FocusState private var focus: BookingsLogic.MarkForm.Field?

    var body: some View {
        let f = Copy.bookings.form.self
        let currencies = currencies
        let busy = bookStore.bookings.pending[booking.id] != nil
        SheetContainer(title: f.markTitle(booking.title)) {
            Text(f.markHint).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            HStack(alignment: .top, spacing: 8) {
                TPField(label: f.paid, error: error?.field == .amount ? error?.message : nil) {
                    TextField("", text: binding(\.amount))
                        .keyboardType(.decimalPad)
                        .focused($focus, equals: .amount)
                        .accessibilityIdentifier("mark.amount")
                }
                .frame(maxWidth: .infinity)
                TPField(label: f.currency) {
                    Picker(f.currency, selection: binding(\.currency)) {
                        ForEach(currencies, id: \.self) { Text($0).tag($0) }
                    }
                    .pickerStyle(.menu)
                    .labelsHidden()
                    .tint(.tp(.ink))
                }
                .frame(width: 112)
            }
            TPField(label: f.confirmationNo, error: error?.field == .confirmationNo ? error?.message : nil) {
                TextField("", text: binding(\.confirmationNo))
                    .textInputAutocapitalization(.characters)
                    .autocorrectionDisabled()
                    .focused($focus, equals: .confirmationNo)
            }
            TPSwitch(title: Copy.ledger.entry.fromBooking, hint: Copy.ledger.entry.fromBookingHint,
                     isOn: binding(\.recordExpense))
            if let failure {
                Text(failure).tpFont(.secondary).foregroundStyle(.tp(.payable))
                    .accessibilityIdentifier("mark.error")
            }
        } footer: {
            VStack(spacing: 0) {
                TPDivider()
                Button {
                    Task { await submit() }
                } label: {
                    Text(f.markSubmit).opacity(busy ? 0 : 1)
                        .overlay { if busy { ProgressView().controlSize(.small).tint(.white) } }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .padding(.horizontal, TPSpace.page)
                .padding(.vertical, 12)
                .accessibilityIdentifier("mark.submit")
            }
            .background(Color.tp(.surface))
        }
        .onAppear { if form == nil { form = BookingsLogic.MarkForm(currency: currencies.first ?? "") } }
    }

    /// 这本书的当地币种和结算币种（相同时只有一个）。
    private var currencies: [String] {
        guard let book = bookStore.book else { return [] }
        return book.localCurrency == book.settleCurrency ? [book.localCurrency] : [book.localCurrency, book.settleCurrency]
    }

    private func binding<T>(_ path: WritableKeyPath<BookingsLogic.MarkForm, T>) -> Binding<T> {
        Binding(
            get: { (form ?? BookingsLogic.MarkForm(currency: currencies.first ?? ""))[keyPath: path] },
            set: { value in
                var next = form ?? BookingsLogic.MarkForm(currency: currencies.first ?? "")
                next[keyPath: path] = value
                form = next
            }
        )
    }

    /// 记到账本的那一笔按默认值记的（我付的、大家平分）：打开记一笔面板让人核对分摊（网页 BookingsPage 的 markBooked）。
    /// 等这个面板收起来再开。
    private func openRecorded(_ id: String) {
        let ledger = bookStore.ledger
        Task {
            try? await Task.sleep(for: .milliseconds(450))
            do {
                ledger.presentEdit(try await ledger.fetchExpense(id))
            } catch {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
        }
    }

    private func submit() async {
        guard let form else { return }
        failure = nil
        switch form.validate() {
        case .failure(let e):
            error = e
            focus = e.field
        case .success(let body):
            error = nil
            let store = bookStore.bookings
            pin(booking)
            let outcome = await store.run(booking, .markBooked(body), env: env, overview: bookStore.overview,
                                          message: body.recordExpense == true ? Copy.ledger.entry.recorded : nil)
            switch outcome {
            case .saved(let saved):
                // 关掉以后才存好的不再弹出记账面板：后来可能正开着别的，提示里已经说了记到了账本。
                let open = turn.isOpen
                close()
                if open, body.recordExpense == true, let id = saved.expenseId { openRecorded(id) }
            case .conflict:
                if !turn.isOpen { env.toasts.show(Copy.errorCopy.conflictLate) }
                close()
            case .removed: close()
            case .failed(let text): failure = text
            case .busy: break
            }
        }
    }
}
