import SwiftUI

/// 记一笔的第一屏（网页 sheet/QuickFields.tsx、PeoplePicker.tsx、EqualPreview.tsx）：金额和币种、谁付的、谁分、
/// 类别、说明和拍小票。

/// 金额：屏幕上最大的字，币种一下就能换。
struct AmountField: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook
    let rates: [Rate]?
    var focused: FocusState<Bool>.Binding

    /// 书的两种货币和有汇率的之外，再给几种常见的（网页 OTHER_CURRENCIES）。没有汇率的照样能记，换算不了直到约定汇率。
    static let otherCurrencies = ["USD", "EUR", "GBP", "HKD", "KRW", "TWD", "SGD", "THB"]

    var body: some View {
        let t = Copy.ledger.sheet.self
        let error = model.issues["amount"]
        let v = model.values
        VStack(alignment: .leading, spacing: 4) {
            AdaptiveStack(spacing: 8) {
                Text(t.amount).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
                Spacer(minLength: 0)
                CurrencyPicker(model: model, rates: rates).layoutPriority(1)
            }
            TextField("", text: $model.values.amount, prompt: Text(verbatim: "0").foregroundStyle(Color.tp(.lineStrong)))
                .keyboardType(.decimalPad)
                .focused(focused)
                .tpFont(.display, .bold, digits: true)
                .foregroundStyle(.tp(.ink))
                .padding(.horizontal, 12)
                .frame(minHeight: 64)
                .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(error == nil ? .lineStrong : .payable), lineWidth: 1)
                }
                .overlay {
                    // 有焦点时外面一圈蓝（网页的焦点环：2 像素，往外 2）。
                    if focused.wrappedValue {
                        RoundedRectangle(cornerRadius: TPRadius.control + 2, style: .continuous)
                            .strokeBorder(Color.tp(.accent), lineWidth: 2).padding(-4)
                    }
                }
                .padding(.top, 4)
                .accessibilityLabel(t.amount)
                .accessibilityValue(spoken(v))
                .accessibilityHint(error ?? "")
                .accessibilityIdentifier("expense.amount")
            if let error {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)).accessibilityIdentifier("expense.amountError")
            }
            if noRate(v) {
                Text(t.noRate(v.currency)).tpFont(.secondary).foregroundStyle(.tp(.attention))
            }
        }
    }

    /// 读屏念「JP¥1,200」，而不是一串数字；还没写时念币种。
    private func spoken(_ v: ExpenseForm.Values) -> String {
        guard let minor = ExpenseForm.parse(v.amount, v.currency) else { return v.amount.isEmpty ? v.currency : v.amount }
        return MoneyFormat.format(MoneyValue(amount: minor, currency: v.currency), book: money)
    }

    /// 这种外币还没有约定汇率，也没填实际扣款。
    private func noRate(_ v: ExpenseForm.Values) -> Bool {
        guard let rates else { return false }
        return v.currency != model.book.settleCurrency && !rates.contains { $0.currency == v.currency }
            && ExpenseForm.trimmed(v.charged).isEmpty
    }
}

/// 书的两种货币是两个选项（一下），其他的在后面一个小菜单里。
private struct CurrencyPicker: View {
    @Bindable var model: ExpenseSheetModel
    let rates: [Rate]?

    var body: some View {
        let q = Copy.ledger.sheet.quick.self
        let book = model.book
        let current = model.values.currency
        let main = book.localCurrency == book.settleCurrency ? [book.localCurrency] : [book.localCurrency, book.settleCurrency]
        var others: [String] = []
        for c in (rates ?? []).map(\.currency) + [current] + AmountField.otherCurrencies
        where !main.contains(c) && !others.contains(c) { others.append(c) }
        let isOther = !main.contains(current)
        return FlowRow(spacing: 6) {
            ForEach(main, id: \.self) { c in
                ChoiceChip(title: c, selected: current == c) { model.values.currency = c }
                    .accessibilityIdentifier("expense.currency.\(c)")
            }
            Menu {
                Picker(q.otherCurrency, selection: Binding(get: { isOther ? current : "" },
                                                           set: { if !$0.isEmpty { model.values.currency = $0 } })) {
                    ForEach(others, id: \.self) { Text($0).tag($0) }
                }
            } label: {
                HStack(spacing: 8) {
                    Text(isOther ? current : q.otherCurrencyNone).tpFont(.emphasis, .semibold).fixedSize()
                    Image(systemName: "chevron.down").font(.system(size: 11, weight: .semibold))
                }
                .foregroundStyle(.tp(isOther ? .white : .ink))
                .padding(.horizontal, 12)
                .frame(minWidth: 84, minHeight: TPSpace.target)
                .background(isOther ? Color.tp(.ink) : Color.tp(.surface),
                            in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(isOther ? .ink : .lineStrong), lineWidth: 1)
                }
            }
            .accessibilityLabel(q.otherCurrency)
            .accessibilityValue(isOther ? current : q.otherCurrencyNone)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(q.currencies)
    }
}

/// 谁付的：一排头像，选一个。第二个付款人在「更多」里。
struct PayerRow: View {
    @Bindable var model: ExpenseSheetModel

    var body: some View {
        let t = Copy.ledger.sheet.self
        if model.values.mode == .personal {
            Text(t.personalPayer).tpFont(.secondary).foregroundStyle(.tp(.ink2))
        } else {
            PeoplePicker(legend: t.quick.payers, radio: true, people: model.people, me: model.book.me,
                         identifier: "expense.payer", isChecked: { $0 == model.values.payer }) { model.values.payer = $0 }
        }
    }
}

/// 谁分：全部点上 = 大家平分；点掉一个人就是只算一部分人。按份数、按金额、只是我自己的在「更多」里。
struct SharersRow: View {
    @Bindable var model: ExpenseSheetModel
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        let v = model.values
        if model.unknownSplit {
            Text(Copy.ios.unknown.split).tpFont(.secondary).foregroundStyle(.tp(.ink2))
        } else if v.mode != .equal && v.mode != .subset {
            Text(v.mode == .personal ? t.personalHint : t.quick.splitElsewhere(Copy.ledger.sheet.modes[v.mode.rawValue]))
                .tpFont(.secondary).foregroundStyle(.tp(.ink2))
        } else {
            let chosen = v.mode == .equal ? model.people.map(\.id) : v.subset
            VStack(alignment: .leading, spacing: 4) {
                PeoplePicker(legend: t.quick.sharers, radio: false, people: model.people, me: model.book.me,
                             error: model.issues["subset"], identifier: "expense.sharer",
                             isChecked: { chosen.contains($0) }) { model.toggleSharer($0) }
                EqualPreview(values: v, count: chosen.count, money: money)
            }
        }
    }
}

/// 「3 个人，每人 JP¥1,000」：金额能读、有人分时才有。
private struct EqualPreview: View {
    let values: ExpenseForm.Values
    let count: Int
    let money: MoneyBook

    var body: some View {
        let t = Copy.ledger.sheet.self
        if let total = ExpenseForm.parse(values.amount, values.currency), total > 0, count > 0 {
            let parts = LedgerShares.allocate(total, Array(repeating: 1, count: count))
            let low = parts.min() ?? 0, high = parts.max() ?? 0
            let fmt = { (a: Int) in MoneyFormat.format(MoneyValue(amount: a, currency: values.currency), book: money) }
            Text(low == high ? t.equalPreview(count, fmt(low)) : t.equalPreviewUneven(count, fmt(low), fmt(high)))
                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
        }
    }
}

/// 一排能点的头像（网页 PeoplePicker）：选中的深色一圈加一个勾，没选中的淡下去，从不只靠颜色区分。
/// 名字在左边（不在上面），小手机上两排都在第一屏里。
struct PeoplePicker: View {
    let legend: String
    /// 单选（谁付的）还是多选（谁分）。
    let radio: Bool
    let people: [Member]
    let me: String
    var error: String?
    var identifier = ""
    let isChecked: (String) -> Bool
    let toggle: (String) -> Void
    @Environment(\.dynamicTypeSize) private var size

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            AdaptiveStack(spacing: 8) {
                Text(legend).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                    .frame(width: size.isAccessibilitySize ? nil : 48, alignment: .leading)
                    .accessibilityHidden(true)
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 4) {
                        ForEach(people, id: \.id) { m in
                            Person(member: m, me: me, radio: radio, checked: isChecked(m.id)) { toggle(m.id) }
                                .accessibilityIdentifier("\(identifier).\(m.name)")
                        }
                    }
                    .padding(.vertical, 4)
                    .padding(.horizontal, 4)
                }
                .scrollClipDisabled()
            }
            if let error {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(legend)
    }
}

private struct Person: View {
    let member: Member
    let me: String
    let radio: Bool
    let checked: Bool
    let action: () -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let label = member.id == me ? Copy.ledger.sheet.payerYou(member.name) : member.name
        let short = member.id == me ? Copy.common.you : member.name
        Button {
            action()
            Haptics.light()
        } label: {
            VStack(spacing: 2) {
                Text(MemberAvatar.initial(member.name))
                    .tpFont(.body, .semibold).foregroundStyle(.tp(.white))
                    .dynamicTypeSize(...DynamicTypeSize.large) // 圆不变大，字也不出圆（同 MemberAvatar）
                    .frame(width: 40, height: 40)
                    .background(Circle().fill(Color.tp(TPColor.member(member.color))))
                    .overlay {
                        if checked {
                            Circle().strokeBorder(Color.tp(.ink), lineWidth: 2).padding(-4)
                            Circle().strokeBorder(Color.tp(.surface), lineWidth: 2).padding(-2)
                        }
                    }
                    .overlay(alignment: .bottomTrailing) {
                        if checked {
                            Image(systemName: "checkmark").font(.system(size: 9, weight: .bold)).foregroundStyle(.tp(.white))
                                .frame(width: 18, height: 18)
                                .background(Circle().fill(Color.tp(.ink)))
                                .overlay(Circle().strokeBorder(Color.tp(.surface), lineWidth: 2))
                                .offset(x: 4, y: 4)
                        }
                    }
                    .opacity(checked ? 1 : 0.4)
                Text(short)
                    .tpFont(.label, checked ? .semibold : .regular)
                    .foregroundStyle(.tp(checked ? .ink : .ink3))
                    .strikethrough(!checked && !radio)
                    .lineLimit(1)
            }
            // 大字时 60 宽连两个字都写不下（只剩「…」），放宽；一排本来就能左右滑。
            .frame(width: dynamicTypeSize.isAccessibilitySize ? 132 : 60)
            .frame(minHeight: TPSpace.target)
            .padding(.vertical, 4)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityAddTraits(checked ? [.isSelected] : [])
        .accessibilityValue(radio ? "" : (checked ? Copy.ios.ledger.sharerIn : Copy.ios.ledger.sharerOut))
    }
}

/// 类别：一排选项，不是菜单。
struct CategoryChips: View {
    @Bindable var model: ExpenseSheetModel

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(Copy.ledger.sheet.category).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                .accessibilityAddTraits(.isHeader)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(LedgerLogic.categories, id: \.self) { c in
                        ChoiceChip(title: Copy.ledger.categories[c.rawValue], selected: model.values.category == c.rawValue) {
                            model.values.category = c.rawValue
                        }
                        .accessibilityIdentifier("expense.category.\(c.rawValue)")
                    }
                }
            }
            .scrollClipDisabled()
        }
    }
}

/// 说明：可以空着（明细里就写类别的名字）。右边是拍小票（只在新记一笔时）。
struct DescriptionRow: View {
    @Bindable var model: ExpenseSheetModel

    var body: some View {
        let t = Copy.ledger.sheet.self
        let error = model.issues["description"]
        let category = Copy.ledger.categories[model.values.category.isEmpty ? "other" : model.values.category]
        VStack(alignment: .leading, spacing: 6) {
            Text(t.description).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
            AdaptiveStack(spacing: 8) {
                TextField("", text: $model.values.description,
                          prompt: Text(t.quick.descriptionPlaceholder(category)).foregroundStyle(Color.tp(.ink3)))
                    .tpFont(.emphasis)
                    .foregroundStyle(.tp(.ink))
                    .submitLabel(.done)
                    .padding(.horizontal, 12)
                    .frame(minHeight: TPSpace.target)
                    .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                            .strokeBorder(Color.tp(error == nil ? .lineStrong : .payable), lineWidth: 1)
                    }
                    .accessibilityLabel(t.description)
                    .accessibilityHint(error ?? "")
                    .accessibilityIdentifier("expense.description")
                if model.creating && !model.readOnly && model.fromAttachment == nil {
                    ReceiptPicker(file: $model.receipt, problem: $model.receiptProblem)
                }
            }
            if let error { Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
            if let problem = model.receiptProblem { Text(problem).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
        }
    }
}
