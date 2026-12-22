import SwiftUI

/// 改这一天（网页 DayEditor，reference/editing/day-editor--default）：城市和这一天叫什么，底部「保存」。
struct DayEditorSheet: View {
    let date: String
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var base: DaySummary?
    @State private var city = ""
    @State private var title = ""
    @State private var errors: [DayForm.Field: String] = [:]

    var body: some View {
        let t = Copy.itinerary.dayEditor.self
        let edits = bookStore.edits
        SheetContainer(title: t.title) {
            if let c = edits.dayConflict {
                ConflictNotice(by: edits.name(c.theirs.updatedByMemberId), theirs: DayForm.theirs(c.theirs),
                               useTheirs: useTheirs,
                               keepMine: { Task { await keepMine() } })
                    .disabled(edits.busy != nil)
                    .accessibilityIdentifier("dayEditor.conflict")
            }
            TPField(label: t.city, error: errors[.city], hint: t.cityHint) {
                TextField("", text: $city).submitLabel(.done).accessibilityIdentifier("dayEditor.city")
            }
            TPField(label: t.dayTitle, error: errors[.title], hint: t.dayTitleHint) {
                TextField("", text: $title).submitLabel(.done).accessibilityIdentifier("dayEditor.title")
            }
        } footer: {
            EditorFooter(error: edits.error) {
                Button { Task { await save() } } label: {
                    HStack(spacing: 6) {
                        if edits.busy == .saving { ProgressView().tint(.tp(.white)) }
                        Text(Copy.common.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(edits.busy != nil)
                .accessibilityIdentifier("dayEditor.save")
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(edits.busy != nil)
        .onAppear(perform: start)
    }

    private func start() {
        guard base == nil else { return }
        bookStore.edits.reset()
        let day = bookStore.itinerary.day(date).value?.day ?? bookStore.overview.value?.days.first { $0.date == date }
        guard let day else { router.edit = nil; return }
        fill(day)
    }

    private func fill(_ day: DaySummary) {
        base = day
        city = day.city ?? ""
        title = day.title ?? ""
    }

    private func save() async {
        errors = DayForm.validate(city: city, title: title)
        guard errors.isEmpty, let base else { return }
        if await bookStore.edits.saveDay(base, patch: DayForm.patch(base, city: city, title: title), env: env) == .done {
            router.edit = nil
        }
    }

    /// 还是用我的：冲突出现以后又在面板里改过的也算我的。
    private func keepMine() async {
        let edits = bookStore.edits
        errors = DayForm.validate(city: city, title: title)
        guard errors.isEmpty, let base, let theirs = edits.dayConflict?.theirs else { return }
        let patch = DayForm.patch(base, city: city, title: title)
        // 我的又都改回去了：没有要写的，就是对方的。
        if patch.isEmpty { return useTheirs() }
        edits.dayConflict = .init(theirs: theirs, patch: patch)
        if await edits.useMineDay(env: env) == .done { router.edit = nil }
    }

    private func useTheirs() {
        if let theirs = bookStore.edits.useTheirsDay() { fill(theirs) }
    }
}

/// 这一段怎么走（网页 LegEditor，reference/editing/leg-editor--default）：方式、线路或车次、大约几分钟、
/// 多少钱（书的当地货币，已经写过的用它自己的）和这个钱是每人还是合计、备注；「保存」，已经有的还能「删掉这一段」。
struct LegEditorSheet: View {
    let date: String
    let fromItemID: String?
    let toItemID: String?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var target: LegTarget?
    @State private var values = LegFormValues()
    @State private var errors: [LegField: String] = [:]

    var body: some View {
        let t = Copy.route.legEditor.self
        let edits = bookStore.edits
        SheetContainer(title: t.title, revealTop: edits.legConflict != nil) {
            if let target {
                if let c = edits.legConflict {
                    ConflictNotice(by: edits.name(c.theirs.updatedByMemberId), theirs: theirsText(c, target: target),
                                   keepMineTitle: c.isDelete ? Copy.itinerary.editor.deleteAnyway : Copy.errorCopy.useMine,
                                   useTheirs: useTheirs,
                                   keepMine: { Task { await keepMine(target) } })
                        .disabled(edits.busy != nil)
                        .accessibilityIdentifier("legEditor.conflict")
                }
                LegFormFields(values: $values, errors: errors, currency: currency(target))
            }
        } footer: {
            // 按钮在底部一直看得到（数字键盘没有「完成」，键盘弹起时也点得到）。网页这里没有分隔线。
            if let target {
                EditorFooter(error: edits.error, divider: false) { buttons(target, edits: edits) }
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(edits.busy != nil)
        .onAppear(perform: start)
    }

    private func buttons(_ target: LegTarget, edits: ItineraryEdits) -> some View {
        let t = Copy.route.legEditor.self
        return AdaptiveStack(spacing: 8) {
            Button { Task { await save(target) } } label: {
                HStack(spacing: 6) {
                    if edits.busy == .saving { ProgressView().tint(.tp(.white)) }
                    Text(t.save)
                }
            }
            .buttonStyle(.tp(.primary, fullWidth: true))
            .disabled(edits.busy != nil)
            .accessibilityIdentifier("legEditor.save")
            if let leg = target.leg {
                Button {
                    Task { if await edits.removeLeg(leg, env: env) == .done { router.edit = nil } }
                } label: {
                    HStack(spacing: 6) {
                        if edits.busy == .removing { ProgressView() }
                        Text(t.delete)
                    }
                }
                .buttonStyle(.tp(.secondaryRemoved))
                .disabled(edits.busy != nil)
                .accessibilityIdentifier("legEditor.delete")
            }
        }
    }

    /// 已经写过的一段用它自己的币种，新的用书的当地货币（网页 `gap.leg?.cost?.currency ?? currency`）。
    private func currency(_ target: LegTarget) -> String {
        target.leg?.cost?.currency ?? bookStore.book?.localCurrency ?? "JPY"
    }

    private func start() {
        guard target == nil else { return }
        bookStore.edits.reset()
        let legs = bookStore.itinerary.day(date).value?.legs ?? []
        let leg = legs.first { $0.fromItemId == fromItemID && $0.toItemId == toItemID }
        target = LegTarget(date: date, fromItemID: fromItemID, toItemID: toItemID, leg: leg)
        values = LegForm.values(leg)
    }

    private func save(_ target: LegTarget) async {
        let cur = currency(target)
        errors = LegForm.validate(values, currency: cur)
        guard errors.isEmpty, let body = LegForm.upsertBody(values, target: target, currency: cur) else { return }
        if await bookStore.edits.saveLeg(body, existing: target.leg, date: date, env: env) == .done {
            router.edit = nil
        }
    }

    /// 对方的版本：「步行 · 约 15 分钟」，再列出和我的不同的每一栏。要删的，拿打开时看到的比。
    private func theirsText(_ conflict: ItineraryEdits.LegConflict, target: LegTarget) -> String {
        let mine = conflict.isDelete ? LegForm.values(target.leg) : values
        return ConflictText.text(LegForm.theirs(conflict.theirs),
                                 LegForm.differences(conflict.theirs, mine: mine, currency: currency(target)))
    }

    /// 还是用我的：冲突出现以后又在面板里改过的也算我的。
    private func keepMine(_ target: LegTarget) async {
        let edits = bookStore.edits
        if case .save(let theirs, _) = edits.legConflict {
            let cur = currency(target)
            errors = LegForm.validate(values, currency: cur)
            guard errors.isEmpty, let body = LegForm.upsertBody(values, target: target, currency: cur) else { return }
            edits.legConflict = .save(theirs: theirs, body: LegForm.onto(theirs, mine: body, base: target.leg))
        }
        if await edits.useMineLeg(env: env) == .done { router.edit = nil }
    }

    private func useTheirs() {
        guard let theirs = bookStore.edits.useTheirsLeg() else { return }
        target?.leg = theirs
        values = LegForm.values(theirs)
    }
}

/// 路段的各栏（网页 LegEditor 的表单）。
private struct LegFormFields: View {
    @Binding var values: LegFormValues
    let errors: [LegField: String]
    let currency: String

    var body: some View {
        let t = Copy.route.legEditor.self
        TPSelect(label: t.mode, options: LegForm.modes.map { ($0.rawValue, Copy.ui.leg.modes[$0.rawValue]) },
                 selection: Binding(get: { values.mode.rawValue }, set: { values.mode = LegMode(rawValue: $0) ?? values.mode }),
                 identifier: "legEditor.mode")
        TPField(label: t.line, error: errors[.line], hint: t.lineHint) {
            TextField("", text: $values.line).submitLabel(.done).accessibilityIdentifier("legEditor.line")
        }
        TPField(label: t.minutes, error: errors[.minutes]) {
            TextField("", text: $values.minutes).keyboardType(.numberPad).accessibilityIdentifier("legEditor.minutes")
        }
        TPField(label: t.cost(currency), error: errors[.cost]) {
            TextField("", text: $values.cost).keyboardType(.decimalPad).accessibilityIdentifier("legEditor.cost")
        }
        VStack(alignment: .leading, spacing: 6) {
            Text(t.costScope).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            HStack(spacing: 8) {
                ChoiceChip(title: t.perPerson, selected: values.costScope == .person, weight: .regular, radio: true) {
                    values.costScope = .person
                }
                ChoiceChip(title: t.total, selected: values.costScope == .total, weight: .regular, radio: true) {
                    values.costScope = .total
                }
            }
        }
        NoteField(label: t.note, text: $values.note, error: errors[.note], hint: t.noteHint, lines: 2,
                  identifier: "legEditor.note")
    }
}

/// 面板底部：错误一句（有的话），下面是按钮；上面一条分隔线（reference 里粘在底部的那一行）。
struct EditorFooter<Buttons: View>: View {
    let error: String?
    var divider = true
    @ViewBuilder var buttons: Buttons

    var body: some View {
        VStack(spacing: 8) {
            if let error {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("editor.error")
            }
            buttons
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity)
        .background(Color.tp(.surface))
        .overlay(alignment: .top) { if divider { TPDivider() } }
        // 没写成的原因读屏马上念出来（焦点还在按钮上）。
        .onChange(of: error) { _, new in
            if let new { UIAccessibility.post(notification: .announcement, argument: new) }
        }
    }
}

extension ItineraryEdits.LegConflict {
    var isDelete: Bool {
        if case .delete = self { return true }
        return false
    }
}
