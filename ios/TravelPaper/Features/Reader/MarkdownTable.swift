import SwiftUI

/// 正文里的表格（网页 features/book/MarkdownTable.tsx）：每一列有个下限（`TableLayout`），列多的表左右滑，第一列钉住，
/// 右边还有内容时渐隐，下面一句「表格较宽，左右滑动看全」。三列以内总是排得下；字放得很大、三列也排不下时照样能滑。
struct MarkdownTable: View {
    let head: [[MarkdownInline]]
    let rows: [[[MarkdownInline]]]
    var ground: TPColor = .ground
    @State private var available: CGFloat = 0
    @State private var edges = Edges()
    @Environment(\.dynamicTypeSize) private var type

    struct Edges: Equatable { var left = false, right = false }
    /// 一格左右各 8。
    static let padding: CGFloat = 16

    var body: some View {
        let widths = TableLayout.columnWidths(
            floors: TableLayout.columnMinWidths(head, rows), widest: TableLayout.widest(head, rows),
            em: TPReaderStyle.table.scaledSize(type), padding: Self.padding, available: available)
        let scrolls = widths.reduce(0, +) > available + 1
        VStack(alignment: .leading, spacing: 4) {
            if available > 0 {
                if scrolls {
                    ScrollView(.horizontal) { grid(widths, pinned: true) }
                        .scrollIndicators(.hidden)
                        .onScrollGeometryChange(for: Edges.self) { g in
                            let x = g.contentOffset.x + g.contentInsets.leading
                            return Edges(left: x > 1, right: g.contentSize.width - g.containerSize.width - x > 1)
                        } action: { _, now in edges = now }
                        .overlay(alignment: .trailing) { fade }
                    Text(Copy.book.reader.tableScroll).tpFont(.label).foregroundStyle(.tp(.ink3))
                } else {
                    grid(widths, pinned: false)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { available = $0 }
    }

    private func grid(_ widths: [CGFloat], pinned: Bool) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            MarkdownTableRow(cells: head, widths: widths, header: true, pinned: pinned ? ground : nil, lifted: edges.left)
            ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                MarkdownTableRow(cells: row, widths: widths, header: false, pinned: pinned ? ground : nil, lifted: edges.left)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("reader.table")
    }

    @ViewBuilder private var fade: some View {
        if edges.right {
            LinearGradient(colors: [Color.tp(ground), Color.tp(ground).opacity(0)], startPoint: .trailing, endPoint: .leading)
                .frame(width: 40)
                .allowsHitTesting(false)
                .accessibilityHidden(true)
        }
    }
}

/// 表格的一行，每一格画自己的下边线（表头是强的）。
struct MarkdownTableRow: View {
    let cells: [[MarkdownInline]]
    let widths: [CGFloat]
    let header: Bool
    /// 第一列钉住时垫在它下面的底色；不钉时为 nil。
    var pinned: TPColor?
    /// 已经往左滑过了：钉住的一列右边画一条线。
    var lifted = false

    var body: some View {
        HStack(alignment: .top, spacing: 0) {
            ForEach(Array(cells.enumerated()), id: \.offset) { i, cell in
                if i == 0, let pinned {
                    box(i, cell)
                        .background(Color.tp(pinned))
                        .overlay(alignment: .trailing) {
                            if lifted { Rectangle().fill(Color.tp(header ? .lineStrong : .line)).frame(width: 1) }
                        }
                        .visualEffect { content, proxy in
                            content.offset(x: max(0, -proxy.frame(in: .scrollView(axis: .horizontal)).minX))
                        }
                        .zIndex(1)
                } else {
                    box(i, cell)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
    }

    private func box(_ i: Int, _ cell: [MarkdownInline]) -> some View {
        ReaderText(cell, style: .table, weight: header ? .semibold : nil)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .frame(width: i < widths.count ? widths[i] : nil, alignment: .leading)
            .frame(maxHeight: .infinity, alignment: header ? .bottom : .top)
            .overlay(alignment: .bottom) { Rectangle().fill(Color.tp(header ? .lineStrong : .divider)).frame(height: 1) }
            .accessibilityAddTraits(header ? .isHeader : [])
    }
}
