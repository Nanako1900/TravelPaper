import SwiftUI

/// 待整理（网页 pages/inbox/InboxPage，产品设计 §8.1–§8.2，reference/editing/inbox--default）：只有我能看到的图，
/// 先放这里、晚点再整理。上面「拍一张」（主要）「选文件」，下面一格一格（最新的在前，下面写什么时候加的），
/// 点一张打开「这一张」：记成一笔账、归到…、删掉。归档的书只能看。从今天页的提醒和待整理入口推入。
struct InboxPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var open: InboxSheetRequest?
    /// 点了「记成一笔账」的那一张：这一张的面板收好以后再开记一笔（两个面板不能同时在动）。
    @State private var recording: Attachment?

    var body: some View {
        let inbox = bookStore.inbox
        let overview = bookStore.overview
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(eyebrow: Copy.inbox.eyebrow, title: Copy.inbox.title)
                if let value = overview.value, inbox.list.value != nil {
                    InboxContent(book: value.book, items: inbox.items, open: { open = InboxSheetRequest(id: $0.id) })
                } else if let failed = overview.value == nil ? overview.error : inbox.list.error {
                    if failed.isNoAccess && overview.value == nil {
                        Color.clear.frame(height: 1).onAppear { router.leaveBook(because: failed) }
                    } else {
                        ErrorState(error: failed, offline: !env.network.isOnline) { Task { await load() } }
                            .padding(.horizontal, TPSpace.page)
                            .padding(.top, 16)
                    }
                } else {
                    InboxSkeleton()
                }
            }
            .padding(.bottom, 28)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh(onReturn: { await load(onReturn: true) }, { await load() })
        .task { await load() }
        .turnSheet(item: $open, onDismiss: recordAfterClose, closed: { bookStore.inbox.reset() }) { request, turn in
            InboxSheet(attachmentID: request.id, close: turn.close) { a in
                recording = a
                turn.close()
            }
            .environment(bookStore)
        }
        .accessibilityIdentifier("inbox.page")
    }

    /// 记成一笔账：打开记一笔（上面是这张图）；记上后把这张图挂到那笔账上，和账在同一组改动里（网页 recordExpense）。
    private func recordAfterClose() {
        guard let a = recording else { return }
        recording = nil
        let inbox = bookStore.inbox
        bookStore.ledger.presentFromAttachment(a) { expense, changeSet in
            await inbox.file(a, to: .init(_type: .expense, id: expense.id), changeSet: changeSet,
                             message: Copy.inbox.toast.recorded)
        }
    }

    private func load(onReturn: Bool = false) async {
        async let o: Void = bookStore.overview.load()
        async let i: Void = onReturn ? bookStore.inbox.reloadOnReturn() : bookStore.inbox.reload()
        _ = await (o, i)
    }
}

struct InboxSheetRequest: Identifiable, Hashable {
    let id: String
}

private struct InboxContent: View {
    let book: Book
    let items: [Attachment]
    let open: (Attachment) -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.inbox.self
        let inbox = bookStore.inbox
        VStack(alignment: .leading, spacing: 12) {
            Text(t.intro).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            if !book.archived {
                FilePickers(cameraPrimary: true, identifier: "inbox") { inbox.uploads.add($0) }
            }
            UploadList(uploads: inbox.uploads)
            if !inbox.uploads.elsewhere.isEmpty {
                Text(Copy.ios.uploads.elsewhere).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                UploadRows(uploads: inbox.uploads, entries: inbox.uploads.elsewhere)
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 8)
        VStack(alignment: .leading, spacing: 12) {
            if items.isEmpty {
                EmptyState(message: t.empty, onAskAI: book.archived ? nil : { router.follow(.connectAI) })
            } else {
                grid
            }
            if inbox.hasMore {
                Button { Task { await inbox.loadMore() } } label: {
                    HStack(spacing: 6) {
                        if inbox.loadingMore { ProgressView() }
                        Text(t.more)
                    }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(inbox.loadingMore)
            }
            VStack(alignment: .leading, spacing: 0) {
                Text(t.aiLine).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                // 网页把「连接 AI」接在这一句后面（可点高度只有 15）；App 单独一个按钮，可点范围 44。
                Button(t.connectAi) { router.follow(.connectAI) }
                    .tpFont(.secondary, .medium)
                    .foregroundStyle(.tp(.accent))
                    .buttonStyle(.tapTarget)
                    .accessibilityIdentifier("inbox.connectAI")
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 20)
    }

    private var grid: some View {
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8, alignment: .top), count: 3),
                  alignment: .leading, spacing: 12) {
            ForEach(items, id: \.id) { a in
                let when = DateText.timestamp(a.createdAt, timeZone: book.timezone)
                VStack(alignment: .leading, spacing: 4) {
                    Button { open(a) } label: { VoucherTile(attachment: a) }
                        .buttonStyle(.plain)
                        .accessibilityLabel(Copy.inbox.item(a.filename, Copy.attachments.addedAt(when)))
                        .accessibilityIdentifier("inbox.tile.\(a.filename)")
                    Text(when).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3)).accessibilityHidden(true)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.inbox.count(items.count))
    }
}

/// 照页面的样子画的骨架（网页 InboxSkeleton）：一句说明、两个按钮、一行三格。
private struct InboxSkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(height: 19)
                HStack(spacing: 8) {
                    SkeletonBlock(width: 74, height: 44, radius: TPRadius.control)
                    SkeletonBlock(width: 72, height: 44, radius: TPRadius.control)
                }
                HStack(spacing: 8) {
                    ForEach(0..<3, id: \.self) { _ in
                        SkeletonBlock(height: 111, radius: TPRadius.control)
                    }
                }
                .padding(.top, 8)
            }
            .padding(.top, 8)
        }
        .padding(.horizontal, TPSpace.page)
        .accessibilityIdentifier("inbox.loading")
    }
}
