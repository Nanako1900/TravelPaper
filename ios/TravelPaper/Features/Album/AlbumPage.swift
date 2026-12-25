import SwiftUI

/// 图册（网页 pages/album/AlbumPage，设计文档 §7）：大家传的原图，按天、按景点。上面是筛选（全部、每一天、未归类）、
/// 按天 / 按景点、传照片；照片墙三列贴边；下面下载原图和「我删掉的」。点照片看大图；「选择」后可以多选，
/// 下载、改归属、删除。归档的书只能看和下载。
///
/// 是一个标签（`pushed` 为 nil，看 `router.albumScope`）；从日程项的「这里的照片」推入时只看那个景点，
/// 返回回到那一项（网页 backTo）。
struct AlbumPage: View {
    var pushed: AlbumScope?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var localScope: AlbumScope
    @State private var selecting = false
    @State private var selected: Set<String> = []
    @State private var viewing: AlbumViewerRequest?
    @State private var sheet: AlbumSheet?
    /// 要删的几张，等确认。
    @State private var deleting: [AlbumPhoto]?
    /// 上传面板里选的「传到哪」，只对选它时的那个范围算（网页 dest 的 key）。
    @State private var uploadPlace: (scope: AlbumScope, place: AlbumPlace)?
    @State private var export: ExportFile?
    /// 从「传照片」进来：上传面板描蓝边（网页 highlight）。
    @State private var highlight = false

    init(pushed: AlbumScope? = nil) {
        self.pushed = pushed
        _localScope = State(initialValue: pushed ?? AlbumScope())
    }

    private var scope: AlbumScope { pushed == nil ? router.albumScope : localScope }

    private func setScope(_ next: AlbumScope) {
        if pushed == nil { router.albumScope = next } else { localScope = next }
    }

    var body: some View {
        let store = bookStore.album
        let pages = store.pages(scope.filter)
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                StaleNote(resources: [bookStore.overview, pages.first, store.summary])
                    .padding(.horizontal, TPSpace.page)
                header(pages)
                // 页头和选择条之间 16（网页 flex gap-4）；选择条停在顶上时贴着顶。
                if selecting { Color.clear.frame(height: 16) }
                Section {
                    content(pages)
                } header: {
                    if selecting { selectionBar(pages) }
                }
            }
            .padding(.bottom, 32)
        }
        .pageRefresh(onReturn: { await load(refresh: false, onReturn: true) }, { await load(refresh: true) })
        .background(Color.tp(.ground))
        .modifier(AlbumTitleBar(pushed: pushed != nil))
        .task(id: scope.filter) { await load(refresh: false) }
        .onChange(of: router.albumWantsUpload, initial: true) { _, wants in if wants { consumeUpload() } }
        .sheet(item: Bindable(store).pickerRequest) { AlbumPickerSheet(request: $0, store: store) }
        .turnSheet(item: $sheet) { sheetView($0, $1) }
        .confirmsAlbumDeletion($deleting) { photos in
            Task { if await bookStore.album.delete(photos) { selected = [] } }
        }
        .fullScreenCover(item: $viewing) { request in
            if let overview = bookStore.overview.value {
                AlbumViewer(request: request, pages: pages, names: names(overview), readOnly: overview.book.archived,
                            me: overview.book.me)
                    .environment(bookStore)
            }
        }
        .exportsFile($export, toasts: env.toasts)
        .accessibilityIdentifier("album.page")
    }

    private func load(refresh: Bool, onReturn: Bool = false) async {
        let store = bookStore.album
        async let o: Void = bookStore.overview.load()
        async let a: Void = store.load(scope.filter, archived: bookStore.archived, onReturn: onReturn)
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, a, m)
        // 景点的名字和次序来自每一天的日程（网页 useAlbumNames 读每一天）。没读过的才读；下拉刷新全部重读。
        guard let overview = bookStore.overview.value else { return }
        let days = overview.days.map { bookStore.itinerary.day($0.date) }.filter { refresh || $0.value == nil }
        let loads = days.map { day in Task { await day.load() } }
        for load in loads { await load.value }
    }

    /// 从「传照片」进来：去选照片，传到这里（网页 `?upload=1` 把选照片的按钮滚到眼前）。
    /// 图册标签只在它是正在看的那一页时接；推入的那一页一出现就接。
    private func consumeUpload() {
        guard pushed != nil || (router.tab == .album && (router.paths[.album]?.isEmpty ?? true)) else { return }
        router.albumWantsUpload = false
        highlight = true
        guard !bookStore.archived else { return }
        bookStore.album.presentPicker(.library, to: currentUploadPlace)
    }

    private var currentUploadPlace: AlbumPlace {
        if let uploadPlace, uploadPlace.scope == scope { return uploadPlace.place }
        return scope.defaultPlace
    }

    private func names(_ overview: BookOverview) -> AlbumNames {
        let days = overview.days.compactMap { bookStore.itinerary.day($0.date).value }
        return AlbumNames(dates: overview.days.map(\.date), days: days, members: bookStore.ledger.named(overview.members),
                          timezone: overview.book.timezone)
    }

    // MARK: - 页头

    @ViewBuilder private func header(_ pages: AlbumPages) -> some View {
        PageTitle(eyebrow: bookStore.book?.title, title: Copy.album.title) {
            if !pages.items.isEmpty {
                Button(selecting ? Copy.album.select.done : Copy.album.select.start) {
                    selecting.toggle()
                    selected = []
                }
                .buttonStyle(.tp(.pill))
                .accessibilityIdentifier("album.select")
            }
        }
        if let summary = bookStore.album.summary.value {
            Text("\(Copy.album.count(summary.total)) · \(Copy.album.usage(AlbumLogic.formatBytes(summary.usedBytes), AlbumLogic.formatBytes(summary.quotaBytes)))")
                .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 16)
                .accessibilityIdentifier("album.usage")
        }
    }

    private func selectionBar(_ pages: AlbumPages) -> some View {
        let photos = pages.items
        let chosen = photos.filter { selected.contains($0.id) }
        let store = bookStore.album
        return AlbumSelectionBar(
            count: chosen.count, total: photos.count,
            canDelete: AlbumLogic.canDelete(chosen, me: bookStore.book?.me ?? ""),
            readOnly: bookStore.archived, zipping: store.zipping == "selection",
            onAll: { selected = chosen.count == photos.count ? [] : Set(photos.map(\.id)) },
            onDownload: {
                Task {
                    if let url = await store.zip(.ids(chosen.map(\.id)), tag: "selection") { export = ExportFile(url: url) }
                }
            },
            onMove: { sheet = .move(chosen) },
            onDelete: { deleting = chosen },
            onDone: {
                selecting = false
                selected = []
            })
    }

    // MARK: - 内容

    @ViewBuilder private func content(_ pages: AlbumPages) -> some View {
        let overview = bookStore.overview.value
        let names = overview.map(names) ?? AlbumNames(dates: [], days: [], members: [], timezone: "UTC")
        AlbumFilterChips(chips: chips(names)) { next in
            setScope(next)
            selected = []
        }
        .padding(.top, 16)
        if scope.itemID == nil {
            TPSegmented(options: [(AlbumView.day, Copy.album.view.byDay), (AlbumView.place, Copy.album.view.byPlace)],
                        selection: Binding(get: { scope.view }, set: { v in
                            var next = scope
                            next.view = v
                            setScope(next)
                        }))
                .accessibilityElement(children: .contain)
                .accessibilityLabel(Copy.album.view.label)
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 12)
        }
        uploadPanel(names).padding(.horizontal, TPSpace.page).padding(.top, 12)
        // 一个高 16 的空隙，不用 padding：墙是一串块（ForEach），padding 会加在每一块上。
        Color.clear.frame(height: 16)
        wall(pages, names: names)
        VStack(alignment: .leading, spacing: 12) {
            if !pages.items.isEmpty {
                AlbumDownloadBlock(scope: scope, zipping: bookStore.album.zipping) { tag, filter in
                    Task { if let url = await bookStore.album.zip(.filter(filter), tag: tag) { export = ExportFile(url: url) } }
                }
            }
            AlbumDeletedSection(photos: bookStore.album.deleted.value?.items ?? [],
                                restoring: bookStore.album.restoring) { p in
                Task { await bookStore.album.restore(p) }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 16)
    }

    /// 全部 · 第1天 … · （选了的景点）· 未归类（有未归类的照片时，网页 chips）。
    private func chips(_ names: AlbumNames) -> [AlbumChip] {
        let view = scope.view
        var chips = [AlbumChip(id: "all", label: Copy.album.filter.all, current: scope.isAll, scope: AlbumScope(view: view))]
        chips += names.dayChoices.map {
            AlbumChip(id: $0.date, label: $0.label, current: scope.date == $0.date && scope.itemID == nil,
                      scope: AlbumScope(date: $0.date, view: view))
        }
        if let itemID = scope.itemID {
            chips.append(AlbumChip(id: "item", label: names.place(itemID) ?? Copy.album.group.goneItem, current: true,
                                   scope: nil))
        }
        if (bookStore.album.summary.value?.unsorted ?? 0) > 0 || scope.unsorted {
            chips.append(AlbumChip(id: "unsorted", label: Copy.album.filter.unsorted, current: scope.unsorted,
                                   scope: AlbumScope(unsorted: true, view: view)))
        }
        return chips
    }

    @ViewBuilder private func uploadPanel(_ names: AlbumNames) -> some View {
        if bookStore.archived {
            Text(Copy.album.upload.archived).tpFont(.secondary).foregroundStyle(.tp(.ink3))
        } else {
            let store = bookStore.album
            let place = currentUploadPlace
            AlbumUploadPanel(
                destination: names.placeLabel(place), uploads: store.uploads,
                pickFailed: store.pickFailed, onPickFailedSeen: { store.clearPickFailed() }, pending: store.leftOver,
                givingUp: store.givingUp, pendingError: store.pendingError, offline: !env.network.isOnline,
                highlight: highlight,
                onChange: { sheet = .destination(place) },
                onPick: { store.presentPicker($0, to: place) },
                onGiveUp: { p in Task { await store.giveUp(p) } },
                onRetry: { store.queue.retry($0.key) },
                onRemove: { item in Task { await store.queue.remove(item.key) } },
                onClearDone: { store.queue.clearFinished(book: store.bookID) })
        }
    }

    @ViewBuilder private func wall(_ pages: AlbumPages, names: AlbumNames) -> some View {
        let photos = pages.items
        if pages.first.value == nil, let error = pages.first.error {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await load(refresh: false) } }
                .padding(.horizontal, TPSpace.page)
        } else if pages.first.value == nil {
            AlbumWallSkeleton()
        } else if photos.isEmpty {
            Card(dashed: true) {
                Text(scope.isAll ? Copy.album.empty : Copy.album.emptyFiltered)
                    .tpFont(.control).foregroundStyle(.tp(.ink2))
            }
            .padding(.horizontal, TPSpace.page)
            .accessibilityIdentifier("album.empty")
        } else {
            let groups = AlbumLogic.group(photos, itemOrder: names.itemOrder)
            let view: AlbumView = scope.itemID != nil ? .day : scope.view
            ForEach(AlbumLogic.blocks(groups, view: view, flat: scope.itemID != nil)) { block in
                AlbumWallBlockView(block: block, names: names, selecting: selecting, selected: selected,
                                   thumbPath: { bookStore.album.path($0, "thumb") }) { photo in
                    if selecting {
                        if selected.contains(photo.id) { selected.remove(photo.id) } else { selected.insert(photo.id) }
                    } else {
                        viewing = AlbumViewerRequest(id: photo.id)
                    }
                }
            }
            if pages.hasMore {
                // 滚到底接着取（网页 IntersectionObserver），也可以点。
                Button(Copy.album.loadMore) { Task { await pages.loadMore() } }
                    .buttonStyle(.tp(.secondary))
                    .disabled(pages.loadingMore)
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 16)
                    .onAppear { Task { await pages.loadMore() } }
            }
        }
    }

    @ViewBuilder private func sheetView(_ sheet: AlbumSheet, _ turn: SheetTurn) -> some View {
        let names = bookStore.overview.value.map(names) ?? AlbumNames(dates: [], days: [], members: [], timezone: "UTC")
        switch sheet {
        case .reader:
            // 只在大图上打开（`AlbumViewer`）。
            EmptyView()
        case .destination(let place):
            DestinationSheet(mode: .upload, title: Copy.album.dest.title, initial: place, names: names, busy: false) { p in
                uploadPlace = (scope, p)
                turn.close()
            }
            .environment(bookStore)
        case .move(let photos):
            DestinationSheet(mode: .move, title: Copy.album.dest.moveTitle(photos.count),
                             initial: AlbumPlace.current(of: photos.first), names: names,
                             busy: bookStore.album.writing) { place in
                Task {
                    if await bookStore.album.move(photos, to: place) {
                        turn.close()
                        selected = []
                    }
                }
            }
            .environment(bookStore)
        }
    }
}

/// 图册标签的第一页不显示导航栏（标题在页面里）；推入的那一页用系统的返回（网页 PageHeader 的 backTo）。
private struct AlbumTitleBar: ViewModifier {
    let pushed: Bool

    func body(content: Content) -> some View {
        if pushed {
            content.navigationTitle("").navigationBarTitleDisplayMode(.inline)
        } else {
            content.toolbar(.hidden, for: .navigationBar)
        }
    }
}

/// 照片墙的骨架：三列 12 个中性底的方格（网页 WallSkeleton）。
struct AlbumWallSkeleton: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        LazyVGrid(columns: AlbumWallBlockView.columns(dynamicTypeSize), spacing: 2) {
            ForEach(0..<12, id: \.self) { _ in Color.tp(.muted).aspectRatio(1, contentMode: .fit) }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Copy.common.loading)
    }
}
