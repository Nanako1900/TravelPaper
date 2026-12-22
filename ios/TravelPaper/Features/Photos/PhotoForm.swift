import Foundation

/// 加一张配图的表单（网页 features/photos/photoForm.ts，契约 PhotoSourceInput 0.10.0）。纯函数，有单元测试。
/// 自己拍的什么也不用填（服务端记成上传的人，下面不写来源）；网上的照片和 AI 生成的要写来源的名字和 https 地址。
/// AI 生成的图不能当作住处或景点的实景照片（规则 `photo_origin_restricted`）。
enum PhotoForm {
    typealias Origin = Components.Schemas.PhotoSourceInput.OriginPayload

    /// 选项的次序（网页 ORIGINS）。
    static let origins: [Origin] = [.own, .external, .aiGenerated]

    enum Field: Hashable, Sendable { case origin, sourceName, sourceURL }

    struct Values: Equatable, Sendable {
        var origin: Origin = .own
        var sourceName = ""
        var sourceURL = ""
    }

    /// 契约：来源名字 1–200 个字。
    static let maxName = 200

    /// 这一类图要不要写来源。
    static func needsSource(_ origin: Origin) -> Bool { origin != .own }

    /// 每一处的第一个问题。`isPlace`：住处或景点（AI 生成的不行）。
    static func validate(_ v: Values, isPlace: Bool) -> [Field: String] {
        let t = Copy.photos.sheet.self
        var out: [Field: String] = [:]
        if isPlace && v.origin == .aiGenerated { out[.origin] = t.aiOnPlace }
        guard needsSource(v.origin) else { return out }
        let name = v.sourceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if name.isEmpty { out[.sourceName] = t.sourceNameRequired }
        else if name.unicodeScalars.count > maxName { out[.sourceName] = t.tooLong }
        let url = v.sourceURL.trimmingCharacters(in: .whitespacesAndNewlines)
        if url.isEmpty { out[.sourceURL] = t.sourceUrlRequired }
        else if !isHTTPS(url) { out[.sourceURL] = t.sourceUrlInvalid }
        return out
    }

    /// `https://` 开头、主机名里没有空白、斜杠和 @（网页的 HTTPS 正则）。
    static func isHTTPS(_ url: String) -> Bool {
        url.range(of: #"^https://[^\s/@]+(/\S*)?$"#, options: [.regularExpression, .caseInsensitive]) != nil
    }

    /// `photo` 部分：自己拍的只发类型，别的带上去掉空白的来源。
    static func credit(_ v: Values) -> Components.Schemas.PhotoSourceInput {
        guard needsSource(v.origin) else { return .init(origin: v.origin) }
        return .init(origin: v.origin, sourceName: v.sourceName.trimmingCharacters(in: .whitespacesAndNewlines),
                     sourceUrl: v.sourceURL.trimmingCharacters(in: .whitespacesAndNewlines))
    }

    /// 「这张图是」的选项文字（`photos.origin.*`）。
    static func title(_ origin: Origin) -> String { Copy.photos.origin[origin.rawValue] }

    /// 来源名字下面的提示（网页 sourceNameHint[origin]）。
    static func nameHint(_ origin: Origin) -> String? {
        let hint = LIfPresent("photos.sheet.sourceNameHint.\(origin.rawValue)") ?? ""
        return hint.isEmpty ? nil : hint
    }
}
