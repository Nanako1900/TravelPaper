import SwiftUI

/// 自由页面（网页 pages/book/PagesPage，产品设计 §7.3）：按次序列出，加、改、上移下移、删，都能撤回。
/// 冲突留在那一行上。归档的书只看。
struct PagesPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var editing: PageEditing?

    var body: some View {
        let t = Copy.book.pages.self
        let store = bookStore.pages
        let list = store.list
        let canWrite = bookStore.book.map { !$0.archived } ?? false
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    PageTitle(title: t.title) {
                        if canWrite, list.value?.items.isEmpty == false {
                            Button(t.add) { editing = .new }
                                .buttonStyle(.tp(.primary))
                                .accessibilityIdentifier("pages.add")
                        }
                    }
                    Text(t.intro).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                        .padding(.horizontal, TPSpace.page).padding(.vertical, 16)
                    BookGate { overview in
                        VStack(alignment: .leading, spacing: 12) {
                            StaleNote(resource: list)
                            ResourceView(resource: list, scope: .part) {
                                BookPagesSkeleton(heights: [96, 96])
                            } content: { value in
                                content(value.items, overview: overview, canWrite: canWrite)
                            }
                        }
                        .padding(.horizontal, TPSpace.page)
                    }
                }
                .padding(.bottom, 28)
            }
            // 冲突出现在那一行上：滚到看得见的地方。
            .onChange(of: store.conflict?.theirs.id) { _, id in if let id { proxy.scrollTo(id, anchor: .center) } }
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh { await load() }
        .task { await load() }
        .turnSheet(item: $editing) { target, turn in
            PageEditorSheet(page: target.page, draft: store.draft(target.page), dates: bookStore.overview.value?.days.map(\.date) ?? [],
                            close: turn.close)
                .environment(bookStore)
        }
        // 人自己关掉面板（或者存好了）才走到这里；登录过期、跟着链接离开时整页都没了，草稿留着。
        .onChange(of: editing) { old, new in
            if new == nil, let old, env.session.account != nil { store.forget(old.page?.id) }
        }
        .accessibilityIdentifier("pages.page")
    }

    @ViewBuilder private func content(_ pages: [Page], overview: BookOverview, canWrite: Bool) -> some View {
        if pages.isEmpty {
            EmptyState(message: Copy.book.pages.empty,
                       onAskAI: canWrite ? { router.follow(.connectAI) } : nil,
                       onAdd: canWrite ? { editing = .new } : nil)
        } else {
            let members = bookStore.ledger.named(overview.members)
            Card.list {
                VStack(spacing: 0) {
                    ForEach(pages, id: \.id) { page in
                        PageRow(page: page, pages: pages, members: members, timezone: overview.book.timezone,
                                canWrite: canWrite, divider: page.id != pages.last?.id) { editing = .page(page) }
                            .id(page.id)
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Copy.book.pages.listLabel)
        }
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let p: Void = bookStore.pages.list.load()
        // 改过这一页的人可能已经退出了：名字在全部同行人里。
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, p, m)
    }
}

/// 开着的编辑面板：新的一页，或者改哪一页（点「改」时看到的那一版）。
enum PageEditing: Identifiable, Equatable {
    case new
    case page(Page)

    var id: String { page?.id ?? "new" }

    var page: Page? {
        if case .page(let p) = self { return p }
        return nil
    }
}

/// 一页：标题和标签（原文、挂在哪一天）、两行摘要、谁什么时候改过、冲突、「改 上移 下移 删除」。
private struct PageRow: View {
    let page: Page
    let pages: [Page]
    let members: [Member]
    let timezone: String
    let canWrite: Bool
    let divider: Bool
    let edit: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(ToastCenter.self) private var toasts

    var body: some View {
        let t = Copy.book.pages.self
        VStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 8) {
                FlowRow(spacing: 8, centered: true) {
                    Text(page.title).tpFont(.emphasis, .semibold).foregroundStyle(.tp(.ink))
                        .accessibilityAddTraits(.isHeader)
                        .accessibilityIdentifier("pages.title.\(page.title)")
                    if page.kind == .original { StatusTag(text: t.original) }
                    if let day = page.pinnedDate { StatusTag(text: t.pinnedTo(DateText.dayLabel(day)), tone: .accent) }
                }
                let excerpt = PageForm.excerpt(page)
                if !excerpt.isEmpty {
                    Text(excerpt).tpFont(.secondary).foregroundStyle(.tp(.ink2)).lineLimit(2)
                        .accessibilityIdentifier("excerpt") // 只露个头，全文点开看（无障碍检查认这个名字）
                }
                Text(t.lastBy(name(page.updatedByMemberId) ?? Copy.book.reader.untitledMember,
                              DateText.timestamp(page.updatedAt, timeZone: timezone)))
                    .tpFont(.label).foregroundStyle(.tp(.ink3))
                conflict
                if canWrite { actions }
            }
            .padding(.vertical, 14).padding(.horizontal, TPSpace.card)
            .frame(maxWidth: .infinity, alignment: .leading)
            if divider { TPDivider() }
        }
    }

    private func name(_ id: String) -> String? { members.first { $0.id == id }?.name }

    @ViewBuilder private var conflict: some View {
        let store = bookStore.pages
        if let c = store.conflict(on: page.id) {
            ConflictNotice(by: name(c.theirs.updatedByMemberId), theirs: Copy.book.pages.theirs(c.theirs.title),
                           useTheirs: { Task { await store.useTheirs(page.id) } },
                           keepMine: { Task { say(await store.useMine(page.id)) } })
                .disabled(store.busy)
                .accessibilityIdentifier("pages.conflict")
        }
    }

    private var actions: some View {
        let t = Copy.book.pages.self
        let store = bookStore.pages
        // 冲突还没选时这一页先不能再改：不然没选的那份字就没了。
        let blocked = store.busy || store.conflict(on: page.id) != nil
        let up = PageForm.moveTarget(pages, id: page.id, .up)
        let down = PageForm.moveTarget(pages, id: page.id, .down)
        return FlowRow(spacing: 8) {
            Button(t.editShort, action: edit)
                .buttonStyle(.tp(.secondary)).disabled(blocked)
                .accessibilityLabel(t.edit(page.title))
            button(t.up, label: t.moveUp(page.title), write: up.map { .move(page, after: $0.after) })
            button(t.down, label: t.moveDown(page.title), write: down.map { .move(page, after: $0.after) })
            button(t.removeShort, label: t.remove(page.title), write: .delete(page))
        }
    }

    /// `write` 为 nil：挪不动，灰着。
    private func button(_ title: String, label: String, write: BookPagesStore.Write?) -> some View {
        let store = bookStore.pages
        return BusyButton(title: title, busy: write != nil && store.pending == write) {
            guard let write else { return }
            Task { say(await store.run(write)) }
        }
        .disabled(store.busy || write == nil || store.conflict(on: page.id) != nil)
        .accessibilityLabel(label)
    }

    private func say(_ outcome: BookPagesStore.Outcome) {
        if case .failed(let why) = outcome { toasts.show(why) }
    }
}

/// 旅书标签下几页的骨架：几块卡片。
struct BookPagesSkeleton: View {
    let heights: [CGFloat]

    var body: some View {
        SkeletonPage {
            VStack(spacing: 12) {
                ForEach(Array(heights.enumerated()), id: \.offset) { SkeletonBlock(height: $1, radius: TPRadius.card) }
            }
        }
    }
}
