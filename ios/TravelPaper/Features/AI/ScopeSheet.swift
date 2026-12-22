import SwiftUI

/// 改范围（网页 ScopeSheet）：能碰哪几本书、只读还是可以改、能不能替我开新书（和授权页同样三样）。
/// 只读时「能替我开新书」不能勾，保存的也永远是 false（开书是写入）。
struct ScopeSheet: View {
    let store: AIConnectionsStore
    let conn: AIConnection
    let done: () -> Void
    @Environment(AppEnvironment.self) private var env
    @State private var bookIDs: [String] = []
    @State private var access: AIConnection.AccessPayload = .read
    @State private var canCreate = false
    @State private var started = false

    var body: some View {
        let t = Copy.ai.scope.self
        let busy = store.busy.contains(conn.id)
        SheetContainer(title: t.title(conn.clientName)) {
            group(t.books, hint: t.booksHint) { bookChoices }
            group(t.access) {
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ForEach([AIConnection.AccessPayload.read, .write], id: \.self) { a in
                        ChoiceChip(title: a == .read ? t.read : t.write, selected: access == a, weight: .regular,
                                   radio: true) { access = a }
                            .accessibilityIdentifier("ai.scope.access.\(a.rawValue)")
                    }
                }
            }
            VStack(alignment: .leading, spacing: 4) {
                ChoiceChip(title: t.canCreate, selected: access == .write && canCreate, weight: .regular,
                           checkbox: true, fullWidth: true) { canCreate.toggle() }
                    .disabled(access != .write)
                    .opacity(access == .write ? 1 : 0.5)
                    .accessibilityIdentifier("ai.scope.canCreate")
                if access != .write {
                    Text(t.canCreateNeedsWrite).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
        } footer: {
            EditorFooter(error: nil) {
                Button(action: save) {
                    HStack(spacing: 6) {
                        if busy { ProgressView().tint(.tp(.white)) }
                        Text(busy ? t.saving : t.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .accessibilityIdentifier("ai.scope.save")
            }
        }
        .presentationDetents([.height(400), .large])
        .interactiveDismissDisabled(busy)
        .onAppear {
            guard !started else { return }
            started = true
            bookIDs = conn.bookIds
            access = conn.access
            canCreate = conn.canCreateBooks
        }
        .task { if store.books.value == nil { await store.books.load() } }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ai.scopeSheet")
    }

    @ViewBuilder private var bookChoices: some View {
        let t = Copy.ai.scope.self
        let mine = AILogic.scopeBooks(store.books.value?.items ?? [])
        if store.books.value != nil {
            if mine.isEmpty {
                Text(t.noBooksYet).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            } else {
                FlowRow(spacing: 8, lineSpacing: 8) {
                    ForEach(mine, id: \.id) { b in
                        ChoiceChip(title: b.title, selected: bookIDs.contains(b.id), weight: .regular, checkbox: true) {
                            bookIDs = AILogic.toggled(bookIDs, b.id)
                        }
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

    private func save() {
        let patch = AILogic.scopePatch(bookIDs: bookIDs, access: access, canCreate: canCreate)
        Task { if await store.saveScope(conn, patch: patch) { done() } }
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
