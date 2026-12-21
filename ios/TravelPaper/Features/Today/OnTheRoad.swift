import SwiftUI

/// 路上：今天的安排，下一站和怎么去，今晚住哪，今天要出示的预订（产品设计 §2，网页 OnTheRoad）。
/// `top` 在标题下面：退税、提醒、待整理。
struct OnTheRoad<Top: View>: View {
    let overview: BookOverview
    let today: String
    @ViewBuilder var top: Top
    @Environment(TodayStore.self) private var store
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let book = overview.book
        let summary = overview.days.first { $0.date == today }
        let detail = store.day(today)
        PhaseHeading(
            line: Copy.today.during.phaseLine(DateText.daysBetween(book.startDate, today) + 1, DateText.dayLabel(today)),
            heading: TodayCopy.duringHeading(city: summary?.city, title: summary?.title),
            subtitle: summary?.city != nil ? summary?.title : nil
        )
        .phaseBlock()
        top
        Group {
            if let value = detail.value {
                DayOnTheRoad(book: book, today: today, detail: value)
            } else if let error = detail.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await detail.load() } }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 20)
            } else {
                // 和「下一站」「今天的安排」同样的形状（标题、卡片），内容到了不跳。
                SkeletonPage {
                    VStack(alignment: .leading, spacing: 12) {
                        SkeletonBlock(width: 64, height: 24)
                        SkeletonBlock(height: 157, radius: TPRadius.card)
                    }
                    .padding(.top, 20)
                    VStack(alignment: .leading, spacing: 12) {
                        SkeletonBlock(width: 80, height: 24).padding(.vertical, 10)
                        SkeletonBlock(height: 414, radius: TPRadius.card)
                    }
                    .padding(.top, 24)
                }
                .padding(.horizontal, TPSpace.page)
            }
        }
        .task(id: today) {
            await detail.load()
            await store.bookings.load()
        }
    }
}

private struct DayOnTheRoad: View {
    let book: Book
    let today: String
    let detail: DayDetail
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let items = detail.items
        let position = TodayLogic.nowAndNext(items, clock: DateText.clock(in: book.timezone, now: env.clock.now()))
        let next = items.first { $0.id == position.nextID }
        let stayID = detail.day.stayItemId
        let stayItem = items.first { $0.id == stayID }
        let list = store.bookings.value?.items ?? []
        let allDone = !items.isEmpty && position.currentID == items.last?.id
        NextStop(book: book, next: next, leg: next.flatMap { TodayLogic.legTo(detail.legs, items: items, itemID: $0.id) },
                 allDone: allDone) { router.follow(.item(date: today, id: $0)) }
        TodaySection(title: Copy.today.during.timeline, identifier: "today.timeline") {
            Button(Copy.today.during.route) { router.follow(.route(today)) }
                .tpFont(.secondary, .semibold)
                .foregroundStyle(.tp(.accent))
                .frame(minHeight: TPSpace.target)
        } content: {
            if items.isEmpty {
                NoteCard(text: Copy.today.during.empty)
            } else {
                Card.list {
                    DividedRows(data: items, inset: 16) { item in
                        timelineRow(item, position: position)
                    }
                }
            }
            RowLink(title: Copy.today.during.seeDay, weight: .medium) { router.follow(.day(today)) }
        }
        TonightStay(detail: detail, stayItem: stayItem,
                    booking: TodayLogic.stayBooking(list, stayItemID: stayID), today: today)
        if store.bookings.value == nil, let error = store.bookings.error {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.bookings.load() } }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 24)
        } else if store.bookings.value != nil {
            TodayBookings(bookings: TodayLogic.todaysBookings(list, items: items, stayItemID: stayID), items: items)
        } else {
            SkeletonBlock(height: 120, radius: TPRadius.card)
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 24)
        }
    }

    private func timelineRow(_ item: Item, position: TodayLogic.DayPosition) -> some View {
        let current = item.id == position.currentID
        let tag: StatusTag? = current ? StatusTag(text: Copy.today.during.now, tone: .accent)
            : item.id == position.nextID ? StatusTag(text: Copy.today.during.next, tone: .neutral)
            : item.undecided == true ? StatusTag(text: Copy.today.during.undecided, tone: .attention) : nil
        return Button { router.follow(.item(date: today, id: item.id)) } label: {
            TimelineRow(time: item.time.timelineTime, title: item.title, note: item.place?.name,
                        tags: tag.map { [$0] } ?? [])
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 16)
        .background { if current { Rectangle().fill(Color.tp(.accentSoft)) } }
        .accessibilityAddTraits(current ? .isSelected : [])
    }
}

/// 下一站：接下来是什么，怎么去（路段和地图链接）。
struct NextStop: View {
    let book: Book
    let next: Item?
    let leg: Leg?
    let allDone: Bool
    let onOpen: (String) -> Void

    var body: some View {
        TodaySection(title: Copy.today.during.nextHeading, top: 20, identifier: "today.next") {
            Card {
                VStack(alignment: .leading, spacing: 4) {
                    if let next {
                        Button { onOpen(next.id) } label: {
                            TimelineRow(time: next.time.timelineTime, title: next.title, note: next.place?.name,
                                        compact: true)
                        }
                        .buttonStyle(.plain)
                        if let leg {
                            LegConnector(modeLabel: LegText.summary(leg, book: book), note: leg.note, onView: LegText.mapsURL(leg))
                                .padding(.leading, 25)
                                .padding(.vertical, 4)
                        } else {
                            Text(Copy.today.during.noLeg).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                                .padding(.vertical, 4)
                                .padding(.leading, 25)
                        }
                        NavigateLink(item: next)
                    } else {
                        Text(allDone ? Copy.today.during.allDone : Copy.today.during.noTimeNext)
                            .tpFont(.body).foregroundStyle(.tp(.ink2))
                    }
                }
            }
        }
    }
}

/// 今晚住：住处、到的那天几点后入住、确认号。
struct TonightStay: View {
    let detail: DayDetail
    let stayItem: Item?
    let booking: Booking?
    let today: String

    var body: some View {
        let name = stayItem?.place?.name ?? stayItem?.title ?? detail.day.stayTitle
        let confirmation = booking?.confirmationNo ?? stayItem?.stay?.confirmationNo
        let checkIn = stayItem?.stay?.checkInDate == today ? stayItem?.stay?.checkInTime : nil
        TodaySection(title: Copy.today.during.stayHeading, identifier: "today.stay") {
            Card {
                VStack(alignment: .leading, spacing: 4) {
                    if let name {
                        Text(name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        if let checkIn {
                            Text(Copy.today.during.checkIn(DateText.clockText(checkIn)))
                                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                        }
                        if let confirmation {
                            Text(Copy.today.during.confirmation(confirmation))
                                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                                .textSelection(.enabled)
                        }
                        if let stayItem { NavigateLink(item: stayItem) }
                    } else {
                        Text(Copy.today.during.noStay).tpFont(.body).foregroundStyle(.tp(.ink2))
                    }
                }
            }
        }
    }
}

/// 今天要出示的：今天各项的预订和确认号（产品设计 §11.6）。
struct TodayBookings: View {
    let bookings: [Booking]
    let items: [Item]

    var body: some View {
        TodaySection(title: Copy.today.during.bookingsHeading, identifier: "today.showToday") {
            if bookings.isEmpty {
                NoteCard(text: Copy.today.during.noBookings)
            } else {
                Card.list {
                    DividedRows(data: bookings) { b in
                        let no = b.confirmationNo ?? items.first { $0.id == b.itemId }?.transport?.reservationNo
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(b.title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                                if b.status == .booked {
                                    Text(no.map { Copy.today.during.confirmation($0) } ?? Copy.today.during.noConfirmation)
                                        .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                                        .textSelection(.enabled)
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            if b.status == .todo { StatusTag(text: Copy.today.during.notBooked, tone: .attention) }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                        .accessibilityElement(children: .combine)
                    }
                }
            }
        }
    }
}

/// 「导航」：从现在的位置坐公共交通去这个地方（Google 地图，网页 lib/maps.ts 的 navigateUrl）。
struct NavigateLink: View {
    let item: Item
    @Environment(\.openURL) private var openURL

    var body: some View {
        if let place = item.place, let url = Maps.navigateURL(name: place.name, address: place.address) {
            RowLink(title: Copy.today.during.navigate, label: Copy.today.during.navigateTo(place.name)) { openURL(url) }
        }
    }
}

/// 路段的一行字和「看这一段」（网页 components/ui/LegConnector）。
enum LegText {
    /// 「步行 · 线路 · 约 10 分钟 · ¥200」
    static func summary(_ leg: Leg, book: Book) -> String {
        var parts = [Copy.ui.leg.modes[leg.mode.rawValue]]
        if let line = leg.line, !line.isEmpty { parts.append(line) }
        if let minutes = leg.minutes { parts.append(Copy.ui.leg.minutes(minutes)) }
        if let cost = leg.cost {
            parts.append(MoneyFormat.format(cost.value, book: MoneyBook(localCurrency: book.localCurrency,
                                                                         settleCurrency: book.settleCurrency)))
        }
        return parts.joined(separator: " · ")
    }

    /// 「看这一段」：只认 http(s) 的地址（AGENTS.md 红线 7）。
    @MainActor static func mapsURL(_ leg: Leg) -> (() -> Void)? {
        guard let url = Maps.safeHTTPURL(leg.mapsUrl) else { return nil }
        return { UIApplication.shared.open(url) }
    }
}

/// Google 地图的链接（网页 lib/maps.ts）：用户写的每个值都经过百分号编码，只拼链接，不查询。
enum Maps {
    /// 「名字 地址」，没有地址时只有名字。
    static func placeQuery(name: String, address: String?) -> String {
        [name.trimmingCharacters(in: .whitespacesAndNewlines),
         (address ?? "").trimmingCharacters(in: .whitespacesAndNewlines)].filter { !$0.isEmpty }.joined(separator: " ")
    }

    /// 坐公共交通去这个地方；没有目的地时为 nil。
    static func navigateURL(name: String, address: String?) -> URL? {
        let destination = placeQuery(name: name, address: address)
        guard !destination.isEmpty else { return nil }
        return URL(string: "https://www.google.com/maps/dir/?api=1&destination=\(encode(destination))&travelmode=transit")
    }

    /// 和 JavaScript 的 encodeURIComponent 一样：只留 A–Z a–z 0–9 - _ . ! ~ * ' ( )。
    static func encode(_ s: String) -> String {
        s.addingPercentEncoding(withAllowedCharacters: unreserved) ?? ""
    }

    private static let unreserved = CharacterSet(
        charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.!~*'()")

    static func safeHTTPURL(_ raw: String?) -> URL? {
        guard let raw, let url = URL(string: raw.trimmingCharacters(in: .whitespacesAndNewlines)),
              let scheme = url.scheme?.lowercased(), scheme == "https" || scheme == "http" else { return nil }
        return url
    }
}
