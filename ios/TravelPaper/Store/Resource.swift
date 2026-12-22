import Foundation
import Observation
import SwiftUI

/// 一个从接口读来的值，带离线副本（对照网页 React Query + app/localCache）：
///
/// 1. 第一次读时先从手机上的副本里拿（如果白名单允许存），马上能显示，并记下是哪一刻存的；
/// 2. 同时去取新的，取到就换上并存起来；
/// 3. 没取到时：有旧的就继续显示旧的（界面写「没连上网络 · 显示的是…的内容」），没有就是出错。
///
/// 页面通过 `ResourceView` 显示它：骨架、出错、没有权限都在那里统一处理（ui.md §7）。
@MainActor
@Observable
final class Resource<Value: Codable & Sendable> {
    private(set) var value: Value?
    /// 正在显示的是这一刻之前存下的旧内容；取到新的之后为 nil。
    private(set) var savedAt: Date?
    private(set) var error: APIError?
    private(set) var isLoading = false
    @ObservationIgnored private var running: Task<Void, Never>?
    /// 读的途中又有人要读：这次读完再读一次。
    @ObservationIgnored private var again = false

    /// 放进来过几次新值（`set`）：读的途中有写入成功了，那次读到的可能是写之前的，不用它，再读一次。
    @ObservationIgnored private var writes = 0

    let key: CacheKey?
    private let cache: LocalCache?
    /// 不在离线缓存里、但手机上另有存放的（凭证的信息存在凭证那里，`Vouchers`）。
    private let local: (@MainActor () -> Cached<Value>?)?
    private let fetcher: @MainActor () async throws(APIError) -> Value

    init(key: CacheKey?, cache: LocalCache?, local: (@MainActor () -> Cached<Value>?)? = nil,
         fetch: @escaping @MainActor () async throws(APIError) -> Value) {
        self.key = key
        self.cache = cache
        self.local = local
        self.fetcher = fetch
    }

    /// 已经有值时只在后台刷新，不清掉正在显示的内容。
    ///
    /// 正在读的时候又要读（写完之后重读，而页面的读还在路上）：不另发，也不直接返回，等这一次读完再读一次，
    /// 读完才返回。在路上的那次可能是写入之前就回答了的，直接返回会让写完之后显示的还是写之前的内容。
    /// 读放在自己的任务里：页面的 `.task` 被取消（换了条件、离开页面）不会让读到一半的变成「没有网络」。
    func load() async {
        if value == nil, let cached = stored() {
            value = cached.value
            savedAt = cached.savedAt
        }
        if let running {
            again = true
            await running.value
            return
        }
        let task = Task { await self.fetchUntilCurrent() }
        running = task
        await task.value
    }

    private func fetchUntilCurrent() async {
        isLoading = true
        repeat {
            again = false
            await fetchOnce()
        } while again
        isLoading = false
        running = nil
    }

    private func fetchOnce() async {
        do {
            let before = writes
            let fresh = try await fetcher()
            guard before == writes else {
                again = true
                return
            }
            value = fresh
            savedAt = nil
            error = nil
            if let key { cache?.put(fresh, for: key) }
        } catch {
            self.error = error
            // 书已经打不开了（被移除、删掉）：不再显示旧的。
            if error.isNoAccess, let key {
                value = nil
                savedAt = nil
                cache?.remove(key)
            }
        }
    }

    private func stored() -> Cached<Value>? {
        if let key, let cached: Cached<Value> = cache?.get(key) { return cached }
        return local?()
    }

    /// 写入之后把新值直接放进来（乐观更新或服务端返回的新版本），同时更新副本。
    func set(_ newValue: Value) {
        writes += 1
        value = newValue
        savedAt = nil
        error = nil
        if let key { cache?.put(newValue, for: key) }
    }

    /// 只在内存里改（乐观更新），失败时用 `set` 放回原来的。
    func update(_ change: (inout Value) -> Void) {
        guard var v = value else { return }
        change(&v)
        value = v
    }

    var showsStale: Bool { savedAt != nil }
}

/// 页面的六种状态（ui.md §7）里和读取有关的四种：加载（骨架）、出错（说明加重试）、
/// 没有权限或不存在（回到我的旅书）、显示旧内容时的说明。空和归档由页面自己按内容判断。
struct ResourceView<Value: Codable & Sendable, Content: View, Skeleton: View>: View {
    let resource: Resource<Value>
    /// 读的是整本书（书的概览、我的旅书）：没有权限或不存在时回到我的旅书。书里的一部分（某一天）不在了，
    /// 只说这一份读不到，可以重试（网页只在 BookLayout 里因为书本身回到我的旅书；某一天是 ErrorState）。
    /// 回到我的旅书时还会清掉手机上这本书的凭证，所以不能因为一天不在了就走。
    var scope: ResourceScope = .book
    @ViewBuilder var skeleton: Skeleton
    @ViewBuilder var content: (Value) -> Content
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router

    var body: some View {
        Group {
            if let value = resource.value {
                content(value)
            } else if let error = resource.error {
                if scope.leavesBook(on: error) {
                    Color.clear.onAppear { router.leaveBook(because: error) }
                } else {
                    // 外边距由页面给：ResourceView 放在页面已经留好页边距的位置。
                    ErrorState(error: error, offline: !env.network.isOnline) {
                        Task { await resource.load() }
                    }
                }
            } else {
                skeleton
            }
        }
    }
}

/// 读不到时要不要离开这本书（并清掉手机上这本书的凭证）。
enum ResourceScope: Sendable {
    /// 书本身（或者书的列表）：没有权限、不存在就是这本书打不开了。
    case book
    /// 书里的一部分（某一天）：不存在只是这一份没有了（日期改了），书还在；没有权限才是书打不开了。
    case part

    func leavesBook(on error: APIError) -> Bool {
        switch self {
        case .book: error.isNoAccess
        case .part: error.code == .forbidden
        }
    }
}

/// 能说「显示的是哪一刻的内容」的东西（`Resource`）。
@MainActor
protocol StaleSource: AnyObject {
    var savedAt: Date? { get }
    var isLoading: Bool { get }
    func load() async
}

extension Resource: StaleSource {}

/// 显示旧内容时页顶的说明。放在页面内容的最上面，一页一条（网页 app/FreshnessNote 是整个 App 一条）：
/// 页面用到几份旧内容，就说最早的那一份是哪一刻的；「重试」把它们都重新取。
struct StaleNote: View {
    let sources: [any StaleSource]
    @Environment(AppEnvironment.self) private var env

    init<Value>(resource: Resource<Value>) { sources = [resource] }
    init(resources: [any StaleSource]) { sources = resources }

    var body: some View {
        let stale = sources.filter { $0.savedAt != nil }
        if let savedAt = stale.compactMap(\.savedAt).min() {
            FreshnessNote(savedAt: savedAt, refreshing: stale.contains { $0.isLoading }, now: env.clock.now()) {
                Task { for source in stale { await source.load() } }
            }
        }
    }
}
