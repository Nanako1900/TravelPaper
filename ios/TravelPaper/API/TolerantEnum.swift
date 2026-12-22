import Foundation

/// 契约里读得到的枚举（日程类型、预订状态、动态的种类……）。后端以后多出一个取值时，已经装在手机上的 App
/// 把它读成 `.unknownValue`，只有那一处写成「不认识」，整页照常显示（网页的 TypeScript 类型本来就不拦）。
///
/// - `unknownValue` 由 `Tools/APIGen/normalize-openapi`（规则 8）在生成前加进枚举，`generate-api.sh` 给这些枚举加上这个协议。
/// - **不发回服务端**：编码它会抛错，请求发不出去。只有存离线副本时允许（`CacheCoding.encoder`），读回来还是不认识。
/// - 给人选的清单不用 `allCases`（里面有它），用 `knownCases`。
protocol TolerantEnum: RawRepresentable, Codable, CaseIterable, Sendable where RawValue == String {
    static var unknownValue: Self { get }
}

enum TolerantValue {
    /// 契约里没有的值，只在 App 里代表「不认识」（和 normalize-openapi 的 `unknownRaw` 一样）。
    static let unknownRaw = "__unknown__"

    /// 自己拼的请求体（合并补丁、能写 null 的 POST）不经过生成的类型：发出去之前再看一遍，里面有「不认识」就不发。
    static func assertSendable(_ json: Data) throws {
        if json.range(of: Data("\"\(unknownRaw)\"".utf8)) != nil {
            throw APIError(status: 0, code: .unknown, message: "unknown value in request")
        }
    }
}

extension CodingUserInfoKey {
    /// 编码到手机上的副本里（不是发给服务端）：允许写「不认识」。
    static let keepsUnknownValues = CodingUserInfoKey(rawValue: "tp.keepsUnknownValues")!
}

extension TolerantEnum {
    init(from decoder: any Decoder) throws {
        let raw = try decoder.singleValueContainer().decode(String.self)
        self = Self(rawValue: raw) ?? .unknownValue
    }

    func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        if rawValue == Self.unknownValue.rawValue, encoder.userInfo[.keepsUnknownValues] as? Bool != true {
            throw EncodingError.invalidValue(self, .init(codingPath: encoder.codingPath,
                                                         debugDescription: "unknown enum value must not be sent"))
        }
        try container.encode(rawValue)
    }
}

extension TolerantEnum where Self: Equatable {
    /// 契约里写着的取值，不含「不认识」。
    static var knownCases: [Self] { allCases.filter { $0 != .unknownValue } }

    var isKnown: Bool { self != .unknownValue }
}

/// 按 code、kind 区分的几种里，这一版不认识的那一种：原来的 JSON 留着，能用的字段（例如指着哪一项）还能读。
extension Components.Schemas.UnknownVariant {
    func text(_ key: String) -> String? { (additionalProperties.value[key] ?? nil) as? String }

    func object(_ key: String) -> [String: (any Sendable)?]? {
        (additionalProperties.value[key] ?? nil) as? [String: (any Sendable)?]
    }
}
