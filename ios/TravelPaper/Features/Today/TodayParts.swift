import SwiftUI

/// 今天页的一节：小节标题（右边可有旁注），下面隔 12 是内容；左右页边距 20，上面留 `top`。
struct TodaySection<Aside: View, Content: View>: View {
    let title: String
    var top: CGFloat = 24
    var identifier: String?
    @ViewBuilder var aside: Aside
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            AdaptiveStack(spacing: 8, verticalSpacing: 0) {
                Text(title).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 8)
                aside
            }
            content
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, top)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(identifier ?? "")
    }
}

extension TodaySection where Aside == EmptyView {
    init(title: String, top: CGFloat = 24, identifier: String? = nil, @ViewBuilder content: () -> Content) {
        self.init(title: title, top: top, identifier: identifier, aside: { EmptyView() }, content: content)
    }
}

/// 卡片里或页面上的一行文字链接（蓝字 14/21，可点高度 44，占满一行）。
struct RowLink: View {
    let title: String
    var weight: TPWeight = .semibold
    var style: TPTextStyle = .control
    var label: String?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .tpFont(style, weight)
                .foregroundStyle(.tp(.accent))
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label ?? title)
        .accessibilityAddTraits(.isLink)
    }
}

/// 一句话的卡片（「没有轮到你订的。」这类）：14/21 墨 2，内边距 16。
struct NoteCard: View {
    let text: String

    var body: some View {
        Card { Text(text).tpFont(.control).foregroundStyle(.tp(.ink2)) }
    }
}

/// 卡片里一串按顺序排的行，行与行之间一条分隔线。
struct DividedRows<Data: RandomAccessCollection, Row: View>: View where Data.Element: Identifiable {
    let data: Data
    /// 分隔线左右缩进（网页时间线的卡片有左右 16 的内边距，分隔线跟着缩进）。
    var inset: CGFloat = 0
    @ViewBuilder var row: (Data.Element) -> Row

    var body: some View {
        VStack(spacing: 0) {
            ForEach(Array(data.enumerated()), id: \.element.id) { index, element in
                if index > 0 { TPDivider().padding(.horizontal, inset) }
                row(element)
            }
        }
    }
}

/// 每个阶段最上面的大标题：小字（12/17 墨 3），36/42 粗的标题，下面可有一行（14/21 墨 2）。
struct PhaseHeading: View {
    let line: String
    let heading: String
    var subtitle: String?
    var spacing: CGFloat = 6

    var body: some View {
        VStack(alignment: .leading, spacing: spacing) {
            Text(line).tpFont(.label).foregroundStyle(.tp(.ink3))
            Text(heading)
                .tpFont(.display, .bold)
                .tracking(-0.36)
                .foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("today.heading")
            if let subtitle { Text(subtitle).tpFont(.control).foregroundStyle(.tp(.ink2)) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

extension View {
    /// 每个阶段的第一块：左右 20，上 24，下 4（网页 px-page pt-6 pb-1）。
    func phaseBlock() -> some View {
        padding(.horizontal, TPSpace.page).padding(.top, 24).padding(.bottom, 4)
    }
}

/// 横排，字号调到「辅助功能」那几档时改成竖排（文字和按钮挤不下时不截断，换到下一行）。
struct AdaptiveStack<Content: View>: View {
    var alignment: VerticalAlignment = .center
    var spacing: CGFloat = 12
    var verticalSpacing: CGFloat = 8
    @ViewBuilder var content: Content
    @Environment(\.dynamicTypeSize) private var size

    var body: some View {
        let layout = size.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: verticalSpacing))
            : AnyLayout(HStackLayout(alignment: alignment, spacing: spacing))
        layout { content }
    }
}
