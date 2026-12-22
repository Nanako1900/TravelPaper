import Foundation

/// 契约里的全部错误码（openapi.yaml 的 ErrorCode），加两个客户端自己的：
/// `network` 是根本没收到回答，`unknown` 是收到了但读不懂。对照网页 src/api/errors.ts。
enum APIErrorCode: String, CaseIterable, Sendable {
    case invalidRequest = "invalid_request"
    case unauthenticated
    case forbidden
    case humanOnly = "human_only"
    case notFound = "not_found"
    case versionConflict = "version_conflict"
    case needsSecondApproval = "needs_second_approval"
    case bookArchived = "book_archived"
    case methodNotAllowed = "method_not_allowed"
    case ruleViolation = "rule_violation"
    case payloadTooLarge = "payload_too_large"
    case rateLimited = "rate_limited"
    case `internal`
    case unavailable
    case albumFull = "album_full"
    case uploadReservationLimit = "upload_reservation_limit"
    case checksumMismatch = "checksum_mismatch"
    case videoNotSupported = "video_not_supported"
    case unsupportedAlbumFile = "unsupported_album_file"
    case previewNotReady = "preview_not_ready"
    case downloadInProgress = "download_in_progress"
    case uploadInProgress = "upload_in_progress"
    case albumBusy = "album_busy"
    case downloadLimit = "download_limit"
    case transferAlreadySent = "transfer_already_sent"
    case network
    case unknown
}

/// API 层抛出的唯一错误类型。`message` 是后端的英文短语，只给开发者看，界面一律用 `ErrorText`。
struct APIError: Error, Sendable, Equatable {
    let status: Int
    let code: APIErrorCode
    let message: String
    /// `details` 的原始 JSON（例如版本冲突时的 `current`），需要时按具体类型再解。
    let details: Data?
    /// 429 的 `Retry-After`，单位秒。
    var retryAfter: Int?
    /// 响应头 `X-Request-ID`，排查问题用，不显示给用户。
    var requestID: String?

    init(status: Int, code: APIErrorCode, message: String, details: Data? = nil,
         retryAfter: Int? = nil, requestID: String? = nil) {
        self.status = status
        self.code = code
        self.message = message
        self.details = details
        self.retryAfter = retryAfter
        self.requestID = requestID
    }

    static let network = APIError(status: 0, code: .network, message: "network error")

    /// 422 `rule_violation` 的规则名（openapi 的 RuleName）。
    var rule: String? { detailObject?["rule"] as? String }

    /// 400 `invalid_request` 指出的字段。
    var fields: [String] { detailObject?["fields"] as? [String] ?? [] }

    /// 409 `version_conflict` 时服务端现在的版本（原始 JSON）。
    var current: Data? {
        guard let value = detailObject?["current"], JSONSerialization.isValidJSONObject(value) else { return nil }
        return try? JSONSerialization.data(withJSONObject: value)
    }

    /// 409 `version_conflict` 时服务端现在的版本，按契约的类型解出来（时间戳和接口一样宽松地读）。
    func current<T: Decodable>(as type: T.Type) -> T? {
        guard let data = current else { return nil }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { d in
            try FlexibleISO8601().decode(try d.singleValueContainer().decode(String.self))
        }
        return try? decoder.decode(T.self, from: data)
    }

    /// `details` 里的一个整数（图册的 `used_bytes`、`limit_bytes`、`size`）。
    func detailInt(_ key: String) -> Int? {
        guard let n = detailObject?[key] as? NSNumber, CFGetTypeID(n) != CFBooleanGetTypeID() else { return nil }
        return n.intValue
    }

    private var detailObject: [String: Any]? {
        guard let details else { return nil }
        return (try? JSONSerialization.jsonObject(with: details)) as? [String: Any]
    }

    /// 解析 `{ "error": { code, message, details } }`；其他一律是 `unknown`。
    static func parse(status: Int, body: Data?, retryAfter: Int? = nil, requestID: String? = nil) -> APIError {
        guard let body,
              let root = try? JSONSerialization.jsonObject(with: body) as? [String: Any],
              let error = root["error"] as? [String: Any]
        else {
            return APIError(status: status, code: .unknown, message: "http \(status)",
                            retryAfter: retryAfter, requestID: requestID)
        }
        let code = (error["code"] as? String).flatMap(APIErrorCode.init(rawValue:)) ?? .unknown
        let details = (error["details"]).flatMap {
            JSONSerialization.isValidJSONObject($0) ? try? JSONSerialization.data(withJSONObject: $0) : nil
        }
        return APIError(status: status, code: code == .network ? .unknown : code,
                        message: error["message"] as? String ?? "error",
                        details: details, retryAfter: retryAfter, requestID: requestID)
    }

    /// 403、404 意味着「回到我的旅书」（ui.md §7）。401 是登录过期，由 `SessionStore.expired()` 回到登录页。
    var isNoAccess: Bool { code == .notFound || code == .forbidden }
    var isConflict: Bool { code == .versionConflict }
}

extension Error {
    /// 任何错误都归成 `APIError`；不认识的是 `unknown`。
    var asAPIError: APIError {
        if let e = self as? APIError { return e }
        if self is URLError { return .network }
        return APIError(status: 0, code: .unknown, message: String(describing: type(of: self)))
    }
}

/// 把错误换成一句中文。后端的 `message` 从不显示（AGENTS.md 红线 9）。对照网页 lib/errors.ts。
enum ErrorText {
    static func text(for error: Error, offline: Bool = false) -> String {
        let e = error.asAPIError
        // `ios.rules`、`ios.errors`：契约里有、网页的文案里还没有的；网页补上之后用网页的。
        if e.code == .ruleViolation, let rule = e.rule,
           let text = LIfPresent("ruleMessages.\(rule)") ?? LIfPresent("ios.rules.\(rule)"), !text.isEmpty {
            return text
        }
        // 完全没有网络时：说这一步要联网（只有记一笔可以先存着）。
        if e.code == .network, offline { return Copy.offline.needsNetwork }
        return LIfPresent("errorMessages.\(e.code.rawValue)") ?? LIfPresent("ios.errors.\(e.code.rawValue)")
            ?? Copy.errorMessages["unknown"]
    }
}
