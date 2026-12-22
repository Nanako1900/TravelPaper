import SwiftUI

/// 时间线的一条（ui.md §6，reference/components/timeline-row.md）：
/// 左边时刻（15/21 半粗等宽，或带虚线框的时段标签），右边标题（15/21 中）、备注（13/19 墨 3）、状态标签。
/// 时刻列宽 66（含间距），上下内边距 13。紧凑版用在今天页：没有上下内边距，标题 14/21 常规（备注照常显示）。
struct TimelineRow<Trailing: View>: View {
    enum Time: Hashable, Sendable {
        case clock(String, end: String? = nil)
        case period(String)
        case none
    }

    let time: Time
    let title: String
    var note: String?
    /// 只写了时段、却排在更晚的钟点后面时，标题下的一句说明（12/17 墨 3）。
    var timeHint: String?
    var tags: [StatusTag] = []
    var compact = false
    var thumbnail: Image?
    @ViewBuilder var trailing: Trailing

    var body: some View {
        HStack(alignment: .top, spacing: 14) {
            // 时刻列 52 宽加 14 的间隔；字放大时跟着变宽，不把「18:00」折成两行。
            timeColumn.fixedSize().frame(minWidth: 52, alignment: .leading)
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .tpFont(compact ? .control : .body, compact ? .regular : .medium)
                    .foregroundStyle(.tp(.ink))
                if let timeHint {
                    Text(timeHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                if let note, !note.isEmpty {
                    Text(note).tpFont(.secondary).foregroundStyle(.tp(.ink3)).lineLimit(3)
                        .accessibilityIdentifier("excerpt") // 只露个头，全文在详情里（无障碍检查认这个名字）
                }
                if !tags.isEmpty {
                    FlowRow(spacing: 6) { ForEach(Array(tags.enumerated()), id: \.offset) { $0.element } }
                        .padding(.top, 2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let thumbnail {
                thumbnail.resizable().scaledToFill().frame(width: 48, height: 48)
                    .clipShape(RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous))
                    .padding(.leading, -6)
            }
            trailing
        }
        .padding(.vertical, compact ? 0 : 13)
        .frame(minHeight: compact ? 21 : TPSpace.target, alignment: .top)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private var timeColumn: some View {
        switch time {
        case .clock(let start, let end):
            VStack(alignment: .leading, spacing: 0) {
                Text(DateText.clockText(start)).tpFont(.body, .semibold, digits: true).foregroundStyle(.tp(.ink))
                if let end {
                    Text(DateText.clockText(end)).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                }
            }
        case .period(let label):
            Text(label)
                .tpFont(.secondary)
                .foregroundStyle(.tp(.ink2))
                .padding(.horizontal, 6)
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous)
                        .strokeBorder(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 1, dash: [3, 2]))
                }
                .fixedSize()
        case .none:
            Color.clear.frame(height: 1)
        }
    }
}

extension TimelineRow where Trailing == EmptyView {
    init(time: Time, title: String, note: String? = nil, timeHint: String? = nil, tags: [StatusTag] = [],
         compact: Bool = false, thumbnail: Image? = nil) {
        self.init(time: time, title: title, note: note, timeHint: timeHint, tags: tags, compact: compact,
                  thumbnail: thumbnail) {
            EmptyView()
        }
    }
}

/// 换行的一排（标签、选项）。一个比整行还宽的（大字号时）按整行宽排，自己折行。
struct FlowRow: Layout {
    var spacing: CGFloat = 6
    var lineSpacing: CGFloat?
    /// 一行里竖直居中（默认顶对齐）。
    var centered = false

    /// 量和放用同一种分法。放的时候给的宽就是量出来的宽，算出来的小数会差一点点：不留余量，
    /// 量的时候一行、放的时候变成两行，第二行就压在下面的字上。
    static let slack: CGFloat = 0.5

    /// 每一行放哪几个（传进来的是每个的宽）。
    static func lines(_ widths: [CGFloat], spacing: CGFloat, width: CGFloat) -> [Range<Int>] {
        var out: [Range<Int>] = [], start = 0, x: CGFloat = 0
        for (i, w) in widths.enumerated() {
            if i > start, x + w > width + slack {
                out.append(start..<i)
                start = i
                x = 0
            }
            x += w + spacing
        }
        if start < widths.count { out.append(start..<widths.count) }
        return out
    }

    private func size(of view: LayoutSubview, width: CGFloat) -> CGSize {
        let ideal = view.sizeThatFits(.unspecified)
        return ideal.width > width + Self.slack ? view.sizeThatFits(ProposedViewSize(width: width, height: nil)) : ideal
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? .infinity
        let sizes = subviews.map { size(of: $0, width: width) }
        let lines = Self.lines(sizes.map(\.width), spacing: spacing, width: width)
        var widest: CGFloat = 0, height: CGFloat = 0
        for (n, line) in lines.enumerated() {
            var x = spacing * CGFloat(line.count - 1), tallest: CGFloat = 0
            for i in line {
                x += sizes[i].width
                tallest = max(tallest, sizes[i].height)
            }
            widest = max(widest, x)
            height += tallest + (n > 0 ? lineSpacing ?? spacing : 0)
        }
        return CGSize(width: min(widest, width), height: height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        // 先分行，再按行放：`centered` 时一行里的高矮不一的（文字和标签）竖直居中（网页 items-center）。
        let sizes = subviews.map { size(of: $0, width: bounds.width) }
        var y = bounds.minY
        for line in Self.lines(sizes.map(\.width), spacing: spacing, width: bounds.width) {
            let lineHeight = sizes[line].map(\.height).max() ?? 0
            var x = bounds.minX
            for i in line {
                let dy = centered ? (lineHeight - sizes[i].height) / 2 : 0
                subviews[i].place(at: CGPoint(x: x, y: y + dy), proposal: ProposedViewSize(sizes[i]))
                x += sizes[i].width + spacing
            }
            y += lineHeight + (lineSpacing ?? spacing)
        }
    }
}

#Preview("时间线") {
    VStack(spacing: 0) {
        TimelineRow(time: .clock("14:30"), title: "到雾川站", note: "出站后走东口")
        TimelineRow(time: .clock("15:30"), title: "入住河畔旅舍", note: "前台在二楼，到了按铃。",
                    tags: [StatusTag(text: "已订", tone: .done)])
        TimelineRow(time: .period("上午"), title: "湖边骑车", note: "租车点 9 点开门")
        TimelineRow(time: .period("晚上"), title: "最后一晚住哪",
                    tags: [StatusTag(text: "待定 · 3 个备选 · 12/3前决定", tone: .attention)])
        TimelineRow(time: .clock("14:30"), title: "到雾川站", compact: true)
    }
    .padding(20)
}
