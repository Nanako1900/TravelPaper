import SwiftUI

/// 改范围（网页 ScopeSheet）：能碰哪几本书、只读还是可以改、能不能替我开新书（和授权页同样三样）。
/// 只读时「能替我开新书」不能勾，保存的也永远是 false（开书是写入）。别人先改过时在面板里选（`ScopeEditor`）。
struct ScopeSheet: View {
    let store: AIConnectionsStore
    let done: () -> Void
    @Environment(AppEnvironment.self) private var env
    @State private var editor: ScopeEditor

    init(store: AIConnectionsStore, conn: AIConnection, isOpen: @escaping () -> Bool, done: @escaping () -> Void) {
        self.store = store
        self.done = done
        _editor = State(initialValue: ScopeEditor(conn, store: store, isOpen: isOpen))
    }

    var body: some View {
        let t = Copy.ai.scope.self
        let fields = editor.form.fields, writes = fields.access == .write
        SheetContainer(title: t.title(editor.conn.clientName), revealTop: editor.form.theirs != nil) {
            if let theirs = editor.form.theirs {
                ConflictNotice(by: nil, theirs: AILogic.theirs(theirs, titles: store.titles),
                               useTheirs: { editor.useTheirs() },
                               keepMine: { Task { if await editor.useMine() { done() } } })
                    .disabled(editor.busy)
                    .accessibilityIdentifier("ai.scope.conflict")
            }
            Group {
                group(t.books, hint: t.booksHint) { bookChoices }
                group(t.access) {
                    FlowRow(spacing: 8, lineSpacing: 8) {
                        ForEach([AIConnection.AccessPayload.read, .write], id: \.self) { a in
                            ChoiceChip(title: a == .read ? t.read : t.write, selected: fields.access == a, weight: .regular,
                                       radio: true) { editor.change { $0.pick(a) } }
                                .accessibilityIdentifier("ai.scope.access.\(a.rawValue)")
                        }
                    }
                }
                VStack(alignment: .leading, spacing: 4) {
                    ChoiceChip(title: t.canCreate, selected: editor.form.mayCreate, weight: .regular,
                               checkbox: true, fullWidth: true) { editor.change { $0.toggleCanCreate() } }
                        .disabled(!writes)
                        .opacity(writes ? 1 : 0.5)
                        .accessibilityIdentifier("ai.scope.canCreate")
                    if !writes { Text(t.canCreateNeedsWrite).tpFont(.label).foregroundStyle(.tp(.ink3)) }
                }
            }
            // 等回答的时候改的不会存下，却会跟着说「范围已保存」：锁着。
            .disabled(editor.busy)
        } footer: {
            EditorFooter(error: nil) {
                Button { Task { if await editor.save() { done() } } } label: {
                    HStack(spacing: 6) {
                        if editor.busy { ProgressView().tint(.tp(.white)) }
                        Text(editor.busy ? t.saving : t.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(editor.busy)
                .accessibilityIdentifier("ai.scope.save")
            }
        }
        .presentationDetents([.height(400), .large])
        .interactiveDismissDisabled(editor.busy)
        .task { if store.books.value == nil { await store.books.load() } }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ai.scopeSheet")
    }

    @ViewBuilder private var bookChoices: some View {
        let t = Copy.ai.scope.self
        let mine = editor.books
        if store.books.value != nil {
            if mine.isEmpty {
                Text(t.noBooksYet).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            } else {
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ForEach(mine, id: \.id) { b in
                        ChoiceChip(title: b.title, selected: editor.form.fields.bookIDs.contains(b.id), weight: .regular,
                                   checkbox: true) { editor.change { $0.toggle(book: b.id) } }
                            .accessibilityIdentifier("ai.scope.book.\(b.title)")
                    }
                }
            }
        } else if let error = store.books.error {
            ErrorState(title: t.booksLoadFailed, error: error, offline: !env.network.isOnline) {
                Task { await store.books.load() }
            }
        } else {
            SkeletonBlock(height: 44)
        }
    }

    private func group<Content: View>(_ legend: String, hint: String? = nil,
                                      @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(legend).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            if let hint { Text(hint).tpFont(.label).foregroundStyle(.tp(.ink3)) }
            content()
        }
    }
}

/// 断开 Claude？（网页 DisconnectSheet）：说清楚马上生效、之前的改动还在；「断开」「先不断开」。
struct DisconnectSheet: View {
    let store: AIConnectionsStore
    let conn: AIConnection
    let done: () -> Void

    var body: some View {
        let t = Copy.ai.disconnectSheet.self
        let busy = store.busy.contains(conn.id)
        SheetContainer(title: t.title(conn.clientName)) {
            Text(t.body).tpFont(.body).foregroundStyle(.tp(.ink2)).fixedSize(horizontal: false, vertical: true)
        } footer: {
            EditorFooter(error: nil) {
                VStack(spacing: 8) {
                    Button {
                        Task {
                            await store.disconnect(conn)
                            done()
                        }
                    } label: {
                        HStack(spacing: 6) {
                            if busy { ProgressView().tint(.tp(.white)) }
                            Text(t.confirm)
                        }
                    }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .disabled(busy)
                    .accessibilityIdentifier("ai.disconnect.confirm")
                    Button(t.cancel, action: done)
                        .buttonStyle(.tp(.secondary, fullWidth: true))
                        .accessibilityIdentifier("ai.disconnect.cancel")
                }
            }
        }
        .presentationDetents([.height(300)])
        .interactiveDismissDisabled(busy)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ai.disconnectSheet")
    }
}
