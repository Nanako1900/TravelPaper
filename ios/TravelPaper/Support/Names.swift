import Foundation

/// 同行人的名字（openapi `NameInput`，后端 members.Name）：去掉两端空白后 1–20 个码点。
/// 任何位置都不收：控制字符（含换行和制表）、行与段分隔符、零宽空格 U+200B、双向控制符。逐条对照网页 lib/names.ts。
enum Names {
    static let maxPoints = 20

    enum Problem: Sendable { case required, tooLong, invalid }

    static func isEdgeSpace(_ cp: UInt32) -> Bool {
        cp == 0x20 || cp == 0xA0 || cp == 0x1680 || (0x2000...0x200A).contains(cp) || cp == 0x202F
            || cp == 0x205F || cp == 0x3000
    }

    static func isRefused(_ cp: UInt32) -> Bool {
        cp <= 0x1F || (0x7F...0x9F).contains(cp) || cp == 0x061C || cp == 0x200B || cp == 0x200E || cp == 0x200F
            || (0x2028...0x202E).contains(cp) || (0x2066...0x2069).contains(cp)
    }

    /// 只去掉上面那些两端空白（不是 Swift 的全部空白）。
    static func trim(_ raw: String) -> String {
        var scalars = Array(raw.unicodeScalars)
        while let first = scalars.first, isEdgeSpace(first.value) { scalars.removeFirst() }
        while let last = scalars.last, isEdgeSpace(last.value) { scalars.removeLast() }
        return String(String.UnicodeScalarView(scalars))
    }

    /// 码点数（契约按码点计长度，一个表情是一个）。
    static func pointCount(_ s: String) -> Int { s.unicodeScalars.count }

    static func problem(_ raw: String) -> Problem? {
        if raw.unicodeScalars.contains(where: { isRefused($0.value) }) { return .invalid }
        let n = pointCount(trim(raw))
        if n == 0 { return .required }
        if n > maxPoints { return .tooLong }
        return nil
    }
}
