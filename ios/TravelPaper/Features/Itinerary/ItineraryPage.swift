import SwiftUI

/// 行程标签（网页 pages/itinerary/ItineraryPage + DayView）：页头「加一项」，日期条，下面是选中的那一天。
/// 换一天时只有日期条下面的内容按日期方向横滑（「减弱动态效果」时淡入淡出）。
/// 打开时：路上是目的地的今天，其余是第一天（网页 DaysIndexRedirect）；书里的链接通过 `router.itineraryDate` 换天。
struct ItineraryPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// 新的一天从哪边进来：往后的日期从右边。
    @State private var forward = true

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    content(proxy: proxy)
                }
                .padding(.bottom, 28)
            }
            .pageRefresh { await refresh() }
        }
        .background(Color.tp(.ground))
        .toolbar(.hidden, for: .navigationBar)
        // 第一页不显示导航栏；这个标题只给推入的详情当返回按钮的名字（网页「返回这一天」）。
        .navigationTitle(Copy.itemDetail.back)
        .task(id: bookStore.bookID) {
            async let b: Void = bookStore.itinerary.bookings.load()
            async let a: Void = bookStore.itinerary.album.load()
            _ = await (b, a)
        }
        // 整趟还是空的：看看是不是 AI 填好了在等确认。
        .task(id: bookStore.overview.value.map(HeldNotice.isEmpty)) { await loadHeld() }
    }

    private func loadHeld() async {
        guard let value = bookStore.overview.value, HeldNotice.isEmpty(value) else { return }
        await bookStore.activity.held.load()
    }

    @ViewBuilder private func content(proxy: ScrollViewProxy) -> some View {
        let overview = bookStore.overview
        if let value = overview.value, let date = selectedDate(value) {
            // 书的概览和这一天，一条说明（说的是更早的那一份）。
            StaleNote(resources: [overview, bookStore.itinerary.day(date)]).padding(.horizontal, TPSpace.page)
            let book = value.book
            PageTitle(eyebrow: book.title, title: Copy.itinerary.title) {
                if !book.archived {
                    Button(Copy.itinerary.addItem) { router.follow(.newItem(date: date)) }
                        .buttonStyle(.tp(.pillAccentOutline))
                        .accessibilityIdentifier("itinerary.addItem")
                }
            }
            DateStrip(days: value.days.map { .init(date: $0.date) },
                      selected: Binding(get: { date }, set: { select($0, from: date) }),
                      onDrop: book.archived ? nil : { payload, day in dropOnDay(payload, day: day, from: date) })
                .padding(.top, 12)
                .accessibilityIdentifier("itinerary.dateStrip")
            HeldNotice(overview: value)
            ZStack(alignment: .top) {
                DayView(overview: value, date: date) {
                    withAnimation(reduceMotion ? nil : .easeOut(duration: 0.3)) { proxy.scrollTo(DayView.headID, anchor: .top) }
                }
                .id(date)
                .transition(dayTransition)
            }
            .frame(maxWidth: .infinity, alignment: .top)
            .clipped()
        } else if overview.value == nil, let error = overview.error {
            if !error.isNoAccess {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await overview.load() } }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 32)
            }
        } else {
            ItinerarySkeleton(withHeader: true)
        }
    }

    /// 把这一天的一项拖到日期条的另一天：挪到那一天的最后（和编辑面板的「挪到另一天」一样）。
    private func dropOnDay(_ payload: String, day: String, from date: String) -> Bool {
        guard day != date, let id = ItemDrag.id(payload),
              let item = bookStore.itinerary.day(date).value?.items.first(where: { $0.id == id }) else { return false }
        Task { await bookStore.edits.moveToDay(item, date: day, inSheet: false, env: env) }
        return true
    }

    /// 正在看的一天：链接要的那天，或者默认的那天。
    private func selectedDate(_ overview: BookOverview) -> String? {
        let today = bookStore.today(now: env.clock.now())
        return ItineraryLogic.defaultDate(dates: overview.days.map(\.date), requested: router.itineraryDate,
                                          today: today?.date, during: today?.phase == .during)
    }

    private var dayTransition: AnyTransition {
        if reduceMotion { return .opacity }
        return .asymmetric(insertion: .move(edge: forward ? .trailing : .leading),
                           removal: .move(edge: forward ? .leading : .trailing))
    }

    /// 换一天：先定好方向（旧的一天按新方向离开），再在下一刻带动画换上新的一天。
    private func select(_ date: String, from current: String) {
        guard date != current else { return }
        forward = date > current
        Task { @MainActor in
            withAnimation(reduceMotion ? .easeOut(duration: 0.15) : .easeOut(duration: 0.28)) {
                router.itineraryDate = date
            }
        }
    }

    /// 在这一天的内容上左右轻扫：往左是后一天，往右是前一天。竖着滚动不受影响。
    private func refresh() async {
        let store = bookStore.itinerary
        async let o: Void = bookStore.overview.load()
        async let b: Void = store.bookings.load()
        async let a: Void = store.album.load()
        _ = await (o, b, a)
        await loadHeld()
        if let value = bookStore.overview.value, let date = selectedDate(value) {
            async let d: Void = store.day(date).load()
            async let g: Void = store.completeness(date).load()
            _ = await (d, g)
        }
    }
}

/// 照页面的样子画的骨架（网页 features/itinerary/ItinerarySkeleton）：（页头、）日期条、这一天的标题、时间线的卡片。
struct ItinerarySkeleton: View {
    var withHeader = false
    var withStrip = true

    var body: some View {
        SkeletonPage {
            if withHeader {
                HStack(alignment: .top, spacing: 12) {
                    VStack(alignment: .leading, spacing: 8) {
                        SkeletonBlock(width: 80, height: 13, radius: 999)
                        SkeletonBlock(width: 64, height: 28)
                    }
                    Spacer(minLength: 0)
                    SkeletonBlock(width: 76, height: TPSpace.target, radius: TPRadius.pill)
                }
                .padding(.top, 16)
                .padding(.horizontal, TPSpace.page)
            }
            if withStrip {
                SkeletonBlock(height: 60, radius: TPRadius.control)
                    .padding(.top, 12)
                    .padding(.horizontal, TPSpace.page)
            }
            DayHeadSkeleton()
            TimelineSkeleton()
        }
        .accessibilityIdentifier("itinerary.loading")
    }
}

/// 这一天的标题、城市和住处、定稿那一行的位置。
struct DayHeadSkeleton: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            SkeletonBlock(width: 192, height: 20).padding(.vertical, 2)
            SkeletonBlock(width: 144, height: 16, radius: 999).padding(.vertical, 2)
            SkeletonBlock(width: 128, height: 18).padding(.vertical, 13)
        }
        .padding(.top, 16)
        .padding(.horizontal, TPSpace.page)
    }
}

/// 时间线的卡片还在读的时候。
struct TimelineSkeleton: View {
    var body: some View {
        SkeletonBlock(height: 320, radius: TPRadius.card)
            .padding(.top, 12)
            .padding(.horizontal, TPSpace.page)
    }
}
