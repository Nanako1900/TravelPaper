import SwiftUI

/// 写一组改动时要用到的：谁是谁、书的时区、能不能写。
struct ActivityContext {
    let people: People
    let timeZone: String
    let readOnly: Bool
}

/// 动态（网页 pages/activity/ActivityPage，产品设计 §9.4）：谁改了什么。上面是等确认的 AI 改动（只有让 AI 改的那个人
/// 本人能生效或丢弃），下面是改动组（手动的一次一行，AI 的和多处的一组，可以展开、整组撤回或撤回其中几处），
/// 最下面是回收站。从今天页的提醒推入（等确认的提醒直接滚到「等确认」）。
struct ActivityPage: View {
    var scrollToHeld = false
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var scrolled = false

    var body: some View {
        let store = bookStore.activity
        let overview = bookStore.overview
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    PageTitle(title: Copy.activity.title)
                    Text(Copy.activity.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        .padding(.horizontal, TPSpace.page).padding(.top, 8)
                    StaleNote(resources: [overview, store.feed, store.held])
                        .padding(.horizontal, TPSpace.page).padding(.top, 8)
                    if let value = overview.value {
                        ActivityContent(overview: value, context: context(value))
                    } else if let failed = overview.error {
                        if failed.isNoAccess {
                            Color.clear.frame(height: 1).onAppear { router.leaveBook(because: failed) }
                        } else {
                            ErrorState(error: failed, offline: !env.network.isOnline) { Task { await load() } }
                                .padding(.horizontal, TPSpace.page).padding(.top, 16)
                        }
                    } else {
                        ActivitySkeleton()
                    }
                }
                .padding(.bottom, 28)
            }
            // 等确认那一块要等概览、改动列表、等确认都读到才出来（`ActivityContent`）：出来了再滚。
            .onChange(of: heldShown) { reveal(proxy) }
            .onAppear { reveal(proxy) }
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
        .accessibilityIdentifier("activity.page")
    }

    private func context(_ overview: BookOverview) -> ActivityContext {
        let book = overview.book
        return ActivityContext(
            people: People(me: book.me, members: bookStore.ledger.named(overview.members),
                           book: MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)),
            timeZone: book.timezone, readOnly: book.archived)
    }

    /// 等确认的组已经显示出来了（`ActivityContent` 的条件，加上有等确认的组）。
    private var heldShown: Bool {
        let store = bookStore.activity
        func loaded<V>(_ r: Resource<V>) -> Bool { r.value != nil || r.error != nil }
        return bookStore.overview.value != nil && loaded(store.feed) && loaded(store.held) && !store.heldItems.isEmpty
    }

    /// 从「等确认」的提醒进来：等确认的组出来以后滚过去一次（网页 `#held`）。
    private func reveal(_ proxy: ScrollViewProxy) {
        guard scrollToHeld, !scrolled, heldShown else { return }
        scrolled = true
        Task { @MainActor in
            await Task.yield()
            proxy.scrollTo(ActivityHeldSection.anchor, anchor: .top)
        }
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let a: Void = bookStore.activity.load()
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, a, m)
    }
}

/// 名字下面的骨架：三块卡片（网页 ListSkeleton）。
private struct ActivitySkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(spacing: 12) {
                ForEach(0..<3, id: \.self) { _ in SkeletonBlock(height: 140, radius: TPRadius.card) }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 24)
    }
}

private struct ActivityContent: View {
    let overview: BookOverview
    let context: ActivityContext
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let store = bookStore.activity
        if let base = overview.book.baseline {
            Button(Copy.activity.compareFinal) { router.follow(.compare(from: base.snapshotId)) }
                .buttonStyle(.tp(.link))
                .padding(.horizontal, TPSpace.page)
                .accessibilityIdentifier("activity.compareFinal")
        }
        // 两份一起等：等确认的后到会把列表往下推（网页 firstLoad(feed) || firstLoad(held)）。
        if firstLoad(store.feed) || firstLoad(store.held) {
            ActivitySkeleton()
        } else {
            ActivityHeldSection(context: context)
            ActivityFeedSection(context: context)
            TrashSection(context: context)
        }
    }

    private func firstLoad<V>(_ r: Resource<V>) -> Bool { r.value == nil && r.error == nil }
}

/// 等确认（网页 HeldSection）：琥珀边的卡片，每一组一行。
struct ActivityHeldSection: View {
    static let anchor = "activity.held"
    let context: ActivityContext
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let store = bookStore.activity
        let items = store.heldItems
        if let error = store.held.error, store.held.value == nil {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.held.load() } }
                .padding(.horizontal, TPSpace.page).padding(.top, 20)
        } else if !items.isEmpty || store.confirmed != nil {
            VStack(alignment: .leading, spacing: 12) {
                SectionHeader(title: Copy.activity.held.heading)
                Text(Copy.activity.held.body).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                if let done = store.confirmed { ConfirmOutcomeNote(done: done) }
                if !items.isEmpty {
                    Card.list(border: .attentionSoft) {
                        ForEach(Array(items.enumerated()), id: \.element.id) { i, cs in
                            HeldGroupRow(cs: cs, context: context)
                            if i < items.count - 1 { TPDivider() }
                        }
                    }
                }
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 24)
            .id(Self.anchor)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier(Self.anchor)
        }
    }
}

/// 改动组的列表（网页 FeedSection）：空的书一句话，往后翻「再看更早的」。
private struct ActivityFeedSection: View {
    let context: ActivityContext
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let store = bookStore.activity
        let items = store.items
        VStack(alignment: .leading, spacing: 12) {
            if let error = store.feed.error, store.feed.value == nil {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.feed.load() } }
            }
            if store.feed.value != nil, store.held.value != nil, items.isEmpty, store.heldItems.isEmpty {
                EmptyState(message: Copy.activity.empty)
            }
            if !items.isEmpty {
                Card.list {
                    ForEach(Array(items.enumerated()), id: \.element.id) { i, cs in
                        ChangeGroupRow(cs: cs, context: context)
                        if i < items.count - 1 { TPDivider() }
                    }
                }
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("activity.feed")
            }
            if store.hasMore {
                Button(store.loadingMore ? Copy.activity.loadingMore : Copy.activity.loadMore) {
                    Task { await store.loadMore() }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(store.loadingMore)
                .accessibilityIdentifier("activity.loadMore")
            } else if store.reachedEnd {
                Text(Copy.activity.end).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 24)
    }
}

/// 回收站（网页 TrashSection）：30 天内删掉的，每一样「恢复」。
private struct TrashSection: View {
    let context: ActivityContext
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let store = bookStore.activity
        let items = store.trash.value?.items ?? []
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: Copy.activity.trash.heading)
            Text(Copy.activity.trash.body).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            if store.trash.value == nil, store.trash.error == nil {
                SkeletonBlock(height: 64)
            }
            if let error = store.trash.error, store.trash.value == nil {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.trash.load() } }
            }
            if store.trash.value != nil, items.isEmpty {
                Text(Copy.activity.trash.empty).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            if !items.isEmpty {
                Card.list {
                    ForEach(Array(items.enumerated()), id: \.element.id) { i, entry in
                        TrashRow(entry: entry, context: context)
                        if i < items.count - 1 { TPDivider() }
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 32)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("activity.trash")
    }
}

private struct TrashRow: View {
    let entry: TrashEntry
    let context: ActivityContext
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let title = Self.title(entry)
        AdaptiveStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                Text(Self.when(entry, context)).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            if !context.readOnly {
                Button(Copy.activity.trash.restore) { Task { await bookStore.activity.restore(entry) } }
                    .buttonStyle(.tp(.secondary))
                    .disabled(bookStore.activity.restoringTrash)
                    .accessibilityLabel(Copy.activity.trash.restoreLabel(title))
                    .accessibilityIdentifier("activity.trash.restore.\(entry.id)")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }

    /// 「日程 · 早市」，没有标题时「一条路段」。
    static func title(_ entry: TrashEntry) -> String {
        let word = ChangeDescribe.entityWord(entry.entity.rawValue)
        if let title = entry.title, !title.isEmpty { return "\(word)\(Copy.ui.diff.contextSeparator)\(title)" }
        return Copy.activity.untitled(word)
    }

    /// 「小禾删于 12/18 22:30 · 1/17 前可以恢复」
    static func when(_ entry: TrashEntry, _ context: ActivityContext) -> String {
        let who = ChangeDescribe.actorLabel(ChangeBy(memberID: entry.deletedByMemberId), context.people)
        let until = DateText.monthDay(DateText.date(of: entry.expiresAt, timeZone: context.timeZone))
        return Copy.activity.trash.deletedBy(who, DateText.timestamp(entry.deletedAt, timeZone: context.timeZone))
            + Copy.ui.diff.contextSeparator + Copy.activity.trash.restorableUntil(until)
    }
}
