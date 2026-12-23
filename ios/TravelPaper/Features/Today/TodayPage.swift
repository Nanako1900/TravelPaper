import SwiftUI

/// 书里的「今天」（网页 pages/today/TodayPage）。按目的地的日期分三个阶段（产品设计 §2）：出发前、路上、
/// 回来后。每个阶段都有和这本书有关的提醒，路上时排在「下一站」后面；回程当天和前一天有「出境前先办退税」。
struct TodayPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var store: TodayStore?
    @State private var scrolled = false

    var body: some View {
        GeometryReader { geo in
            let screen = geo.size.height + geo.safeAreaInsets.top + geo.safeAreaInsets.bottom
            // 网页 clamp(264px, 40svh, 340px)
            let hero = min(max(264, screen * 0.4), 340)
            ScrollViewReader { proxy in
                ScrollView {
                    if let store {
                        TodayContent(heroHeight: hero, topInset: geo.safeAreaInsets.top) {
                            withAnimation(.tpScroll) { proxy.scrollTo(TodayAnchor.reminders, anchor: .top) }
                        }
                        .environment(store)
                        .padding(.bottom, 28)
                    }
                }
            }
            .scrollIndicators(.hidden)
            .pageRefresh { await refresh() }
            .onScrollGeometryChange(for: Bool.self) { $0.contentOffset.y + $0.contentInsets.top > 1 } action: { _, now in
                scrolled = now
            }
            // 往下滚之后，状态栏后面是底色，内容不从字底下穿过去（没滚时封面一直画到屏幕顶）。
            .overlay(alignment: .top) {
                Color.tp(.ground)
                    .frame(height: geo.safeAreaInsets.top)
                    .offset(y: -geo.safeAreaInsets.top)
                    .opacity(scrolled ? 1 : 0)
                    .tpAnimation(0.15, value: scrolled)
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
            }
        }
        .background(Color.tp(.ground))
        .toolbar(.hidden, for: .navigationBar)
        .toolbarColorScheme(coverOnTop ? .dark : nil, for: .navigationBar)
        .task(id: bookStore.bookID) {
            if store?.bookID != bookStore.bookID {
                store = TodayStore(bookID: bookStore.bookID, env: env, bookings: bookStore.bookings.list,
                                   itinerary: bookStore.itinerary, ledger: bookStore.ledger)
            }
            await store?.attention.load()
        }
    }

    /// 封面在状态栏后面（没往下滚）时，状态栏用白字。
    private var coverOnTop: Bool { bookStore.book?.coverPhotoId != nil && !scrolled }

    private func refresh() async {
        guard let store else { return }
        async let overview: Void = bookStore.overview.load()
        async let attention: Void = store.attention.load()
        async let bookings: Void = store.bookings.load()
        _ = await (overview, attention, bookings)
        if let today = bookStore.today(now: env.clock.now()) {
            await store.day(today.date).load()
            if let start = bookStore.book?.startDate { await store.day(start).load() }
            if let end = bookStore.book?.endDate, TodayLogic.departureCountdown(today: today.date, departure: end) != nil {
                await store.taxRefunds.load()
            }
            if today.phase == .after {
                await store.balances.load()
                await store.settlement.load()
            }
        }
    }
}

/// 页面本身：书的概览没读到时是骨架或出错；提醒第一次还没回来时也先是骨架（它在页面上方，晚到会把页面往下推）。
private struct TodayContent: View {
    let heroHeight: CGFloat
    let topInset: CGFloat
    let showReminders: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(TodayStore.self) private var store

    var body: some View {
        let overview = bookStore.overview
        if let value = overview.value, !(store.attention.value == nil && store.attention.error == nil) {
            VStack(alignment: .leading, spacing: 0) {
                StaleNote(resource: overview).padding(.horizontal, TPSpace.page)
                TodayFrame(book: value.book, members: value.members, heroHeight: heroHeight, topInset: topInset) {
                    TodayPhases(overview: value, now: env.clock.now(), showReminders: showReminders)
                }
            }
            .tpAnimation(0.2, value: store.attention.value?.items.count)
            #if DEBUG
            .onAppear { LaunchClock.contentAppeared() }
            #endif
        } else if overview.value == nil, let error = overview.error {
            if !error.isNoAccess {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await overview.load() } }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 32)
            }
        } else {
            TodaySkeleton(book: overview.value?.book, heroHeight: heroHeight, topInset: topInset)
        }
    }
}

/// 三个阶段各自的内容。
private struct TodayPhases: View {
    let overview: BookOverview
    let now: Date
    let showReminders: () -> Void

    var body: some View {
        let book = overview.book
        let today = DateText.today(in: book.timezone, now: now)
        switch BookPhase.on(start: book.startDate, end: book.endDate, today: today) {
        case .before:
            Countdown(overview: overview, today: today)
            AttentionCard(overview: overview, withoutInbox: true)
            InboxCard(count: overview.counts.inbox)
            CompareCard(book: book)
            MyBookings(overview: overview)
            DepartureDay(book: book)
        case .during:
            OnTheRoad(overview: overview, today: today, showReminders: showReminders)
        case .after:
            AfterTrip(overview: overview, today: today)
            AttentionCard(overview: overview)
        }
    }
}

/// 照路上那天的今天页一块一块地画（页头、封面、当天的标题、和你有关、下一站），内容到了不跳
/// （网页 TodaySkeleton）。书的概览已经有了（只在等提醒）并且有封面时，封面的框和底色照页面画。
struct TodaySkeleton: View {
    let book: Book?
    let heroHeight: CGFloat
    let topInset: CGFloat

    var body: some View {
        let cover = book?.coverPhotoId != nil
        SkeletonPage {
            if cover {
                header(cover: true)
                    .frame(minHeight: heroHeight * 0.66 - 24, alignment: .top)
                    .background(alignment: .top) {
                        HeroBackdrop(topInset: topInset).frame(height: heroHeight + topInset).offset(y: -topInset)
                    }
            } else {
                header(cover: false)
                // 「加封面」那一行的位置（归档的书没有）。
                if book?.archived != true { Color.clear.frame(height: TPSpace.target).padding(.top, 12) }
            }
            VStack(alignment: .leading, spacing: 6) {
                SkeletonBlock(width: 160, height: 17, radius: 999)
                SkeletonBlock(width: 208, height: 42)
                SkeletonBlock(width: 96, height: 21)
            }
            .phaseBlock()
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 80, height: 24)
                SkeletonBlock(height: 93, radius: TPRadius.card)
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 24)
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 80, height: 24)
                SkeletonBlock(height: 157, radius: TPRadius.card)
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 20)
        }
        .accessibilityIdentifier("today.loading")
    }

    private func header(cover: Bool) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 8) {
                SkeletonBlock(width: 64, height: 13, radius: 999)
                SkeletonBlock(width: 112, height: 18)
            }
            Spacer(minLength: 0)
            HStack(spacing: 10) {
                SkeletonBlock(width: 72, height: 30, radius: TPRadius.pill)
                SkeletonBlock(width: 64, height: cover ? 32 : TPSpace.target, radius: TPRadius.pill)
            }
        }
        .padding(.top, 16)
        .padding(.horizontal, TPSpace.page)
    }
}

/// 旅行期间悬浮在书里每一页上的「拍一张」「记一笔」（网页 features/onTheRoad/OnTheRoadActions）：
/// 归档的书没有。挂在每个标签的导航栈上，内容可以从它下面滚过去；每一页自己用 `onTheRoadRoom()` 在底部空出它的高度，
/// 页尾能滚到它上面。字号到辅助功能那几档时按钮很大，它后面铺满底色：下面的字不会露一半、压一半。「记一笔」打开共用的记账面板（日期默认是目的地的今天）；
/// 「拍一张」打开相机（没有相机的设备打开相册），照片进我的待整理（`BookStore.inbox` 的上传队列），
/// 在路上的和没传上的显示在按钮上面，传好一张出「放进待整理了 · 撤回」。
struct OnTheRoadActions: ViewModifier {
    @Environment(BookStore.self) private var bookStore
    @Environment(AppEnvironment.self) private var env
    @State private var camera = false
    @State private var library = false
    @State private var height: CGFloat = 0
    @Environment(\.dynamicTypeSize) private var size

    func body(content: Content) -> some View {
        let during = !bookStore.archived && bookStore.today(now: env.clock.now())?.phase == .during
        let uploads = bookStore.inbox.uploads
        content.environment(\.onTheRoadHeight, during ? height : 0).safeAreaInset(edge: .bottom, spacing: 0) {
            if during {
                VStack(alignment: .trailing, spacing: 8) {
                    if !uploads.isEmpty {
                        UploadList(uploads: uploads)
                            .padding(8)
                            .background(Color.tp(.ground), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
                            .overlay {
                                RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                                    .strokeBorder(Color.tp(.line), lineWidth: 1)
                            }
                            .frame(maxWidth: 352)
                            .padding(.horizontal, TPSpace.page)
                    }
                    OnTheRoadBar(onCapture: capture, onAddExpense: { bookStore.ledger.presentAddExpense() })
                        .accessibilityElement(children: .contain)
                        .accessibilityLabel(Copy.today.actions.label)
                        .accessibilityIdentifier("today.actions")
                }
                .frame(maxWidth: .infinity, alignment: .trailing)
                .padding(.vertical, 8)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height = $0 }
                .background {
                    if size.isAccessibilitySize { Color.tp(.ground).ignoresSafeArea(edges: .bottom) }
                }
            }
        }
        .fullScreenCover(isPresented: $camera) {
            AlbumCamera { image, metadata in
                camera = false
                if let image { uploads.add(CameraFile.picked(image, metadata: metadata, now: Date())) }
            }
            .ignoresSafeArea()
        }
        .sheet(isPresented: $library) {
            AttachmentPhotoPicker(single: false) { providers in
                library = false
                Task { uploads.add(await AttachmentPhotoPicker.load(providers)) }
            }
            .ignoresSafeArea()
        }
    }

    private func capture() {
        #if DEBUG
        // 界面测试 `TP_PICKER_SAMPLES`：不经过系统的相机和选择器，直接交出画出来的图（见 SamplePhotos）。
        if let spec = ProcessInfo.processInfo.environment["TP_PICKER_SAMPLES"] {
            bookStore.inbox.uploads.add(SamplePhotos.files(spec: spec).map { LocalFile(data: $0.data, name: $0.name) })
            return
        }
        #endif
        if AlbumCamera.available { camera = true } else { library = true }
    }
}

extension View {
    /// 书里每个标签都挂上路上的「拍一张」「记一笔」。
    func onTheRoadActions() -> some View { modifier(OnTheRoadActions()) }
    /// `NavigationStack` 里的一页：路上时底部空出那两个按钮的高度（外面的安全区传不进来，和 `toastRoom()` 一样）。
    func onTheRoadRoom() -> some View { modifier(OnTheRoadRoom()) }
}

private struct OnTheRoadRoom: ViewModifier {
    @Environment(\.onTheRoadHeight) private var height

    func body(content: Content) -> some View {
        content.safeAreaInset(edge: .bottom, spacing: 0) { Color.clear.frame(height: height).allowsHitTesting(false) }
    }
}

private struct OnTheRoadHeightKey: EnvironmentKey { static let defaultValue: CGFloat = 0 }

private extension EnvironmentValues {
    var onTheRoadHeight: CGFloat {
        get { self[OnTheRoadHeightKey.self] }
        set { self[OnTheRoadHeightKey.self] = newValue }
    }
}
