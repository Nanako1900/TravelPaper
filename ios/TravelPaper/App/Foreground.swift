import Observation
import SwiftUI

/// App 离开和回到前台（iOS 03 第 8 条）：回来时让正在看的那一页重读一次。`RootView` 建一个，放进环境。
///
/// 只认真的进过后台。拉下控制中心、来电横幅、App 里的选照片面板只是「不活跃」，不算离开。
/// 离开不到 `minimumAway` 又回来不重读（切出去看一眼、复制一段字），除非已经 `maximumAge` 没有因为回到前台重读过。
/// 没有定时重读：App 一直开着时只有「现在」往前走（`AppClock`），不问服务端。
@MainActor
@Observable
final class Foreground {
    /// 离开至少这么多秒，回来才重读。
    static let minimumAway: TimeInterval = 30
    /// 一直只离开一小会儿（在地图和旅书之间来回切）时，最多隔这么久也要重读一次。
    static let maximumAge: TimeInterval = 5 * 60

    /// 一次离开：离开和回来的那一刻（`AppClock` 的时间）。
    struct Away: Equatable, Sendable {
        let left: Date
        let back: Date
    }

    /// 加一：正在看的页面重读（`pageRefresh`）。
    private(set) var refreshes = 0
    /// 最近一次离开，每次回来都换（不管要不要重读）。
    private(set) var lastAway: Away?

    @ObservationIgnored private let minimumAway: TimeInterval
    @ObservationIgnored private var left: (real: Date, clock: Date)?
    @ObservationIgnored private var refreshedAt: Date

    /// `now`：真实的时间，只用来算离开了多久（界面测试里 `AppClock` 是固定的）。
    init(minimumAway: TimeInterval = Foreground.minimumAway, now: Date = Date()) {
        self.minimumAway = minimumAway
        refreshedAt = now
    }

    func phaseChanged(to phase: ScenePhase, clock: AppClock, now: Date = Date()) {
        switch phase {
        case .background:
            if left == nil { left = (now, clock.now()) }
        case .active:
            guard let left else { return }
            self.left = nil
            clock.returned()
            lastAway = Away(left: left.clock, back: clock.now())
            let away = now.timeIntervalSince(left.real), age = now.timeIntervalSince(refreshedAt)
            // 负数：手机的时间被往回调了，不知道过了多久，就重读。
            guard away >= minimumAway || away < 0 || age >= Self.maximumAge || age < 0 else { return }
            refreshedAt = now
            refreshes += 1
        default: break
        }
    }
}

extension View {
    /// 这一页怎么重读：下拉刷新，和回到前台时（只有正在看的那一页；别的标签、压在下面的页面出现时自己的 `.task` 会读）。
    /// 重读只换内容，不动滚动的位置，也不碰正在填的字。
    /// `onReturn`：回到前台时读的和下拉刷新不一样的页面（少读一些，或者往后翻过的几页要留着）。
    func pageRefresh(onReturn: (@MainActor () async -> Void)? = nil,
                     _ action: @escaping @MainActor () async -> Void) -> some View {
        refreshable { await action() }.modifier(RefreshOnReturn(action: onReturn ?? action))
    }
}

/// 一页一页接着读的列表，回到前台时重读：往后翻过多少就重读多少，不缩回第一页（缩回去滚动的位置就没了）。
enum PagedReload {
    /// 从 `cursor` 起读到不少于 `count` 条或者读完。有一页没读到就是 nil（宁可少，不能漏一段）。
    @MainActor static func more<T>(count: Int, from cursor: String?,
                                   page: @MainActor (String) async throws(APIError) -> ([T], String?)) async -> (items: [T], cursor: String?)? {
        var items: [T] = [], next = cursor
        while items.count < count, let c = next {
            guard let (some, after) = try? await page(c) else { return nil }
            items += some
            next = after
        }
        return (items, next)
    }
}

private struct RefreshOnReturn: ViewModifier {
    let action: @MainActor () async -> Void
    @Environment(Foreground.self) private var foreground: Foreground?
    @State private var visible = false

    func body(content: Content) -> some View {
        content
            .onAppear { visible = true }
            .onDisappear { visible = false }
            .onChange(of: foreground?.refreshes) { if visible { Task { await action() } } }
    }
}
