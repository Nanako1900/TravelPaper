import Foundation
import OpenAPIRuntime

/// 时间戳（UTC，RFC 3339）。后端可能带也可能不带小数秒（`…T09:30:00Z` 或 `…T09:30:00.123Z`），两种都收。
/// 发出去时带毫秒。
struct FlexibleISO8601: DateTranscoder {
    func encode(_ date: Date) throws -> String {
        date.formatted(.iso8601.year().month().day().time(includingFractionalSeconds: true).timeZone(separator: .omitted))
    }

    func decode(_ string: String) throws -> Date {
        if let d = try? Date(string, strategy: .iso8601.year().month().day().time(includingFractionalSeconds: true)) {
            return d
        }
        if let d = try? Date(string, strategy: .iso8601) { return d }
        throw DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "not an RFC 3339 timestamp"))
    }
}
