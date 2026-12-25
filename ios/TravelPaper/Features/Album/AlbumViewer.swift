import SwiftUI

/// 打开哪一张大图。
struct AlbumViewerRequest: Identifiable, Hashable {
    let id: String
}

/// 看大图（网页 PhotoViewer）：全屏墨底，左右滑换一张（双指、双击放大，放大时不翻页），
/// 上面关闭、「1 / 15」、上一张、下一张；下面谁拍的、什么时候、归在哪、原图的格式和大小，
/// 和「放进阅读页」「下载原图」「存到手机」「改归属」「删除」。用 `.fullScreenCover` 打开。
struct AlbumViewer: View {
    let pages: AlbumPages
    let names: AlbumNames
    let readOnly: Bool
    /// 我是谁：只有传的人能删（网页 canDelete）。
    let me: String
    @State private var current: String?
    @State private var zoomed = false
    @State private var export: ExportFile?
    /// 改归属的面板（在大图上面打开，网页也是叠在大图上）。
    @State private var sheet: AlbumSheet?
    /// 要删的那一张，等确认。
    @State private var deleting: [AlbumPhoto]?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.dismiss) private var dismiss
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    init(request: AlbumViewerRequest, pages: AlbumPages, names: AlbumNames, readOnly: Bool, me: String) {
        self.pages = pages
        self.names = names
        self.readOnly = readOnly
        self.me = me
        _current = State(initialValue: request.id)
    }

    var body: some View {
        let photos = pages.items
        let index = photos.firstIndex { $0.id == current }
        VStack(spacing: 0) {
            if let index {
                topBar(index: index, count: photos.count, photos: photos)
                strip(photos)
                details(photos[index])
            }
        }
        .background(Color.tp(.ink).ignoresSafeArea())
        .toastHost()
        .exportsFile($export, toasts: env.toasts)
        .turnSheet(item: $sheet) { sheet, turn in
            switch sheet {
            case .move(let photos):
                DestinationSheet(mode: .move, title: Copy.album.dest.moveTitle(photos.count),
                                 initial: AlbumPlace.current(of: photos.first),
                                 names: names, busy: bookStore.album.writing) { place in
                    Task { if await bookStore.album.move(photos, to: place) { turn.close() } }
                }
            case .reader(let photo):
                ReaderPhotoSheet(photo, book: bookStore, names: names, done: turn.close).environment(bookStore)
            case .destination:
                EmptyView()
            }
        }
        .confirmsAlbumDeletion($deleting) { photos in Task { await bookStore.album.delete(photos) } }
        // 这一张不在了（删掉了、移到别处）：关掉（网页 viewIndex < 0）。
        .onChange(of: index == nil) { _, gone in if gone { dismiss() } }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(index.map { Copy.album.viewer.label(photos[$0].filename) } ?? "")
        .accessibilityIdentifier("album.viewer")
    }

    private func go(_ photos: [AlbumPhoto], _ i: Int) {
        guard photos.indices.contains(i) else { return }
        withAnimation(reduceMotion ? nil : .easeOut(duration: 0.25)) { current = photos[i].id }
        // 快到已经读到的最后一张时接着取。
        if i >= photos.count - 3 { Task { await pages.loadMore() } }
    }

    private func topBar(index: Int, count: Int, photos: [AlbumPhoto]) -> some View {
        let v = Copy.album.viewer.self
        return HStack(spacing: 0) {
            Button { dismiss() } label: {
                Image(systemName: "xmark").font(.system(size: 20, weight: .medium)).foregroundStyle(.tp(.white))
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .accessibilityLabel(v.close)
            .accessibilityIdentifier("album.viewer.close")
            Spacer(minLength: 8)
            Text(v.position(index + 1, count)).tpFont(.secondary, digits: true).foregroundStyle(.tp(.white))
                .accessibilityIdentifier("album.viewer.position")
            Spacer(minLength: 8)
            Button { go(photos, index - 1) } label: { stepLabel(v.prev, "chevron.left") }.disabled(index == 0)
                .buttonStyle(ViewerTextButton())
            Button { go(photos, index + 1) } label: { stepLabel(v.next, "chevron.right") }.disabled(index == count - 1)
                .buttonStyle(ViewerTextButton())
        }
        .padding(.horizontal, 8)
        .padding(.top, 8)
    }

    /// 辅助功能的大字时一行放不下两个「上一张 / 下一张」，换成箭头（读屏名字不变）。
    @ViewBuilder private func stepLabel(_ title: String, _ icon: String) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            Image(systemName: icon).accessibilityLabel(title)
        } else {
            Text(title)
        }
    }

    /// 一张一张横排，按页停；只建出附近的几张（懒加载）。放大时不翻页，拖动的是图。
    private func strip(_ photos: [AlbumPhoto]) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(spacing: 0) {
                ForEach(photos) { photo in
                    AlbumSlide(photo: photo, path: bookStore.album.path(photo, "preview")) { zoomed = $0 }
                        .containerRelativeFrame(.horizontal)
                        .id(photo.id)
                }
            }
            .scrollTargetLayout()
        }
        .scrollTargetBehavior(.paging)
        .scrollPosition(id: $current)
        .scrollDisabled(zoomed)
        .frame(maxHeight: .infinity)
        .onChange(of: current) { _, id in
            zoomed = false
            if let i = photos.firstIndex(where: { $0.id == id }), i >= photos.count - 3 {
                Task { await pages.loadMore() }
            }
        }
    }

    /// 辅助功能的大字时几行字和五个按钮比屏幕还高：最多占六成，里面能滚，照片一直看得到。
    @ViewBuilder private func details(_ photo: AlbumPhoto) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            ScrollView { info(photo) }
                .containerRelativeFrame(.vertical) { height, _ in height * 0.6 }
                .background(Color.tp(.surface).ignoresSafeArea(edges: .bottom))
        } else {
            info(photo)
        }
    }

    private func info(_ photo: AlbumPhoto) -> some View {
        let v = Copy.album.viewer.self
        let work = bookStore.album.fetching[photo.id]
        return VStack(alignment: .leading, spacing: 8) {
            Text(v.by(names.member(photo.uploadedByMemberId))).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
            Text("\(names.taken(photo)) · \(v.where) \(names.where(photo))")
                .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                .fixedSize(horizontal: false, vertical: true)
            Text("\(v.original(AlbumLogic.fileKind(photo.filename), AlbumLogic.formatBytes(photo.size))) · \(photo.filename)")
                .tpFont(.label).foregroundStyle(.tp(.ink3))
                .fixedSize(horizontal: false, vertical: true)
            if photo.preview != .ready {
                Text(photo.preview == .pending ? v.pendingPreview : v.noPreview)
                    .tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            FlowRow(spacing: 8) {
                if !readOnly {
                    Button(Copy.ios.readerPhoto.action) { sheet = .reader(photo) }.buttonStyle(.tp(.secondary))
                        .accessibilityIdentifier("album.viewer.reader")
                }
                Button(work?.kind == .download ? v.saving(work?.percent ?? 0) : v.download) {
                    Task { if let url = await bookStore.album.original(photo) { export = ExportFile(url: url) } }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(work != nil)
                .accessibilityIdentifier("album.viewer.download")
                Button(work?.kind == .save ? v.saving(work?.percent ?? 0) : v.save) {
                    Task { await bookStore.album.saveToPhotos(photo) }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(work != nil)
                .accessibilityIdentifier("album.viewer.save")
                if !readOnly {
                    Button(v.move) { sheet = .move([photo]) }.buttonStyle(.tp(.secondary))
                        .accessibilityIdentifier("album.viewer.move")
                }
                if !readOnly && photo.uploadedByMemberId == me {
                    Button(v.delete) { deleting = [photo] }.buttonStyle(.tp(.secondaryRemoved))
                        .disabled(bookStore.album.writing)
                        .accessibilityIdentifier("album.viewer.delete")
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 12)
        .padding(.bottom, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface).ignoresSafeArea(edges: .bottom))
    }
}

/// 大图上面的文字按钮：13 白字，不能点时 0.4。
private struct ViewerTextButton: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .tpFont(.secondary)
            .foregroundStyle(.tp(.white))
            .padding(.horizontal, 12)
            .frame(minHeight: TPSpace.target)
            .contentShape(Rectangle())
            .opacity(isEnabled ? (configuration.isPressed ? 0.7 : 1) : 0.4)
    }
}

/// 一张：2048 的预览按屏幕大小用 ImageIO 解出来，可以放大；没有预览时是格式和文件名（网页 Slide），
/// 框按照片的长宽比（不知道时 4:3），左右各留 8。
private struct AlbumSlide: View {
    let photo: AlbumPhoto
    let path: String
    let onZoom: (Bool) -> Void
    @Environment(\.displayScale) private var displayScale

    var body: some View {
        GeometryReader { geo in
            let maxPixel = min(2048, Int((max(geo.size.width, geo.size.height) * displayScale).rounded(.up)))
            Group {
                if photo.preview == .ready {
                    ZoomableImage(path: path, label: photo.filename, maxPixel: max(maxPixel, 1), onZoom: onZoom)
                } else {
                    NoPreview(photo: photo, large: true)
                        .aspectRatio(ratio, contentMode: .fit)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .accessibilityElement(children: .combine)
                }
            }
            .padding(.horizontal, 8)
            .frame(width: geo.size.width, height: geo.size.height)
        }
    }

    private var ratio: CGFloat {
        if let w = photo.width, let h = photo.height, w > 0, h > 0 { return CGFloat(w) / CGFloat(h) }
        return 4 / 3
    }
}
