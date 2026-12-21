import SwiftUI

/// 卡片（ui.md §5–§6，reference/components/card.md）：白底、一像素边线、圆角 14、不用投影。
struct Card<Content: View>: View {
    var padding: EdgeInsets = EdgeInsets(top: TPSpace.card, leading: TPSpace.card,
                                         bottom: TPSpace.card, trailing: TPSpace.card)
    var background: TPColor = .surface
    var dashed = false
    /// 边线的颜色（等确认的那张卡片是琥珀底色的边，网页 border-attention-soft）。
    var border: TPColor = .line
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 0) { content }
            .padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(background), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                    .strokeBorder(Color.tp(dashed ? .lineStrong : border),
                                  style: StrokeStyle(lineWidth: 1, dash: dashed ? [4, 3] : []))
            }
    }
}

extension Card {
    /// 列表卡片：行自带内边距（每行 14/16/14/16，行与行之间 1 像素分隔线）。
    static func list(background: TPColor = .surface, border: TPColor = .line,
                     @ViewBuilder content: () -> Content) -> Card {
        Card(padding: EdgeInsets(), background: background, border: border, content: content)
    }
}

/// 列表卡片里的一行：内边距 14/16，下面一条分隔线（最后一行不画）。
struct CardRow<Content: View>: View {
    var divider = true
    var padding = EdgeInsets(top: 14, leading: 16, bottom: 14, trailing: 16)
    @ViewBuilder var content: Content

    var body: some View {
        VStack(spacing: 0) {
            HStack(alignment: .center, spacing: 12) { content }
                .padding(padding)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
            if divider { Rectangle().fill(Color.tp(.divider)).frame(height: 1) }
        }
    }
}

/// 卡片里的分隔线。
struct TPDivider: View {
    var body: some View {
        Rectangle().fill(Color.tp(.divider)).frame(height: 1)
    }
}

#Preview("卡片") {
    VStack(spacing: 12) {
        Card {
            Text("待整理 2 张").tpFont(.body, .semibold)
            Text("订单截图和小票，拍了还没变成账").tpFont(.label).foregroundStyle(.tp(.ink3))
        }
        Card.list {
            CardRow { Text("星原山庄 2 晚").tpFont(.body, .semibold); Spacer() }
            CardRow(divider: false) { Text("雾川拉面").tpFont(.body, .semibold); Spacer() }
        }
        Card(dashed: true) { Text("这一天还空着。").tpFont(.control) }
    }
    .padding(20)
    .background(Color.tp(.ground))
}
