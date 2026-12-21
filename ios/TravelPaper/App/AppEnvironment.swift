import Foundation
import Observation

typealias Me = Components.Schemas.Me

/// App 里所有长寿的对象，从入口注入到视图（`.environment`）。测试里换成假实现。
@MainActor
@Observable
final class AppEnvironment {
    let config: AppConfig
    let clock: AppClock
    let network: NetworkState
    let session: SessionStore
    let cache: LocalCache
    /// 存在手机上的凭证（离线可开）。
    let vouchers: Vouchers
    /// 没网时记的账（发件箱）。只发现在登录的人的。
    let outbox: Outbox
    /// 没有配置服务器（发布版没填 Signing.local.xcconfig）时为 nil，界面显示说明。
    let api: APIClient?
    let images: ImageLoader
    let toasts = ToastCenter()

    init(config: AppConfig, network: NetworkState, api: APIClient?, cache: LocalCache, vouchers: Vouchers? = nil,
         outbox: OutboxStore? = nil) {
        self.config = config
        self.clock = AppClock(fixed: config.fixedNow)
        self.network = network
        self.api = api
        self.cache = cache
        let vouchers = vouchers ?? Vouchers.make(inMemory: true)
        self.vouchers = vouchers
        let session = SessionStore(api: api, cache: cache, vouchers: vouchers)
        self.session = session
        let outbox = Outbox(store: outbox ?? OutboxStore.make(inMemory: true), api: api, network: network)
        outbox.owner = { [weak session] in session?.account?.id }
        self.outbox = outbox
        self.images = ImageLoader(api: api) { [vouchers, cache] path in
            await vouchers.file(owner: cache.owner, path: path)
        }
        session.onClearLocal = { [images] in Task { await images.clear() } }
    }

    static func live() -> AppEnvironment {
        let config = AppConfig.load()
        let network = NetworkState()
        let keychain = Keychain()
        let cache = LocalCache.make(inMemory: config.inMemoryStore)
        let vouchers = Vouchers.make(inMemory: config.inMemoryStore)
        let outbox = OutboxStore.make(inMemory: config.inMemoryStore)
        if config.resetState {
            keychain.remove("dev-session-cookie")
            cache.clearAll()
            vouchers.clearAll()
            outbox.clearAll()
        }
        var api: APIClient?
        if let url = config.serverURL {
            let session = APIClient.makeSession()
            // 正式登录（B9）接上之前，只有开发登录一种。发布版没有开发登录，`config.devLogin` 为 false。
            let auth = DevSessionAuth(serverURL: url, session: session, keychain: keychain)
            api = APIClient(serverURL: url, auth: auth, session: session, network: network)
        }
        return AppEnvironment(config: config, network: network, api: api, cache: cache, vouchers: vouchers,
                              outbox: outbox)
    }
}
