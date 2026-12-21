import SwiftUI

/// 一行里左边是字、右边是金额或按钮：平时左右排；辅助功能的大字时上下排，
/// 免得不换行的金额把左边挤成一个字一行。
struct AdaptiveRow<Content: View>: View {
    var alignment: VerticalAlignment = .center
    var spacing: CGFloat = 12
    @ViewBuilder var content: Content
    @Environment(\.dynamicTypeSize) private var size

    var body: some View {
        let layout = Self.stacked(size)
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(alignment: alignment, spacing: spacing))
        layout { content }
    }

    /// 上下排吗。
    nonisolated static func stacked(_ size: DynamicTypeSize) -> Bool { size.isAccessibilitySize }
}
