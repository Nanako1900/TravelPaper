import Foundation

/// 页面正文和手记用的那一小部分 Markdown（网页 features/book/markdownParse.ts，data-model.md 的 Page.body_md）：
/// 标题、段落、引用、列表、**加粗**、[链接](https://…)、表格。解析成普通的数据，由 `MarkdownView` 画出来。
///
/// 用户写的都是数据：HTML 从来不解释（`<script>` 在这里就是几个字），图片语法也不认（只剩文字，不去取任何地址），
/// 地址不是 http(s) 的链接只留下它的字，不成为链接。
enum MarkdownInline: Equatable, Sendable {
    case text(String)
    case strong([MarkdownInline])
    case link(URL, [MarkdownInline])
    case lineBreak
}

enum MarkdownBlock: Equatable, Sendable {
    /// `level` 是 1…3（#### 以下都当 3 级）。
    case heading(level: Int, [MarkdownInline])
    case paragraph([MarkdownInline])
    case quote([MarkdownInline])
    case list(ordered: Bool, start: Int, items: [[MarkdownInline]])
    case table(head: [[MarkdownInline]], rows: [[[MarkdownInline]]])
}

enum Markdown {
    /// 网页用的是正则；这里逐个码点地读，结果一样，而且一个没有配对的「**」或「[」不会让很长的正文反复从头找。
    typealias Line = [Unicode.Scalar]

    static func parse(_ source: String) -> [MarkdownBlock] {
        let lines = lines(source)
        var blocks: [MarkdownBlock] = []
        var i = 0
        while i < lines.count {
            if isBlank(lines[i]) {
                i += 1
                continue
            }
            let (block, next) = readBlock(lines, i)
            blocks.append(block)
            i = max(next, i + 1)
        }
        return blocks
    }

    /// 去掉标记的文字，例如一行的预览。
    static func plainText(_ source: String) -> String {
        parse(source).map { block in
            switch block {
            case .heading(_, let content), .paragraph(let content), .quote(let content): flat(content)
            case .list(_, _, let items): items.map { flat($0) }.joined(separator: " ")
            case .table(let head, let rows):
                ([head] + rows).map { $0.map { flat($0) }.joined(separator: " ") }.joined(separator: " ")
            }
        }.joined(separator: " ")
    }

    /// 一段行内内容的文字；换行写成 `lineBreak`。
    static func flat(_ content: [MarkdownInline], lineBreak: String = " ") -> String {
        content.map { piece in
            switch piece {
            case .text(let s): s
            case .lineBreak: lineBreak
            case .strong(let children), .link(_, let children): flat(children, lineBreak: lineBreak)
            }
        }.joined()
    }

    /// 正文第一行是标题、而且只是重复这一页的名字时（AI 常这样开头），去掉这一行：一样，或者一个是另一个的开头。
    /// 只影响显示，存着的正文不变。
    static func stripLeadingTitle(_ source: String, title: String) -> String {
        let lines = lines(source)
        guard let first = lines.firstIndex(where: { !isBlank($0) }), let heading = heading(lines[first]) else {
            return source
        }
        let a = normalizedTitle(string(heading.text)), b = normalizedTitle(title)
        guard !a.isEmpty, !b.isEmpty, a.hasPrefix(b) || b.hasPrefix(a) else { return source }
        return lines[(first + 1)...].map { string($0) }.joined(separator: "\n")
    }

    private static func normalizedTitle(_ s: String) -> String {
        String(String.UnicodeScalarView(s.unicodeScalars.filter { c in
            if isSpace(c) || c == "`" { return false }
            switch c.properties.generalCategory {
            case .connectorPunctuation, .dashPunctuation, .openPunctuation, .closePunctuation, .initialPunctuation,
                 .finalPunctuation, .otherPunctuation, .mathSymbol, .currencySymbol, .modifierSymbol, .otherSymbol:
                return false
            default: return true
            }
        })).lowercased()
    }

    // MARK: - 行内

    static func parseInline(_ source: String) -> [MarkdownInline] { parseInline(Array(source.unicodeScalars)) }

    /// `**粗**` 和 `[字](地址)`，其余都是文字。
    static func parseInline(_ s: Line) -> [MarkdownInline] {
        var out: [MarkdownInline] = []
        var last = 0, i = 0
        // 从这里往后找不到配对的了，不用再找（正文很长时不重复扫）。
        var noBoldBefore = 0, noLinkBefore = 0, noAddressBefore = 0
        func flush(to end: Int) {
            if end > last { out.append(.text(string(s[last..<end]))) }
        }
        while i < s.count {
            if s[i] == "*", i >= noBoldBefore, i + 1 < s.count, s[i + 1] == "*" {
                switch closingBold(s, from: i) {
                case .found(let close):
                    flush(to: i)
                    out.append(.strong(parseInline(Array(s[(i + 2)..<close]))))
                    i = close + 2
                    last = i
                    continue
                case .none(let end): noBoldBefore = end
                }
            } else if s[i] == "[", i >= noLinkBefore {
                switch link(s, from: i, noAddressBefore: &noAddressBefore) {
                case .found(let label, let address, let end):
                    flush(to: i)
                    let children = parseInline(Array(s[label]))
                    if let url = Maps.safeHTTPURL(string(s[address])) {
                        out.append(.link(url, children))
                    } else {
                        out += children
                    }
                    i = end
                    last = i
                    continue
                case .none(let end): noLinkBefore = end
                }
            }
            i += 1
        }
        flush(to: s.count)
        return out
    }

    private enum Bold { case found(Int), none(until: Int) }

    /// 从 `**` 起找最近的另一个 `**`，中间至少一个字，不跨行。
    private static func closingBold(_ s: Line, from i: Int) -> Bold {
        var j = i + 2
        while j < s.count, !isLineEnd(s[j]) {
            if j >= i + 3, s[j] == "*", j + 1 < s.count, s[j + 1] == "*" { return .found(j) }
            j += 1
        }
        return .none(until: j)
    }

    private enum LinkMatch { case found(label: Range<Int>, address: Range<Int>, end: Int), none(until: Int) }

    private static func link(_ s: Line, from i: Int, noAddressBefore: inout Int) -> LinkMatch {
        var j = i + 1
        while j < s.count, s[j] != "]", s[j] != "\n" { j += 1 }
        // 这个「]」之前的每一个「[」都会停在同一个地方。
        guard j < s.count, s[j] == "]", j > i + 1, j + 1 < s.count, s[j + 1] == "(" else { return .none(until: j) }
        // 上一个地址从前面一直读到那里都没有「)」，从中间开始读也一样没有。
        guard j + 2 >= noAddressBefore else { return .none(until: j) }
        var k = j + 2
        while k < s.count, s[k] != ")", !isSpace(s[k]) { k += 1 }
        guard k < s.count, s[k] == ")" else {
            noAddressBefore = k
            return .none(until: j)
        }
        guard k > j + 2 else { return .none(until: j) }
        return .found(label: (i + 1)..<j, address: (j + 2)..<k, end: k + 1)
    }

    // MARK: - 块

    private static func readBlock(_ lines: [Line], _ i: Int) -> (MarkdownBlock, Int) {
        if let h = heading(lines[i]) {
            return (.heading(level: min(h.level, 3), parseInline(trim(h.text))), i + 1)
        }
        if isTableStart(lines, i) { return readTable(lines, i) }
        if bullet(lines[i]) != nil { return readList(lines, i, ordered: false) }
        if numbered(lines[i]) != nil { return readList(lines, i, ordered: true) }
        return quote(lines[i]) != nil ? readQuote(lines, i) : readParagraph(lines, i)
    }

    private static func startsBlock(_ lines: [Line], _ i: Int) -> Bool {
        heading(lines[i]) != nil || bullet(lines[i]) != nil || numbered(lines[i]) != nil || quote(lines[i]) != nil
            || isTableStart(lines, i)
    }

    private static func readTable(_ lines: [Line], _ i: Int) -> (MarkdownBlock, Int) {
        let head = cells(lines[i]).map { parseInline($0) }
        var rows: [[[MarkdownInline]]] = []
        var j = i + 2
        while j < lines.count, lines[j].contains("|") {
            let row = cells(lines[j])
            rows.append(head.indices.map { $0 < row.count ? parseInline(row[$0]) : [] })
            j += 1
        }
        return (.table(head: head, rows: rows), j)
    }

    private static func readList(_ lines: [Line], _ i: Int, ordered: Bool) -> (MarkdownBlock, Int) {
        var items: [[Line]] = []
        var j = i
        while j < lines.count {
            let line = lines[j]
            if let text = ordered ? numbered(line)?.text : bullet(line) {
                items.append([text])
            } else if !isBlank(line), let first = line.first, isSpace(first), !startsBlock(lines, j) {
                items[items.count - 1].append(trim(line))
            } else {
                break
            }
            j += 1
        }
        let start = ordered ? numbered(lines[i])?.number ?? 1 : 1
        return (.list(ordered: ordered, start: start, items: items.map(joinLines)), j)
    }

    private static func readQuote(_ lines: [Line], _ i: Int) -> (MarkdownBlock, Int) {
        var run: [Line] = []
        var j = i
        while j < lines.count, let text = quote(lines[j]) {
            run.append(text)
            j += 1
        }
        return (.quote(joinLines(run)), j)
    }

    private static func readParagraph(_ lines: [Line], _ i: Int) -> (MarkdownBlock, Int) {
        var run: [Line] = []
        var j = i
        while j < lines.count, !isBlank(lines[j]), j == i || !startsBlock(lines, j) {
            run.append(trim(lines[j]))
            j += 1
        }
        return (.paragraph(joinLines(run)), j)
    }

    /// 几行连成一段，行与行之间换行。
    private static func joinLines(_ lines: [Line]) -> [MarkdownInline] {
        lines.enumerated().flatMap { i, line in (i == 0 ? [] : [MarkdownInline.lineBreak]) + parseInline(line) }
    }

    // MARK: - 一行是什么

    /// `^(#{1,6})\s+(.*)$`
    private static func heading(_ line: Line) -> (level: Int, text: Line)? {
        let level = line.prefix { $0 == "#" }.count
        guard (1...6).contains(level), let text = afterSpaces(line[level...]) else { return nil }
        return (level, text)
    }

    /// `^\s*[-*+]\s+(.*)$`
    private static func bullet(_ line: Line) -> Line? {
        let rest = line.drop(while: isSpace)
        guard let mark = rest.first, mark == "-" || mark == "*" || mark == "+" else { return nil }
        return afterSpaces(rest.dropFirst())
    }

    /// `^\s*(\d{1,9})[.)]\s+(.*)$`
    private static func numbered(_ line: Line) -> (number: Int, text: Line)? {
        let rest = line.drop(while: isSpace)
        let digits = rest.prefix { ("0"..."9").contains($0) }
        guard (1...9).contains(digits.count), let mark = rest.dropFirst(digits.count).first, mark == "." || mark == ")",
              let number = Int(string(digits)), let text = afterSpaces(rest.dropFirst(digits.count + 1)) else { return nil }
        return (number, text)
    }

    /// `^>\s?(.*)$`
    private static func quote(_ line: Line) -> Line? {
        guard line.first == ">" else { return nil }
        let rest = line.dropFirst()
        return Array(rest.first.map(isSpace) == true ? rest.dropFirst() : rest)
    }

    /// 至少一个空白，然后是内容（`\s+(.*)$`）。
    private static func afterSpaces(_ s: ArraySlice<Unicode.Scalar>) -> Line? {
        guard let first = s.first, isSpace(first) else { return nil }
        return Array(s.drop(while: isSpace))
    }

    private static func isTableStart(_ lines: [Line], _ i: Int) -> Bool {
        i + 1 < lines.count && lines[i].contains("|") && isTableRule(lines[i + 1])
    }

    /// 表头下面那一行：`|---|:--:|`。
    static func isTableRule(_ line: Line) -> Bool {
        cells(line).allSatisfy { cell in
            var dashes = cell[...]
            if dashes.first == ":" { dashes = dashes.dropFirst() }
            if dashes.last == ":" { dashes = dashes.dropLast() }
            return dashes.count >= 3 && dashes.allSatisfy { $0 == "-" }
        }
    }

    private static func cells(_ line: Line) -> [Line] {
        var s = trim(line)[...]
        if s.first == "|" { s = s.dropFirst() }
        if s.last == "|" { s = s.dropLast() }
        return s.split(separator: "|", omittingEmptySubsequences: false).map { trim(Array($0)) }
    }

    // MARK: - 字符

    private static func lines(_ source: String) -> [Line] {
        // 按码点换：Swift 把 "\r\n" 当成一个字符。
        var out: [Line] = [[]]
        var previous: Unicode.Scalar?
        for c in source.unicodeScalars {
            if c == "\n" || c == "\r" {
                if !(c == "\n" && previous == "\r") { out.append([]) }
            } else {
                out[out.count - 1].append(c)
            }
            previous = c
        }
        return out
    }

    private static func string(_ s: some Sequence<Unicode.Scalar>) -> String {
        var view = String.UnicodeScalarView()
        view.append(contentsOf: s)
        return String(view)
    }

    private static func trim(_ s: Line) -> Line {
        guard let first = s.firstIndex(where: { !isSpace($0) }), let last = s.lastIndex(where: { !isSpace($0) }) else {
            return []
        }
        return Array(s[first...last])
    }

    private static func isBlank(_ s: Line) -> Bool { s.allSatisfy(isSpace) }

    /// JavaScript 的 `\s`：Unicode 的空白，加上 BOM，不含 U+0085。
    private static func isSpace(_ c: Unicode.Scalar) -> Bool {
        c.value == 0xFEFF || (c.value != 0x85 && c.properties.isWhitespace)
    }

    private static func isLineEnd(_ c: Unicode.Scalar) -> Bool {
        c == "\n" || c == "\r" || c.value == 0x2028 || c.value == 0x2029
    }
}
