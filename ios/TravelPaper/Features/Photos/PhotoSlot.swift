import SwiftUI

/// 配图放在设计里该在的地方（网页 features/photos/PhotoSlot，产品设计 §8.6）：一张大图和它的来源，几张时下面一排小图，点了换大图。
/// 能做的事收在「配图」后面：每张一行，标出主图，别的「设为主图」，每张「删掉」（都能撤回），再加一张（最多 6 张，从不替换）。
/// 归档的书没有图时什么也不画。
/// 书的封面、某一天、一项日程共用（`cover`：用封面的说法）。
struct PhotoSlot: View {
    let target: PhotoTarget
    /// 这里的 `photo_ids`（最早的在前；没有图时服务端不给）。
    let photoIDs: [String]?
    /// 主图：某一天的 `photo_id`、日程项和书的 `cover_photo_id`（没选过是最早的一张）。
    let primaryID: String?
    /// 看到的这一天、这一项、这本书的版本：选主图时的 If-Match。
    let version: Int
    let alt: String
    var isPlace = false
    var readOnly = false
    var cover = false
    /// 本来就是来改配图的地方（编辑面板、换封面）：能做的事一直展开。
    var managing = false
    /// 主图的高度上限（网页 max-h-56）。
    var maxHeight: CGFloat = 224
    /// 选了主图、删了一张、加了一张之后（目标的版本变了，编辑面板要换上最新的）。
    var onWritten: (() -> Void)?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var removal: AttachmentRemoval?
    @State private var primary = PrimaryState()
    @State private var adding: PhotoAdding?
    @State private var width: CGFloat = 350
    @State private var viewer: ViewerRequest?
    @State private var expanded = false
    /// 点了小图、正在看的那一张；nil 是主图。
    @State private var shownID: String?

    nonisolated static let maxPhotos = 6

    /// 选主图的状态（网页 usePrimary）。
    struct PrimaryState {
        var busy = false
        var error: String?
        var conflict: (photoID: String, by: String?, version: Int)?
    }

    var body: some View {
        let ids = photoIDs ?? (primaryID.map { [$0] } ?? [])
        let locked = readOnly || bookStore.archived
        if !(ids.isEmpty && locked) {
            content(ids, locked: locked)
                .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
                .task(id: ids) { await ItineraryStore.loadAll(ids.map { bookStore.itinerary.attachment($0) }) }
                .onAppear(perform: start)
                .fullScreenCover(item: $viewer) { PhotoViewer(photos: $0.photos, index: $0.index) }
                .turnSheet(item: $adding) { _, turn in
                    PhotoAddSheet(title: cover ? Copy.photos.sheet.titleCover : Copy.photos.sheet.titleAdd, target: target,
                                  isPlace: isPlace, close: turn.close)
                        .environment(bookStore)
                }
        }
    }

    /// 封面和配图的说法（`photos.coverWords.*` / `photos.photoWords.*`）。
    private func word(_ key: String) -> String {
        cover ? Copy.photos.coverWords[key] : Copy.photos.photoWords[key]
    }

    private func content(_ ids: [String], locked: Bool) -> some View {
        let entries = ids.map { bookStore.itinerary.attachment($0) }
        let photos = entries.compactMap(\.value)
        let pending = photos.isEmpty && entries.contains { $0.value == nil && $0.error == nil }
        // 没连上网时不说「配图没加载出来」：配图的字节本来就不存手机（页顶已经说了没网），和以前一样整块不画。
        let failed = entries.first {
            $0.value == nil && $0.error != nil && $0.error?.code != .notFound && $0.error?.code != .network
        }
        let main = photos.first { $0.id == primaryID } ?? photos.first
        return VStack(alignment: .leading, spacing: 8) {
            if pending { SkeletonBlock(height: min(width * 2 / 3, maxHeight), radius: TPRadius.control) }
            if let failed, let error = failed.error {
                ErrorState(title: Copy.photos.loadFailed, error: error, offline: !env.network.isOnline) {
                    Task { for r in entries where r.error != nil { await r.load() } }
                }
            }
            let shown = photos.first { $0.id == shownID } ?? main
            let controls = !locked && (managing || expanded || photos.isEmpty)
            if let shown { figure(shown, photos: photos, foldable: !locked && !managing) }
            if controls, !photos.isEmpty {
                rows(photos, mainID: main?.id)
            } else if photos.count > 1 {
                strip(photos, shownID: shown?.id)
            }
            notices
            if controls {
                if ids.count < Self.maxPhotos {
                    Button(ids.isEmpty ? word("add") : word("addMore")) { adding = PhotoAdding() }
                        .buttonStyle(.tp(.link))
                        .frame(minHeight: TPSpace.target)
                        .accessibilityIdentifier("photos.add")
                } else {
                    Text(Copy.photos.full(Self.maxPhotos)).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
        }
    }

    /// 大图（点开全屏看）和它的来源：自己拍的不写，网上的写来源（可点），AI 生成的写「AI 生成」。
    private func figure(_ main: Attachment, photos: [Attachment], foldable: Bool) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Button {
                viewer = ViewerRequest(photos: photos.map { .init(id: $0.id, path: $0.urls.content, label: alt) },
                                       index: photos.firstIndex { $0.id == main.id } ?? 0)
            } label: {
                RemoteImage(path: main.urls.content)
                    .frame(height: min(width * 2 / 3, maxHeight))
                    .frame(maxWidth: .infinity)
                    .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(alt)
            .accessibilityHint(Copy.attachments.viewer.title)
            // 最大的字时上下排：挤在一行会把来源截成「…」。
            AdaptiveStack(spacing: 12, verticalSpacing: 0) {
                let credit = main.photo.flatMap { $0.origin == .own ? nil : $0 }
                if let credit { PhotoCredit(credit).frame(maxWidth: .infinity, alignment: .leading) }
                if foldable { fold.frame(maxWidth: credit == nil ? .infinity : nil, alignment: .trailing) }
            }
        }
    }

    /// 「配图 ⌄」：展开和收起能做的事。
    private var fold: some View {
        Button { expanded.toggle() } label: {
            HStack(spacing: 4) {
                Text(Copy.photos.heading)
                Image(systemName: expanded ? "chevron.up" : "chevron.down").font(.system(size: 12, weight: .semibold))
                    .accessibilityHidden(true)
            }
        }
        .buttonStyle(.tp(.link))
        .frame(minHeight: TPSpace.target)
        .fixedSize()
        .accessibilityValue(expanded ? Copy.ios.photos.opened : Copy.ios.photos.folded)
        .accessibilityIdentifier("photos.fold")
    }

    /// 几张时的一排小图：点一张，上面的大图换成它（不改主图）。
    private func strip(_ photos: [Attachment], shownID: String?) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                    let on = photo.id == shownID
                    Button { self.shownID = photo.id } label: { thumb(photo, i) }
                        .buttonStyle(.plain)
                        .overlay {
                            if on {
                                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                                    .strokeBorder(Color.tp(.accent), lineWidth: 2)
                            }
                        }
                        .accessibilityLabel(Copy.photos.nth(alt, i + 1))
                        .accessibilityAddTraits(on ? [.isSelected] : [])
                        .accessibilityIdentifier("photos.show.\(i + 1)")
                }
            }
        }
        .padding(.bottom, 4)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.photos.all(photos.count))
    }

    private func thumb(_ photo: Attachment, _ i: Int) -> some View {
        Color.clear.frame(width: 56, height: 56)
            .overlay { RemoteImage(path: photo.urls.thumb) }
            .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .contentShape(Rectangle())
    }

    /// 这里的每一张，一张一行：哪一张是主图，别的「设为主图」，每张「删掉」。
    private func rows(_ photos: [Attachment], mainID: String?) -> some View {
        let t = Copy.photos.self
        let busy = primary.busy || removal?.busy == true
        return VStack(spacing: 0) {
            ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                if i > 0 { TPDivider() }
                HStack(spacing: 12) {
                    thumb(photo, i)
                        .accessibilityElement()
                        .accessibilityLabel(t.nth(alt, i + 1))
                        .accessibilityAddTraits(.isImage)
                    AdaptiveStack(spacing: 12, verticalSpacing: 0) {
                        if photo.id == mainID {
                            StatusTag(text: t.primary, tone: .accent).frame(maxWidth: .infinity, alignment: .leading)
                        } else {
                            Button(t.makePrimary) { Task { await choose(photo.id, version: version) } }
                                .buttonStyle(.tp(.link))
                                .frame(minHeight: TPSpace.target)
                                .disabled(busy)
                                .accessibilityLabel(t.makePrimaryNamed(i + 1))
                                .accessibilityIdentifier("photos.primary.\(i + 1)")
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        Button(t.removeShort) { Task { await removal?.remove(photo, message: t.toast.removed) } }
                            .buttonStyle(.tp(.removedLink))
                            .frame(minHeight: TPSpace.target)
                            .disabled(busy)
                            .accessibilityLabel(t.removeNamed(i + 1))
                            .accessibilityIdentifier("photos.remove.\(i + 1)")
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
            }
        }
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .overlay { RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous).strokeBorder(Color.tp(.line)) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(t.all(photos.count))
    }

    /// 撞上别人刚换过主图或删过这张：说是谁，「用对方的」或者再来一次；其他错误一句话。
    @ViewBuilder private var notices: some View {
        let t = Copy.photos.self
        if let c = primary.conflict {
            ConflictNotice(by: c.by, theirs: t.theirs,
                           useTheirs: { primary.conflict = nil },
                           keepMine: { Task { await choose(c.photoID, version: c.version) } })
                .disabled(primary.busy)
        }
        if let removal, let theirs = removal.conflict {
            ConflictNotice(by: bookStore.edits.name(theirs.updatedByMemberId), theirs: t.theirs,
                           keepMineTitle: word("remove"),
                           useTheirs: { removal.reset() },
                           keepMine: { Task { await removal.remove(theirs, message: t.toast.removed) } })
                .disabled(removal.busy)
        }
        if let error = primary.error ?? removal?.error {
            Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
        }
    }

    private func start() {
        guard removal == nil else { return }
        let book = bookStore
        let r = AttachmentRemoval(bookID: book.bookID, env: env)
        r.putTheirs = { book.itinerary.attachment($0.id).set($0) }
        let written = onWritten
        r.refresh = {
            await book.refreshAfterAttachments()
            written?()
        }
        removal = r
    }

    /// 选主图：改目标自己（If-Match 是看到的版本），成功后「主图已换好 · 撤回」。
    private func choose(_ photoID: String, version: Int) async {
        guard !primary.busy, let api = env.api else {
            if env.api == nil { primary.error = ErrorText.text(for: APIError.network, offline: true) }
            return
        }
        primary = PrimaryState(busy: true)
        let book = bookStore
        do {
            let cs = try await AttachmentAPI.setPrimary(api: api, bookID: book.bookID, target: target, version: version,
                                                        photoID: photoID)
            primary = PrimaryState()
            shownID = nil
            Haptics.success()
            let written = onWritten
            env.toasts.show(Copy.photos.toast.primary, undo: ChangeSets.undoAction(cs, bookID: book.bookID, env: env) {
                await book.refreshAfterAttachments()
                written?()
            })
            await book.refreshAfterAttachments()
            written?()
        } catch {
            var next = PrimaryState()
            if error.isConflict, let current = error.current(as: VersionedBy.self) {
                next.conflict = (photoID, book.edits.name(current.updatedByMemberId), current.version)
            } else {
                next.error = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
            primary = next
        }
    }
}

/// 正在加一张配图。
private struct PhotoAdding: Identifiable { let id = UUID() }

/// 版本冲突时服务端现在的版本里我们要的两样：版本号和谁改的。
struct VersionedBy: Decodable {
    let version: Int
    let updatedByMemberId: String?

    enum CodingKeys: String, CodingKey {
        case version
        case updatedByMemberId = "updated_by_member_id"
    }
}

/// 封面的一切（网页 features/photos/CoverSheet）：主图和来源、每一张的设为主图和删掉、再加一张封面图。
/// 没有封面时直接是加封面的面板（网页今天页的「加封面」）。删掉最后一张时面板留着（还能撤回、能再加）。
struct CoverSheet: View {
    let close: () -> Void
    @Environment(BookStore.self) private var bookStore
    @State private var addOnly: Bool?

    var body: some View {
        Group {
            if let book = bookStore.book {
                if addOnly ?? (book.coverPhotoId == nil && (book.photoIds ?? []).isEmpty) && !book.archived {
                    PhotoAddSheet(title: Copy.photos.sheet.titleCover, target: .init(_type: .book, id: book.id),
                                  isPlace: false, close: close)
                } else {
                    SheetContainer(title: Copy.photos.sheet.titleCover) {
                        PhotoSlot(target: .init(_type: .book, id: book.id), photoIDs: book.photoIds,
                                  primaryID: book.coverPhotoId, version: book.version,
                                  alt: Copy.photos.coverAlt(book.title), readOnly: book.archived, cover: true, managing: true)
                    }
                    .presentationDetents([.medium, .large])
                }
            }
        }
        .onAppear {
            // 打开时定下是哪一种，之后加上、删掉都不换面板。
            if addOnly == nil, let book = bookStore.book {
                addOnly = book.coverPhotoId == nil && (book.photoIds ?? []).isEmpty && !book.archived
            }
        }
    }
}
