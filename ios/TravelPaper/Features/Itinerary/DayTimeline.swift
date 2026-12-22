import SwiftUI

/// 时间线和它下面的几行（网页 DayView 的 timeline）：一张卡片的时间线（或空的一天），提示，
/// 「看这一天怎么走」，「这一天的照片 N 张」「传照片」。
struct DayTimelineSection: View {
    let overview: BookOverview
    let detail: DayDetail
    let askAI: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let date = detail.day.date
        let archived = overview.book.archived
        VStack(alignment: .leading, spacing: 12) {
            if detail.items.isEmpty {
                EmptyState(message: Copy.itinerary.empty,
                           onAskAI: archived ? nil : askAI,
                           onAdd: archived ? nil : { router.follow(.newItem(date: date)) })
            } else {
                DayTimeline(overview: overview, detail: detail)
                Text(Copy.itinerary.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            Button { router.follow(.route(date)) } label: {
                Text(Copy.itinerary.day.route)
                    .tpFont(.control, .medium)
                    .foregroundStyle(.tp(.accent))
                    .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("itinerary.route")
            AlbumEntry(count: bookStore.itinerary.album.value?.byDate.first { $0.date == date }?.count ?? 0,
                       label: ItineraryCopy.albumThisDay, archived: archived) { upload in
                router.follow(.album(date: date, itemID: nil, upload: upload))
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 12)
    }
}

/// 「这一天的照片 6 张」「这里的照片 2 张」，右边「传照片」（网页 features/album/AlbumEntry）。
/// 张数来自图册的计数（存在手机上，离线也有）。
struct AlbumEntry: View {
    let count: Int
    let label: (Int) -> String
    let archived: Bool
    let open: (_ upload: Bool) -> Void

    var body: some View {
        HStack(spacing: 12) {
            Button { open(false) } label: {
                Text(label(count))
                    .tpFont(.control, .medium)
                    .foregroundStyle(.tp(.accent))
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            Spacer(minLength: 0)
            if !archived {
                Button { open(true) } label: {
                    Text(Copy.album.entry.upload).frame(minWidth: TPSpace.target, alignment: .trailing)
                }
                .buttonStyle(.tp(.link))
            }
        }
    }
}

/// 这一天的时间线（网页 DayTimeline）：每一条点进日程详情；关于某一条的检查提示在它下面，
/// 关于整天的在最上面。只写了时段、却排在更晚的钟点后面的，标题下说明实际在哪个钟点之前。
struct DayTimeline: View {
    let overview: BookOverview
    let detail: DayDetail
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let items = detail.items
        let ids = Set(items.map(\.id))
        let dayChecks = detail.checks.filter { $0.itemId.map { !ids.contains($0) } ?? true }
        let earlier = TimeOrder.periodsOutOfOrder(items.map { ($0.id, $0.time) })
        let bookings = bookStore.itinerary.bookings
        let known = bookings.value != nil || bookings.error != nil
        let list = bookings.value?.items ?? []
        let book = overview.book
        let today = DateText.today(in: book.timezone, now: env.clock.now())
        Card(padding: EdgeInsets(top: 0, leading: TPSpace.card, bottom: 0, trailing: TPSpace.card)) {
            if !dayChecks.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(Array(dayChecks.enumerated()), id: \.offset) { CheckHint(check: $0.element) }
                }
                .padding(.top, 12)
            }
            ForEach(Array(items.enumerated()), id: \.element.id) { n, item in
                let own = detail.checks.filter { $0.itemId == item.id }
                let tags = ItemTags.tags(item, booking: DetailFacts.bookingOf(item, in: list), me: book.me,
                                         members: overview.members, bookingsKnown: known, today: today)
                let hint = earlier[item.id].flatMap { clock in
                    item.time.periodLabel.map { Copy.itinerary.periodEarlier($0, DateText.clockText(clock)) }
                }
                VStack(alignment: .leading, spacing: 0) {
                    Button { router.follow(.item(date: item.date, id: item.id)) } label: {
                        TimelineRow(time: item.time.timelineTime, title: item.title, note: item.note,
                                    timeHint: hint, tags: tags.map(\.view))
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("itinerary.item.\(item.title)")
                    .modifier(ReorderRow(item: item, items: items, enabled: !book.archived))
                    if !own.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            ForEach(Array(own.enumerated()), id: \.offset) { CheckHint(check: $0.element) }
                        }
                        .padding(.bottom, 12)
                    }
                    if n < items.count - 1 { TPDivider() }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.itinerary.timelineLabel(DateText.dayLabel(detail.day.date)))
    }
}

/// 检查提示（网页 CheckHint）：琥珀浅底的一句话。这一版不认识的种类说「有一条提醒这个版本还看不懂」。
struct CheckHint: View {
    let check: DayCheck

    var body: some View {
        Text(ItineraryCopy.check(check))
            .tpFont(.secondary)
            .foregroundStyle(.tp(.attention))
            .padding(.vertical, 10)
            .padding(.horizontal, 12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
    }
}

/// 「让 AI 填」（网页 AskAiSheet）：一句可以复制给自己的 AI 的话，和去连接 AI 的入口（产品设计 §5.7）。
struct AskAISheet: View {
    let bookTitle: String
    let dayLabel: String
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss
    @State private var copied = false

    var body: some View {
        let t = Copy.itinerary.askAi.self
        let prompt = t.prompt(bookTitle, dayLabel)
        SheetContainer(title: t.title) {
            Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            Text(prompt)
                .tpFont(.body)
                .foregroundStyle(.tp(.ink))
                .textSelection(.enabled)
                .padding(.vertical, 10)
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            FlowRow(spacing: 8) {
                Button(copied ? t.copied : t.copy) {
                    UIPasteboard.general.string = prompt
                    copied = true
                    Haptics.light()
                    UIAccessibility.post(notification: .announcement, argument: t.copied)
                }
                .buttonStyle(.tp(.accent))
                Button(t.connect) {
                    dismiss()
                    router.follow(.connectAI)
                }
                .buttonStyle(.tp(.secondary))
            }
        }
        .presentationDetents([.medium, .large])
    }
}
