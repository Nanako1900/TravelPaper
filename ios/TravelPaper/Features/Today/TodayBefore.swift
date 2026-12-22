import SwiftUI

/// 出发前：「还有 N 天出发」、一句话的概要、按城市分的路线（网页 Countdown）。
struct Countdown: View {
    let overview: BookOverview
    let today: String

    var body: some View {
        let book = overview.book
        let left = max(0, DateText.daysBetween(today, book.startDate))
        let nights = DateText.daysBetween(book.startDate, book.endDate)
        let people = overview.members.filter { $0.status == .active }.count
        let segments = TodayLogic.routeSegments(overview.days, endDate: book.endDate)
        VStack(alignment: .leading, spacing: 14) {
            PhaseHeading(line: Copy.today.phaseLine(DateText.dayLabel(today)), heading: TodayCopy.countdown(left),
                         subtitle: Copy.today.summary(DateText.dayLabel(book.startDate), DateText.dayLabel(book.endDate),
                                                      people, nights),
                         spacing: 14)
            if !segments.isEmpty { RouteCard(segments: segments) }
        }
        .phaseBlock()
    }
}

/// 按城市分段的路线：每行最多三段，段与段之间一条虚线。
private struct RouteCard: View {
    let segments: [TodayLogic.RouteSegment]

    var body: some View {
        let rows = stride(from: 0, to: segments.count, by: 3).map { Array(segments[$0..<min($0 + 3, segments.count)]) }
        VStack(spacing: 0) {
            ForEach(Array(rows.enumerated()), id: \.offset) { r, row in
                HStack(alignment: .top, spacing: 0) {
                    ForEach(Array(row.enumerated()), id: \.offset) { i, segment in
                        if r > 0 || i > 0 { DashedRule().padding(.vertical, 10) }
                        SegmentCell(segment: segment)
                    }
                }
                .fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous).strokeBorder(Color.tp(.line), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
    }
}

private struct SegmentCell: View {
    let segment: TodayLogic.RouteSegment
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(DateText.span(segment.from, segment.to)).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
                .accessibilityLabel("\(DateText.full(segment.from)) – \(DateText.full(segment.to))")
            Text(segment.city ?? Copy.today.noCity).tpFont(.city, .bold).foregroundStyle(.tp(.ink))
            Text(Copy.today.nights(segment.nights)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            if let stay = segment.stayTitle {
                Text(stay).tpFont(.label).foregroundStyle(.tp(.ink3))
                    .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 2)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}

/// 竖的虚线（2 像素，强边线色）。
struct DashedRule: View {
    var body: some View {
        GeometryReader { geo in
            Path { p in
                p.move(to: CGPoint(x: 1, y: 0))
                p.addLine(to: CGPoint(x: 1, y: geo.size.height))
            }
            .stroke(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 2, dash: [6, 6]))
        }
        .frame(width: 2)
        .accessibilityHidden(true)
    }
}

/// 和定稿相比：这本书离商量好的那一版改了多少（产品设计 §10.3，网页 CompareCard）。
struct CompareCard: View {
    let book: Book
    @Environment(AppRouter.self) private var router

    var body: some View {
        let base = book.baseline
        TodaySection(title: Copy.today.compare.heading, identifier: "today.compare") {
            if let base {
                StatusTag(text: Copy.today.compare.finalOn(DateText.monthDay(DateText.date(of: base.setAt,
                                                                                          timeZone: book.timezone))))
            }
        } content: {
            Card(padding: EdgeInsets(top: 16, leading: 16, bottom: 6, trailing: 16)) {
                VStack(alignment: .leading, spacing: 6) {
                    if let base {
                        if base.changesSince == 0 {
                            Text(Copy.today.compare.same).tpFont(.emphasis, .semibold).padding(.bottom, 10)
                        } else {
                            Text(TodayCopy.compareChanged(total: base.changesSince, ai: base.aiChangesSince))
                                .tpFont(.emphasis, .semibold)
                            Text(TodayCopy.compareManual(base.changesSince - base.aiChangesSince)
                                 + Copy.today.compare.aiOnly)
                                .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                            RowLink(title: Copy.today.compare.view) { router.follow(.compare(from: base.snapshotId)) }
                        }
                    } else {
                        Text(Copy.today.compare.noFinal).tpFont(.emphasis, .semibold)
                        Text(Copy.today.compare.noFinalBody).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                        RowLink(title: Copy.today.compare.history) { router.follow(.history) }
                    }
                }
                .foregroundStyle(.tp(.ink))
            }
        }
    }
}

/// 出发那天：第一天的前几项和这一天的检查提示（网页 DepartureDay）。
struct DepartureDay: View {
    let book: Book
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env
    private static let preview = 4

    var body: some View {
        let day = store.day(book.startDate)
        TodaySection(title: Copy.today.departure.heading(DateText.dayLabel(book.startDate)), top: 16,
                     identifier: "today.departure") {
            if let detail = day.value {
                Card {
                    VStack(alignment: .leading, spacing: 14) {
                        if detail.items.isEmpty {
                            Text(Copy.today.departure.empty).tpFont(.control).foregroundStyle(.tp(.ink2))
                        }
                        ForEach(detail.items.prefix(Self.preview), id: \.id) { item in
                            Button { router.follow(.item(date: book.startDate, id: item.id)) } label: {
                                TimelineRow(time: item.time.timelineTime, title: item.title, compact: true)
                                    .expandedTapArea()
                            }
                            .buttonStyle(.plain)
                        }
                        ForEach(Array(detail.checks.enumerated()), id: \.offset) { _, check in
                            Text(TodayCopy.check(check))
                                .tpFont(.secondary)
                                .foregroundStyle(.tp(.attention))
                                .padding(.horizontal, 12)
                                .padding(.vertical, 10)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(Color.tp(.attentionFaint),
                                            in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        }
                        let more = detail.items.count - Self.preview
                        if more > 0 {
                            RowLink(title: Copy.today.departure.more(more), weight: .medium) {
                                router.follow(.day(book.startDate))
                            }
                        }
                    }
                }
            } else if let error = day.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await day.load() } }
            } else {
                SkeletonBlock(height: 160)
            }
        }
        .task(id: book.startDate) { await day.load() }
    }
}

extension View {
    /// 行本身不到 44 高（今天页的紧凑时间线），点击区上下各扩到 44，不改排版。
    func expandedTapArea(height: CGFloat = 21) -> some View {
        let extra = max(0, (TPSpace.target - height) / 2)
        return padding(.vertical, extra).contentShape(Rectangle()).padding(.vertical, -extra)
    }
}
