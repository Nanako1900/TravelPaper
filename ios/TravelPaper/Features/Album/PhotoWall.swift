import SwiftUI

/// 照片墙的一块（网页 PhotoWall）：一天的标题（17 粗，右边张数）、一个景点的标题（15 半粗 墨 2）、
/// 或者三列的方格（列距、行距 2，贴着屏幕两边）。方格的大小是定的，图来了也不会挪动。
struct AlbumWallBlockView: View {
    let block: AlbumWallBlock
    let names: AlbumNames
    let selecting: Bool
    let selected: Set<String>
    let thumbPath: (AlbumPhoto) -> String
    let tap: (AlbumPhoto) -> Void

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// 三列；辅助功能的大字时两列，没有预览的格子里才放得下字。
    static func columns(_ size: DynamicTypeSize) -> [GridItem] {
        Array(repeating: GridItem(.flexible(), spacing: 2), count: size.isAccessibilitySize ? 2 : 3)
    }

    var body: some View {
        switch block.kind {
        case .day(let date, let count):
            let title = date.map(names.day) ?? Copy.album.group.unsorted
            SectionHeader(title: title, aside: Copy.album.count(count))
                .padding(.horizontal, TPSpace.page)
                .padding(.top, block.top)
        case .place(let itemID, let count):
            let title = itemID.map { names.place($0) ?? Copy.album.group.goneItem } ?? Copy.album.group.noPlace
            HStack(alignment: .firstTextBaseline) {
                Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink2))
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 8)
                Text(Copy.album.count(count)).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, block.top)
        case .grid(let photos):
            LazyVGrid(columns: Self.columns(dynamicTypeSize), spacing: 2) {
                ForEach(photos) { photo in
                    PhotoTile(photo: photo, path: thumbPath(photo), label: names.tileLabel(photo, selecting: selecting),
                              selecting: selecting, selected: selected.contains(photo.id)) { tap(photo) }
                }
            }
            .padding(.top, block.top)
        }
    }
}

/// 墙上的一格（网页 PhotoTile）：点开大图；选择时点一下选中（右上角一个勾，不只是颜色），选中的加一圈 4 像素的蓝框。
struct PhotoTile: View {
    let photo: AlbumPhoto
    let path: String
    let label: String
    let selecting: Bool
    let selected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Color.tp(.muted)
                .aspectRatio(1, contentMode: .fit)
                .overlay {
                    if photo.preview == .ready {
                        AlbumThumb(path: path) { NoPreview(photo: photo) }
                    } else {
                        NoPreview(photo: photo)
                    }
                }
                .overlay(alignment: .topTrailing) { if selecting { check } }
                .overlay { if selecting && selected { Rectangle().strokeBorder(Color.tp(.accent), lineWidth: 4) } }
                .clipped()
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityAddTraits(selecting && selected ? .isSelected : [])
        .accessibilityIdentifier("album.tile")
    }

    private var check: some View {
        ZStack {
            Circle().fill(selected ? Color.tp(.accent) : Color.tp(.ink).opacity(0.3))
            Circle().strokeBorder(Color.tp(.white), lineWidth: 2)
            if selected {
                Image(systemName: "checkmark").font(.system(size: 11, weight: .bold)).foregroundStyle(.tp(.white))
            }
        }
        .frame(width: 24, height: 24)
        .padding(6)
        .accessibilityHidden(true)
    }
}

/// 格子里的小图：长边 400 的预览按格子的大小（乘屏幕倍数）用 ImageIO 缩出来，滚到附近才取；没取到前是中性底，
/// 来了淡入（减弱动态效果时直接出现）。取不到时显示 `fallback`（格式和文件名）。
struct AlbumThumb<Fallback: View>: View {
    let path: String
    @ViewBuilder var fallback: Fallback
    @Environment(AppEnvironment.self) private var env
    @Environment(\.displayScale) private var displayScale
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var image: UIImage?
    @State private var failed = false

    var body: some View {
        GeometryReader { geo in
            ZStack {
                if let image {
                    Image(uiImage: image).resizable().scaledToFill()
                        .frame(width: geo.size.width, height: geo.size.height)
                        .clipped()
                        .transition(.opacity)
                } else if failed {
                    fallback
                }
            }
            .animation(reduceMotion ? nil : .easeOut(duration: 0.2), value: image != nil)
            .task(id: path) {
                let side = Int((max(geo.size.width, geo.size.height) * displayScale).rounded(.up))
                let loaded = await env.images.thumbnail(path, maxPixel: max(side, 1))
                image = loaded
                failed = loaded == nil && !Task.isCancelled
            }
        }
    }
}

/// 没有预览（还在生成、或者这种格式出不了）的照片：格式、文件名，和一句「预览生成中」「没有预览」（网页 NoPreview）。
struct NoPreview: View {
    let photo: AlbumPhoto
    var large = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        // 辅助功能的大字时格子还是那么大：每句一行，放不下就缩到刚好放下（仍比平常的字大），不截成「…」。
        let squeeze = !large && dynamicTypeSize.isAccessibilitySize
        VStack(spacing: large ? 6 : 4) {
            Text(Copy.album.tile.kind(AlbumLogic.fileKind(photo.filename)))
                .tpFont(large ? .body : .label, .semibold)
                .foregroundStyle(.tp(.ink2))
                .padding(.horizontal, 6)
                .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous)
                        .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                }
            Text(photo.filename).lineLimit(squeeze ? 1 : 2).multilineTextAlignment(.center)
            Text(photo.preview == .pending ? Copy.album.tile.pending : Copy.album.tile.none)
                .lineLimit(squeeze ? 1 : nil)
        }
        .minimumScaleFactor(squeeze ? 0.4 : 1)
        .tpFont(large ? .body : .label)
        .foregroundStyle(.tp(large ? .ink2 : .ink3))
        .padding(6)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.tp(.muted))
    }
}
