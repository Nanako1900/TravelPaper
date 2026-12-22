import SwiftUI

/// 状态标签（ui.md §3、§6，reference/components/status-tag.md）：12/17 半粗，内边距 4/8，圆角 6。
/// 颜色规则：琥珀只表示「要处理」，绿只表示「办完了」。
struct StatusTag: View {
    enum Tone: Sendable {
        /// 要处理：待订、待出境确认、提醒、待定
        case attention
        /// 办完了：已订、已结清、已到账、新增
        case done
        /// 修改、选中、「可以改」
        case accent
        /// 删除
        case removed
        /// 中性：定稿于、经 AI
        case neutral
    }

    let text: String
    var tone: Tone = .neutral
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        Text(text)
            .tpFont(.label, .semibold)
            .foregroundStyle(foreground)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(background, in: RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous))
            // 平常不折行；辅助功能的大字时长的标签（「待定 · 3 个备选 · …」）比屏幕宽，折行而不是伸出去。
            .fixedSize(horizontal: !dynamicTypeSize.isAccessibilitySize, vertical: true)
    }

    private var foreground: Color {
        switch tone {
        case .attention: .tp(.attention)
        case .done: .tp(.done)
        case .accent: .tp(.accentStrong)
        case .removed: .tp(.removed)
        case .neutral: .tp(.ink2)
        }
    }

    private var background: Color {
        switch tone {
        case .attention: .tp(.attentionSoft)
        case .done: .tp(.doneSoft)
        case .accent: .tp(.accentSoft)
        case .removed: .tp(.removedSoft)
        case .neutral: .tp(.muted)
        }
    }
}

#Preview("状态标签") {
    VStack(alignment: .leading, spacing: 8) {
        StatusTag(text: "待订", tone: .attention)
        StatusTag(text: "已订", tone: .done)
        StatusTag(text: "~ 修改", tone: .accent)
        StatusTag(text: "+ 新增", tone: .done)
        StatusTag(text: "− 删除", tone: .removed)
        StatusTag(text: "定稿于 11/29", tone: .neutral)
        StatusTag(text: "待定 · 3 个备选 · 12/3前决定", tone: .attention)
    }
    .padding(20)
}
