import SwiftUI

/// 正在排成要打印的样子（网页的 `print:` 样式）：图事先读好放在这里；改、写、在地图上看这类链接不画，链接是下划线。
struct ReaderPrintContext {
    let images: [String: UIImage]
}

extension EnvironmentValues {
    /// 在屏幕上看时为 nil。
    @Entry var readerPrint: ReaderPrintContext?
}

/// 配图（网页 ReaderFigure）：3:2、圆角 10，不是自己的下面写来源。没有图什么也不画，不留空位。
struct ReaderFigure: View {
    let photo: ReaderBook.Photo?
    let label: String
    @Environment(\.readerPrint) private var print

    var body: some View {
        if let photo, print == nil || print?.images[photo.path] != nil {
            VStack(alignment: .leading, spacing: 4) {
                Color.tp(.muted)
                    .aspectRatio(3.0 / 2.0, contentMode: .fit)
                    .overlay {
                        if let image = print?.images[photo.path] {
                            Image(uiImage: image).resizable().scaledToFill()
                        } else if print == nil {
                            AlbumThumb(path: photo.path) { EmptyView() }
                        }
                    }
                    .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                    .accessibilityElement()
                    .accessibilityAddTraits(.isImage)
                    .accessibilityLabel(label)
                if photo.origin != .own {
                    PhotoCredit(origin: photo.origin, sourceName: photo.sourceName, sourceURL: photo.sourceURL)
                }
            }
        }
    }
}

/// 封面（网页 ReadingView 的 Cover）：旅书、书名、日期、经过的城市、同行人、封面图，下面是 `extra`。
struct ReaderCover<Extra: View>: View {
    let book: ReaderBook
    @ViewBuilder var extra: Extra

    var body: some View {
        let r = Copy.book.reader.self
        let route = ReaderLogic.route(book.days.map(\.city))
        VStack(alignment: .leading, spacing: 16) {
            Text(r.eyebrow).tracking(2.4).tpFont(.label).foregroundStyle(.tp(.ink3)).padding(.vertical, 2)
            Text(book.title).readerFont(.bookTitle).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityHeading(.h1)
                .accessibilityIdentifier("reader.title")
            Text(r.dates(DateText.span(book.startDate, book.endDate), DateText.range(book.startDate, book.endDate).count,
                         ReaderLogic.nights(book.startDate, book.endDate)))
                .readerFont(.dates, digits: true).foregroundStyle(.tp(.ink2))
            if !route.isEmpty {
                Text(route.joined(separator: Copy.ios.reader.routeSeparator)).readerFont(.route).foregroundStyle(.tp(.ink2))
            }
            FlowRow(spacing: 12, lineSpacing: 12) {
                ForEach(book.members) { ReaderPersonLabel(person: $0) }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Copy.common.members(book.members.count))
            ReaderFigure(photo: book.coverPhoto, label: book.title)
            extra
        }
    }
}

/// 头像和名字。
struct ReaderPersonLabel: View {
    let person: ReaderBook.Person
    var spacing: CGFloat = 6
    var weight: Font.Weight?

    var body: some View {
        HStack(spacing: spacing) {
            MemberAvatar(name: person.name, color: person.color, size: 24).accessibilityHidden(true)
            Text(person.name).readerFont(.person, weight).foregroundStyle(.tp(.ink))
        }
        .accessibilityElement(children: .combine)
    }
}

/// 目录：总览、每一天、自由页面，点一行跳到那一章。
struct ReaderContents: View {
    let book: ReaderBook
    let freePages: [ReaderBook.Page]
    let jump: (ReaderAnchor) -> Void

    var body: some View {
        let r = Copy.book.reader.self
        Card {
            Text(r.toc).readerFont(.contentsTitle).foregroundStyle(.tp(.ink))
                .padding(.bottom, 8)
                .accessibilityAddTraits(.isHeader)
            row(.overview) { Text(r.overview).foregroundStyle(.tp(.accent)) }
            ForEach(Array(book.days.enumerated()), id: \.element.id) { i, day in
                row(.day(day.date)) {
                    AdaptiveStack(alignment: .firstTextBaseline, spacing: 8, verticalSpacing: 0) {
                        Text(r.dayNumber(i + 1)).fontWeight(.semibold).foregroundStyle(.tp(.accent)).fixedSize()
                        Text(ReaderCopy.tocDay(day)).foregroundStyle(.tp(.ink2))
                    }
                }
            }
            ForEach(freePages) { page in
                row(.page(page.id)) { Text(page.title).foregroundStyle(.tp(.accent)) }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("reader.toc")
    }

    private func row(_ anchor: ReaderAnchor, @ViewBuilder label: () -> some View) -> some View {
        Button { jump(anchor) } label: {
            label()
                .multilineTextAlignment(.leading)
                .readerFont(.row)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("toc.\(anchor.identifier)")
    }
}

/// 总览：几个人、几晚，每晚住哪。
struct ReaderOverview: View {
    let book: ReaderBook
    @Environment(\.dynamicTypeSize) private var type

    var body: some View {
        let r = Copy.book.reader.self
        let stays = ReaderLogic.staysByNight(book.days)
        VStack(alignment: .leading, spacing: 12) {
            Text(r.overview).readerFont(.chapter).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityHeading(.h2)
                .accessibilityIdentifier(ReaderAnchor.overview.identifier)
            Text([r.overviewPeople(book.members.count), r.overviewNights(ReaderLogic.nights(book.startDate, book.endDate))]
                .joined(separator: " · "))
                .readerFont(.lead).foregroundStyle(.tp(.ink))
            if !stays.isEmpty {
                Text(r.staysHeading).readerFont(.row, .semibold).foregroundStyle(.tp(.ink2))
                    .accessibilityAddTraits(.isHeader)
                if type.isAccessibilitySize {
                    VStack(alignment: .leading, spacing: 8) {
                        ForEach(stays, id: \.date) { s in VStack(alignment: .leading, spacing: 0) { night(s) } }
                    }
                } else {
                    Grid(alignment: .topLeading, horizontalSpacing: 16, verticalSpacing: 4) {
                        ForEach(stays, id: \.date) { s in GridRow { night(s) } }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private func night(_ stay: ReaderLogic.NightStay) -> some View {
        Text(DateText.dayLabel(stay.date)).readerFont(.row, digits: true).foregroundStyle(.tp(.ink3))
        Text(stay.title ?? Copy.book.reader.stayNone).readerFont(.row).foregroundStyle(.tp(.ink))
    }
}

/// 加载骨架，一块一块照开头的样子（网页 ReaderSkeleton）。
struct ReaderSkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 16) {
                SkeletonBlock(width: 40, height: 17)
                SkeletonBlock(width: 176, height: 42)
                SkeletonBlock(width: 192, height: 29)
                SkeletonBlock(width: 112, height: 32)
                SkeletonBlock(width: 224, height: 25)
                SkeletonBlock(height: 96)
            }
            SkeletonBlock(height: 420, radius: TPRadius.card).padding(.top, 32)
        }
        .padding(.top, 24)
    }
}
