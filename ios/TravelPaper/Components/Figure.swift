import SwiftUI

/// 读一张站内图片，没取到之前是中性底。
struct RemoteImage: View {
    let path: String?
    var contentMode: ContentMode = .fill
    @Environment(AppEnvironment.self) private var env
    @State private var image: UIImage?

    var body: some View {
        ZStack {
            Color.tp(.muted)
            if let image {
                Image(uiImage: image).resizable().aspectRatio(contentMode: contentMode)
            }
        }
        .clipped()
        .task(id: path) {
            guard let path else { return }
            image = await env.images.image(path)
        }
    }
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

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            TabView(selection: $index) {
                ForEach(Array(photos.enumerated()), id: \.element.id) { i, photo in
                    Button { onOpen?(i) } label: {
                        RemoteImage(path: photo.path)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(photo.label)
                    .tag(i)
                }
            }
            .tabViewStyle(.page(indexDisplayMode: .never))
            .aspectRatio(aspect, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: rounded ? TPRadius.control : 0, style: .continuous))
            .overlay(alignment: .bottomTrailing) {
                if photos.count > 1 {
                    Text("\(index + 1) / \(photos.count)")
                        .tpFont(.label, digits: true)
                        .foregroundStyle(.tp(.white))
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(Color.tp(.ink).opacity(0.6), in: Capsule())
                        .padding(12)
                        .accessibilityHidden(true)
                }
            }
            if photos.indices.contains(index) {
                let p = photos[index]
                PhotoCredit(origin: p.origin, sourceName: p.sourceName, sourceURL: p.sourceURL)
                    .padding(.horizontal, rounded ? 0 : TPSpace.page)
            }
        }
    }
}
