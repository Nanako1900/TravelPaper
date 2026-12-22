import Foundation

/// 只读链接设置里不碰网络的部分（网页 pages/share/useShareActions.ts）。补丁是 SharePatch 的 JSON，只有这次要改的键。
enum ShareLogic {
    typealias Patch = [String: JSONValue]

    /// 能选的三样。手记从不公开（openapi `include.journals` 恒为 false），没有开关。
    enum Part: String, CaseIterable {
        case stayNames = "stay_names"
        case ledger
        case taxRefunds = "tax_refunds"

        var title: String { Copy.book.share.include[rawValue] }
        var hint: String { Copy.book.share.includeHint[rawValue] }

        func isOn(_ include: Components.Schemas.ShareInclude) -> Bool {
            switch self {
            case .stayNames: include.stayNames
            case .ledger: include.ledger
            case .taxRefunds: include.taxRefunds
            }
        }
    }

    static func enabled(_ on: Bool) -> Patch { ["enabled": .bool(on)] }
    static let rotate: Patch = ["rotate": .bool(true)]
    static func mode(_ mode: ShareSettings.ModePayload) -> Patch { ["mode": .string(mode.rawValue)] }
    /// `date` 为空：不设到期（写 null）。
    static func expires(_ date: String?) -> Patch {
        ["expires_on": date.flatMap { $0.isEmpty ? nil : .string($0) } ?? .null]
    }
    static func include(_ part: Part, _ on: Bool) -> Patch { ["include": .object([part.rawValue: .bool(on)])] }

    /// 撤回：把这次改的那几样写回原来的值。开关链接、换新链接撤不回（旧链接已经没有了），为 nil。
    static func undo(_ before: ShareSettings, _ patch: Patch) -> Patch? {
        if patch["rotate"] != nil || patch["enabled"] != nil { return nil }
        var back: Patch = [:]
        if patch["mode"] != nil {
            // 原来的是这一版不认识的一种：写不回去，不给撤回。
            guard before.mode.isKnown else { return nil }
            back["mode"] = .string(before.mode.rawValue)
        }
        if patch["expires_on"] != nil { back["expires_on"] = before.expiresOn.map(JSONValue.string) ?? .null }
        if case .object(let changed)? = patch["include"] {
            let old = Part.allCases.filter { changed[$0.rawValue] != nil }
                .map { ($0.rawValue, JSONValue.bool($0.isOn(before.include))) }
            back["include"] = .object(Dictionary(uniqueKeysWithValues: old))
        }
        return back
    }

    /// 写成之后说什么。
    static func done(_ patch: Patch) -> String {
        let s = Copy.book.share.self
        if patch["rotate"] != nil { return s.rotated }
        switch patch["enabled"] {
        case .bool(true): return s.turnedOn
        case .bool(false): return s.turnedOff
        default: return s.saved
        }
    }

    /// 冲突时「现在是…」（网页 share.theirs，带判断的文案没导出）。
    static func theirs(_ s: ShareSettings) -> String { s.enabled ? Copy.ios.share.linkOn : Copy.ios.share.linkOff }

    /// 打开着时的地址。只认 http(s)：它要交给系统浏览器打开。
    static func url(_ s: ShareSettings) -> URL? { s.enabled ? Maps.safeHTTPURL(s.url) : nil }

    /// 永远不会出现在只读链接里的九样（网页 share.neverList）。
    static var neverList: [String] { (0..<9).map { Copy.book.share.neverList[String($0)] } }
}
