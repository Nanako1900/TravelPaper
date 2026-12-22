import SwiftUI

/// 一天（网页 ReaderDay）：上边线、日期和城市、「第 n 天」和这一天的名字、配图、各项和怎么过去、挂在这一天的页面、手记。
struct ReaderDayView: View {
    let day: ReaderBook.Day
    let number: Int
    let book: ReaderBook
    let pages: [ReaderBook.Page]
    /// 我的标识：有我的手记写「改我的手记」，没有写「写我的手记」。
    let me: String
    /// 归档的书没有「改」「写」的入口。
    let archived: Bool
    @Environment(AppRouter.self) private var router

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(alignment: .top, spacing: 12) {
                ReaderDayHeading(day: day, number: number)
                Spacer(minLength: 0)
                if !archived {
                    // 只有一个字：可点的范围至少 44 宽，字还是靠右。
                    Button { router.follow(.day(day.date)) } label: {
                        Text(Copy.book.reader.edit).frame(minWidth: TPSpace.target, alignment: .trailing)
                    }
                        .buttonStyle(.tp(.link))
                        .accessibilityLabel(Copy.book.reader.editItinerary(number))
                        .accessibilityIdentifier("reader.edit.\(day.date)")
                }
            }
            ReaderFigure(photo: day.photo, label: day.title ?? "")
            ReaderDayItems(day: day, photos: book.itemPhotos)
            if !pages.isEmpty {
                VStack(alignment: .leading, spacing: 16) {
                    ForEach(pages) { ReaderPageBody(page: $0, ground: .surface) }
                }
                .padding(TPSpace.card)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            }
            if !archived || !day.journals.isEmpty { journals }
        }
        .padding(.top, 24)
        .overlay(alignment: .top) { Rectangle().fill(Color.tp(.line)).frame(height: 1) }
    }

    private var journals: some View {
        let r = Copy.book.reader.self
        return VStack(alignment: .leading, spacing: 12) {
            AdaptiveStack(alignment: .firstTextBaseline, spacing: 12, verticalSpacing: 0) {
                Text(r.journals).readerFont(.journalsTitle).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 0)
                if !archived {
                    Button(day.journals.contains { $0.memberID == me } ? r.editJournal : r.writeJournal) {
                        router.journalDate = day.date
                        router.follow(.journal)
                    }
                    .buttonStyle(.tp(.link))
                    .accessibilityIdentifier("reader.journal.\(day.date)")
                }
            }
            if day.journals.isEmpty { Text(r.noJournal).tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
            VStack(alignment: .leading, spacing: 16) {
                ForEach(day.journals, id: \.memberID) { ReaderJournalEntry(entry: $0, members: book.members) }
            }
        }
        .padding(.top, 16)
        .overlay(alignment: .top) { TPDivider() }
    }
}

struct ReaderDayHeading: View {
    let day: ReaderBook.Day
    let number: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(ReaderCopy.dayMeta(day)).tpFont(.label).foregroundStyle(.tp(.ink3))
            VStack(alignment: .leading, spacing: 0) {
                Text(Copy.book.reader.dayNumber(number)).readerFont(.dayTitle).foregroundStyle(.tp(.ink))
                if let title = day.title, !title.isEmpty {
                    Text(title).readerFont(.daySubtitle).foregroundStyle(.tp(.ink2))
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            .accessibilityHeading(.h2)
            .accessibilityIdentifier(ReaderAnchor.day(day.date).identifier)
        }
    }
}

/// 这一天的各项，中间是怎么过去；还没有安排时一句话。
struct ReaderDayItems: View {
    let day: ReaderBook.Day
    let photos: [String: ReaderBook.Photo]

    var body: some View {
        if day.items.isEmpty {
            Text(Copy.book.reader.dayEmpty).readerFont(.lead).foregroundStyle(.tp(.ink3))
        } else {
            let earlier = TimeOrder.periodsOutOfOrder(day.items.map { ($0.id, $0.time) })
            ForEach(ReaderLogic.sequence(items: day.items, legs: day.legs)) { entry in
                ReaderDayEntryView(entry: entry, photos: photos, earlier: earlier)
            }
        }
    }
}

struct ReaderDayEntryView: View {
    let entry: ReaderLogic.DayEntry
    let photos: [String: ReaderBook.Photo]
    /// 排在更晚的钟点后面的时段（`TimeOrder.periodsOutOfOrder`）。
    let earlier: [String: String]

    var body: some View {
        switch entry {
        case .item(let item):
            ReaderItemEntry(item: item, photo: photos[item.id], earlierThan: earlier[item.id])
        case .leg(let leg, let from, let to):
            ReaderLegLine(leg: leg, from: from, to: to)
        }
    }
}

/// 一项（网页 ItemEntry）：左边 48 点的时刻，右边名字和标签、车票、住几晚、地点、备注、链接、配图。
struct ReaderItemEntry: View {
    let item: Item
    let photo: ReaderBook.Photo?
    let earlierThan: String?

    var body: some View {
        AdaptiveStack(alignment: .top, spacing: 12, verticalSpacing: 4) {
            time
            VStack(alignment: .leading, spacing: 4) {
                FlowRow(spacing: 6, lineSpacing: 2, centered: true) {
                    Text(item.title).readerFont(.itemTitle).foregroundStyle(.tp(.ink))
                        .accessibilityAddTraits(.isHeader)
                    ReaderTag(text: Copy.itinerary.types[item._type.rawValue], ink: .ink2, background: .muted)
                    if item.highlight { ReaderTag(text: Copy.book.reader.highlight, ink: .accent, background: .accentSoft) }
                    if item.undecided == true {
                        ReaderTag(text: Copy.book.reader.undecided, ink: .attention, background: .attentionSoft)
                    }
                }
                if let earlierThan, let label = item.time.periodLabel {
                    Text(Copy.itinerary.periodEarlier(label, DateText.clockText(earlierThan)))
                        .tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                ReaderItemDetails(item: item, photo: photo)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("reader.item.\(item.id)")
    }

    private var time: some View {
        let t = item.time.formatted
        return VStack(alignment: .leading, spacing: 0) {
            if !t.primary.isEmpty {
                Text(t.primary).readerFont(.person, .semibold, digits: true).foregroundStyle(.tp(.ink2))
            }
            if let end = t.secondary { Text(end).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3)) }
        }
        .padding(.top, 2)
        .frame(minWidth: 48, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}

/// 名字后面的小标签（12/17 中，左右 6，圆角 6）。
struct ReaderTag: View {
    let text: String
    let ink: TPColor
    let background: TPColor
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        Text(text).tpFont(.label, .medium).foregroundStyle(.tp(ink))
            .padding(.horizontal, 6)
            .background(Color.tp(background), in: RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous))
            .fixedSize(horizontal: !dynamicTypeSize.isAccessibilitySize, vertical: true)
    }
}

private struct ReaderItemDetails: View {
    let item: Item
    let photo: ReaderBook.Photo?
    @Environment(\.readerPrint) private var print

    var body: some View {
        if let transport = item.transport {
            VStack(alignment: .leading, spacing: 0) {
                Text(ReaderCopy.ticket(transport)).readerFont(.person)
                if let times = ReaderCopy.ticketTimes(transport) { Text(times).readerFont(.person, digits: true) }
            }
            .foregroundStyle(.tp(.ink2))
        }
        if let stay = item.stay {
            let nights = DateText.daysBetween(stay.checkInDate, stay.checkOutDate)
            if nights > 0 { Text(Copy.book.reader.stayNights(nights)).readerFont(.person).foregroundStyle(.tp(.ink2)) }
        }
        if let place = item.place { placeLines(place) }
        if let note = item.note {
            VStack(alignment: .leading, spacing: 8) {
                ForEach(Array(ReaderLogic.paragraphs(note).enumerated()), id: \.offset) { _, paragraph in
                    Text(paragraph).readerFont(.note).foregroundStyle(.tp(.ink))
                }
            }
            .textSelection(.enabled)
        }
        let links = DetailFacts.links(item.links)
        if !links.isEmpty {
            // 折成几行时行距 20：每个链接上下各伸 10，正好不压到上下一行的。
            FlowRow(spacing: 12, lineSpacing: 20) {
                ForEach(Array(links.enumerated()), id: \.offset) { _, link in ReaderLink(title: link.label, url: link.url) }
            }
        }
        ReaderFigure(photo: photo, label: item.title)
    }

    private func placeLines(_ place: Components.Schemas.Place) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            // AI 常把地点写得和这一项的名字一样，说两遍就多余了。
            if place.name != item.title, !place.name.isEmpty {
                Text(place.name).readerFont(.person).foregroundStyle(.tp(.ink2))
            }
            if let address = place.address, !address.isEmpty {
                Text(address).readerFont(.person).foregroundStyle(.tp(.ink3))
            }
            if print == nil, let maps = Maps.safeHTTPURL(place.mapsUrl) {
                ReaderLink(title: Copy.book.reader.mapLink, url: maps)
            }
        }
    }
}

/// 14/25 的蓝字链接，可点的范围上下扩到 44。
struct ReaderLink: View {
    let title: String
    let url: URL

    var body: some View {
        Link(destination: url) {
            Text(title).readerFont(.person).foregroundStyle(.tp(.accent)).multilineTextAlignment(.leading)
                .padding(.vertical, 10).contentShape(Rectangle())
        }
        .padding(.vertical, -10)
    }
}

/// 两项之间怎么过去（左边一条虚线），两头是从住处出发、回住处。
struct ReaderLegLine: View {
    let leg: Leg
    let from: ReaderLogic.End
    let to: ReaderLogic.End
    @Environment(\.dynamicTypeSize) private var type

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(ReaderCopy.leg(leg, from: from, to: to))
            if let note = leg.note, !note.isEmpty { Text(note) }
        }
        .tpFont(.secondary)
        .foregroundStyle(.tp(.ink3))
        .padding(.vertical, 4)
        .padding(.leading, 14)
        .overlay(alignment: .leading) {
            DashedLine().stroke(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 2, dash: [5, 4])).frame(width: 2)
        }
        .padding(.leading, type.isAccessibilitySize ? 0 : 60)
        .accessibilityElement(children: .combine)
    }

    private struct DashedLine: Shape {
        func path(in rect: CGRect) -> Path {
            Path { p in
                p.move(to: CGPoint(x: rect.midX, y: rect.minY))
                p.addLine(to: CGPoint(x: rect.midX, y: rect.maxY))
            }
        }
    }
}

/// 一页（网页 PageBody）：名字和正文。
struct ReaderPageBody: View {
    let page: ReaderBook.Page
    var ground: TPColor = .ground

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(page.title).readerFont(.pageTitle).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityHeading(.h3)
                .accessibilityIdentifier(ReaderAnchor.page(page.id).identifier)
            MarkdownView(source: page.body, title: page.title, ground: ground)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 一个人这一天的手记。不在名单里的人（已经退出）写「同行人」。
struct ReaderJournalEntry: View {
    let entry: ReaderBook.Entry
    let members: [ReaderBook.Person]

    var body: some View {
        let person = members.first { $0.id == entry.memberID }
        let name = person?.name ?? Copy.book.reader.untitledMember
        VStack(alignment: .leading, spacing: 8) {
            if let person {
                ReaderPersonLabel(person: person, spacing: 8, weight: .semibold)
            } else {
                Text(name).readerFont(.person, .semibold).foregroundStyle(.tp(.ink))
            }
            MarkdownView(source: entry.body, style: .journal)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.book.reader.journalOf(name))
    }
}
