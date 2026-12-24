import SwiftUI

/// 日程项能改的每一栏（网页 ItemFormFields，产品设计 §5.8，reference/editing/item-editor--new、--stay）：
/// 做什么、时间（四种写法）、类型、住宿或交通的细节、备注、地点（名字、地址、Google 地图链接）、预估花费、链接、谁去、
/// 要预订、重点。
struct ItemFormFields: View {
    @Binding var values: ItemFormValues
    let errors: [ItemField: String]
    /// 打开时看到的这一项；加一项时是 nil。
    let base: Item?
    let book: Book
    /// 现在在书里的同行人（退出的不能再勾）。
    let members: [Member]
    /// 换类型会清掉东西时，先问的那一次：要换成什么。
    @State private var asking: ItemType?
    /// 刚选的类型换不成的原因（放了几个备选的）。
    @State private var blocked: String?

    private var money: MoneyBook { .init(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency) }

    private func pick(_ type: ItemType) {
        blocked = ItemForm.typeBlocked(base, to: type)
        if let blocked {
            UIAccessibility.post(notification: .announcement, argument: blocked)
            return
        }
        if ItemForm.lost(values, base: base, to: type, book: money).isEmpty { values.type = type } else { asking = type }
    }

    var body: some View {
        let t = Copy.itinerary.editor.self
        VStack(alignment: .leading, spacing: 16) {
            TPField(label: t.title, error: errors[.title]) {
                TextField("", text: $values.title).submitLabel(.done).accessibilityIdentifier("editor.title")
            }
            TimeFields(values: $values, errors: errors)
            TPSelect(label: t.type, options: ItemForm.types.map { ($0.rawValue, Copy.itinerary.types[$0.rawValue]) },
                     selection: Binding(get: { values.type.rawValue },
                                        set: { ItemType(rawValue: $0).map(pick) }),
                     identifier: "editor.type", error: blocked ?? errors[.type])
                .alert(Copy.ios.editor.changeTypeTitle(asking.map { Copy.itinerary.types[$0.rawValue] } ?? ""),
                       isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }), presenting: asking) { type in
                    Button(Copy.ios.editor.changeTypeConfirm, role: .destructive) { values.type = type }
                    Button(Copy.common.cancel, role: .cancel) {}
                } message: { type in
                    Text(Copy.ios.editor.changeTypeBody(ItemForm.lost(values, base: base, to: type, book: money)
                        .map { "\($0.label)\(Copy.ui.diff.colon)\($0.value)" }.joined(separator: "\n")))
                }
            if values.type == .stay { StayFields(values: $values, errors: errors, base: base) }
            if values.type == .transport { TransportFields(values: $values, errors: errors, base: base) }
            NoteField(label: t.note, text: $values.note, error: errors[.note], lines: 3, identifier: "editor.note")
            PlaceFields(values: $values, errors: errors)
            EstimateFields(values: $values.estimate, errors: errors, book: book)
            LinkFields(links: $values.links, errors: errors)
            WhoFields(values: $values, error: errors[.participants], members: members)
            TPSwitch(title: t.needsBooking, hint: t.needsBookingHint, isOn: $values.needsBooking)
                .accessibilityIdentifier("editor.needsBooking")
            TPSwitch(title: t.highlight, hint: t.highlightHint, isOn: $values.highlight)
                .accessibilityIdentifier("editor.highlight")
        }
    }
}

/// 时间：四个单选的胶囊，选了具体时刻或起止再填钟点，选了时段填一个词（下面几个常用的点一下就填上）。
private struct TimeFields: View {
    @Binding var values: ItemFormValues
    let errors: [ItemField: String]

    var body: some View {
        let t = Copy.itinerary.editor.self
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                Text(t.time).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ForEach(TimeKind.allCases, id: \.self) { kind in
                        ChoiceChip(title: kind.title, selected: values.timeKind == kind, weight: .regular, radio: true) {
                            values.timeKind = kind
                            values.unknownTime = nil
                        }
                        .accessibilityIdentifier("editor.time.\(kind.rawValue)")
                    }
                }
            }
            switch values.timeKind {
            case .exact:
                ClockField(label: t.at, text: $values.start, error: errors[.start], identifier: "editor.start")
            case .range:
                AdaptiveStack(alignment: .top, spacing: 12, verticalSpacing: 16) {
                    ClockField(label: t.start, text: $values.start, error: errors[.start], identifier: "editor.start")
                    ClockField(label: t.end, text: $values.end, error: errors[.end], identifier: "editor.end")
                }
            case .period:
                VStack(alignment: .leading, spacing: 8) {
                    TPField(label: t.period, error: errors[.label], hint: t.periodHint) {
                        TextField("", text: $values.label).submitLabel(.done).accessibilityIdentifier("editor.period")
                    }
                    FlowRow(spacing: 8, lineSpacing: 8) {
                        ForEach(ItemForm.periodPresets, id: \.self) { p in
                            FilterPill(title: p, selected: values.label == p) { values.label = p }
                        }
                    }
                }
            case .none:
                EmptyView()
            }
        }
    }
}

/// 钟点（`HH:MM`）。网页是浏览器的时间框；这里是数字和标点键盘的文字框，「930」「9:30」都认（`ItemForm.clock`）。
struct ClockField: View {
    let label: String
    @Binding var text: String
    let error: String?
    var hint: String?
    let identifier: String

    var body: some View {
        TPField(label: label, error: error, hint: hint) {
            TextField("", text: $text, prompt: Text(verbatim: "--:--").foregroundStyle(Color.tp(.ink3)))
                .keyboardType(.numbersAndPunctuation)
                .monospacedDigit()
                .submitLabel(.done)
                .accessibilityIdentifier(identifier)
                .onSubmit { if let c = ItemForm.clock(text) { text = c } }
        }
        .frame(maxWidth: .infinity)
    }
}

/// 多行的输入（备注）：边框和单行的一样，上下 10，至少几行高。
struct NoteField: View {
    let label: String
    @Binding var text: String
    let error: String?
    var hint: String?
    let lines: Int
    let identifier: String

    var body: some View {
        TPField(label: label, error: error, hint: hint) {
            TextField("", text: $text, axis: .vertical)
                .lineLimit(lines, reservesSpace: true)
                .padding(.vertical, 10)
                .accessibilityIdentifier(identifier)
        }
    }
}

/// 地点：名字、地址、Google 地图链接（贴分享链接）。
private struct PlaceFields: View {
    @Binding var values: ItemFormValues
    let errors: [ItemField: String]

    var body: some View {
        let t = Copy.itinerary.editor.self
        VStack(alignment: .leading, spacing: 6) {
            Text(t.place).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            VStack(alignment: .leading, spacing: 12) {
                TPField(label: t.placeName, error: errors[.placeName]) {
                    TextField("", text: $values.placeName).submitLabel(.done).accessibilityIdentifier("editor.placeName")
                }
                TPField(label: t.placeAddress) {
                    TextField("", text: $values.placeAddress).submitLabel(.done).accessibilityIdentifier("editor.placeAddress")
                }
                TPField(label: t.placeLink, error: errors[.placeURL], hint: t.placeLinkHint) {
                    TextField("", text: $values.placeURL)
                        .keyboardType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.done)
                        .accessibilityIdentifier("editor.placeURL")
                }
            }
        }
    }
}

/// 谁去：每个同行人一个可以勾掉的胶囊；都勾上就是所有人（包括以后加入的）。
private struct WhoFields: View {
    @Binding var values: ItemFormValues
    let error: String?
    let members: [Member]

    var body: some View {
        let t = Copy.itinerary.editor.self
        VStack(alignment: .leading, spacing: 6) {
            Text(t.who).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            Text(t.whoHint).tpFont(.label).foregroundStyle(.tp(.ink3))
            FlowRow(spacing: 8, lineSpacing: 8) {
                ForEach(members, id: \.id) { m in
                    let on = values.participants.contains(m.id)
                    ChoiceChip(title: m.name, selected: on, weight: .regular, checkbox: true) {
                        if on { values.participants.removeAll { $0 == m.id } } else { values.participants.append(m.id) }
                    }
                    .accessibilityIdentifier("editor.who.\(m.name)")
                }
            }
            if let error { Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
        }
    }
}
