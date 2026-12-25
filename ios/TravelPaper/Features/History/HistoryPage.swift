import SwiftUI

/// 历史（网页 pages/history/HistoryPage，产品设计 §10）：和定稿相比改了多少，对比（选两版或一版和现在，只看 AI 改的，
/// 恢复一处、一组），各版（和现在比、设为定稿、整版恢复），右上「存一版」。从今天、动态、行程推入；
/// 带着对比条件进来时（网页 `#compare`）滚到对比。
struct HistoryPage: View {
    /// 进来时要看的对比（nil：默认的，定稿和现在）。
    var initial: CompareParams?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var params = CompareParams()
    @State private var sheet: HistorySheet?
    /// 换了对比条件之后要滚到对比（网页 scrollIntoView）。
    @State private var scrollRequest = 0
    @State private var started = false

    var body: some View {
        let store = bookStore.history
        let overview = bookStore.overview
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    PageTitle(title: Copy.history.title)
                    Text(Copy.history.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        .padding(.horizontal, TPSpace.page).padding(.top, 8)
                    StaleNote(resources: [overview, store.snapshots])
                        .padding(.horizontal, TPSpace.page).padding(.top, 8)
                    if let value = overview.value, let list = store.snapshots.value {
                        HistoryContent(overview: value, snapshots: list.items, params: $params,
                                       sheet: $sheet, showCompare: showCompare)
                    } else if let failed = overview.value == nil ? overview.error : store.snapshots.error {
                        if failed.isNoAccess, overview.value == nil {
                            Color.clear.frame(height: 1).onAppear { router.leaveBook(because: failed) }
                        } else {
                            ErrorState(error: failed, offline: !env.network.isOnline) { Task { await load() } }
                                .padding(.horizontal, TPSpace.page).padding(.top, 16)
                        }
                    } else {
                        HistorySkeleton()
                    }
                }
                .padding(.bottom, 40)
            }
            .onChange(of: scrollRequest) { reveal(proxy) }
            .onChange(of: store.snapshots.value != nil) { if initial != nil { reveal(proxy) } }
            .onAppear { if initial != nil { reveal(proxy) } }
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let book = bookStore.book, !book.archived {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(Copy.history.save) { sheet = .save }
                        .tpFont(.control, .semibold)
                        .accessibilityIdentifier("history.save")
                }
            }
        }
        .pageRefresh { await load() }
        .task {
            if !started {
                started = true
                if let initial { params = initial }
                store.clearOutcome()
            }
            await load()
        }
        .turnSheet(item: $sheet) { sheet, turn in
            switch sheet {
            case .save:
                SaveVersionSheet(done: turn.close)
            case .restore(let snapshot, let name):
                RestoreVersionSheet(snapshot: snapshot, name: name) {
                    turn.close()
                    params = CompareParams(from: snapshot.id, ai: params.ai)
                }
            }
        }
        .accessibilityIdentifier("history.page")
    }

    private func showCompare(_ next: CompareParams) {
        params = next
        scrollRequest += 1
    }

    private func reveal(_ proxy: ScrollViewProxy) {
        guard bookStore.history.snapshots.value != nil else { return }
        Task { @MainActor in
            await Task.yield()
            withAnimation(.tpScroll) { proxy.scrollTo(ComparePanel.anchor, anchor: .top) }
        }
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        // 各版和读过的对比一起重新取（回到这一页、下拉刷新：别处可能改过）。
        async let s: Void = bookStore.history.reload()
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, s, m)
    }
}

enum HistorySheet: Identifiable {
    case save
    case restore(Snapshot, name: String)

    var id: String {
        switch self {
        case .save: "save"
        case .restore(let s, _): "restore-\(s.id)"
        }
    }
}

/// 标题和说明是真的，定稿的横幅和对比是骨架（网页 HistorySkeleton）。
private struct HistorySkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 16) {
                SkeletonBlock(height: 120, radius: TPRadius.card)
                SkeletonBlock(width: 64, height: 24)
                SkeletonBlock(height: 220, radius: TPRadius.card)
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 16)
    }
}

private struct HistoryContent: View {
    let overview: BookOverview
    let snapshots: [Snapshot]
    @Binding var params: CompareParams
    @Binding var sheet: HistorySheet?
    let showCompare: (CompareParams) -> Void
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let book = overview.book
        let store = bookStore.history
        let members = bookStore.ledger.named(overview.members)
        let names = NameContext(me: book.me, names: Dictionary(members.map { ($0.id, $0.name) }) { a, _ in a },
                                timeZone: book.timezone)
        let people = People(me: book.me, names: names.names,
                            book: MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency))
        let from = params.from ?? HistoryLogic.defaultFrom(snapshots)?.id
        let compare = from.map { store.compare(from: $0, params: params) }
        // 第一次对比和页面一起等：后到的话会把「各版」往下推。之后换条件只在对比那一块里转圈。
        let firstCompareLoading = compare.map { $0.value == nil && $0.error == nil } == true && !store.anyCompared
        BaselineBanner(book: book, names: names) { ai in
            showCompare(CompareParams(from: book.baseline?.snapshotId, ai: ai))
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 16)
        // 对比在这里取（对比那一块第一次要等它取到才出现）；换了条件就取新的。
        .task(id: from.map { params.keyPart(from: $0) }) { await compare?.load() }
        if firstCompareLoading {
            SkeletonPage {
                VStack(alignment: .leading, spacing: 16) {
                    SkeletonBlock(width: 64, height: 24)
                    SkeletonBlock(height: 420, radius: TPRadius.card)
                }
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 24)
        } else {
            if let from, let compare {
                ComparePanel(overview: overview, people: people, names: names, snapshots: snapshots, from: from,
                             compare: compare, params: $params)
            }
            VersionList(snapshots: snapshots, names: names, readOnly: book.archived, busy: store.busy,
                        onCompare: { showCompare(CompareParams(from: $0.id, ai: params.ai)) },
                        onSetFinal: { s in
                            Task {
                                await store.setFinal(s, displayName: HistoryLogic.snapshotName(s, names),
                                                     previous: snapshots.first { $0.isCurrentFinal })
                            }
                        },
                        onRestore: { sheet = .restore($0, name: HistoryLogic.snapshotName($0, names)) })
        }
    }
}

/// 「小禾定稿于 11/29 · 之后改了 6 处，其中 5 处经 AI」和看改了什么（网页 BaselineBanner，产品设计 §10.3）。
private struct BaselineBanner: View {
    let book: Book
    let names: NameContext
    let onView: (Bool) -> Void

    var body: some View {
        let t = Copy.history.baseline.self
        if let base = book.baseline {
            Card {
                VStack(alignment: .leading, spacing: 8) {
                    StatusTag(text: HistoryLogic.finalOn(base, names), tone: .accent)
                    Text(base.changesSince == 0 ? t.same
                         : HistoryLogic.changedSince(total: base.changesSince, ai: base.aiChangesSince))
                        .tpFont(.emphasis, .semibold).foregroundStyle(.tp(.ink))
                    if base.changesSince > 0 {
                        FlowRow(spacing: 8) {
                            Button(t.view) { onView(false) }.buttonStyle(.tp(.primary))
                                .accessibilityIdentifier("history.baseline.view")
                            if base.aiChangesSince > 0 {
                                Button(t.viewAi) { onView(true) }.buttonStyle(.tp(.secondary))
                                    .accessibilityIdentifier("history.baseline.viewAi")
                            }
                        }
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(t.heading)
        } else {
            Card {
                VStack(alignment: .leading, spacing: 4) {
                    Text(t.noFinal).tpFont(.emphasis, .semibold).foregroundStyle(.tp(.ink))
                    Text(t.noFinalBody).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                }
            }
        }
    }
}

/// 各版（网页 VersionList）：自动的和起了名字的，谁、什么时候、和现在差几处，哪一版是定稿，每一版能做什么。
private struct VersionList: View {
    let snapshots: [Snapshot]
    let names: NameContext
    let readOnly: Bool
    let busy: Bool
    let onCompare: (Snapshot) -> Void
    let onSetFinal: (Snapshot) -> Void
    let onRestore: (Snapshot) -> Void

    var body: some View {
        let t = Copy.history.versions.self
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: t.heading)
            if snapshots.isEmpty {
                EmptyState(message: t.empty)
            } else {
                Card.list {
                    ForEach(Array(snapshots.enumerated()), id: \.element.id) { i, s in
                        row(s)
                        if i < snapshots.count - 1 { TPDivider() }
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 32)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("history.versions")
    }

    private func row(_ s: Snapshot) -> some View {
        let t = Copy.history.versions.self
        let name = HistoryLogic.snapshotName(s, names)
        let when = DateText.timestamp(s.createdAt, timeZone: names.timeZone)
        let who = s.createdByMemberId.map { t.by(HistoryLogic.personName($0, names), when) } ?? t.at(when)
        return VStack(alignment: .leading, spacing: 6) {
            FlowRow(spacing: 8, centered: true) {
                Text(name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                if s.isCurrentFinal { StatusTag(text: t.current, tone: .accent) }
                if HistoryLogic.pastFinal(s) { StatusTag(text: t.pastFinal) }
                if HistoryLogic.isAuto(s) { StatusTag(text: t.auto) }
            }
            .accessibilityElement(children: .combine)
            Text(who + Copy.ui.diff.contextSeparator + HistoryLogic.diffToNow(s.diffToNow))
                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
            FlowRow(spacing: 8, centered: true) {
                if s.diffToNow > 0 {
                    Button(t.compare) { onCompare(s) }.buttonStyle(.tp(.secondary))
                        .accessibilityIdentifier("history.version.compare")
                }
                if !readOnly, !s.isCurrentFinal {
                    Button(t.setFinal) { onSetFinal(s) }.buttonStyle(.tp(.secondary)).disabled(busy)
                        .accessibilityIdentifier("history.setFinal.\(s.id)")
                }
                if !readOnly, s.diffToNow > 0 {
                    Button(t.restore) { onRestore(s) }.buttonStyle(.tp(.link)).padding(.horizontal, 8).disabled(busy)
                        .accessibilityIdentifier("history.restore.\(s.id)")
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("history.version.\(s.id)")
    }
}
