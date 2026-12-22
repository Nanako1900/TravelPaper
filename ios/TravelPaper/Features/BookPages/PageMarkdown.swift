import SwiftUI

/// 自由页面和手记用的那一小部分 Markdown（网页 features/book/markdownParse.ts）：标题、段落、列表、引用、**加粗**、
/// [链接](https://…)、表格。用户写的都是数据：HTML 不解释，只是字；地址不是 http(s) 的链接只留下字。
///
/// 这里只给编辑时的「预览」、手记页和列表摘要用。阅读页自己的排版在 `Features/Reader/`。
enum PageMarkdown {
    indirect enum Inline: Equatable {
        case text(String)
        case strong([Inline])
        case link(URL, [Inline])
        case lineBreak
    }

    enum Block: Equatable {
        case heading(level: Int, [Inline])
        case paragraph([Inline])
        case quote([Inline])
        case list(ordered: Bool, start: Int, items: [[Inline]])
        case table(head: [[Inline]], rows: [[[Inline]]])
    }

    // MARK: - 解析

    static func parse(_ source: String) -> [Block] {
        let lines = self.lines(source)
        var blocks: [Block] = []
        var i = 0
        while i < lines.count {
            if blank(lines[i]) {
                i += 1
                continue
            }
            let (block, next) = readBlock(lines, i)
            blocks.append(block)
            i = max(next, i + 1)
        }
        return blocks
    }

    /// `**加粗**` 和 `[字](地址)`，其余都是字。
    static func parseInline(_ source: String) -> [Inline] {
        var out: [Inline] = []
        var last = source.startIndex
        for m in source.matches(of: #/\*\*(.+?)\*\*|\[([^\]\n]+)\]\(([^)\s]+)\)/#) {
            if m.range.lowerBound > last { out.append(.text(String(source[last..<m.range.lowerBound]))) }
            if let bold = m.output.1 {
                out.append(.strong(parseInline(String(bold))))
            } else if let label = m.output.2 {
                let children = parseInline(String(label))
                if let url = Maps.safeHTTPURL(m.output.3.map(String.init)) {
                    out.append(.link(url, children))
                } else {
                    out += children
                }
            }
            last = m.range.upperBound
        }
        if last < source.endIndex { out.append(.text(String(source[last...]))) }
        return out
    }

    /// 不带标记的字，一行。
    static func plainText(_ source: String) -> String {
        parse(source).map { block in
            switch block {
            case .heading(_, let x), .paragraph(let x), .quote(let x): flat(x)
            case .list(_, _, let items): items.map(flat).joined(separator: " ")
            case .table(let head, let rows):
                ([head] + rows).map { $0.map(flat).joined(separator: " ") }.joined(separator: " ")
            }
        }.joined(separator: " ")
    }

    /// 正文的第一行是标题、又只是重复这一页的标题时去掉它（AI 常常这样开头）：一样，或者一个是另一个的开头。
    static func stripLeadingTitle(_ source: String, title: String) -> String {
        let lines = self.lines(source)
        guard let first = lines.firstIndex(where: { !blank($0) }), let h = heading(lines[first]) else { return source }
        let a = normalized(h.text), b = normalized(title)
        guard !a.isEmpty, !b.isEmpty, a.hasPrefix(b) || b.hasPrefix(a) else { return source }
        return lines[(first + 1)...].joined(separator: "\n")
    }

    static func flat(_ xs: [Inline]) -> String {
        xs.map { x in
            switch x {
            case .text(let s): s
            case .strong(let c), .link(_, let c): flat(c)
            case .lineBreak: " "
            }
        }.joined()
    }

    private static func normalized(_ s: String) -> String {
        s.replacing(#/[\s\p{P}\p{S}]+/#, with: "").lowercased()
    }

    private static func lines(_ s: String) -> [String] {
        s.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
            .split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
    }

    private static func blank(_ s: String) -> Bool { s.allSatisfy(\.isWhitespace) }
    private static func trim(_ s: some StringProtocol) -> String { s.trimmingCharacters(in: .whitespaces) }

    private static func heading(_ line: String) -> (level: Int, text: String)? {
        guard let m = line.wholeMatch(of: #/(#{1,6})\s+(.*)/#) else { return nil }
        return (min(m.output.1.count, 3), trim(m.output.2))
    }

    /// 一条列表项：没有编号的 `number` 是 nil。
    private static func item(_ line: String) -> (number: Int?, text: String)? {
        if let m = line.wholeMatch(of: #/\s*[-*+]\s+(.*)/#) { return (nil, String(m.output.1)) }
        if let m = line.wholeMatch(of: #/\s*(\d{1,9})[.)]\s+(.*)/#) { return (Int(m.output.1) ?? 1, String(m.output.2)) }
        return nil
    }

    private static func quoted(_ line: String) -> String? {
        line.wholeMatch(of: #/>\s?(.*)/#).map { String($0.output.1) }
    }

    private static func tableStarts(_ lines: [String], _ i: Int) -> Bool {
        guard lines[i].contains("|"), i + 1 < lines.count else { return false }
        return lines[i + 1].wholeMatch(of: #/\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)*\|?\s*/#) != nil
    }

    private static func startsBlock(_ lines: [String], _ i: Int) -> Bool {
        heading(lines[i]) != nil || item(lines[i]) != nil || quoted(lines[i]) != nil || tableStarts(lines, i)
    }

    /// 几行之间换行。
    private static func joined(_ lines: [String]) -> [Inline] {
        lines.enumerated().flatMap { i, l in i == 0 ? parseInline(l) : [.lineBreak] + parseInline(l) }
    }

    private static func readBlock(_ lines: [String], _ i: Int) -> (Block, Int) {
        if let h = heading(lines[i]) { return (.heading(level: h.level, parseInline(h.text)), i + 1) }
        if tableStarts(lines, i) { return readTable(lines, i) }
        if let first = item(lines[i]) { return readList(lines, i, start: first.number) }
        return readRun(lines, i, quote: quoted(lines[i]) != nil)
    }

    private static func cells(_ line: String) -> [String] {
        var s = trim(line)[...]
        if s.hasPrefix("|") { s = s.dropFirst() }
        if s.hasSuffix("|") { s = s.dropLast() }
        return s.split(separator: "|", omittingEmptySubsequences: false).map(trim)
    }

    private static func readTable(_ lines: [String], _ i: Int) -> (Block, Int) {
        let head = cells(lines[i])
        var rows: [[[Inline]]] = []
        var j = i + 2
        while j < lines.count, lines[j].contains("|") {
            let row = cells(lines[j])
            rows.append(head.indices.map { parseInline($0 < row.count ? row[$0] : "") })
            j += 1
        }
        return (.table(head: head.map(parseInline), rows: rows), j)
    }

    private static func readList(_ lines: [String], _ i: Int, start: Int?) -> (Block, Int) {
        var items: [[String]] = []
        var j = i
        while j < lines.count {
            let l = lines[j]
            if let one = item(l), (one.number != nil) == (start != nil) {
                items.append([one.text])
            } else if !blank(l), l.first?.isWhitespace == true, !startsBlock(lines, j) {
                items[items.count - 1].append(trim(l))
            } else {
                break
            }
            j += 1
        }
        return (.list(ordered: start != nil, start: start ?? 1, items: items.map(joined)), j)
    }

    private static func readRun(_ lines: [String], _ i: Int, quote: Bool) -> (Block, Int) {
        var run: [String] = []
        var j = i
        while j < lines.count, !blank(lines[j]) {
            if quote {
                guard let q = quoted(lines[j]) else { break }
                run.append(q)
            } else {
                if j > i, startsBlock(lines, j) { break }
                run.append(trim(lines[j]))
            }
            j += 1
        }
        return (quote ? .quote(joined(run)) : .paragraph(joined(run)), j)
    }

    // MARK: - 显示

    /// 一段字：加粗、可点的链接（系统浏览器打开）、换行。
    static func attributed(_ xs: [Inline]) -> AttributedString {
        xs.reduce(into: AttributedString()) { out, x in
            switch x {
            case .text(let s): out += AttributedString(s)
            case .lineBreak: out += AttributedString("\n")
            case .strong(let c):
                var bold = attributed(c)
                bold.inlinePresentationIntent = .stronglyEmphasized
                out += bold
            case .link(let url, let c):
                var link = attributed(c)
                link.link = url
                out += link
            }
        }
    }
}

/// 把一段 Markdown 排出来（网页 Markdown.tsx，`text-[15px] leading-7`）：段与段之间 12。
struct PageMarkdownView: View {
    private let blocks: [PageMarkdown.Block]

    init(source: String) { blocks = PageMarkdown.parse(source) }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in view(block) }
        }
        .foregroundStyle(.tp(.ink))
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private func view(_ block: PageMarkdown.Block) -> some View {
        switch block {
        case .heading(let level, let x):
            Text(PageMarkdown.attributed(x))
                .tpFont(level == 1 ? .city : level == 2 ? .section : .body, .bold, serif: level < 3)
                .accessibilityAddTraits(.isHeader)
                .padding(.top, 8)
        case .paragraph(let x):
            ReadingText(x)
        case .quote(let x):
            ReadingText(x).foregroundStyle(.tp(.ink2))
                .padding(.leading, 12)
                .overlay(alignment: .leading) { Rectangle().fill(Color.tp(.lineStrong)).frame(width: 2) }
        case .list(let ordered, let start, let items):
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(items.enumerated()), id: \.offset) { i, item in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(ordered ? "\(start + i)." : "•").tpFont(.body, digits: true)
                            .frame(minWidth: 16, alignment: .trailing)
                        ReadingText(item)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        case .table(let head, let rows):
            table(head: head, rows: rows)
        }
    }

    private func table(head: [[PageMarkdown.Inline]], rows: [[[PageMarkdown.Inline]]]) -> some View {
        ScrollView(.horizontal) {
            Grid(alignment: .topLeading, horizontalSpacing: 0, verticalSpacing: 0) {
                row(head, weight: .semibold)
                ForEach(Array(rows.enumerated()), id: \.offset) { _, cells in
                    TPDivider()
                    row(cells, weight: .regular)
                }
            }
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.skeleton, style: .continuous)
                    .strokeBorder(Color.tp(.line), lineWidth: 1)
            }
        }
        .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
    }

    private func row(_ cells: [[PageMarkdown.Inline]], weight: TPWeight) -> some View {
        GridRow {
            ForEach(Array(cells.enumerated()), id: \.offset) { _, cell in
                Text(PageMarkdown.attributed(cell)).tpFont(.secondary, weight)
                    .frame(maxWidth: 180, alignment: .leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 10).padding(.vertical, 8)
            }
        }
    }
}

/// 正文 15、行高 28（网页 leading-7，不是令牌）：比 `.body` 的 21 每行多 7。
private struct ReadingText: View {
    let content: AttributedString
    @ScaledMetric(relativeTo: .body) private var extra: CGFloat = 7
    @ScaledMetric(relativeTo: .body) private var spacing: CGFloat = 10

    init(_ xs: [PageMarkdown.Inline]) { content = PageMarkdown.attributed(xs) }

    var body: some View {
        Text(content)
            .lineSpacing(spacing)
            .tpFont(.body)
            .tint(.tp(.accent))
            .padding(.vertical, extra / 2)
            .fixedSize(horizontal: false, vertical: true)
    }
}
