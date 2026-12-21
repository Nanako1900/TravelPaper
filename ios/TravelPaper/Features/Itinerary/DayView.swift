import SwiftUI

/// 选中的一天（网页 DayView）：这一天的标题、「这一天还缺什么」、时间线、怎么走、这一天的照片。
/// 一天的内容还在读时，标题先用书的概览里的摘要画出来，只有时间线是骨架。
struct DayView: View {
    let overview: BookOverview
    let date: String
    /// 「这一天还没有配图」：滚到这一天的标题（配图在那里）。
    let scrollToHead: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var askAI = false

    static let headID = "itinerary.dayHead"

    var body: some View {
        let store = bookStore.itinerary
        let day = store.day(date)
        let summary = overview.days.first { $0.date == date }
        let archived = overview.book.archived
        VStack(alignment: .leading, spacing: 0) {
            StaleNote(resource: day).padding(.horizontal, TPSpace.page).padding(.top, 8)
            ResourceView(resource: day) {
                if let summary {
                    DayHeader(book: overview.book, day: summary)
                    TimelineSkeleton()
                } else {
                    SkeletonPage {
                        DayHeadSkeleton()
                        TimelineSkeleton()
                    }
                }
            } content: { detail in
                DayHeader(book: overview.book, day: detail.day)
                if !archived {
                    DayGaps(date: date, items: detail.items, scrollToHead: scrollToHead)
                }
                DayTimelineSection(overview: overview, detail: detail) { askAI = true }
            }
            .padding(.horizontal, day.value == nil && day.error != nil ? TPSpace.page : 0)
            .padding(.top, day.value == nil && day.error != nil ? 16 : 0)
        }
        .task(id: date) {
            async let d: Void = day.load()
            async let g: Void = store.completeness(date).load()
            _ = await (d, g)
        }
        .sheet(isPresented: $askAI) {
            AskAISheet(bookTitle: overview.book.title, dayLabel: DateText.dayLabel(date))
        }
    }
}

/// 这一天的标题（网页 DayHeader）：配图，「12/10 周四 · 到雾川」，城市和住处，和定稿比，改这一天。
struct DayHeader: View {
    let book: Book
    let day: DaySummary
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.itinerary.day.self
        VStack(alignment: .leading, spacing: 4) {
            DayPhoto(day: day, archived: book.archived)
            Text(ItineraryCopy.dayHeading(day.date, title: day.title))
                .tpFont(.section, .bold)
                .foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
            Text("\(day.city.map { t.city($0) } ?? t.noCity) · \(day.stayTitle.map { t.stay($0) } ?? t.noStay)")
                .tpFont(.secondary)
                .foregroundStyle(.tp(.ink2))
            if book.baseline != nil || !book.archived {
                FlowRow(spacing: 16) {
                    if book.baseline != nil {
                        Button(day.drift > 0 ? t.drift(day.drift) : t.sameAsFinal) {
                            router.follow(day.drift > 0 ? .compareDay(day.date) : .history)
                        }
                        .tpFont(.secondary, .medium)
                        .foregroundStyle(.tp(.accent))
                        .frame(minHeight: TPSpace.target)
                    }
                    if !book.archived {
                        Button(t.edit) { router.follow(.editDay(day.date)) }.buttonStyle(.tp(.link))
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 16)
        .id(DayView.headID)
    }
}

/// 这一天的配图（网页 features/photos DayPhoto → PhotoSlot）：主图和来源，几张时下面一排小图标出主图。
/// 「加配图」「再加一张配图」去编辑（第 5 段）；设为主图和删掉也在那里做。归档的书没有图时什么也不画。
struct DayPhoto: View {
    let day: DaySummary
    let archived: Bool
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var width: CGFloat = 350
    @State private var viewer: ViewerRequest?

    static let maxPhotos = 6

    var body: some View {
        let store = bookStore.itinerary
        let ids = day.photoIds ?? (day.photoId.map { [$0] } ?? [])
        let entries = ids.map { store.attachment($0) }
        let photos = entries.compactMap(\.value)
        let pending = photos.isEmpty && entries.contains { $0.value == nil && $0.error == nil }
        let main = photos.first { $0.id == day.photoId } ?? photos.first
        let alt = Copy.photos.dayAlt(DateText.dayLabel(day.date))
        if !(ids.isEmpty && archived) {
            VStack(alignment: .leading, spacing: 8) {
                if pending {
                    SkeletonBlock(height: min(width * 2 / 3, 224), radius: TPRadius.control)
                }
                if let main {
                    VStack(alignment: .leading, spacing: 4) {
                        Button {
                            viewer = ViewerRequest(photos: photos.map { .init(id: $0.id, path: $0.urls.content, label: alt) },
                                                   index: photos.firstIndex { $0.id == main.id } ?? 0)
                        } label: {
                            RemoteImage(path: main.urls.content)
                                .frame(height: min(width * 2 / 3, 224))
                                .frame(maxWidth: .infinity)
                                .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(alt)
                        .accessibilityHint(Copy.attachments.viewer.title)
                        if let credit = main.photo { PhotoCredit(credit) }
                    }
                }
                if photos.count > 1 || (!archived && !photos.isEmpty) {
                    thumbnails(photos, mainID: main?.id, alt: alt)
                }
                if !archived {
                    if ids.count < Self.maxPhotos {
                        Button(ids.isEmpty ? Copy.photos.photoWords.add : Copy.photos.photoWords.addMore) {
                            router.follow(.addDayPhoto(day.date))
                        }
                        .buttonStyle(.tp(.link))
                    } else {
                        Text(Copy.photos.full(Self.maxPhotos)).tpFont(.label).foregroundStyle(.tp(.ink3))
                    }
                }
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
            .task(id: ids) { await ItineraryStore.loadAll(entries) }
            .fullScreenCover(item: $viewer) { PhotoViewer(photos: $0.photos, index: $0.index) }
        }
    }

    private func thumbnails(_ photos: [Attachment], mainID: String?, alt: String) -> some View {
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8, alignment: .top), count: 3),
                  alignment: .leading, spacing: 8) {
            ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                VStack(alignment: .leading, spacing: 4) {
                    Color.clear
                        .aspectRatio(1, contentMode: .fit)
                        .overlay { RemoteImage(path: photo.urls.thumb) }
                        .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        .accessibilityElement()
                        .accessibilityLabel(Copy.photos.nth(alt, i + 1))
                        .accessibilityAddTraits(.isImage)
                    if photo.id == mainID {
                        StatusTag(text: Copy.photos.primary, tone: .accent)
                    }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.photos.all(photos.count))
    }
}

/// 打开大图：哪几张，从第几张开始。
struct ViewerRequest: Identifiable {
    let id = UUID()
    let photos: [PhotoViewer.Photo]
    let index: Int
}

extension PhotoCredit {
    /// 附件里记的来源（契约 PhotoSource）。
    init(_ source: Components.Schemas.PhotoSource) {
        self.init(origin: Origin(rawValue: source.origin.rawValue) ?? .own, sourceName: source.sourceName,
                  sourceURL: DetailFacts.safeHTTPURL(source.sourceUrl))
    }
}

/// 这一天还缺什么（网页 DayGaps）：标题下面一行收着的提示，点开是服务端查出的缺口，每一条去补它的地方。
/// 这一天齐了、还在读、或者读不到时（例如离线）什么也不画：它只是提示。归档的书没有。
struct DayGaps: View {
    let date: String
    let items: [Item]
    let scrollToHead: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var open = false

    var body: some View {
        let lines = GapLines.lines(bookStore.itinerary.issues(date), items: items)
        let t = Copy.completeness.self
        if !lines.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                Button { open.toggle() } label: {
                    HStack(spacing: 12) {
                        Text(t.summary(lines.count)).foregroundStyle(.tp(.ink2))
                        Spacer(minLength: 0)
                        Text(open ? t.hide : t.show).fontWeight(.semibold).foregroundStyle(.tp(.ink))
                    }
                    .tpFont(.secondary)
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityValue(open ? t.hide : t.show)
                .accessibilityIdentifier("itinerary.gaps")
                if open {
                    VStack(alignment: .leading, spacing: 8) {
                        VStack(alignment: .leading, spacing: 0) {
                            ForEach(lines) { line in
                                Button { go(line.target) } label: {
                                    HStack(spacing: 12) {
                                        Text(line.text).foregroundStyle(.tp(.ink2))
                                            .frame(maxWidth: .infinity, alignment: .leading)
                                        Text(verbatim: "›").foregroundStyle(.tp(.ink3)).accessibilityHidden(true)
                                    }
                                    .tpFont(.secondary)
                                    .padding(.vertical, 6)
                                    .frame(minHeight: TPSpace.target)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        Text(aiHint)
                            .tpFont(.label)
                            .foregroundStyle(.tp(.ink3))
                            .environment(\.openURL, OpenURLAction { _ in
                                router.follow(.connectAI)
                                return .handled
                            })
                    }
                    .padding(.top, 4)
                    .padding(.bottom, 12)
                    .overlay(alignment: .top) { TPDivider() }
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(t.listLabel)
                }
            }
            .padding(.horizontal, 12)
            .background(Color.tp(.muted).opacity(0.6),
                        in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 8)
        }
    }

    /// 「这些通常可以交给你的 AI 去补… 连接 AI」，末尾的「连接 AI」是链接。
    private var aiHint: AttributedString {
        var text = AttributedString(Copy.completeness.aiHint + " ")
        var link = AttributedString(Copy.completeness.connectAi)
        link.link = URL(string: "travelpaper-app:connect-ai")
        link.foregroundColor = Color.tp(.accent)
        link.inlinePresentationIntent = .stronglyEmphasized
        text.append(link)
        return text
    }

    private func go(_ target: GapTarget) {
        switch target {
        case .item(let id): router.follow(.item(date: date, id: id))
        case .day: open = false
        case .route: router.follow(.route(date))
        case .editDay: router.follow(.editDay(date))
        case .dayPhoto: scrollToHead()
        case .addItem: router.follow(.newItem(date: date))
        }
    }
}
