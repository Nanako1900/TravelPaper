import SwiftUI
import UIKit

/// 阅读页的字（网页 features/book/*.tsx 里直接写的字号，reference/book/reader--default.md「不是令牌的值」）。
/// 比界面的字大一些、行距松一些；标题用系统宋体（ui.md §4、设计文档 §5）。它们不是 CSS 令牌，所以不放进 `TPTextStyle`。
enum TPReaderStyle: CaseIterable, Sendable {
    case bookTitle      // 36/42 粗 宋体
    case route          // 18/32 宋体：雾川 → 星原
    case dates          // 16/29
    case person         // 14/25：同行人、地点、链接
    case contentsTitle  // 18/32 粗 宋体：目录
    case row            // 15/27：目录的一行、每晚住哪
    case chapter        // 22/32 粗 宋体：总览
    case dayTitle       // 24/32 粗 宋体：第 1 天、自由页面
    case daySubtitle    // 18/28 半粗 宋体
    case pageTitle      // 20/32 粗 宋体：一页的名字
    case journalsTitle  // 18/28 粗 宋体：手记
    case itemTitle      // 16/24 半粗
    case lead           // 16/29：总览的一句
    case page           // 16/30：页面正文
    case note           // 15/28：备注
    case journal        // 15/27：手记正文
    case heading1       // 19/28 粗 宋体：正文里的标题
    case heading2       // 17/24 粗 宋体
    case heading3       // 15/28 粗
    case table          // 14/24

    var size: CGFloat { metrics.size }
    var lineHeight: CGFloat { metrics.line }

    private var metrics: (size: CGFloat, line: CGFloat) {
        switch self {
        case .bookTitle: (36, 42)
        case .route, .contentsTitle: (18, 32.4)
        case .dates, .lead: (16, 28.8)
        case .person: (14, 25.2)
        case .row, .journal: (15, 27)
        case .chapter: (22, 32)
        case .dayTitle: (24, 32)
        case .daySubtitle, .journalsTitle: (18, 28)
        case .pageTitle: (20, 32)
        case .itemTitle: (16, 24)
        case .page: (16, 29.6)
        case .note: (15, 28)
        case .heading1: (19, 28)
        case .heading2: (17, 24)
        case .heading3: (15, 27.75)
        case .table: (14, 24)
        }
    }

    var weight: Font.Weight {
        switch self {
        case .bookTitle, .contentsTitle, .chapter, .dayTitle, .pageTitle, .journalsTitle, .heading1, .heading2, .heading3: .bold
        case .daySubtitle, .itemTitle: .semibold
        default: .regular
        }
    }

    var serif: Bool {
        switch self {
        case .bookTitle, .route, .contentsTitle, .chapter, .dayTitle, .daySubtitle, .pageTitle, .journalsTitle,
             .heading1, .heading2: true
        default: false
        }
    }

    private var relativeTo: UIFont.TextStyle {
        switch self {
        case .bookTitle: .largeTitle
        case .dayTitle, .chapter: .title2
        case .pageTitle, .heading1: .title3
        case .person, .table: .subheadline
        default: .body
        }
    }

    func scaledSize(_ type: DynamicTypeSize) -> CGFloat { scaled(size, type) }
    func scaledLineHeight(_ type: DynamicTypeSize) -> CGFloat { scaled(lineHeight, type) }

    private func scaled(_ value: CGFloat, _ type: DynamicTypeSize) -> CGFloat {
        let traits = UITraitCollection(preferredContentSizeCategory: UIContentSizeCategory(type))
        return UIFontMetrics(forTextStyle: relativeTo).scaledValue(for: value, compatibleWith: traits)
    }

    /// 标题是系统宋体（`TPSongti`，只有常规和粗两种）；它还没到手机上时先用系统的衬线体，汉字是苹方。
    @MainActor
    func font(_ type: DynamicTypeSize, weight: Font.Weight? = nil) -> Font {
        let weight = weight ?? self.weight
        guard serif, TPSongti.shared.isReady else {
            return .system(size: scaledSize(type), weight: weight, design: serif ? .serif : .default)
        }
        return .custom(TPSongti.name(weight != .regular), fixedSize: scaledSize(type))
    }

    /// 这种字自己一行多高，差多少补到规格的行高。
    @MainActor
    func naturalLineHeight(_ type: DynamicTypeSize) -> CGFloat {
        let size = scaledSize(type)
        let songti = serif && TPSongti.shared.isReady ? UIFont(name: TPSongti.bold, size: size) : nil
        return (songti ?? UIFont.systemFont(ofSize: size)).lineHeight
    }
}

private struct TPReaderFontModifier: ViewModifier {
    let style: TPReaderStyle
    let weight: Font.Weight?
    let digits: Bool
    @Environment(\.dynamicTypeSize) private var type

    func body(content: Content) -> some View {
        let font = style.font(type, weight: weight)
        let natural = style.naturalLineHeight(type)
        let extra = max(0, style.scaledLineHeight(type) - natural)
        return content
            .font(digits ? font.monospacedDigit() : font)
            .lineSpacing(extra)
            .padding(.vertical, extra / 2)
    }
}

extension View {
    /// 阅读页的字，随动态字体放大缩小。`weight` 只在同一级字有两种粗细时给。
    func readerFont(_ style: TPReaderStyle, _ weight: Font.Weight? = nil, digits: Bool = false) -> some View {
        modifier(TPReaderFontModifier(style: style, weight: weight, digits: digits))
    }
}
