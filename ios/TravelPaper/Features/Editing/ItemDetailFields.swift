import SwiftUI

/// 日程项里预估花费、链接、住宿的入住和退房、交通的班次和座位（iOS 03 第二部分 B）。网页的编辑面板没有这几栏。

/// 一块的小标题（和「时间」「地点」「谁去」一样）。
private struct FormHeading: View {
    let title: String
    var hint: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            if let hint { Text(hint).tpFont(.label).foregroundStyle(.tp(.ink3)) }
        }
    }
}

/// 预估花费：大约多少、最多多少（只有一个数就空着），哪种货币，每人还是合计。
struct EstimateFields: View {
    @Binding var values: EstimateValues
    let errors: [ItemField: String]
    let book: Book

    var body: some View {
        let t = Copy.ios.editor.self, leg = Copy.route.legEditor.self
        VStack(alignment: .leading, spacing: 6) {
            FormHeading(title: t.estimate)
            VStack(alignment: .leading, spacing: 12) {
                AdaptiveStack(alignment: .top, spacing: 12, verticalSpacing: 12) {
                    TPField(label: t.estimateFrom, error: errors[.estimateMin]) {
                        TextField("", text: $values.min).keyboardType(.decimalPad)
                            .accessibilityIdentifier("editor.estimate.min")
                    }
                    TPField(label: t.estimateTo, error: errors[.estimateMax], hint: t.estimateToHint) {
                        TextField("", text: $values.max).keyboardType(.decimalPad)
                            .accessibilityIdentifier("editor.estimate.max")
                    }
                }
                TPSelect(label: t.currency, options: currencies.map { ($0, NewBookForm.currencyLabel($0)) },
                         selection: $values.currency, identifier: "editor.estimate.currency")
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ChoiceChip(title: leg.perPerson, selected: values.perPerson, weight: .regular, radio: true) {
                        values.perPerson = true
                    }
                    .accessibilityIdentifier("editor.estimate.perPerson")
                    ChoiceChip(title: leg.total, selected: !values.perPerson, weight: .regular, radio: true) {
                        values.perPerson = false
                    }
                    .accessibilityIdentifier("editor.estimate.total")
                }
            }
        }
    }

    /// 这一项现在用的、当地的、结算的排在前面，后面是常用的。
    private var currencies: [String] {
        var out: [String] = []
        for c in [values.currency, book.localCurrency, book.settleCurrency] + NewBookForm.currencies where !out.contains(c) {
            out.append(c)
        }
        return out
    }
}

/// 链接：一个一行，名字和网址，能加能去掉。
struct LinkFields: View {
    @Binding var links: [LinkValues]
    let errors: [ItemField: String]

    var body: some View {
        let t = Copy.ios.editor.self
        VStack(alignment: .leading, spacing: 8) {
            FormHeading(title: t.links, hint: t.linksHint)
            ForEach(Array($links.enumerated()), id: \.element.id) { i, $link in
                HStack(alignment: .top, spacing: 4) {
                    VStack(alignment: .leading, spacing: 8) {
                        TPField(label: t.linkURL(i + 1), error: errors[.linkURL(i)]) {
                            TextField("", text: $link.url)
                                .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
                                .submitLabel(.done)
                                .accessibilityIdentifier("editor.link.url.\(i)")
                        }
                        TPField(label: t.linkName(i + 1), error: errors[.linkLabel(i)], hint: t.linkNameHint) {
                            TextField("", text: $link.label).submitLabel(.done)
                                .accessibilityIdentifier("editor.link.label.\(i)")
                        }
                    }
                    Button { links.removeAll { $0.id == link.id } } label: {
                        Image(systemName: "xmark").frame(width: TPSpace.target, height: TPSpace.target)
                            .contentShape(Rectangle())
                    }
                    .foregroundStyle(.tp(.ink2))
                    .accessibilityLabel(t.linkRemove(i + 1))
                    .accessibilityIdentifier("editor.link.remove.\(i)")
                }
            }
            if links.count < ItemForm.linksMax {
                Button(t.linkAdd) { links.append(.init()) }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityIdentifier("editor.link.add")
            }
        }
    }
}

/// 住宿：入住日就是这一项所在的日期，改它等于挪到那一天，退房日跟着挪同样的天数；下面说清会变成哪天。
struct StayFields: View {
    @Binding var values: ItemFormValues
    let errors: [ItemField: String]
    let base: Item?

    var body: some View {
        let t = Copy.ios.editor.self
        VStack(alignment: .leading, spacing: 12) {
            SheetDateField(label: t.checkInDate,
                           date: Binding(get: { values.stay.checkIn },
                                         set: { values.stay = ItemForm.changingCheckIn(values.stay, to: $0) }),
                           error: errors[.checkIn], identifier: "editor.checkIn")
            if let note {
                Text(note).tpFont(.secondary).foregroundStyle(.tp(.attention))
                    .accessibilityIdentifier("editor.moveNote")
            }
            // 已经写过住宿的不能清掉退房日：房型、确认号都挂在它上面。
            if base?.stay != nil {
                SheetDateField(label: t.checkOutDate, date: $values.stay.checkOut, error: errors[.checkOut],
                               identifier: "editor.checkOut")
            } else {
                OptionalDateField(label: t.checkOutDate, date: $values.stay.checkOut,
                                  fallback: DateText.addDays(values.stay.checkIn, 1), error: errors[.checkOut],
                                  identifier: "editor.checkOut")
            }
            AdaptiveStack(alignment: .top, spacing: 12, verticalSpacing: 12) {
                ClockField(label: t.checkInTime, text: $values.stay.checkInTime, error: errors[.checkInTime],
                           hint: t.optional, identifier: "editor.checkInTime")
                ClockField(label: t.checkOutTime, text: $values.stay.checkOutTime, error: errors[.checkOutTime],
                           hint: t.optional, identifier: "editor.checkOutTime")
            }
        }
    }

    private var note: String? {
        guard let base else { return Copy.ios.editor.willAddOn(DateText.dayLabel(values.stay.checkIn)) }
        return ItemForm.moveNote(values, base: base)
    }
}

/// 长途交通：从哪到哪、坐什么、车次、时刻、座席和座位。人数、票价、取票这些不在这里改。
struct TransportFields: View {
    @Binding var values: ItemFormValues
    let errors: [ItemField: String]
    let base: Item?

    var body: some View {
        let t = Copy.ios.editor.self
        VStack(alignment: .leading, spacing: 12) {
            field(t.from, \.from, .from, "from")
            field(t.to, \.to, .to, "to")
            field(t.service, \.service, .service, "service", hint: t.serviceHint)
            field(t.number, \.number, .number, "number", hint: t.optional)
            AdaptiveStack(alignment: .top, spacing: 12, verticalSpacing: 12) {
                ClockField(label: t.departTime, text: $values.transport.departTime, error: errors[.departTime],
                           hint: t.optional, identifier: "editor.transport.depart")
                ClockField(label: t.arriveTime, text: $values.transport.arriveTime, error: errors[.arriveTime],
                           hint: t.optional, identifier: "editor.transport.arrive")
            }
            field(t.seatClass, \.seatClass, .seatClass, "seatClass", hint: t.optional)
            field(t.seats, \.seats, .seats, "seats", hint: t.seatsHint)
            if base?.transport == nil, !values.transport.isBlank {
                Text(t.paxNote(values.participants.count)).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
        }
    }

    private func field(_ label: String, _ key: WritableKeyPath<TransportValues, String>, _ error: ItemField, _ id: String,
                       hint: String? = nil) -> some View {
        TPField(label: label, error: errors[error], hint: hint) {
            TextField("", text: Binding(get: { values.transport[keyPath: key] }, set: { values.transport[keyPath: key] = $0 }))
                .submitLabel(.done)
                .accessibilityIdentifier("editor.transport.\(id)")
        }
    }
}
