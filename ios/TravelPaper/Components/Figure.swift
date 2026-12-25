import SwiftUI

/// 读一张站内图片，没取到之前是中性底。
struct RemoteImage: View {
    let path: String?
    var contentMode: ContentMode = .fill
    @Environment(AppEnvironment.self) private var env
    @Environment(\.imageRetry) private var retry
    @State private var image: UIImage?
    @State private var shown: String?

    private struct Attempt: Equatable {
        let path: String?
        let retry: Int
    }

    var body: some View {
        ZStack {
            Color.tp(.muted)
            if let image {
                Image(uiImage: image).resizable().aspectRatio(contentMode: contentMode)
            }
        }
        .clipped()
        .task(id: Attempt(path: path, retry: retry)) {
            // 取到了的不再取。
            guard let path, image == nil || shown != path else { return }
            image = await env.images.image(path)
            shown = path
        }
    }
}

extension EnvironmentValues {
    /// 页面重读时加一：这一页上没取到的图再取一次。
    @Entry var imageRetry = 0
}

/// 配图（ui.md §6，reference/components/figure.md）。日程详情：整宽 4:3，可左右滑，右下「1 / 2」，点开看大图；
/// 下面一行来源。行程页这一天：圆角 10。没有图时不留空位（调用方不放这个视图）。
struct Figure: View {
    struct Photo: Identifiable, Hashable {
        let id: String
        let path: String
        let origin: PhotoCredit.Origin
        let sourceName: String
        let sourceURL: URL?
        let label: String
    }

    let photos: [Photo]
    var rounded = false
    var aspect: CGFloat = 4.0 / 3.0
    var onOpen: ((Int) -> Void)?
    @State private var index = 0
    @State private var drag: CGFloat = 0
    @State private var width: CGFloat = 0
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var current: Int { min(max(index, 0), max(photos.count - 1, 0)) }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            // 自己排一行图、按手指横移，不用嵌套的横向滚动视图或 TabView 的分页：
            // 那两种放在导航栏下的竖向滚动里，会按安全区把每一页往上挪、下面空出一截。
            Color.clear
                .aspectRatio(aspect, contentMode: .fit)
                .overlay(alignment: .leading) { strip }
                .clipShape(RoundedRectangle(cornerRadius: rounded ? TPRadius.control : 0, style: .continuous))
                .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
                .simultaneousGesture(photos.count > 1 ? swipe : nil)
                .overlay(alignment: .bottomTrailing) { counter }
                .accessibilityElement(children: .contain)
            if photos.indices.contains(current), photos[current].origin != .own {
                let p = photos[current]
                PhotoCredit(origin: p.origin, sourceName: p.sourceName, sourceURL: p.sourceURL)
                    .padding(.horizontal, rounded ? 0 : TPSpace.page)
            }
        }
    }

    private var strip: some View {
        HStack(spacing: 0) {
            ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                Button { onOpen?(i) } label: {
                    RemoteImage(path: photo.path)
                        .frame(width: width, height: width / aspect)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(photo.label)
                .accessibilityHidden(i != current)
                // 读屏在图上左右三指滑动换一张。
                .accessibilityScrollAction { edge in
                    switch edge {
                    case .trailing: go(to: current + 1)
                    case .leading: go(to: current - 1)
                    default: break
                    }
                }
            }
        }
        .offset(x: -CGFloat(current) * width + drag)
    }

    @ViewBuilder private var counter: some View {
        if photos.count > 1 {
            Text(Copy.itemDetail.photos.count(current + 1, photos.count))
                .tpFont(.label, digits: true)
                .foregroundStyle(.tp(.white))
                .padding(.horizontal, 8)
                .padding(.vertical, 2)
                .background(Color.tp(.ink).opacity(0.6), in: Capsule())
                .padding(12)
                .accessibilityHidden(true)
        }
    }

    private var swipe: some Gesture {
        DragGesture(minimumDistance: 12)
            .onChanged { value in
                let dx = value.translation.width
                guard abs(dx) > abs(value.translation.height) else { return }
                // 第一张往右、最后一张往左时有阻力。
                let atEdge = (current == 0 && dx > 0) || (current == photos.count - 1 && dx < 0)
                drag = atEdge ? dx / 3 : dx
            }
            .onEnded { value in
                let dx = value.predictedEndTranslation.width
                var next = current
                if abs(value.translation.width) > abs(value.translation.height) && abs(dx) > width / 3 {
                    next += dx < 0 ? 1 : -1
                }
                go(to: next)
            }
    }

    private func go(to next: Int) {
        withAnimation(reduceMotion ? nil : .snappy(duration: 0.25)) {
            index = min(max(next, 0), photos.count - 1)
            drag = 0
        }
    }
}
