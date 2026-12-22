import SwiftUI

/// 存一版的表单（网页 SaveVersionSheet 的 zod 规则）：名字去掉首尾空白后 1–40 个字。按码点数（和书名、名字一样，
/// 契约的 Title 按码点）：按字形数时 40 个合成的表情有两百多个码点，过了这里却被服务端拒绝，只得到一句笼统的提示。
enum SaveVersionForm {
    static let maxLength = 40

    /// 没问题时 nil，否则那一句中文。
    static func error(_ name: String) -> String? {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return Copy.history.saveSheet.nameRequired }
        if Names.pointCount(trimmed) > maxLength { return Copy.history.saveSheet.nameTooLong }
        return nil
    }
}

/// 存一版（网页 SaveVersionSheet）：起个名字，可以同时设为定稿。
struct SaveVersionSheet: View {
    let done: () -> Void
    @Environment(BookStore.self) private var bookStore
    @State private var name = ""
    @State private var final = false
    @State private var error: String?
    @FocusState private var focused: Bool

    var body: some View {
        let t = Copy.history.saveSheet.self
        let store = bookStore.history
        SheetContainer(title: t.title) {
            TPField(label: t.name, error: error, hint: t.nameHint) {
                TextField("", text: $name, prompt: Text(t.namePlaceholder).foregroundStyle(.tp(.ink3)))
                    .submitLabel(.done)
                    .focused($focused)
                    .onSubmit { save() }
                    .accessibilityIdentifier("history.saveSheet.name")
            }
            TPSwitch(title: t.final, hint: t.finalHint, isOn: $final)
                .accessibilityIdentifier("history.saveSheet.final")
        } footer: {
            EditorFooter(error: nil) {
                Button(action: save) {
                    HStack(spacing: 6) {
                        if store.busy { ProgressView().tint(.tp(.white)) }
                        Text(t.submit)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(store.busy)
                .accessibilityIdentifier("history.saveSheet.submit")
            }
        }
        // 按内容高（网页的面板也是），键盘出来时能拉到大档。
        .presentationDetents([.height(380), .large])
        .interactiveDismissDisabled(store.busy)
    }

    private func save() {
        error = SaveVersionForm.error(name)
        guard error == nil else {
            Haptics.warning()
            return
        }
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        Task { if await bookStore.history.save(name: trimmed, final: final) { done() } }
    }
}

/// 整版恢复（网页 RestoreVersionSheet，产品设计 §14）：选范围，默认行程和路段、预订、页面，账本要勾上才动；
/// 恢复之前服务端先存一版现在的样子，恢复本身也能撤回。
struct RestoreVersionSheet: View {
    static let scopes: [RestoreScope] = [.itinerary, .bookings, .pages, .ledger]
    static let defaults: Set<RestoreScope> = [.itinerary, .bookings, .pages]

    let snapshot: Snapshot
    let name: String
    let done: () -> Void
    @Environment(BookStore.self) private var bookStore
    @State private var selected = RestoreVersionSheet.defaults

    var body: some View {
        let t = Copy.history.restoreSheet.self
        let store = bookStore.history
        let none = selected.isEmpty
        SheetContainer(title: t.title(name)) {
            Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            VStack(alignment: .leading, spacing: 8) {
                Text(t.scopes).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                    .accessibilityAddTraits(.isHeader)
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ForEach(Self.scopes, id: \.self) { scope in
                        let on = selected.contains(scope)
                        ChoiceChip(title: LIfPresent("history.restoreSheet.scope.\(scope.rawValue)") ?? scope.rawValue,
                                   selected: on, weight: .regular, checkbox: true) {
                            if on { selected.remove(scope) } else { selected.insert(scope) }
                        }
                        .accessibilityIdentifier("history.restoreSheet.\(scope.rawValue)")
                    }
                }
                if none {
                    Text(t.noScope).tpFont(.secondary).foregroundStyle(.tp(.payable))
                } else {
                    Text(t.ledgerHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
        } footer: {
            EditorFooter(error: nil) {
                Button {
                    let scopes = Self.scopes.filter { selected.contains($0) }
                    Task { if await store.restoreVersion(snapshot, scopes: scopes) { done() } }
                } label: {
                    HStack(spacing: 6) {
                        if store.busy { ProgressView().tint(.tp(.white)) }
                        Text(t.submit)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(none || store.busy)
                .accessibilityIdentifier("history.restoreSheet.submit")
            }
        }
        .presentationDetents([.medium, .large])
        .interactiveDismissDisabled(store.busy)
    }
}
