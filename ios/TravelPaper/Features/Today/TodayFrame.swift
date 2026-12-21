import SwiftUI

/// 今天页的框（网页 TodayFrame）：页头，有封面时封面是页头的背景——页头下面清楚，往下逐渐模糊、
/// 淡进页面的底色。封面的事（来源、每一张、设为主图、删掉、再加一张）都在一个「换封面」胶囊后面。
/// 没有封面：普通的页头和「加封面」，不留空带。
struct TodayFrame<Content: View>: View {
    let book: Book
    let members: [Member]
    /// 封面框的高度（网页 clamp(264px, 40svh, 340px)），由页面按屏幕高度算好。
    let heroHeight: CGFloat
    /// 状态栏的高度：封面一直画到屏幕最上面。
    let topInset: CGFloat
    @ViewBuilder var content: Content
    @Environment(AppRouter.self) private var router

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if book.coverPhotoId != nil {
                VStack(alignment: .leading, spacing: 0) {
                    TodayHeader(book: book, members: members, onImage: true)
                    Spacer(minLength: 0)
                    HStack {
                        Spacer()
                        Button { router.follow(.coverSheet) } label: {
                            GlassPill(text: book.archived ? Copy.photos.coverAbout : Copy.photos.coverManage, small: true)
                        }
                        .buttonStyle(.plain)
                        .frame(minHeight: TPSpace.target)
                    }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.bottom, 10)
                }
                // 和标题开始的位置对齐：封面高度的 0.66，减去第一块上面的 24。
                .frame(minHeight: heroHeight * 0.66 - 24, alignment: .top)
                .background(alignment: .top) {
                    HeroBackdrop(book: book, topInset: topInset)
                        .frame(height: heroHeight + topInset)
                        .offset(y: -topInset)
                        .accessibilityHidden(true)
                }
            } else {
                TodayHeader(book: book, members: members)
                if !book.archived {
                    // TODO(第 2 段 C：配图)：加封面的面板。
                    Button(Copy.photos.coverWords.add) { router.follow(.coverSheet) }
                        .buttonStyle(.tp(.link))
                        .padding(.horizontal, TPSpace.page)
                        .padding(.top, 12)
                }
            }
            content
        }
    }
}

/// 封面框（网页 HeroBackdrop + todayHero.css）：图之前是中性底色，三层逐渐加重的模糊，
/// 页头下面一层暗色渐变，最后淡进底色。骨架也画它，页面不跳。
/// 「减少透明度」打开时不画模糊，只有淡出。
struct HeroBackdrop: View {
    var book: Book?
    /// 框往上多画的一段（状态栏）。渐变的位置照网页按封面框本身算，不算这一段。
    var topInset: CGFloat = 0
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    /// 网页写死的 #7d8794（非令牌）：图还没到时的底色。
    static let tint = Color(red: 0x7D / 255, green: 0x87 / 255, blue: 0x94 / 255)

    var body: some View {
        GeometryReader { geo in
            ZStack {
                Self.tint
                if let book, let id = book.coverPhotoId {
                    CoverImage(bookTitle: book.title, photoID: id) { image in
                        layers(image, size: geo.size)
                    }
                }
                scrim(geo.size.height)
                fade(geo.size.height)
            }
            .frame(width: geo.size.width, height: geo.size.height)
            .clipped()
        }
    }

    /// 网页里封面框高度的比例 → 这里（多了状态栏那一段）的比例。
    private func at(_ location: CGFloat, _ height: CGFloat) -> CGFloat {
        guard height > 0 else { return location }
        return (topInset + location * (height - topInset)) / height
    }

    @ViewBuilder private func layers(_ image: Image, size: CGSize) -> some View {
        let h = size.height
        let picture = image.resizable().scaledToFill().frame(width: size.width, height: size.height)
            // object-position: 50% 45%
            .clipped()
        picture
        if !reduceTransparency {
            picture.blur(radius: Self.blur(3), opaque: true).mask(Self.ramp(at(0.22, h), at(0.40, h)))
            picture.blur(radius: Self.blur(8), opaque: true).mask(Self.ramp(at(0.34, h), at(0.54, h)))
            picture.blur(radius: Self.blur(18), opaque: true).mask(Self.ramp(at(0.46, h), at(0.66, h)))
        }
    }

    /// CSS 的 blur(px) 和 SwiftUI 的模糊半径都是高斯的标准差，照数用。
    /// （网页参考图是无头 WebKit 截的，backdrop-filter 画得比 CSS 写的轻，这里照 CSS。）
    static func blur(_ cssPixels: CGFloat) -> CGFloat { cssPixels }

    /// 从透明到不透明的竖向渐变（CSS 的 mask-image: linear-gradient(transparent a, #000 b)）。
    static func ramp(_ a: CGFloat, _ b: CGFloat) -> LinearGradient {
        LinearGradient(stops: [.init(color: .clear, location: a), .init(color: .black, location: b)],
                       startPoint: .top, endPoint: .bottom)
    }

    /// 页头下面：白字压在亮的天空上也看得清。
    private func scrim(_ h: CGFloat) -> some View {
        let ink = Color(red: 8 / 255, green: 12 / 255, blue: 20 / 255)
        return LinearGradient(stops: [
            .init(color: ink.opacity(0.62), location: at(0, h)),
            .init(color: ink.opacity(0.52), location: at(0.14, h)),
            .init(color: ink.opacity(0.36), location: at(0.24, h)),
            .init(color: ink.opacity(0.14), location: at(0.34, h)),
            .init(color: ink.opacity(0), location: at(0.44, h)),
        ], startPoint: .top, endPoint: .bottom)
    }

    /// 缓缓淡进底色，不留一条边。
    private func fade(_ h: CGFloat) -> some View {
        let ground = Color.tp(.ground)
        return LinearGradient(stops: [
            .init(color: ground.opacity(0), location: at(0.34, h)),
            .init(color: ground.opacity(0.08), location: at(0.40, h)),
            .init(color: ground.opacity(0.28), location: at(0.47, h)),
            .init(color: ground.opacity(0.56), location: at(0.54, h)),
            .init(color: ground.opacity(0.8), location: at(0.60, h)),
            .init(color: ground.opacity(0.94), location: at(0.65, h)),
            .init(color: ground.opacity(1), location: at(0.72, h)),
        ], startPoint: .top, endPoint: .bottom)
    }
}

/// 书的封面图（网页 features/photos/CoverImage）：先放小图（马上铺满），再把原图淡入盖上去。
/// 没取到图之前什么都不画，露出底色（离线时也是这样）。
struct CoverImage<Layers: View>: View {
    let bookTitle: String
    let photoID: String
    @ViewBuilder var layers: (Image) -> Layers
    @Environment(AppEnvironment.self) private var env
    @Environment(TodayStore.self) private var store
    @State private var thumb: UIImage?
    @State private var full: UIImage?

    var body: some View {
        let attachment = store.attachment(photoID)
        ZStack {
            if let thumb { layers(Image(uiImage: thumb)) }
            if let full { layers(Image(uiImage: full)).transition(.opacity) }
        }
        .tpAnimation(0.28, value: full != nil)
        .accessibilityElement()
        .accessibilityLabel(Copy.photos.coverAlt(bookTitle))
        .accessibilityAddTraits(.isImage)
        .task(id: photoID) {
            await attachment.load()
            guard let urls = attachment.value?.urls else { return }
            thumb = await env.images.image(urls.thumb)
            full = await env.images.image(urls.content)
        }
    }
}
