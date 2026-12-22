import SwiftUI

/// 间距，取自 ui.md §2 和 index.css 的 `--spacing-*`。
enum TPSpace {
    /// 页面左右留白
    static let page: CGFloat = 20
    /// 卡片内边距
    static let card: CGFloat = 16
    /// 卡片之间
    static let gap: CGFloat = 12
    /// 最小可点高度
    static let target: CGFloat = 44
}

/// 圆角，取自 ui.md §5 和 index.css 的 `--radius-*`。
enum TPRadius {
    static let card: CGFloat = 14
    static let control: CGFloat = 10
    static let tag: CGFloat = 6
    static let pill: CGFloat = 22
    /// 日期条里的每一天（网页实测，非令牌：reference/README「不一致」#8）
    static let dateDay: CGFloat = 12
    /// 骨架块（网页实测，非令牌）
    static let skeleton: CGFloat = 8
}

/// 动效时长，取自 index.css 的 `--animate-*`。一律经过 `tpAnimation`，尊重「减少动效」。
enum TPMotion {
    static let sheetIn: Double = 0.18
    static let toastIn: Double = 0.16
}

extension View {
    /// 在「减少动效」打开时不做动画。
    func tpAnimation<V: Equatable>(_ duration: Double, value: V) -> some View {
        modifier(ReduceMotionAnimation(duration: duration, value: value))
    }
}

private struct ReduceMotionAnimation<V: Equatable>: ViewModifier {
    let duration: Double
    let value: V
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content.animation(reduceMotion ? nil : .easeOut(duration: duration), value: value)
    }
}
