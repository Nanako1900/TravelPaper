import SwiftUI

/// 加一项预订（网页 AddBookingSheet，产品设计 §5.2）：不挂在日程项上的一件事，例如办电话卡。要订什么、最晚哪天订、备注。
/// 加上后收起并「已加上 · 撤回」；没加上（包括没网）写在按钮上面，填的不丢。
struct AddBookingSheet: View {
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var values = BookingForm.AddValues()
    @State private var errors: [BookingForm.Field: String] = [:]
    @State private var submitted = false
    @State private var busy = false
    @State private var failure: String?
    /// 幂等键：没加上、什么都没改再点「加上」时用同一个（服务端其实收到了的话不会多出一项）；改了就换一个。
    @State private var key = APIClient.idempotencyKey()

    var body: some View {
        let f = Copy.bookings.form.self
        SheetContainer(title: f.addTitle) {
            TPField(label: f.title, error: errors[.title]) {
                TextField("", text: $values.title).submitLabel(.done).accessibilityIdentifier("booking.title")
            }
            OptionalDateField(label: f.due, date: $values.dueDate, fallback: bookStore.book?.startDate,
                              identifier: "booking.due")
            NoteField(label: f.note, text: $values.note, error: errors[.note], lines: 2, identifier: "booking.note")
        } footer: {
            EditorFooter(error: failure) {
                Button { Task { await submit() } } label: {
                    HStack(spacing: 6) {
                        if busy { ProgressView().tint(.tp(.white)) }
                        Text(f.add)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .accessibilityIdentifier("booking.submit")
            }
        }
        .presentationDetents([.large])
        .interactiveDismissDisabled(busy)
        .onChange(of: values) {
            key = APIClient.idempotencyKey()
            if submitted { errors = BookingForm.validate(values) }
        }
    }

    private func submit() async {
        // 连点两下：第二下不发（按钮要等下一帧才变灰）。
        guard !busy else { return }
        submitted = true
        errors = BookingForm.validate(values)
        guard errors.isEmpty else {
            Haptics.warning()
            if let first = errors[.title] ?? errors[.note] { UIAccessibility.post(notification: .announcement, argument: first) }
            return
        }
        busy = true
        failure = nil
        let why = await bookStore.bookings.create(BookingForm.addBody(values), key: key, env: env,
                                                  overview: bookStore.overview)
        busy = false
        if let why { turn.tell(why, env: env) { failure = $0 } } else { close() }
    }
}

/// 改一项预订（网页 EditBookingSheet，reference/editing/booking-editor--default）：每一个字段都能改；已订的还有实付和
/// 确认号；下面是这一项的附件（凭证），再下面是其他操作（放弃认领、不用了 / 改回待订、删除）。都能撤回。
/// 写好了（或者撞上别人刚改过，冲突在清单那一行上让人选）就收起；没写成写在按钮上面，填的不丢。
struct EditBookingSheet: View {
    let bookingID: String
    /// 写之前把这一行钉在预订清单里原来的那一组。
    let pin: (Booking) -> Void
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    /// 打开时看到的这一项（版本也是它的）。
    @State private var base: Booking?
    @State private var values = BookingForm.EditValues()
    @State private var errors: [BookingForm.Field: String] = [:]
    @State private var submitted = false
    @State private var failure: String?

    var body: some View {
        let f = Copy.bookings.form.self
        let busy = base.map { bookStore.bookings.pending[$0.id] != nil } ?? false
        SheetContainer(title: f.editTitle) {
            if let base {
                fields(base)
                section {
                    AttachmentsSection(target: .init(_type: .booking, id: base.id), ids: base.attachmentIds ?? [])
                }
                section {
                    otherActions(base, busy: busy)
                }
            }
        } footer: {
            EditorFooter(error: failure) {
                Button { Task { await save() } } label: {
                    HStack(spacing: 6) {
                        if busy && bookStore.bookings.pending[bookingID] == .edit { ProgressView().tint(.tp(.white)) }
                        Text(f.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .accessibilityIdentifier("booking.save")
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(busy)
        .onChange(of: values) { if submitted { errors = BookingForm.validate(values) } }
        .onAppear(perform: start)
    }

    @ViewBuilder private func fields(_ base: Booking) -> some View {
        let f = Copy.bookings.form.self
        TPField(label: f.title, error: errors[.title]) {
            TextField("", text: $values.title).submitLabel(.done).accessibilityIdentifier("booking.title")
        }
        TPSelect(label: f.assignee, options: assignees, selection: $values.assignee, identifier: "booking.assignee")
        OptionalDateField(label: f.due, date: $values.dueDate, fallback: bookStore.book?.startDate,
                          identifier: "booking.due")
        OptionalDateField(label: f.freeCancel, date: $values.freeCancelUntil, fallback: bookStore.book?.startDate,
                          identifier: "booking.freeCancel")
        if base.status == .booked {
            HStack(alignment: .top, spacing: 8) {
                TPField(label: f.paid, error: errors[.amount]) {
                    TextField("", text: $values.amount).keyboardType(.decimalPad).accessibilityIdentifier("booking.amount")
                }
                .frame(maxWidth: .infinity)
                TPSelect(label: f.currency, options: currencies(base).map { ($0, $0) }, selection: $values.currency,
                         identifier: "booking.currency")
                    .frame(width: 112)
            }
            TPField(label: f.confirmationNo, error: errors[.confirmationNo]) {
                TextField("", text: $values.confirmationNo)
                    .textInputAutocapitalization(.characters).autocorrectionDisabled()
                    .accessibilityIdentifier("booking.confirmation")
            }
        }
        NoteField(label: f.note, text: $values.note, error: errors[.note], lines: 2, identifier: "booking.note")
    }

    /// 上面一条分隔线、16 的空白隔开的一块（网页 mt-5 border-t pt-4）。
    private func section<C: View>(@ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            TPDivider()
            content().padding(.top, 16)
        }
        .padding(.top, 4)
    }

    private func otherActions(_ base: Booking, busy: Bool) -> some View {
        let a = Copy.bookings.actions.self
        return AdaptiveStack(spacing: 8) {
            ForEach(BookingForm.otherWrites(base, me: bookStore.book?.me ?? ""), id: \.kind) { write in
                Button { Task { await run(write) } } label: {
                    HStack(spacing: 6) {
                        if bookStore.bookings.pending[base.id] == write.kind { ProgressView() }
                        Text(LIfPresent("bookings.actions.\(Self.actionKey(write.kind))") ?? a.delete)
                    }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(busy)
                .accessibilityIdentifier("booking.\(write.kind.rawValue)")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.bookings.form.otherActions)
    }

    /// 「放弃认领」「不用了」「改回待订」「删除」的文案键（`bookings.actions.*`）。
    static func actionKey(_ kind: BookingsStore.Kind) -> String {
        kind == .markBooked ? "markBooked" : kind.rawValue
    }

    /// 谁负责：还没人认领，或者书里的一个人（我写「名字（你）」）。
    private var assignees: [(value: String, title: String)] {
        let f = Copy.bookings.form.self
        let me = bookStore.book?.me
        let active = bookStore.members.filter { $0.status == .active }.sorted { $0.order < $1.order }
        return [("", f.nobody)] + active.map { ($0.id, $0.id == me ? f.youSuffix($0.name) : $0.name) }
    }

    private func currencies(_ base: Booking) -> [String] {
        guard let book = bookStore.book else { return [] }
        var out: [String] = []
        for c in [base.paid?.currency, book.localCurrency, book.settleCurrency].compactMap({ $0 }) where !out.contains(c) {
            out.append(c)
        }
        return out
    }

    private func start() {
        guard base == nil else { return }
        guard let b = bookStore.bookings.list.value?.items.first(where: { $0.id == bookingID }),
              let book = bookStore.book else { close(); return }
        base = b
        values = BookingForm.editDefaults(b, currency: book.localCurrency)
    }

    private func save() async {
        guard let base else { return }
        submitted = true
        errors = BookingForm.validate(values)
        guard errors.isEmpty else {
            Haptics.warning()
            if let first = [BookingForm.Field.title, .amount, .confirmationNo, .note].compactMap({ errors[$0] }).first {
                UIAccessibility.post(notification: .announcement, argument: first)
            }
            return
        }
        let patch = BookingForm.editPatch(base, values)
        if patch.isEmpty { close(); return }
        await run(.edit(patch))
    }

    private func run(_ write: BookingsStore.Write) async {
        guard let base else { return }
        failure = nil
        pin(base)
        switch await bookStore.bookings.run(base, write, env: env, overview: bookStore.overview, quiet: true) {
        case .saved, .removed: close()
        case .conflict:
            // 冲突在清单那一行上；面板已经关掉的另说一句，那一行可能被后来的面板盖着。
            if !turn.isOpen { env.toasts.show(Copy.errorCopy.conflictLate) }
            close()
        case .failed(let text): turn.tell(text, env: env) { failure = $0 }
        case .busy: break
        }
    }
}
