import Foundation

/// 加一项预订、改一项预订的表单（网页 pages/bookings/forms.ts 的 addSchema、editSchema、editDefaults、editPatch）。
/// 纯函数，有单元测试。校验一次说出全部问题（中文）；改的时候只发改了的字段（合并补丁，空着的写 null 清掉），
/// 这样「还是用我的」只把这几处再写一遍。
enum BookingForm {
    enum Field: Hashable, Sendable { case title, note, amount, confirmationNo }

    struct AddValues: Equatable, Sendable {
        var title = ""
        /// `YYYY-MM-DD`，空着是没有截止。
        var dueDate = ""
        var note = ""
    }

    struct EditValues: Equatable, Sendable {
        var title = ""
        /// 谁负责：成员的标识，空着是还没人认领。
        var assignee = ""
        var dueDate = ""
        var freeCancelUntil = ""
        var note = ""
        var amount = ""
        var currency = ""
        var confirmationNo = ""
    }

    // MARK: - 校验

    static func validate(_ v: AddValues) -> [Field: String] {
        var out: [Field: String] = [:]
        if let e = titleError(v.title) { out[.title] = e }
        if let e = noteError(v.note) { out[.note] = e }
        return out
    }

    static func validate(_ v: EditValues) -> [Field: String] {
        var out: [Field: String] = [:]
        if let e = titleError(v.title) { out[.title] = e }
        if let e = noteError(v.note) { out[.note] = e }
        let amount = trim(v.amount)
        if !amount.isEmpty, MoneyFormat.parse(amount, currency: v.currency) == nil {
            out[.amount] = BookingsCopy.amountInvalid(v.currency)
        }
        if trim(v.confirmationNo).count > 60 { out[.confirmationNo] = Copy.bookings.form.confirmationTooLong }
        return out
    }

    private static func titleError(_ title: String) -> String? {
        let t = trim(title)
        if t.isEmpty { return Copy.bookings.form.titleRequired }
        if t.count > 100 { return Copy.bookings.form.titleTooLong }
        return nil
    }

    private static func noteError(_ note: String) -> String? {
        trim(note).count > 500 ? Copy.bookings.form.noteTooLong : nil
    }

    static func trim(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }

    // MARK: - 变成请求

    /// `POST /bookings` 的请求体：不挂在日程项上的一件事（例如办电话卡）。
    static func addBody(_ v: AddValues) -> Components.Schemas.NewBooking {
        let note = trim(v.note)
        return .init(title: trim(v.title), dueDate: v.dueDate.isEmpty ? nil : v.dueDate, note: note.isEmpty ? nil : note)
    }

    /// 打开「改」时的样子（`currency`：没有实付时默认的币种，书的当地币种）。
    static func editDefaults(_ b: Booking, currency: String) -> EditValues {
        EditValues(title: b.title, assignee: b.assigneeMemberId ?? "", dueDate: b.dueDate ?? "",
                   freeCancelUntil: b.freeCancelUntil ?? "", note: b.note ?? "",
                   amount: b.paid.map { MoneyFormat.decimalString($0.amount, $0.currency) } ?? "",
                   currency: b.paid?.currency ?? currency, confirmationNo: b.confirmationNo ?? "")
    }

    /// 只含改了的字段的合并补丁。实付和确认号只有已订的才能改。
    static func editPatch(_ b: Booking, _ v: EditValues) -> [String: JSONValue] {
        var next: [(String, JSONValue, JSONValue)] = [
            ("title", .string(trim(v.title)), .string(b.title)),
            ("assignee_member_id", orNull(v.assignee), orNull(b.assigneeMemberId)),
            ("due_date", orNull(v.dueDate), orNull(b.dueDate)),
            ("free_cancel_until", orNull(v.freeCancelUntil), orNull(b.freeCancelUntil)),
            ("note", orNull(trim(v.note)), orNull(b.note)),
        ]
        if b.status == .booked {
            next.append(("paid", paid(v), b.paid.map(money) ?? .null))
            next.append(("confirmation_no", orNull(trim(v.confirmationNo)), orNull(b.confirmationNo)))
        }
        var patch: [String: JSONValue] = [:]
        for (key, value, old) in next where value != old { patch[key] = value }
        return patch
    }

    private static func orNull(_ s: String?) -> JSONValue {
        guard let s, !s.isEmpty else { return .null }
        return .string(s)
    }

    private static func paid(_ v: EditValues) -> JSONValue {
        let text = trim(v.amount)
        guard !text.isEmpty, let amount = MoneyFormat.parse(text, currency: v.currency) else { return .null }
        return .object(["amount": .int(amount), "currency": .string(v.currency)])
    }

    private static func money(_ m: Components.Schemas.NonNegativeMoney) -> JSONValue {
        .object(["amount": .int(m.amount), "currency": .string(m.currency)])
    }

    /// 「改」面板下面的其他操作（网页 EditBookingSheet 的 otherWrites）：我负责的待订可以放弃认领；待订的可以「不用了」，
    /// 别的可以「改回待订」；都能删除。
    static func otherWrites(_ b: Booking, me: String) -> [BookingsStore.Write] {
        var list: [BookingsStore.Write] = []
        if b.status == .todo && b.assigneeMemberId == me { list.append(.unclaim) }
        list.append(b.status == .todo ? .drop : .reopen)
        list.append(.delete)
        return list
    }
}
