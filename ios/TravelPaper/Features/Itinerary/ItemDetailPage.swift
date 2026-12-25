import SwiftUI

/// 日程详情（网页 ItemDetailPage + ItemDetail）：从右边推入，系统的返回（手势）回到这一天，右上「编辑」。
/// 读的是这一天（存在手机上），所以离线也能打开看过的详情。这一项已经不在这一天了（删掉、挪走）就回到这一天。
struct ItemDetailPage: View {
    let date: String
    let itemID: String
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss
    @Environment(Foreground.self) private var foreground: Foreground?
    @State private var imageRetry = 0

    var body: some View {
        let store = bookStore.itinerary
        let day = store.day(date)
        let item = day.value?.items.first { $0.id == itemID }
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    StaleNote(resource: day).padding(.horizontal, TPSpace.page).padding(.bottom, 8)
                    if let overview = bookStore.overview.value {
                        ResourceView(resource: day, scope: .part) {
                            DetailSkeleton()
                        } content: { detail in
                            if let item = detail.items.first(where: { $0.id == itemID }) {
                                ItemDetail(overview: overview, detail: detail, item: item) { id in
                                    withAnimation(.tpScroll) { proxy.scrollTo(id, anchor: .top) }
                                }
                            } else {
                                Color.clear.frame(height: 1).onAppear { dismiss() }
                            }
                        }
                        .padding(.horizontal, day.value == nil && day.error != nil ? TPSpace.page : 0)
                    } else if let error = bookStore.overview.error, !error.isNoAccess {
                        ErrorState(error: error, offline: !env.network.isOnline) {
                            Task { await bookStore.overview.load() }
                        }
                        .padding(.horizontal, TPSpace.page)
                    } else {
                        DetailSkeleton()
                    }
                }
                .padding(.bottom, 28)
            }
            .pageRefresh {
                async let d: Void = day.load()
                async let b: Void = store.bookings.load()
                async let a: Void = store.album.load()
                _ = await (d, b, a)
                await readMissingPhotos()
            }
        }
        // 切出去一小会儿不整页重读（`Foreground`），没读到的配图照样补上。
        .onChange(of: foreground?.lastAway) { Task { await readMissingPhotos() } }
        .environment(\.imageRetry, imageRetry)
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let item, bookStore.book?.archived == false {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(Copy.itemDetail.edit) { router.follow(.editItem(date: date, id: itemID)) }
                        .tpFont(.control, .semibold)
                        .foregroundStyle(.tp(.accent))
                        .accessibilityLabel(Copy.itemDetail.editNamed(item.title))
                }
            }
        }
        .task(id: itemID) {
            async let d: Void = day.load()
            async let b: Void = store.bookings.load()
            async let a: Void = store.album.load()
            _ = await (d, b, a)
        }
    }
}

extension ItemDetailPage {
    /// 这一项没读到的配图补读一次：没读到描述的，和描述有了、图没取到的。
    private func readMissingPhotos() async {
        imageRetry += 1
        let store = bookStore.itinerary
        guard let item = store.day(date).value?.items.first(where: { $0.id == itemID }) else { return }
        await store.loadMissing(DetailFacts.orderedPhotoIDs(item.photoIds, main: item.coverPhotoId))
    }
}

/// 只知道项的标识（「还没定下选哪个」的提醒，网页 ItemByIdRedirect）：读出它在哪一天，再显示那一天里的它。
/// 读不到（删掉了，或者离线）就回到行程。
struct ItemByIDPage: View {
    let itemID: String
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss
    @State private var found: Item?

    var body: some View {
        if let found {
            ItemDetailPage(date: found.date, itemID: found.id)
        } else {
            ScrollView { DetailSkeleton() }
                .background(Color.tp(.ground))
                .task(id: itemID) {
                    do {
                        let item = try await bookStore.itinerary.item(itemID)
                        router.itineraryDate = item.date
                        found = item
                    } catch {
                        dismiss()
                    }
                }
        }
    }
}

/// 照详情的样子画的骨架（网页 DetailSkeleton）：标签、标题、时间、两块。
struct DetailSkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 16) {
                SkeletonBlock(width: 96, height: 20)
                SkeletonBlock(width: 262, height: 32)
                SkeletonBlock(width: 175, height: 20)
                SkeletonBlock(height: 96)
                SkeletonBlock(height: 96)
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 12)
        }
        .accessibilityIdentifier("item.loading")
    }
}

/// 一项的详情，路上看的（网页 ItemDetail）：配图，是什么、什么时候，在地图中打开和看凭证，
/// 再按类型是住宿或车次、预订、凭证、照片、备注、链接、预估花费、到下一站怎么走。只画有的东西，
/// AI 只填了一半的一项也读得通。
struct ItemDetail: View {
    let overview: BookOverview
    let detail: DayDetail
    let item: Item
    /// 滚到页面里的某一块（「看凭证」滚到凭证）。
    let scrollTo: (String) -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.openURL) private var openURL

    static let vouchersID = "item.vouchers"

    var body: some View {
        let store = bookStore.itinerary
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let bookings = store.bookings
        let booking = bookings.value.flatMap { DetailFacts.bookingOf(item, in: $0.items) }
        let today = DateText.today(in: book.timezone, now: env.clock.now())
        let vouchers = DetailFacts.voucherIDs(item, booking: booking)
        let photos = DetailFacts.orderedPhotoIDs(item.photoIds, main: item.coverPhotoId)
        VStack(alignment: .leading, spacing: 16) {
            DetailPhotos(ids: photos, title: item.title)
            VStack(alignment: .leading, spacing: 20) {
                head(tags: ItemTags.head(item, booking: booking, me: book.me, members: overview.members,
                                         bookingsKnown: bookings.value != nil || bookings.error != nil, today: today))
                ItemCandidates(item: item, book: book, members: overview.members, today: today)
                actions(vouchers: vouchers)
                if let place = item.place { PlaceBlock(place: place) }
                let stay = DetailFacts.stay(item.stay)
                if !stay.isEmpty {
                    DetailSection(title: Copy.itemDetail.stay.heading) { FactList(facts: stay) }
                }
                if let transport = item.transport {
                    DetailSection(title: Copy.itemDetail.transport.heading) {
                        Text(Copy.itemDetail.transport.route(transport.from, transport.to))
                            .tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        FactList(facts: DetailFacts.transport(transport, book: money))
                    }
                }
                if let booking { BookingBlock(booking: booking, overview: overview, money: money) }
                VouchersBlock(ids: vouchers, itemID: item.id, archived: book.archived)
                    .id(Self.vouchersID)
                AlbumEntry(count: store.album.value?.byItem.first { $0.itemId == item.id }?.count ?? 0,
                           label: ItineraryCopy.albumHere, archived: book.archived) { upload in
                    router.follow(.album(date: item.date, itemID: item.id, upload: upload))
                }
                MoreBlocks(item: item, money: money)
                if let next = DetailFacts.nextLeg(item, dayItems: detail.items, legs: detail.legs) {
                    NextLegBlock(leg: next.leg, to: next.to, money: money)
                }
                if !book.archived {
                    Button(Copy.ledger.entry.fromItem) {
                        bookStore.ledger.presentAddExpense(ExpensePrefill(item: item))
                    }
                        .buttonStyle(.tp(.accentOutline))
                }
            }
            .padding(.horizontal, TPSpace.page)
        }
        .task(id: photos) { await ItineraryStore.loadAll(photos.map { store.attachment($0) }) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.itemDetail.label(item.title))
    }

    private func head(tags: [ItemTag]) -> some View {
        var when = [DateText.dayLabel(item.date)]
        if !item.time.isNone { when.append(ItineraryCopy.time(item.time)) }
        return VStack(alignment: .leading, spacing: 6) {
            FlowRow(spacing: 6) { ForEach(tags, id: \.self) { $0.view } }
            Text(item.title)
                .tpFont(.title, .bold)
                .foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("item.title")
            Text(when.joined(separator: " · ")).tpFont(.body, digits: true).foregroundStyle(.tp(.ink2))
        }
    }

    /// 在地图中打开、看凭证：路上最先要用的两样（网页 Actions）。
    @ViewBuilder private func actions(vouchers: [String]) -> some View {
        let map = DetailFacts.placeMapURL(item.place)
        let files = vouchers.filter { bookStore.itinerary.attachment($0).value != nil }
        if map != nil || !files.isEmpty {
            FlowRow(spacing: 8) {
                if let map {
                    Button(Copy.itemDetail.place.openMap) { openURL(map) }.buttonStyle(.tp(.pillAccent))
                }
                if !files.isEmpty {
                    Button(files.count > 1 ? Copy.itemDetail.vouchers.showCount(files.count) : Copy.itemDetail.vouchers.show) {
                        if files.count == 1, let only = files.first {
                            router.follow(.voucher(only))
                        } else {
                            scrollTo(Self.vouchersID)
                        }
                    }
                    .buttonStyle(.tp(map == nil ? .pillAccent : .pill))
                }
            }
        }
    }
}
