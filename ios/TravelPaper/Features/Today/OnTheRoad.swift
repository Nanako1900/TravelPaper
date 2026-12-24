import SwiftUI

/// 路上：首屏先回答下一站去哪、怎么去、要出示什么（iOS 03 第二部分 A，次序和网页不同）。
/// 当天就到期的提醒在「下一站」上面留一行；退税、今天的安排、提醒、待整理都在后面。
struct OnTheRoad: View {
    let overview: BookOverview
    let today: String
    /// 滚到「和你有关」。
    let showReminders: () -> Void
    @Environment(TodayStore.self) private var store
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let book = overview.book
        let summary = overview.days.first { $0.date == today }
        let detail = store.day(today)
        let leaving = TodayLogic.departureCountdown(today: today, departure: book.endDate) != nil
        PhaseHeading(
            line: Copy.today.during.phaseLine(DateText.daysBetween(book.startDate, today) + 1, DateText.dayLabel(today)),
            heading: TodayCopy.duringHeading(city: summary?.city, title: summary?.title),
            subtitle: summary?.city != nil ? summary?.title : nil
        )
        .phaseBlock()
        // 回程前一天和当天要提醒先办退税（`TaxRefundPin`）。挂在一直画着的标题上；没读到不影响别的，下拉、回到前台再读。
        .task(id: leaving) { if leaving { await store.taxRefunds.load() } }
        DueTodayLine(overview: overview, today: today, showAll: showReminders)
        Group {
            if let value = detail.value {
                DayOnTheRoad(overview: overview, today: today, detail: value, plan: plan(value))
            } else if let error = detail.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await detail.load() } }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, 20)
                TaxRefundPin(overview: overview, today: today)
            } else {
                skeleton
            }
        }
        .task(id: today) { await load(detail) }
        // 今天的安排还在读：后面的先不画，免得读到时被推下去。
        if detail.value != nil || detail.error != nil {
            AttentionCard(overview: overview, withoutInbox: true).id(TodayAnchor.reminders)
            InboxCard(count: overview.counts.inbox)
        }
    }

    private var earlier: [DayDetail] {
        overview.days.filter { $0.date < today }.compactMap { store.day($0.date).value }
    }

    private func plan(_ detail: DayDetail) -> TodayPlan {
        TodayPlan(detail: detail, earlier: earlier, bookings: store.bookings.value?.items ?? [], me: overview.book.me,
                  clock: DateText.clock(in: overview.book.timezone, now: env.clock.now()))
    }

    private func load(_ detail: Resource<DayDetail>) async {
        await detail.load()
        await store.bookings.load()
        guard let value = detail.value else { return }
        // 第一遍读入住那天；读到以后发现那一项不是我的，第二遍再找我的。
        for _ in 0..<2 {
            for date in TodayPlan.daysForStay(value, days: overview.days, loaded: earlier, me: overview.book.me) {
                await store.day(date).load()
            }
        }
        // 今天要用的凭证现在就存到手机上，不等人点开。
        let plan = plan(value)
        await bookStore.keep(vouchers: plan.toShow.flatMap(\.vouchers) + (plan.stay?.vouchers ?? []), env: env)
    }

    /// 和「下一站」「今天要出示的」同样的形状（标题、卡片），内容到了不跳。
    private var skeleton: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 64, height: 24)
                SkeletonBlock(height: 157, radius: TPRadius.card)
            }
            .padding(.top, 20)
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 80, height: 24).padding(.vertical, 10)
                SkeletonBlock(height: 92, radius: TPRadius.card)
            }
            .padding(.top, 24)
        }
        .padding(.horizontal, TPSpace.page)
    }
}

/// 今天页里能滚到的地方。
enum TodayAnchor { case reminders }

/// 今天就到期的提醒，一行：只有一件就说是什么，点进它的页面；有几件就说几件，点了滚到下面的「和你有关」。
struct DueTodayLine: View {
    let overview: BookOverview
    let today: String
    let showAll: () -> Void
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router

    var body: some View {
        let book = overview.book
        let due = DueToday.items((store.attention.value?.items ?? []).filter { $0.target.bookId == book.id }, today: today)
        if let first = due.first {
            Button {
                if due.count == 1 { router.follow(TodayLogic.attentionLink(first)) } else { showAll() }
            } label: {
                Text(due.count > 1 ? Copy.ios.today.dueMany(due.count) : TodayLogic.attentionText(first) {
                    TodayLogic.name(of: $0, me: book.me, members: overview.members)
                })
                .tpFont(.control, .medium)
                .foregroundStyle(.tp(.attention))
                .multilineTextAlignment(.leading)
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityAddTraits(.isLink)
            .accessibilityIdentifier("today.due")
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 12)
        }
    }
}

private struct DayOnTheRoad: View {
    let overview: BookOverview
    let today: String
    let detail: DayDetail
    let plan: TodayPlan
    /// 时间线看全部，还是只看我参加的。上面几块总是我的。
    @State private var everyone = false
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        NextStop(book: overview.book, plan: plan) { router.follow(.item(date: today, id: $0)) }
        if store.bookings.value == nil, let error = store.bookings.error {
            ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.bookings.load() } }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 24)
        } else if store.bookings.value != nil {
            ToShowToday(rows: plan.toShow)
        } else {
            SkeletonBlock(height: 120, radius: TPRadius.card)
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 24)
        }
        TonightStay(stay: plan.stay, today: today)
        TaxRefundPin(overview: overview, today: today)
        timeline
    }

    private var timeline: some View {
        TodaySection(title: Copy.today.during.timeline, identifier: "today.timeline") {
            Button(Copy.today.during.route) { router.follow(.route(today)) }
                .tpFont(.secondary, .semibold)
                .foregroundStyle(.tp(.accent))
                .buttonStyle(.tapTarget)
        } content: {
            let items = everyone ? detail.items : plan.mine
            if plan.isSplit {
                TPSegmented(options: [(false, Copy.ios.today.mine), (true, Copy.ios.today.everyone)], selection: $everyone)
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(Copy.ios.today.whose)
                    .accessibilityIdentifier("today.whose")
            }
            if items.isEmpty {
                NoteCard(text: plan.isSplit ? Copy.ios.today.noneMine : Copy.today.during.empty)
            } else {
                Card.list {
                    DividedRows(data: items, inset: 16) { timelineRow($0) }
                }
            }
            RowLink(title: Copy.today.during.seeDay, weight: .medium) { router.follow(.day(today)) }
        }
    }

    private func timelineRow(_ item: Item) -> some View {
        let current = item.id == plan.position.currentID
        var tags: [StatusTag] = []
        if current {
            tags.append(StatusTag(text: Copy.today.during.now, tone: .accent))
        } else if item.id == plan.position.nextID {
            tags.append(StatusTag(text: Copy.today.during.next, tone: .neutral))
        } else if item.undecided == true {
            tags.append(StatusTag(text: Copy.today.during.undecided, tone: .attention))
        }
        if let who = ItemTags.who(item, members: overview.members) { tags.append(who.view) }
        return Button { router.follow(.item(date: today, id: item.id)) } label: {
            TimelineRow(time: item.time.timelineTime, title: item.title, note: item.place?.name, tags: tags)
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 16)
        .background { if current { Rectangle().fill(Color.tp(.accentSoft)) } }
        .accessibilityAddTraits(current ? .isSelected : [])
        .accessibilityIdentifier("today.item.\(item.title)")
    }
}

/// 下一站：接下来是什么，怎么去（路段和地图链接）。
struct NextStop: View {
    let book: Book
    let plan: TodayPlan
    let onOpen: (String) -> Void

    var body: some View {
        TodaySection(title: Copy.today.during.nextHeading, top: 20, identifier: "today.next") {
            Card {
                VStack(alignment: .leading, spacing: 4) {
                    if let next = plan.next {
                        Button { onOpen(next.id) } label: {
                            TimelineRow(time: next.time.timelineTime, title: next.title, note: next.place?.name,
                                        compact: true)
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("today.next.item")
                        if let leg = plan.leg {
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
                        Text(nothing).tpFont(.body).foregroundStyle(.tp(.ink2))
                    }
                }
            }
        }
    }

    private var nothing: String {
        switch plan.rest {
        case .empty: Copy.today.during.empty
        case .notMine: Copy.ios.today.noneMine
        case .untimed: Copy.today.during.noTimeNext
        case .done: Copy.today.during.allDone
        }
    }
}

/// 名字在左，右边「看凭证」（没有凭证是「看这一项」），整行能点；大字时上下排。
private struct OpenRow: View {
    let title: String
    let vouchers: Int
    let action: () -> Void

    private var link: String {
        switch vouchers {
        case 0: Copy.ios.today.openItem
        case 1: Copy.itemDetail.vouchers.show
        default: Copy.itemDetail.vouchers.showCount(vouchers)
        }
    }

    var body: some View {
        Button(action: action) {
            AdaptiveStack(verticalSpacing: 2) {
                Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    .multilineTextAlignment(.leading)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(link).tpFont(.control, .semibold).foregroundStyle(.tp(.accent))
            }
            .frame(minHeight: TPSpace.target)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("today.open.\(title)")
    }
}

/// 今晚住：住处、到的那天几点后入住、确认号。点名字就是凭证。
struct TonightStay: View {
    let stay: TodayPlan.Stay?
    let today: String
    @Environment(AppRouter.self) private var router

    var body: some View {
        TodaySection(title: Copy.today.during.stayHeading, identifier: "today.stay") {
            Card {
                VStack(alignment: .leading, spacing: 4) {
                    if let stay {
                        OpenRow(title: stay.name, vouchers: stay.vouchers.count) { router.follow(stay.link) }
                        if stay.item?.stay?.checkInDate == today, let checkIn = stay.item?.stay?.checkInTime {
                            Text(Copy.today.during.checkIn(DateText.clockText(checkIn)))
                                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                        }
                        if let no = stay.confirmation {
                            Text(Copy.today.during.confirmation(no))
                                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                                .selectableText()
                        }
                        if let item = stay.item { NavigateLink(item: item) }
                    } else {
                        Text(Copy.today.during.noStay).tpFont(.body).foregroundStyle(.tp(.ink2))
                    }
                }
            }
        }
    }
}

/// 今天要出示的：今天我参加的各项的预订、确认号和凭证（产品设计 §11.6）。点名字就是凭证。
struct ToShowToday: View {
    let rows: [TodayPlan.ToShow]
    @Environment(AppRouter.self) private var router

    var body: some View {
        TodaySection(title: Copy.today.during.bookingsHeading, identifier: "today.showToday") {
            if rows.isEmpty {
                NoteCard(text: Copy.today.during.noBookings)
            } else {
                Card.list {
                    DividedRows(data: rows) { row in
                        VStack(alignment: .leading, spacing: 0) {
                            OpenRow(title: row.title, vouchers: row.vouchers.count) { router.follow(row.link) }
                            if row.booking?.status == .todo {
                                StatusTag(text: Copy.today.during.notBooked, tone: .attention)
                            } else if let no = row.confirmation {
                                Text(Copy.today.during.confirmation(no))
                                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                                    .selectableText()
                            } else if row.booking?.status == .booked {
                                Text(Copy.today.during.noConfirmation).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                    }
                }
            }
        }
    }
}

/// 「导航」：人贴的地图链接，没有就是从现在的位置坐公共交通过去（`Maps.navigateURL`）。
struct NavigateLink: View {
    let item: Item
    @Environment(\.openURL) private var openURL

    var body: some View {
        if let place = item.place, let url = Maps.navigateURL(place) {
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
