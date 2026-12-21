import SwiftUI

/// 看大图（设计文档 §4「大图：全屏」，网页 useOpenAttachment 的查看器）：黑底全屏，左右滑换一张，
/// 双指或双击放大、拖动；左上关闭，右上「1 / 2」。用 `.fullScreenCover` 打开。
struct PhotoViewer: View {
    struct Photo: Identifiable, Hashable, Sendable {
        let id: String
        /// 原图的站内路径（附件的 `urls.content`）。
        let path: String
        let label: String
    }

    let photos: [Photo]
    @State var index: Int
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ZStack(alignment: .top) {
            Color.black.ignoresSafeArea()
            TabView(selection: $index) {
                ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                    ZoomableImage(path: photo.path, label: photo.label).tag(i)
                }
            }
            .tabViewStyle(.page(indexDisplayMode: .never))
            .ignoresSafeArea()
            HStack {
                Button { dismiss() } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: 44, height: 44)
                        .background(Color.black.opacity(0.4), in: Circle())
                }
                .accessibilityLabel(Copy.common.close)
                .accessibilityIdentifier("viewer.close")
                Spacer()
                if photos.count > 1 {
                    Text(Copy.itemDetail.photos.count(index + 1, photos.count))
                        .tpFont(.label, digits: true)
                        .foregroundStyle(.white)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(Color.black.opacity(0.4), in: Capsule())
                }
            }
            .padding(.horizontal, 12)
            .padding(.top, 8)
        }
        .statusBarHidden()
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.attachments.viewer.title)
    }
}

/// 一张可以放大的图：双指缩放（1–4 倍），双击在原大小和 2 倍之间换，放大后可以拖。
/// 读屏用「放大」「缩小」两个动作。`maxPixel`：只解到这么大（ImageIO 缩略图，图册的大图）；
/// `onZoom`：放大了没有（图册的大图放大时不再左右翻页）。
struct ZoomableImage: View {
    let path: String
    let label: String
    var maxPixel: Int?
    var onZoom: ((Bool) -> Void)?
    @Environment(AppEnvironment.self) private var env
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var image: UIImage?
    @State private var scale: CGFloat = 1
    @State private var base: CGFloat = 1
    @State private var offset: CGSize = .zero
    @State private var lastOffset: CGSize = .zero

    var body: some View {
        GeometryReader { geo in
            Group {
                if let image {
                    Image(uiImage: image).resizable().scaledToFit()
                } else {
                    ProgressView().tint(.white)
                }
            }
            .frame(width: geo.size.width, height: geo.size.height)
            .scaleEffect(scale)
            .offset(offset)
            .contentShape(Rectangle())
            .gesture(magnify, including: .all)
            .simultaneousGesture(scale > 1 ? pan : nil)
            .onTapGesture(count: 2) { zoom(to: scale > 1 ? 1 : 2) }
        }
        .task(id: path) {
            if let maxPixel {
                image = await env.images.thumbnail(path, maxPixel: maxPixel)
            } else {
                image = await env.images.image(path)
            }
        }
        .onChange(of: scale > 1) { _, zoomed in onZoom?(zoomed) }
        .accessibilityElement()
        .accessibilityLabel(label)
        .accessibilityAddTraits(.isImage)
        .accessibilityAction(named: Copy.attachments.viewer.zoomIn) { zoom(to: min(4, scale * 2)) }
        .accessibilityAction(named: Copy.attachments.viewer.zoomOut) { zoom(to: max(1, scale / 2)) }
    }

    private var magnify: some Gesture {
        MagnifyGesture()
            .onChanged { scale = min(4, max(1, base * $0.magnification)) }
            .onEnded { _ in
                base = scale
                if scale <= 1 { zoom(to: 1) }
            }
    }

    private var pan: some Gesture {
        DragGesture()
            .onChanged { offset = CGSize(width: lastOffset.width + $0.translation.width,
                                         height: lastOffset.height + $0.translation.height) }
            .onEnded { _ in lastOffset = offset }
    }

    private func zoom(to value: CGFloat) {
        withAnimation(reduceMotion ? nil : .easeOut(duration: 0.2)) {
            scale = value
            base = value
            if value <= 1 {
                offset = .zero
                lastOffset = .zero
            }
        }
    }
}
