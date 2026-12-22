import SwiftUI
import UIKit

/// 字号层级，取自 ui.md §4 和 index.css 的 `--text-*`（字号/行高，单位是点）。
/// 另加三级网页实际在用、但不是令牌的字（docs/design/reference/README.md「网页版自身的不一致」#1、#2）：
/// 按钮和列表行标题的 14/21，书名等强调字的 16/21；今天页城市名的 20/28。
///
/// 用系统字体（SF 与苹方），随「动态字体」放大缩小：以默认大小（Large）为基准，按系统的比例缩放。
enum TPTextStyle: String, CaseIterable, Sendable {
    case display    // 36/42 今天的倒计时
    case title      // 24/32 页面标题
    case section    // 17/24 小节标题
    case emphasis   // 16/21 书名等强调（非令牌，网页实测）
    case city       // 20/28 今天页按城市分段的城市名（非令牌，网页实测）
    case body       // 15/21 正文
    case control    // 14/21 按钮、列表行标题（非令牌，网页实测）
    case secondary  // 13/19 次要文字
    case label      // 12/17 标签和来源
    case nav        // 11/14 底部导航

    var size: CGFloat {
        switch self {
        case .display: 36
        case .title: 24
        case .section: 17
        case .emphasis: 16
        case .city: 20
        case .body: 15
        case .control: 14
        case .secondary: 13
        case .label: 12
        case .nav: 11
        }
    }

    var lineHeight: CGFloat {
        switch self {
        case .display: 42
        case .title: 32
        case .section: 24
        case .emphasis: 21
        case .city: 28
        case .body: 21
        case .control: 21
        case .secondary: 19
        case .label: 17
        case .nav: 14
        }
    }

    /// 对应的 CSS 令牌；不是令牌的两级为 nil。
    var cssName: String? {
        switch self {
        case .emphasis, .control, .city: nil
        default: "--text-\(rawValue)"
        }
    }

    /// 缩放时参照的系统文字样式。
    var relativeTo: UIFont.TextStyle {
        switch self {
        case .display: .largeTitle
        case .title: .title2
        case .city: .title3
        case .section: .headline
        case .emphasis, .body: .body
        case .control: .subheadline
        case .secondary: .footnote
        case .label: .caption1
        case .nav: .caption2
        }
    }
}

enum TPWeight: Sendable {
    case regular, medium, semibold, bold

    var font: Font.Weight {
        switch self {
        case .regular: .regular
        case .medium: .medium
        case .semibold: .semibold
        case .bold: .bold
        }
    }
}

private struct TPFontModifier: ViewModifier {
    let style: TPTextStyle
    let weight: TPWeight
    let monospacedDigits: Bool
    let serif: Bool
    let mono: Bool
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    func body(content: Content) -> some View {
        let metrics = UIFontMetrics(forTextStyle: style.relativeTo)
        let traits = UITraitCollection(preferredContentSizeCategory: UIContentSizeCategory(dynamicTypeSize))
        let size = metrics.scaledValue(for: style.size, compatibleWith: traits)
        let lineHeight = metrics.scaledValue(for: style.lineHeight, compatibleWith: traits)
        var font = Font.system(size: size, weight: weight.font, design: mono ? .monospaced : serif ? .serif : .default)
        if monospacedDigits { font = font.monospacedDigit() }
        let uiFont = UIFont.systemFont(ofSize: size)
        return content
            .font(font)
            .lineSpacing(max(0, lineHeight - uiFont.lineHeight))
            .padding(.vertical, max(0, lineHeight - uiFont.lineHeight) / 2)
    }
}

extension View {
    /// 用设计令牌的字号。`digits: true` 用于时刻和金额（等宽数字，ui.md §4）；`mono: true` 是等宽字体
    /// （网页 `font-mono`：连接 AI 的 MCP 地址）。
    func tpFont(_ style: TPTextStyle, _ weight: TPWeight = .regular, digits: Bool = false, serif: Bool = false,
                mono: Bool = false) -> some View {
        modifier(TPFontModifier(style: style, weight: weight, monospacedDigits: digits, serif: serif, mono: mono))
    }
}

extension UIContentSizeCategory {
    init(_ size: DynamicTypeSize) {
        switch size {
        case .xSmall: self = .extraSmall
        case .small: self = .small
        case .medium: self = .medium
        case .large: self = .large
        case .xLarge: self = .extraLarge
        case .xxLarge: self = .extraExtraLarge
        case .xxxLarge: self = .extraExtraExtraLarge
        case .accessibility1: self = .accessibilityMedium
        case .accessibility2: self = .accessibilityLarge
        case .accessibility3: self = .accessibilityExtraLarge
        case .accessibility4: self = .accessibilityExtraExtraLarge
        case .accessibility5: self = .accessibilityExtraExtraExtraLarge
        @unknown default: self = .large
        }
    }
}
