import Foundation

/// 从 String Catalog 取一句文案。键见 `Copy`（由网页 src/copy 生成）。
/// 带参数的文案是 `%1$@` 形式的格式串，参数一律按文字传入，词序留在中文里。
func L(_ key: String, _ args: any CustomStringConvertible...) -> String {
    let format = Bundle.main.localizedString(forKey: key, value: "\u{0}", table: nil)
    if format == "\u{0}" {
        assertionFailure("missing copy key: \(key)")
        return ""
    }
    if args.isEmpty { return format.replacingOccurrences(of: "%%", with: "%") }
    return String(format: format, arguments: args.map { $0.description as NSString })
}

/// 有这条文案就返回，没有返回 nil（不报错）。用于按服务端给的键找文案、找不到再退回通用说法的地方。
func LIfPresent(_ key: String) -> String? {
    let format = Bundle.main.localizedString(forKey: key, value: "\u{0}", table: nil)
    return format == "\u{0}" ? nil : format.replacingOccurrences(of: "%%", with: "%")
}
