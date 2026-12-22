import SwiftUI

/// 按钮（ui.md §5–§6，reference/components/button.md）。一屏里只有一个主要按钮，其余是描边的次要按钮。
/// 字一律是 14/21 半粗（网页实测的「控件字」），高 44。
enum TPButtonKind: Sendable {
    /// 墨底白字，内边距 16
    case primary
    /// 蓝底白字，内边距 16（网页 variant="accent"，例如「复制这句话」）
    case accent
    /// 白底、强边线、墨字，内边距 14
    case secondary
    /// 白底、强边线、删除色的字（图册里的「删除」，网页 Button + text-removed）
    case secondaryRemoved
    /// 白底、蓝边、蓝字
    case accentOutline
    /// 胶囊：白底、强边线、墨字，圆角 22（页头操作）
    case pill
    /// 胶囊的主要版本：墨底白字，圆角 22（路上悬浮的「记一笔」）
    case pillPrimary
    /// 胶囊的强调版本：蓝底白字，圆角 22，内边距 16（日程详情的「在地图中打开」）
    case pillAccent
    /// 胶囊的蓝色描边版本：白底、蓝边、蓝字，圆角 22（行程页头的「加一项」）
    case pillAccentOutline
    /// 文字链接按钮：蓝字，无边框
    case link
    /// 文字按钮的删除色（橙字，无边框），例如配图和附件下面的「删掉」（网页 variant="link" + text-removed）
    case removedLink
    /// 文字按钮的危险色（应付橙），例如「断开」
    case destructiveLink
}

struct TPButtonStyle: ButtonStyle {
    let kind: TPButtonKind
    var fullWidth = false
    @Environment(\.isEnabled) private var isEnabled
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .tpFont(.control, .semibold)
            // 平常一行；辅助功能的大字一行放不下时换行，不截断。
            .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1)
            .multilineTextAlignment(.center)
            .foregroundStyle(foreground)
            .padding(.horizontal, horizontalPadding)
            .frame(minHeight: TPSpace.target)
            .frame(maxWidth: fullWidth ? .infinity : nil)
            .background(background, in: shape)
            .overlay { if let border { shape.strokeBorder(border, lineWidth: 1) } }
            .contentShape(shape)
            .opacity(isEnabled ? (configuration.isPressed ? 0.75 : 1) : 0.5)
    }

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: isPill ? TPRadius.pill : TPRadius.control, style: .continuous)
    }

    private var isPill: Bool {
        switch kind {
        case .pill, .pillPrimary, .pillAccent, .pillAccentOutline: true
        default: false
        }
    }

    private var horizontalPadding: CGFloat {
        switch kind {
        case .primary, .pillPrimary, .pillAccent, .accent: 16
        case .secondary, .secondaryRemoved, .accentOutline, .pill, .pillAccentOutline: 14
        case .link, .removedLink: 0
        case .destructiveLink: 8
        }
    }

    private var foreground: Color {
        switch kind {
        case .primary, .pillPrimary, .pillAccent, .accent: .tp(.white)
        case .secondary, .pill: .tp(.ink)
        case .secondaryRemoved, .removedLink: .tp(.removed)
        case .accentOutline, .pillAccentOutline, .link: .tp(.accent)
        case .destructiveLink: .tp(.payable)
        }
    }

    private var background: Color {
        switch kind {
        case .primary, .pillPrimary: .tp(.ink)
        case .pillAccent, .accent: .tp(.accent)
        case .secondary, .secondaryRemoved, .pill, .accentOutline, .pillAccentOutline: .tp(.surface)
        case .link, .removedLink, .destructiveLink: .clear
        }
    }

    private var border: Color? {
        switch kind {
        case .secondary, .secondaryRemoved, .pill: .tp(.lineStrong)
        case .accentOutline, .pillAccentOutline: .tp(.accent)
        default: nil
        }
    }
}

extension ButtonStyle where Self == TPButtonStyle {
    static func tp(_ kind: TPButtonKind, fullWidth: Bool = false) -> TPButtonStyle {
        TPButtonStyle(kind: kind, fullWidth: fullWidth)
    }
}

/// 自己定字号和颜色的文字或图标按钮：样子不变，可点的范围至少 44 高（ui.md §2、§6）。
/// 尺寸要写在按钮里面：写在外面的 `.frame(minHeight:)` 只占位置，点上去没有反应。
struct TapTargetButtonStyle: ButtonStyle {
    /// 夹在行里的：多出来的可点范围伸到上下，不占排版的位置。
    var inline = false
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        Group {
            if inline {
                configuration.label.expandedTapTarget()
            } else {
                configuration.label.frame(minHeight: TPSpace.target).contentShape(Rectangle())
            }
        }
        .opacity(isEnabled ? (configuration.isPressed ? 0.75 : 1) : 0.5)
    }
}

extension ButtonStyle where Self == TapTargetButtonStyle {
    static var tapTarget: TapTargetButtonStyle { TapTargetButtonStyle() }
    static var inlineTapTarget: TapTargetButtonStyle { TapTargetButtonStyle(inline: true) }
}

/// 夹在一行字里的网址。不用系统的 `Link`：它的可点范围只有字那么高，里面再撑也没有用。
struct InlineLink: View {
    let title: String
    let url: URL
    let style: TPTextStyle
    /// 上下挨着的几个网址：各占 44 高，不往外伸（伸出去的会盖住上面那一个）。
    var stacked = false
    @Environment(\.openURL) private var openURL

    var body: some View {
        Button { openURL(url) } label: { Text(title).tpFont(style).foregroundStyle(.tp(.accent)) }
            .buttonStyle(TapTargetButtonStyle(inline: !stacked))
            .accessibilityAddTraits(.isLink)
            .accessibilityRemoveTraits(.isButton)
    }
}

extension View {
    /// 行内的小链接：样子不变，可点的范围上下各扩到 44（ui.md §6，reference/README「给原生实现的提示」）。
    /// 写在按钮或链接的里面（label 上），写在外面不起作用。
    func expandedTapTarget() -> some View {
        padding(.vertical, 14).contentShape(Rectangle()).padding(.vertical, -14)
    }
}

extension View {
    /// 能长按选中来拷贝的一段字，点一下没有反应：不是按钮，不用 44 高。`selectable` 这个名字给无障碍检查认
    /// （系统把能选的字也当成能点的）；字里有链接的不要用它，要放在里面最小的那个 `Text` 上。
    func selectableText() -> some View {
        textSelection(.enabled).accessibilityIdentifier("selectable")
    }
}

/// 保存、定下、撤回这类动作带轻触感反馈（设计文档 §5）。
enum Haptics {
    @MainActor static func success() {
        UINotificationFeedbackGenerator().notificationOccurred(.success)
    }

    @MainActor static func light() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    /// 表单里还有要改的地方。
    @MainActor static func warning() {
        UINotificationFeedbackGenerator().notificationOccurred(.warning)
    }
}

#Preview("按钮") {
    VStack(alignment: .leading, spacing: 12) {
        Button("去整理") {}.buttonStyle(.tp(.primary))
        Button("开一本") {}.buttonStyle(.tp(.primary, fullWidth: true))
        Button("标为已订") {}.buttonStyle(.tp(.secondary))
        Button("我来订") {}.buttonStyle(.tp(.accentOutline))
        Button("邀请") {}.buttonStyle(.tp(.pill))
        Button("加封面") {}.buttonStyle(.tp(.link))
        Button("以 新朋友 的身份进入") {}.buttonStyle(.tp(.primary, fullWidth: true)).disabled(true)
    }
    .padding(20)
    .background(Color.tp(.ground))
}
