import SwiftUI

/// 「更多」（网页 sheet/MoreSection.tsx、SplitFields.tsx、MoreFields.tsx、TaxRefundFields.tsx，产品设计 §6.2–§6.8）：
/// 默认收着。平分之外的分法、第二个付款人、实际扣款、日期、退税，以及这笔连着什么。
struct MoreSection: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 0) {
                Button(model.more ? t.less : t.more) { withAnimation(.tpScroll) { model.more.toggle() } }
                    .buttonStyle(.tp(.link))
                    .frame(minHeight: TPSpace.target)
                    .accessibilityAddTraits(model.more ? [.isSelected] : [])
                    .accessibilityIdentifier("expense.more")
                if !model.more {
                    let date = model.values.date
                    Text(!date.isEmpty && date != model.today
                         ? "\(t.quick.moreDate(DateText.monthDay(date))) · \(t.quick.moreSummary)" : t.quick.moreSummary)
                        .tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
            if model.more {
                if !model.unknownSplit { SplitFields(model: model, money: money) }
                SecondPayerFields(model: model, money: money)
                SheetDateField(label: t.date, hint: t.quick.dateHint, date: $model.values.date, error: model.issues["date"],
                               identifier: "expense.date")
                TPSwitch(title: t.taxRefund, hint: t.taxRefundHint,
                         isOn: Binding(get: { model.values.taxRefund }, set: { model.setTaxRefund($0) }))
                    .accessibilityIdentifier("expense.taxRefund")
                if model.values.taxRefund { TaxRefundFields(model: model, money: money) }
                if model.link.itemID != nil || model.link.bookingID != nil {
                    Text(t.quick.linked).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                }
            }
        }
    }
}

/// 怎么分（在「更多」里）：平分、按份数、按金额、只是我自己的。平分包括所有人和只算一部分人（在头像上点）。
private struct SplitFields: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let current: SplitMode = model.values.mode == .subset ? .equal : model.values.mode
        VStack(alignment: .leading, spacing: 8) {
            Text(t.quick.splitMode).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            HStack(spacing: 6) {
                ForEach([SplitMode.equal, .shares, .exact, .personal], id: \.self) { mode in
                    // 记好的一笔不能在「只是我自己的」和分摊之间换（服务端不让）。
                    let off = model.visibility.map { ($0 == .personal) != (mode == .personal) } ?? false
                    ChoiceChip(title: t.modes[mode.rawValue], selected: current == mode) { model.pickMode(mode) }
                        .frame(maxWidth: .infinity)
                        .disabled(off)
                        .opacity(off ? 0.4 : 1)
                        .accessibilityIdentifier("expense.mode.\(mode.rawValue)")
                }
            }
            if model.visibility != nil {
                Text(t.visibilityFixed).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            if let error = model.issues["shares"] ?? model.issues["exact"] {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
            }
            if model.values.mode == .shares { SharesRows(model: model, money: money) }
            if model.values.mode == .exact { ExactRows(model: model, money: money) }
        }
    }
}

private struct SharesRows: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let v = model.values
        let weights = model.people.map { Int(ExpenseForm.trimmed(v.shares[$0.id] ?? "")) ?? 0 }
        let total = ExpenseForm.parse(v.amount, v.currency)
        let parts = (total ?? 0) > 0 && weights.contains { $0 > 0 } ? LedgerShares.allocate(total!, weights) : nil
        VStack(alignment: .leading, spacing: 8) {
            Text(t.sharesHint).tpFont(.label).foregroundStyle(.tp(.ink3))
            ForEach(Array(model.people.enumerated()), id: \.element.id) { i, m in
                HStack(alignment: .bottom, spacing: 12) {
                    TPField(label: t.sharesLabel(LedgerLogic.listName(m, me: model.book.me)),
                            error: model.issues["shares.\(m.id)"]) {
                        TextField("", text: binding(\.shares, m.id)).keyboardType(.numberPad)
                    }
                    Text(parts != nil && weights[i] > 0
                         ? t.sharesPreview(MoneyFormat.format(MoneyValue(amount: parts![i], currency: v.currency), book: money)) : "")
                        .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                        .frame(width: 112, alignment: .trailing).frame(minHeight: TPSpace.target)
                }
            }
        }
    }

    private func binding(_ path: WritableKeyPath<ExpenseForm.Values, [String: String]>, _ id: String) -> Binding<String> {
        Binding(get: { model.values[keyPath: path][id] ?? "" }, set: { model.values[keyPath: path][id] = $0 })
    }
}

private struct ExactRows: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let v = model.values
        let gap = ExpenseForm.exactGap(v)
        let fmt = { (a: Int) in MoneyFormat.format(MoneyValue(amount: a, currency: v.currency), book: money) }
        VStack(alignment: .leading, spacing: 8) {
            Text(t.exactHint).tpFont(.label).foregroundStyle(.tp(.ink3))
            ForEach(model.people, id: \.id) { m in
                TPField(label: t.exactLabel(LedgerLogic.listName(m, me: model.book.me)), error: model.issues["exact.\(m.id)"]) {
                    TextField("", text: Binding(get: { model.values.exact[m.id] ?? "" },
                                                set: { model.values.exact[m.id] = $0 }))
                        .keyboardType(.decimalPad)
                }
            }
            if let gap {
                Text(gap == 0 ? t.exactEven : gap > 0 ? t.exactShort(fmt(gap)) : t.exactOver(fmt(-gap)))
                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(gap == 0 ? .done : .attention))
            }
        }
    }
}

/// 第二个付款人和实际扣款：大多数账都用不上，所以在「更多」里（§6.2、§6.3）。
private struct SecondPayerFields: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let v = model.values
        VStack(alignment: .leading, spacing: 16) {
            if v.mode != .personal {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .top, spacing: 8) {
                        TPSelect(label: t.secondPayer,
                                 options: [("", t.secondPayerNone)] + model.people.filter { $0.id != v.payer }.map {
                                     ($0.id, LedgerLogic.listName($0, me: model.book.me))
                                 },
                                 selection: $model.values.secondPayer, identifier: "expense.secondPayer")
                        if !v.secondPayer.isEmpty {
                            TPField(label: t.secondAmount, error: model.issues["secondAmount"]) {
                                TextField("", text: $model.values.secondAmount).keyboardType(.decimalPad)
                            }
                        }
                    }
                    if let e = model.issues["secondPayer"] { Text(e).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
                    if let line = firstPays(v) {
                        Text(line).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                    }
                }
            }
            if v.currency != v.settle {
                TPField(label: t.charged(v.settle), error: model.issues["charged"], hint: t.chargedHint) {
                    TextField("", text: $model.values.charged).keyboardType(.decimalPad)
                }
            }
        }
    }

    /// 「阿树付 JP¥800」：第二个人付了一部分时，第一个人付剩下的。
    private func firstPays(_ v: ExpenseForm.Values) -> String? {
        guard !v.secondPayer.isEmpty, let total = ExpenseForm.parse(v.amount, v.currency),
              let second = ExpenseForm.parse(v.secondAmount, v.currency), second > 0, second < total,
              let first = model.people.first(where: { $0.id == v.payer }) else { return nil }
        let name = first.id == model.book.me ? Copy.common.you : first.name
        return Copy.ledger.sheet.firstPays(name, MoneyFormat.format(MoneyValue(amount: total - second, currency: v.currency),
                                                                     book: money))
    }
}

/// 退税（§6.8）：用谁的护照、店名、购买日、税率、含税金额、预计退税（跟着价钱和税率算，直到自己改）、怎么退回来。
private struct TaxRefundFields: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let computed = ExpenseForm.computedRefund(model.values)
        VStack(alignment: .leading, spacing: 16) {
            TPSelect(label: t.passport, options: model.people.map { ($0.id, LedgerLogic.listName($0, me: model.book.me)) },
                     selection: $model.values.trPassport)
            Text(t.passportHint).tpFont(.label).foregroundStyle(.tp(.ink3)).padding(.top, -10)
            TPField(label: t.store, error: model.issues["trStore"]) {
                TextField("", text: $model.values.trStore).accessibilityIdentifier("expense.trStore")
            }
            SheetDateField(label: t.purchaseDate, date: $model.values.trDate, error: model.issues["trDate"],
                           identifier: "expense.trDate")
            VStack(alignment: .leading, spacing: 6) {
                Text(t.taxRate).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                HStack(spacing: 8) {
                    ForEach(ExpenseForm.taxRates, id: \.self) { r in
                        ChoiceChip(title: LIfPresent("ledger.sheet.taxRates.\(r)") ?? r, selected: model.values.trRate == r,
                                   weight: .regular, radio: true) {
                            model.values.trRate = r
                            model.followEstimate()
                        }
                    }
                }
            }
            TPField(label: t.taxIncluded, error: model.issues["trIncluded"]) {
                TextField("", text: Binding(get: { model.values.trIncluded }, set: {
                    model.values.trIncluded = $0
                    model.followEstimate()
                }))
                .keyboardType(.decimalPad)
            }
            VStack(alignment: .leading, spacing: 4) {
                TPField(label: t.estimate, error: model.issues["trEstimate"],
                        hint: computed.map { t.estimateHint(MoneyFormat.format($0, book: money)) }) {
                    TextField("", text: Binding(get: { model.values.trEstimate }, set: {
                        model.values.trEstimate = $0
                        model.estimateTouched = true
                    }))
                    .keyboardType(.decimalPad)
                }
                if model.estimateTouched && computed != nil {
                    Button(t.useComputed) { model.useComputedEstimate() }.buttonStyle(.tp(.link))
                }
            }
            TPField(label: t.method, error: model.issues["trMethod"], hint: t.methodHint) {
                TextField("", text: $model.values.trMethod)
            }
        }
        .padding(12)
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous).strokeBorder(Color.tp(.line), lineWidth: 1)
        }
    }
}

/// 日期（目的地的一天，`YYYY-MM-DD`）：系统的日期选择器，按 UTC 读写，不会因为手机所在的时区差一天。
struct SheetDateField: View {
    let label: String
    var hint: String?
    @Binding var date: String
    var error: String?
    var identifier = ""

    var body: some View {
        TPField(label: label, error: error, hint: hint) {
            HStack {
                DatePicker(label, selection: Binding(get: { Self.parse(date) ?? Date() }, set: { date = Self.format($0) }),
                           displayedComponents: .date)
                    .labelsHidden()
                    .fitsDatePicker()
                    .environment(\.locale, Locale(identifier: "zh_CN"))
                    .environment(\.timeZone, Self.utc)
                    .accessibilityIdentifier(identifier)
                Spacer(minLength: 0)
            }
        }
    }

    static let utc = TimeZone(identifier: "UTC")!

    static func parse(_ s: String) -> Date? {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.timeZone = utc
        f.dateFormat = "yyyy-MM-dd"
        return f.date(from: s)
    }

    static func format(_ d: Date) -> String {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.timeZone = utc
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f.string(from: d)
    }
}
