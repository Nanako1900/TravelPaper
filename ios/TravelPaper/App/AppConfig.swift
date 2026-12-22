import Foundation
import Observation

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
    /// 界面测试：撤回提示至少停这么多秒（`TP_TOAST_SECONDS`，代替默认的 6 秒和「正在撤回」的 15 秒）。
    /// 慢的 CI 机器上，提示可能在测试点到「撤回」之前就走了。只在调试版读；发布版恒为 nil。
    var toastSeconds: Double? = nil
    /// 通用链接的域名（Associated Domains 的 `applinks:`，来自 xcconfig 的 `TP_ASSOCIATED_DOMAIN`，见 README）。
    /// 仓库里是空的：没有它时只认连的服务器自己的链接。
    var associatedDomain: String? = nil
    /// 正式登录开没开（xcconfig 的 `TP_APP_LOGIN`，后端 B9 上线后才开，见 README「正式登录」）。和开发登录二选一。
    var appLogin = false
    /// 界面测试（只在调试版读）：固定的「现在」从那一刻开始走（`TP_CLOCK_RUNS=1`）。
    var clockRuns = false
    /// 界面测试：从后台回来以后固定的「现在」换成这一刻（`TP_NOW_ON_RETURN`），模仿过了一夜。
    var nowOnReturn: Date? = nil
    /// 界面测试：离开多少秒回来才重读（`TP_FOREGROUND_SECONDS`，代替 `Foreground.minimumAway`）。
    var foregroundSeconds: TimeInterval? = nil

    /// App 的时钟（整个 App 一个）。
    @MainActor func makeClock() -> AppClock {
        guard clockRuns, let start = fixedNow else { return AppClock(fixed: fixedNow, onReturn: nowOnReturn) }
        let offset = start.timeIntervalSinceNow
        return AppClock(system: { Date().addingTimeInterval(offset) })
    }

    /// 有没有一种能用的登录。没有时不显示登录按钮，只说还不能登录。
    var canLogIn: Bool { appLogin || devLogin }

    /// 认哪些主机的链接：连的服务器，加上配的通用链接域名。
    var linkHosts: Set<String> {
        Set([serverURL?.host()?.lowercased(), associatedDomain?.lowercased()].compactMap { $0 }.filter { !$0.isEmpty })
    }

    static func load(bundle: Bundle = .main, environment: [String: String] = ProcessInfo.processInfo.environment) -> AppConfig {
        let plistURL = (bundle.object(forInfoDictionaryKey: "TPServerURL") as? String).flatMap(Self.validURL)
        let devLogin = (bundle.object(forInfoDictionaryKey: "TPDevLogin") as? String) == "YES"
        let domain = (bundle.object(forInfoDictionaryKey: "TPAssociatedDomain") as? String)
            .map { $0.trimmingCharacters(in: .whitespaces) }.flatMap { $0.isEmpty ? nil : $0 }
        let wantsAppLogin = (bundle.object(forInfoDictionaryKey: "TPAppLogin") as? String) == "YES"
        #if DEBUG
        let server = environment["TP_SERVER_URL"].flatMap(Self.validURL) ?? plistURL
        let fixedNow = environment["TP_FIXED_NOW"].flatMap { ISO8601DateFormatter().date(from: $0) }
        // 令牌不走明文：正式登录要 https，调试版另外准许本机的假后端。
        let appLogin = (wantsAppLogin || environment["TP_APP_LOGIN"] == "1")
            && server.map { $0.scheme == "https" || Self.isDevHost($0) } == true
        // 开发登录只对本机或局域网里的开发后端开放，指向别处时不出现。
        return AppConfig(serverURL: server, devLogin: devLogin && !appLogin && server.map(Self.isDevHost) == true,
                         fixedNow: fixedNow,
                         resetState: environment["TP_RESET"] == "1",
                         inMemoryStore: environment["TP_IN_MEMORY_STORE"] == "1",
                         toastSeconds: environment["TP_TOAST_SECONDS"].flatMap(Double.init).flatMap { $0 > 0 ? $0 : nil },
                         associatedDomain: domain, appLogin: appLogin,
                         clockRuns: environment["TP_CLOCK_RUNS"] == "1",
                         nowOnReturn: environment["TP_NOW_ON_RETURN"].flatMap { ISO8601DateFormatter().date(from: $0) },
                         foregroundSeconds: environment["TP_FOREGROUND_SECONDS"].flatMap(Double.init))
        #else
        return AppConfig(serverURL: plistURL, devLogin: false, fixedNow: nil, resetState: false, inMemoryStore: false,
                         associatedDomain: domain, appLogin: wantsAppLogin && plistURL?.scheme == "https")
        #endif
    }

    /// 本机（回环、*.localhost）或局域网（*.local、私有 IPv4 段）：开发后端所在的地方。
    static func isDevHost(_ url: URL) -> Bool {
        guard let host = url.host()?.lowercased() else { return false }
        if ["127.0.0.1", "localhost", "::1", "[::1]"].contains(host) { return true }
        if host.hasSuffix(".localhost") || host.hasSuffix(".local") { return true }
        let parts = host.split(separator: ".").compactMap { Int($0) }
        guard parts.count == 4, host.split(separator: ".").count == 4 else { return false }
        return parts[0] == 10 || (parts[0] == 192 && parts[1] == 168) || (parts[0] == 172 && (16...31).contains(parts[1]))
    }

    static func validURL(_ string: String) -> URL? {
        let trimmed = string.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty, let url = URL(string: trimmed), let scheme = url.scheme,
              scheme == "https" || scheme == "http", url.host() != nil else { return nil }
        return url
    }
}

/// 唯一的「现在」。页面判断今天是哪天、处在哪个阶段时都经过它（对照网页 lib/clock.ts）。
///
/// 在视图里读 `now()` 的，时间往前走时会重新画：App 开着时每到整分钟一次（`run`），从后台回来时马上一次。
/// 「现在」「下一站」、今天是哪天、「5 分钟前的内容」因此都跟着走。只重新画，不请求服务端。
/// 界面测试的时钟是固定的，不走，截图每次一样。
@MainActor
@Observable
final class AppClock {
    /// 时间走了几次。读 `now()` 就等于看着它。
    private var ticks = 0
    @ObservationIgnored private var fixed: Date?
    @ObservationIgnored private var onReturn: Date?
    @ObservationIgnored private let system: @MainActor () -> Date

    init(fixed: Date? = nil, onReturn: Date? = nil, system: @escaping @MainActor () -> Date = { Date() }) {
        self.fixed = fixed
        self.onReturn = onReturn
        self.system = system
    }

    func now() -> Date {
        _ = ticks
        return fixed ?? system()
    }

    func tick() { ticks += 1 }

    /// 从后台回来：可能过了一夜，马上重新画。
    func returned() {
        if let onReturn { fixed = onReturn }
        onReturn = nil
        tick()
    }

    /// 到下一个整分钟还有多久。各地的时区都差整分钟，所以不用管书在哪里。
    static func untilNextMinute(from now: Date) -> TimeInterval {
        let past = now.timeIntervalSince1970.truncatingRemainder(dividingBy: 60)
        return 60 - (past < 0 ? past + 60 : past)
    }

    /// App 开着时一直跑（`RootView` 的 `.task`，进后台就取消）。
    func run() async {
        guard fixed == nil else { return }
        while true {
            // 多等一点点，醒来时一定已经过了整分钟。
            let wait = Self.untilNextMinute(from: system()) + 0.05
            guard (try? await Task.sleep(for: .seconds(wait), tolerance: .milliseconds(200))) != nil else { return }
            tick()
        }
    }
}
