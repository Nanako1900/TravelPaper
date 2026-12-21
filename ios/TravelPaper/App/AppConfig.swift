import Foundation

/// 启动时读一次的配置。服务器地址来自 Info.plist 的 `TPServerURL`（由 xcconfig 填，见 README），
/// 调试版可以用启动参数覆盖，界面测试靠它连本机的假数据后端。
struct AppConfig: Sendable {
    let serverURL: URL?
    let devLogin: Bool
    /// 固定的「现在」。只在调试版、只由界面测试设，用来和网页版的规格截图对上同一刻。
    let fixedNow: Date?
    /// 界面测试：启动时先清掉本机的登录凭据和离线缓存。
    let resetState: Bool
    /// 界面测试：用内存里的离线缓存，不碰磁盘上的。
    let inMemoryStore: Bool

    static func load(bundle: Bundle = .main, environment: [String: String] = ProcessInfo.processInfo.environment) -> AppConfig {
        let plistURL = (bundle.object(forInfoDictionaryKey: "TPServerURL") as? String).flatMap(Self.validURL)
        let devLogin = (bundle.object(forInfoDictionaryKey: "TPDevLogin") as? String) == "YES"
        #if DEBUG
        let server = environment["TP_SERVER_URL"].flatMap(Self.validURL) ?? plistURL
        let fixedNow = environment["TP_FIXED_NOW"].flatMap { ISO8601DateFormatter().date(from: $0) }
        return AppConfig(serverURL: server, devLogin: devLogin, fixedNow: fixedNow,
                         resetState: environment["TP_RESET"] == "1",
                         inMemoryStore: environment["TP_IN_MEMORY_STORE"] == "1")
        #else
        return AppConfig(serverURL: plistURL, devLogin: false, fixedNow: nil, resetState: false, inMemoryStore: false)
        #endif
    }

    static func validURL(_ string: String) -> URL? {
        let trimmed = string.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty, let url = URL(string: trimmed), let scheme = url.scheme,
              scheme == "https" || scheme == "http", url.host() != nil else { return nil }
        return url
    }
}

/// 唯一的「现在」。页面判断今天是哪天、处在哪个阶段时都经过它（对照网页 lib/clock.ts）。
struct AppClock: Sendable {
    let fixed: Date?
    func now() -> Date { fixed ?? Date() }
}
