import SwiftUI

/// 这本书（网页 pages/settings/SettingsPage，产品设计 §4）：书名、旅行日期（网页没有）、同行人、邀请链接、归档、删除。故意朴素。
/// 从今天页右上的「设置」推入（书里的任何人都能改，平权）；归档的书只看，写的入口都不画。
struct SettingsPage: View {
    @Environment(BookStore.self) private var bookStore
    @Environment(AppEnvironment.self) private var env
    @State private var sheet: SettingsSheet?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                BookGate { overview in
                    let members = bookStore.ledger.named(overview.members)
                    PageTitle(eyebrow: overview.book.title, title: Copy.settings.title)
                    BookNameSection(book: overview.book, members: members)
                        .padding(.top, 24)
                    TripDatesSection(book: overview.book, members: members)
                        .padding(.top, 28)
                    SettingsMembersSection(book: overview.book, members: members, sheet: $sheet)
                        .padding(.top, 28)
                    InviteSection(book: overview.book)
                        .padding(.top, 28)
                    ArchiveSection(book: overview.book, members: members)
                        .padding(.top, 28)
                    if !overview.book.archived {
                        DeleteSection(book: overview.book, members: members, sheet: $sheet)
                            .padding(.top, 28)
                    }
                }
            }
            .padding(.bottom, 24)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh { await load() }
        .task { await load() }
        .turnSheet(item: $sheet) { sheet, turn in
            SettingsSheetView(sheet: sheet, close: turn.close)
                .environment(bookStore)
        }
        .onDisappear { bookStore.settings.dismissConflict() }
        .accessibilityIdentifier("settings.page")
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let m: Void = bookStore.ledger.members.load()
        async let i: Void = bookStore.settings.invite.load()
        _ = await (o, m, i)
    }
}

/// 页面里一块的标题（17/24 粗），下面 12。
struct SettingsHeading: View {
    let title: String

    var body: some View {
        Text(title).tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
    }
}

/// 冲突时的说明：谁刚改过、现在是什么，「用对方的」「还是用我的」（网页 ConflictNotice + theirsName）。
struct SettingsConflictNotice: View {
    let conflict: SettingsStore.Conflict
    let book: Book
    let members: [Member]
    /// 「用对方的」重读完之后。
    var usedTheirs: () -> Void = {}
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let store = bookStore.settings
        ConflictNotice(by: LedgerLogic.nameOf(conflict.current.updatedBy, me: book.me, members: members),
                       theirs: SettingsLogic.theirs(conflict),
                       useTheirs: {
                           Task {
                               await store.useTheirs()
                               usedTheirs()
                           }
                       },
                       keepMine: { Task { await store.useMine() } })
            .disabled(store.busy)
            .accessibilityIdentifier("settings.conflict")
    }
}

/// 书名：改书名（PATCH，If-Match），撤回、冲突。
private struct BookNameSection: View {
    let book: Book
    let members: [Member]
    @Environment(BookStore.self) private var bookStore
    @State private var title = ""
    @State private var error: String?
    @State private var held = HeldEdit<Book>()

    var body: some View {
        let t = Copy.settings.name.self
        let store = bookStore.settings
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            Card {
                VStack(alignment: .leading, spacing: 12) {
                    TPField(label: t.label, error: error) {
                        TextField("", text: $title)
                            .submitLabel(.done)
                            .onSubmit(save)
                            .disabled(book.archived)
                            .accessibilityIdentifier("settings.title")
                    }
                    if !book.archived {
                        BusyButton(title: t.save, busy: store.pendingKey == "book-name", action: save)
                            .accessibilityIdentifier("settings.saveTitle")
                    }
                    if let c = store.conflict, c.key == "book-name" {
                        SettingsConflictNotice(conflict: c, book: book, members: members)
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        // 服务端的书名变了（存好了、用了对方的）就换上；人正在改的不动，保存时带开始改时看着的那一版。
        .onAppear { sync() }
        .onChange(of: book.title) { sync() }
    }

    private func sync() {
        title = held.sync(title, server: book.title, source: book)
    }

    private func save() {
        error = SettingsLogic.titleError(title)
        guard error == nil else { return Haptics.warning() }
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed != book.title else { return }
        let base = held.target(server: book.title, source: book)
        Task {
            await bookStore.settings.run(.renameBook(base, title: trimmed), key: "book-name",
                                         done: Copy.settings.name.saved, undoable: true)
        }
    }
}

/// 归档 / 取消归档（任何人都能做，能撤回）。
private struct ArchiveSection: View {
    let book: Book
    let members: [Member]
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.settings.archive.self
        let store = bookStore.settings
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            BusyButton(title: book.archived ? t.unarchive : t.archive, busy: store.pendingKey == "book") {
                Task {
                    let write: SettingsWrite = book.archived ? .unarchive(book) : .archive(book)
                    await store.run(write, key: "book", done: book.archived ? t.unarchived : t.archived, undoable: true)
                }
            }
            .accessibilityIdentifier("settings.archive")
            if let c = store.conflict, c.key == "book" {
                SettingsConflictNotice(conflict: c, book: book, members: members)
            }
        }
        .padding(.horizontal, TPSpace.page)
    }
}

/// 删除这本书（产品设计 §4.2）：要另一位同行人同意；之前只有发起的人能撤销。只有一个登录过的人时马上生效。
/// 7 天内能在我的旅书里恢复。
private struct DeleteSection: View {
    let book: Book
    let members: [Member]
    @Binding var sheet: SettingsSheet?
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.settings.deletion.self
        let store = bookStore.settings
        let alone = SettingsLogic.alone(members)
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            if let pending = book.pendingDeletion {
                let mine = pending.requestedByMemberId == book.me
                VStack(alignment: .leading, spacing: 8) {
                    Text(mine ? t.pendingMine : t.pending(LedgerLogic.nameOf(pending.requestedByMemberId, me: book.me,
                                                                            members: members)))
                    if mine {
                        BusyButton(title: t.cancel, busy: store.pendingKey == "deletion") {
                            Task { await store.run(.cancelDeletion(book), key: "deletion", done: t.cancelled) }
                        }
                        .accessibilityIdentifier("settings.deletion.cancel")
                    } else {
                        BusyButton(title: t.approve, kind: .accent, busy: store.pendingKey == "deletion") {
                            Task {
                                if await store.run(.approveDeletion(book), key: "deletion", done: t.deleted) != nil {
                                    router.bookGone()
                                }
                            }
                        }
                        .accessibilityIdentifier("settings.deletion.approve")
                    }
                }
                .tpFont(.secondary).foregroundStyle(.tp(.attention))
                .padding(TPSpace.card)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.tp(.attentionSoft), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            } else {
                Text(alone ? t.bodyAlone : t.body).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                Button(t.request) { sheet = .delete(alone: alone) }
                    .buttonStyle(.tp(.destructiveLink))
                    .padding(.leading, -8)
                    .accessibilityIdentifier("settings.deletion.request")
            }
            if let c = store.conflict, c.key == "deletion" {
                SettingsConflictNotice(conflict: c, book: book, members: members)
            }
        }
        .padding(.horizontal, TPSpace.page)
    }
}

/// 描边的次要按钮，写的时候前面转圈、不能再点。
struct BusyButton: View {
    let title: String
    var kind: TPButtonKind = .secondary
    let busy: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if busy { ProgressView().tint(kind == .secondary ? .tp(.ink) : .tp(.white)) }
                Text(title)
            }
        }
        .buttonStyle(.tp(kind))
        .disabled(busy)
    }
}
