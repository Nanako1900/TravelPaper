import CoreGraphics

/// 表格的每一列最窄能到多少，再窄就左右滑（网页 features/book/tableLayout.ts）。没有这个下限，手机会把八列的表
/// 挤到一个字一行。单位是表格字号的 em：一个汉字约 1em，其他字符约 0.55em。
enum TableLayout {
    /// 列数不超过这么多的表总是排进屏幕，更多的可以左右滑。
    static let fitColumns = 3
    /// 要排进屏幕的表，各列下限加起来的上限。
    static let fitBudget = 19.0
    static let minEm = 3.0
    /// 下限再宽也不超过它，更长的字在格子里换行。
    static let maxEm = 12.0

    /// 一格里最长的一行大约多宽。
    static func textEm(_ text: String) -> Double {
        text.split(separator: "\n", omittingEmptySubsequences: false)
            .map { line in line.unicodeScalars.reduce(0) { $0 + em($1) } }
            .max() ?? 0
    }

    private static func em(_ c: Unicode.Scalar) -> Double {
        switch c.value {
        case 0x2E80...0x9FFF, 0xAC00...0xD7AF, 0xF900...0xFAFF, 0xFF00...0xFFEF: 1
        default: 0.55
        }
    }

    /// 短的一格留在一行里；长的折成三行左右。
    private static func floor(for em: Double) -> Double {
        let want = em <= 7 ? em : max(7, em / 3)
        return min(maxEm, max(minEm, (want * 2).rounded(.up) / 2))
    }

    /// 每一列里最长的一行有多宽。
    static func widest(_ head: [[MarkdownInline]], _ rows: [[[MarkdownInline]]]) -> [Double] {
        head.indices.map { c in
            ([head] + rows).map { c < $0.count ? textEm(Markdown.flat($0[c], lineBreak: "\n")) : 0 }.max() ?? 0
        }
    }

    /// 每一列的下限。列少的表按比例缩到不用滑动。
    static func columnMinWidths(_ head: [[MarkdownInline]], _ rows: [[[MarkdownInline]]]) -> [Double] {
        let floors = widest(head, rows).map(floor(for:))
        let total = floors.reduce(0, +)
        guard floors.count <= fitColumns, total > fitBudget else { return floors }
        return floors.map { max(minEm, ($0 * fitBudget * 2 / total).rounded(.down) / 2) }
    }

    /// 每一列画多宽（浏览器的自动表格布局）：放得下全部内容就按内容放、多出来的按比例分；放不下就从下限起，
    /// 剩下的地方分给还没放下的列；下限加起来已经超过 `available` 就按下限，表格左右滑。
    /// `padding` 是一格左右内边距之和。
    static func columnWidths(floors: [Double], widest: [Double], em: CGFloat, padding: CGFloat,
                             available: CGFloat) -> [CGFloat] {
        let least = floors.map { CGFloat($0) * em + padding }
        let most = zip(widest, least).map { max(CGFloat($0) * em + padding, $1) }
        let leastTotal = least.reduce(0, +), mostTotal = most.reduce(0, +)
        if leastTotal >= available || leastTotal == 0 { return least }
        if mostTotal <= available { return most.map { $0 * available / mostTotal } }
        let share = (available - leastTotal) / (mostTotal - leastTotal)
        return zip(least, most).map { $0 + ($1 - $0) * share }
    }
}
