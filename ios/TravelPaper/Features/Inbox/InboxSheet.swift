import SwiftUI

/// 点开待整理里的一张（网页 InboxItemSheet + FileTargetSheet，reference/editing/inbox--open）：上面是大图（点开全屏），
/// 下面是名字和什么时候加的；底部「记成一笔账」（主要）「归到…」「删掉」。「归到…」在同一个面板里换成选去处
/// （一笔账、一项预订、一项日程，可以搜），选好就归过去并收起。版本冲突时说是谁、对方那边现在是什么样。
struct InboxSheet: View {
    let attachmentID: String
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    /// 打开时的这一张（归好、删掉之后列表里就没有了，面板收起前还要画它）。
    @State private var attachment: Attachment?
    @State private var choosing = false
    @State private var viewer: ViewerRequest?
    @State private var viewing: ViewedAttachment?
    /// 面板的高度：大图约是屏幕高度的一半（网页 max-height: 50vh；大档的面板比屏幕矮一截状态栏）。
    @State private var sheetHeight: CGFloat = 0

    var body: some View {
        Group {
            if let attachment, let book = bookStore.book {
                if choosing {
                    FileTargetSheet(book: book) { target in
                        Task {
                            if await bookStore.inbox.file(attachment, to: target.target) { close() } else { choosing = false }
                        }
                    } back: {
                        choosing = false
                    }
                } else {
                    item(attachment, book: book)
                }
            }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { sheetHeight = $0 }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(bookStore.inbox.busy)
        .onAppear {
            guard attachment == nil else { return }
            bookStore.inbox.reset()
            attachment = bookStore.inbox.items.first { $0.id == attachmentID }
            if attachment == nil { close() }
        }
        .onDisappear { bookStore.inbox.reset() }
        .fullScreenCover(item: $viewer) { PhotoViewer(photos: $0.photos, index: $0.index) }
        .sheet(item: $viewing) { AttachmentViewerSheet(id: $0.id).environment(bookStore) }
    }

    private func item(_ a: Attachment, book: Book) -> some View {
        let t = Copy.inbox.sheet.self
        let inbox = bookStore.inbox
        let when = DateText.timestamp(a.createdAt, timeZone: book.timezone)
        return SheetContainer(title: t.title) {
            if book.archived { Text(t.readOnly).tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
            if a.mime == .applicationPdf {
                Button { viewing = ViewedAttachment(id: a.id) } label: { VoucherTile(attachment: a).frame(maxWidth: 192) }
                    .buttonStyle(.plain)
                    .frame(maxWidth: .infinity)
                    .accessibilityLabel(Copy.attachments.openPdf(a.filename))
            } else {
                Button {
                    viewer = ViewerRequest(photos: [.init(id: a.id, path: a.urls.content, label: a.filename)], index: 0)
                } label: {
                    RemoteImage(path: a.urls.content, contentMode: .fit)
                        .frame(maxWidth: .infinity)
                        .frame(height: sheetHeight > 0 ? sheetHeight * 0.53 : 320)
                        .background(Color.tp(.muted))
                        .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                }
                .buttonStyle(.plain)
                .accessibilityLabel(t.viewLarge)
                .accessibilityValue(a.filename)
                .accessibilityIdentifier("inbox.sheet.image")
            }
            Text(Copy.inbox.item(a.filename, Copy.attachments.addedAt(when))).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            if let c = inbox.shownConflict {
                ConflictNotice(by: bookStore.edits.name(c.theirs.updatedByMemberId),
                               theirs: t.theirs(c.theirs.role == .inbox ? t.stillInbox : t.filedAway),
                               keepMineTitle: c.kind == .delete ? t.delete : Copy.errorCopy.useMine,
                               useTheirs: {
                                   inbox.reset()
                                   if c.theirs.role != .inbox { close() }
                               },
                               keepMine: { Task { if await inbox.useMine() { close() } } })
                    .disabled(inbox.busy)
                    .accessibilityIdentifier("inbox.conflict")
            }
            if let error = inbox.shownError {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)).accessibilityIdentifier("inbox.error")
            }
        } footer: {
            if !book.archived { footer(a) }
        }
    }

    private func footer(_ a: Attachment) -> some View {
        let t = Copy.inbox.sheet.self
        let inbox = bookStore.inbox
        return EditorFooter(error: nil) {
            AdaptiveStack(spacing: 8) {
                Button(t.newExpense) { recordExpense(a) }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .accessibilityIdentifier("inbox.newExpense")
                Button(t.fileTo) { inbox.reset(); choosing = true }
                    .buttonStyle(.tp(.accentOutline))
                    .accessibilityIdentifier("inbox.fileTo")
                Button { Task { if await inbox.remove(a) { close() } } } label: {
                    HStack(spacing: 6) {
                        if inbox.removal.busy { ProgressView() }
                        Text(t.delete)
                    }
                }
                .buttonStyle(.tp(.secondaryRemoved))
                .accessibilityIdentifier("inbox.delete")
            }
            .disabled(inbox.busy)
        }
    }

    /// 记成一笔账：收起这个面板，打开记一笔（图在上面）；记上后把这张图挂到那笔账上，和账在同一组改动里
    /// （网页 recordExpense）。等这个面板收起来再开下一个。
    private func recordExpense(_ a: Attachment) {
        let ledger = bookStore.ledger, inbox = bookStore.inbox
        close()
        Task {
            try? await Task.sleep(for: .milliseconds(450))
            ledger.presentFromAttachment(a) { expense, changeSet in
                await inbox.file(a, to: .init(_type: .expense, id: expense.id), changeSet: changeSet,
                                 message: Copy.inbox.toast.recorded)
            }
        }
    }
}

/// 归到…（网页 FileTargetSheet）：选一笔账、一项预订（不含不用了的）或一项日程，上面可以搜（名字、说明、日期）。
/// 最多列 30 条，多了说还有几条。
struct FileTargetSheet: View {
    let book: Book
    let pick: (InboxTarget) -> Void
    let back: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var kind: AttachmentTarget._TypePayload = .expense
    @State private var query = ""

    static let shown = 30
    static let kinds: [AttachmentTarget._TypePayload] = [.expense, .booking, .item]

    var body: some View {
        let t = Copy.inbox.picker.self
        let loaded = options
        let found = InboxTargets.filter(loaded.options, query: query)
        SheetContainer(title: t.title) {
            VStack(alignment: .leading, spacing: 6) {
                Text(t.kind).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
                HStack(spacing: 8) {
                    ForEach(Self.kinds, id: \.self) { k in
                        ChoiceChip(title: t.kinds[k.rawValue], selected: kind == k, weight: .regular, radio: true) { kind = k }
                            .accessibilityIdentifier("fileTo.kind.\(k.rawValue)")
                    }
                }
            }
            TPField(label: t.search, hint: t.searchHint) {
                TextField("", text: $query).submitLabel(.search).autocorrectionDisabled()
                    .accessibilityIdentifier("fileTo.search")
            }
            if loaded.pending {
                VStack(spacing: 8) {
                    SkeletonBlock(height: 48, radius: TPRadius.control)
                    SkeletonBlock(height: 48, radius: TPRadius.control)
                }
                .accessibilityElement()
                .accessibilityLabel(t.loading)
            } else if let error = loaded.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await load(retry: true) } }
            } else if found.isEmpty {
                Text(loaded.options.isEmpty ? t.noneYet : t.none).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            } else {
                results(found)
            }
        } footer: {
            EditorFooter(error: nil) {
                Button(Copy.common.back) { back() }.buttonStyle(.tp(.secondary, fullWidth: true))
            }
        }
        .task(id: kind) { await load(retry: false) }
    }

    private func results(_ found: [InboxTarget]) -> some View {
        let t = Copy.inbox.picker.self
        let busy = bookStore.inbox.busy
        return VStack(alignment: .leading, spacing: 8) {
            VStack(spacing: 0) {
                ForEach(Array(found.prefix(Self.shown).enumerated()), id: \.element.id) { i, o in
                    if i > 0 { TPDivider() }
                    Button { pick(o) } label: {
                        VStack(alignment: .leading, spacing: 0) {
                            Text(o.label).tpFont(.body, .medium).foregroundStyle(.tp(.ink))
                            Text(o.detail).tpFont(.label).foregroundStyle(.tp(.ink3))
                        }
                        .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .disabled(busy)
                    .accessibilityLabel(t.pick(o.label))
                    .accessibilityValue(o.detail)
                    .accessibilityIdentifier("fileTo.option.\(o.label)")
                }
            }
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous).strokeBorder(Color.tp(.line), lineWidth: 1)
            }
            if found.count > Self.shown {
                Text(t.more(found.count - Self.shown)).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
        }
    }

    /// 这一类的选项、还在读、读不出来。
    private var options: (options: [InboxTarget], pending: Bool, error: APIError?) {
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        switch kind {
        case .expense:
            let r = bookStore.ledger.expenses
            return (InboxTargets.expenses(r.value?.items ?? [], book: money), r.value == nil && r.error == nil,
                    r.value == nil ? r.error : nil)
        case .booking:
            let r = bookStore.bookings.list
            return (InboxTargets.bookings((r.value?.items ?? []).filter { $0.status != .dropped }),
                    r.value == nil && r.error == nil, r.value == nil ? r.error : nil)
        case .item:
            let days = dates.map { bookStore.itinerary.day($0) }
            let failed = days.first { $0.value == nil && $0.error != nil }
            return (InboxTargets.items(days.compactMap(\.value)), days.contains { $0.value == nil && $0.error == nil },
                    failed?.error)
        }
    }

    private var dates: [String] { bookStore.overview.value?.days.map(\.date) ?? [] }

    private func load(retry: Bool) async {
        switch kind {
        case .expense: await bookStore.ledger.expenses.load()
        case .booking: await bookStore.bookings.list.load()
        case .item:
            let days = dates.map { bookStore.itinerary.day($0) }
            await withTaskGroup(of: Void.self) { group in
                for d in days where retry || d.value == nil { group.addTask { await d.load() } }
            }
        }
    }
}
