import SwiftUI

/// 这一天怎么走（网页 pages/route/RoutePage，产品设计 §5.4–§5.6）：从行程的某一天推入，系统的返回回到那一天。
/// 一站一张卡片（时间、名字、地点、备注、「导航」，长途票和住处），站和站之间是路段（方式、时长、花费、
/// 「看这一段」）或者还没写的空当。只读：「改这一段」「加一段怎么走」是第 5 段的编辑面板。
/// 读的是这一天（存在手机上）和预订清单，所以离线也能看。
struct RoutePage: View {
    let date: String
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let day = bookStore.itinerary.day(date)
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(eyebrow: Copy.route.title, title: DateText.dayLabel(date))
                if let overview = bookStore.overview.value {
                    if overview.days.contains(where: { $0.date == date }) {
                        StaleNote(resources: [bookStore.overview, day, bookStore.bookings.list])
                            .padding(.horizontal, TPSpace.page).padding(.top, 8)
                        ResourceView(resource: day, scope: .part) {
                            ItinerarySkeleton(withStrip: false)
                        } content: { detail in
                            RouteDay(overview: overview, detail: detail)
                        }
                        .padding(.horizontal, day.value == nil && day.error != nil ? TPSpace.page : 0)
                        .padding(.top, day.value == nil && day.error != nil ? 16 : 0)
                    } else {
                        // 这一天已经不在书里了（改了日期）：回到行程（网页 Navigate replace）。
                        Color.clear.frame(height: 1).onAppear { dismiss() }
                    }
                } else if let error = bookStore.overview.error, !error.isNoAccess {
                    ErrorState(error: error, offline: !env.network.isOnline) {
                        Task { await bookStore.overview.load() }
                    }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 16)
                } else {
                    ItinerarySkeleton(withStrip: false)
                }
            }
            .padding(.bottom, 28)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load(day) }
        .task(id: date) { await load(day) }
        .accessibilityIdentifier("route.page")
    }

    private func load(_ day: Resource<DayDetail>) async {
        async let d: Void = day.load()
        async let b: Void = bookStore.bookings.list.load()
        _ = await (d, b)
    }
}

/// 这一天：城市和当晚住处，「在地图上看这一天」，然后一站一站。
private struct RouteDay: View {
    let overview: BookOverview
    let detail: DayDetail
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.openURL) private var openURL

    var body: some View {
        let book = overview.book
        let date = detail.day.date
        let index = overview.days.firstIndex { $0.date == date }
        let morning = index.flatMap { $0 > 0 ? overview.days[$0 - 1].stayTitle : nil }
        let night = detail.day.stayTitle
        let items = detail.items
        let layout = RouteLogic.build(items: items, legs: detail.legs, morning: morning, night: night)
        let wholeDay = Maps.dayRouteURL(RouteLogic.dayPlaces(items))
        let subtitle = RouteCopy.subtitle(city: index.flatMap { overview.days[$0].city }, stay: night)
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                if !subtitle.isEmpty {
                    Text(subtitle).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                }
                if let wholeDay {
                    Button(Copy.route.wholeDay) { openURL(wholeDay) }
                        .tpFont(.control, .medium)
                        .foregroundStyle(.tp(.accent))
                        .frame(minHeight: TPSpace.target)
                        .accessibilityAddTraits(.isLink)
                    Text(Copy.route.wholeDayHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
            .padding(.top, 4)
            VStack(alignment: .leading, spacing: 0) {
                if items.isEmpty {
                    EmptyState(message: Copy.route.empty)
                } else {
                    stops(layout: layout, items: items, morning: morning, night: night, book: book)
                }
                Text(Copy.route.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3)).padding(.top, 16)
            }
            .padding(.top, 16)
        }
        .padding(.horizontal, TPSpace.page)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private func stops(layout: RouteLayout, items: [Item], morning: String?, night: String?, book: Book) -> some View {
        let bookings = bookStore.bookings.list
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let stays = (morning: morning.map { PlaceLike(name: $0, address: nil) }, night: night.map { PlaceLike(name: $0, address: nil) })
        let gap = { (g: RouteGap) in
            RouteGapView(gap: g, money: money, archived: book.archived,
                         label: Copy.route.legBetween(RouteCopy.stayName(g.from?.title ?? morning),
                                                      RouteCopy.stayName(g.to?.title ?? night)),
                         mapsURL: RouteLogic.gapMapsURL(g, morning: stays.morning, night: stays.night))
        }
        if let start = layout.start {
            Text(Copy.route.stayStart).tpFont(.label).foregroundStyle(.tp(.ink3))
            gap(start)
        }
        ForEach(Array(items.enumerated()), id: \.element.id) { i, item in
            if i > 0, i - 1 < layout.between.count { gap(layout.between[i - 1]) }
            RouteStop(book: book, money: money, item: item, members: overview.members,
                      booking: bookings.value.map { DetailFacts.bookingOf(item, in: $0.items) } ?? (bookings.error != nil ? .some(nil) : nil))
        }
        if let end = layout.end {
            gap(end)
            Text(Copy.route.stayEnd).tpFont(.label).foregroundStyle(.tp(.ink3))
        }
    }
}

/// 两站之间：写了的是路段（网页 LegGap + LegConnector），没写的是「加一段怎么走」（归档的书只有虚线）。
private struct RouteGapView: View {
    let gap: RouteGap
    let money: MoneyBook
    let archived: Bool
    /// 「A → B」，给读屏念按钮。
    let label: String
    let mapsURL: URL?
    @Environment(AppRouter.self) private var router
    @Environment(\.openURL) private var openURL

    var body: some View {
        Group {
            if let leg = gap.leg {
                LegConnector(leg: leg, book: money, onView: mapsURL.map { url in { openURL(url) } },
                             onEdit: archived ? nil : { router.follow(.editLeg(date: leg.date, from: leg.fromItemId, to: leg.toItemId)) },
                             editLabel: Copy.route.editLegFor(label))
                    .padding(.vertical, 4)
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(label)
            } else if archived {
                dashes.frame(height: 24)
            } else {
                HStack(spacing: 12) {
                    dashes.frame(height: 40)
                    Button(Copy.route.addLeg) {
                        router.follow(.editLeg(date: gap.to?.date ?? gap.from?.date ?? "", from: gap.from?.id, to: gap.to?.id))
                    }
                        .buttonStyle(.tp(.link))
                        .accessibilityLabel(Copy.route.addLegFor(label))
                }
            }
        }
        .padding(.leading, 25)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var dashes: some View {
        Rectangle().fill(.clear).frame(width: 2)
            .overlay {
                GeometryReader { geo in
                    Path { p in
                        p.move(to: CGPoint(x: 1, y: 0))
                        p.addLine(to: CGPoint(x: 1, y: geo.size.height))
                    }
                    .stroke(Color.tp(.line), style: StrokeStyle(lineWidth: 2, dash: [4, 4]))
                }
            }
            .accessibilityHidden(true)
    }
}

/// 这一页里带判断的文案（网页 copy/route.ts 里的函数，只导出了参数都在的那个分支）。
enum RouteCopy {
    /// route.subtitle：「雾川 · 当晚住 河畔旅舍」，没有的部分不写。
    static func subtitle(city: String?, stay: String?) -> String {
        [city, stay.map { Copy.ios.route.stayTonight($0) }].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// route.stayName：没有名字的住处叫「住处」。
    static func stayName(_ name: String?) -> String { name ?? Copy.ios.route.stayNameDefault }

    /// route.ticket.times
    static func times(depart: String?, arrive: String?) -> String? {
        switch (depart, arrive) {
        case let (d?, a?): Copy.route.ticket.times(d, a)
        case let (d?, nil): Copy.ios.route.ticket.departs(d)
        case let (nil, a?): Copy.ios.route.ticket.arrives(a)
        default: nil
        }
    }

    /// route.ticket.service：没有车次号时只写班次。
    static func service(_ service: String, number: String?) -> String {
        number.flatMap { $0.isEmpty ? nil : Copy.route.ticket.service(service, $0) } ?? service
    }

    /// route.stay.checkIn / checkOut：没有时刻时只写日期。
    static func checkIn(_ date: String, time: String?) -> String {
        time.map { Copy.route.stay.checkIn(date, $0) } ?? Copy.ios.route.stay.checkInDate(date)
    }

    static func checkOut(_ date: String, time: String?) -> String {
        time.map { Copy.route.stay.checkOut(date, $0) } ?? Copy.ios.route.stay.checkOutDate(date)
    }

    /// route.stay.room：「三人间 · 3 人」，没有的部分不写。
    static func room(_ room: String?, guests: Int?) -> String? {
        let text = [room, guests.flatMap { $0 > 0 ? Copy.ios.route.stay.guests($0) : nil }]
            .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
        return text.isEmpty ? nil : text
    }

    /// route.ticket.fillIn：没有座席时不写最后一段。
    static func fillIn(date: String, from: String, to: String, pax: Int, seat: String?) -> String {
        seat.flatMap { $0.isEmpty ? nil : Copy.route.ticket.fillIn(date, from, to, pax, $0) }
            ?? Copy.ios.route.ticket.fillInNoSeat(date, from, to, pax)
    }
}
