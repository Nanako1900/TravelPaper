import Foundation

/// iOS 的「智能标点」把打出来的 `---` 换成破折号，表头下面那一行就认不出来了，SwiftUI 的输入框没有关掉它的开关。
/// 保存和预览之前把那一行换回连字符。只动这一种行：上一行是表头（有 `|`、还不在表格里），这一行只有 `|`、`:`、空格和
/// 横线，每一格都是一条横线，而且真的有被换掉的。别的字一个也不动，正文里的「——」、表格里写着「—」的格子都留着。
extension Markdown {
    static func repairTableRules(_ source: String) -> String {
        guard source.unicodeScalars.contains(where: { smartDashes[$0] != nil }) else { return source }
        var out = String.UnicodeScalarView()
        var line = Line(), previous = Line(), inTable = false
        func endLine() {
            var fixed = line
            if inTable {
                inTable = line.contains("|")
            } else if previous.contains("|") {
                if let rule = repairedRule(line) { fixed = rule }
                inTable = isTableRule(fixed)
            }
            out.append(contentsOf: fixed)
            previous = line
            line = []
        }
        for c in source.unicodeScalars {
            if c == "\n" || c == "\r" {
                // "\r\n" 是一个换行：两个都原样写出去，中间不算有一行。
                if !(c == "\n" && line.isEmpty && out.last == "\r") { endLine() }
                out.append(c)
            } else {
                line.append(c)
            }
        }
        endLine()
        return String(out)
    }

    /// 系统会换成的横线，各顶几个连字符。
    private static let smartDashes: [Unicode.Scalar: Int] = ["\u{2013}": 2, "\u{2014}": 3, "\u{2015}": 3]

    /// 这一行换回来的样子；不是被换掉的分隔行时为 nil。
    private static func repairedRule(_ line: Line) -> Line? {
        guard line.contains(where: { smartDashes[$0] != nil }) else { return nil }
        var fixed = Line()
        var i = 0
        while i < line.count {
            guard line[i] == "-" || smartDashes[line[i]] != nil else {
                fixed.append(line[i])
                i += 1
                continue
            }
            var dashes = 0, smart = false
            while i < line.count, line[i] == "-" || smartDashes[line[i]] != nil {
                dashes += smartDashes[line[i]] ?? 1
                smart = smart || line[i] != "-"
                i += 1
            }
            fixed += Line(repeating: "-", count: smart ? max(3, dashes) : dashes)
        }
        return isTableRule(fixed) ? fixed : nil
    }
}
