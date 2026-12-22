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
    /// 图册的上传队列（整个 App 一个，`AlbumStore` 看自己那本书的）。
    let uploads: UploadQueue
    /// 没有配置服务器（发布版没填 Signing.local.xcconfig）时为 nil，界面显示说明。
    let api: APIClient?
    /// 正式登录（`config.appLogin` 开着才有）。
    let login: AppLogin?
    let images: ImageLoader
    let toasts = ToastCenter()
    /// 页面和手记里没保存的字（只在内存里）。
    let drafts = EditorDrafts()

    init(config: AppConfig, network: NetworkState, api: APIClient?, cache: LocalCache, vouchers: Vouchers? = nil,
         outbox: OutboxStore? = nil, uploads: UploadStore? = nil, transfer: (any FileTransfer)? = nil,
         login: AppLogin? = nil) {
        self.login = login
        self.config = config
        self.clock = AppClock(fixed: config.fixedNow)
        toasts.minimumSeconds = config.toastSeconds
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
        let transfer = transfer ?? ForegroundTransfer(session: api?.session ?? .shared)
        let uploads = UploadQueue(store: uploads ?? UploadStore.make(inMemory: true),
                                  deps: .live(api: api, transfer: transfer, network: network))
        uploads.owner = { [weak session] in session?.account?.id }
        uploads.adopt(transfer)
        self.uploads = uploads
        // 退出、登录过期：没传完的照片全部停下、删掉副本（原件还在相册里）。
        session.onClearLocal = { [images, uploads] in
            uploads.clearAll()
            Task { await images.clear() }
        }
        session.onSignOut = { [drafts] in drafts.clear() }
        session.onAccount = { [drafts] in drafts.keepOnly(owner: $0) }
        // 上一次启动留下的、已经不在队列里的后台传输停掉；还在传的由队列按名字接上。
        Task { uploads.start(running: await transfer.runningTags(), stop: { transfer.cancel($0) }) }
    }

    static func live() -> AppEnvironment {
        let config = AppConfig.load()
        // 上次分享面板开着时 App 被结束掉，导出的整本书、原图还留在临时目录里：删掉。
        try? FileManager.default.removeItem(at: DownloadTask.root)
        let network = NetworkState()
        let keychain = Keychain()
        let cache = LocalCache.make(inMemory: config.inMemoryStore)
        let vouchers = Vouchers.make(inMemory: config.inMemoryStore)
        let outbox = OutboxStore.make(inMemory: config.inMemoryStore)
        let uploads = UploadStore.make(inMemory: config.inMemoryStore)
        if config.resetState {
            uploads.clearAll()
            keychain.remove("dev-session-cookie")
            cache.clearAll()
            vouchers.clearAll()
            outbox.clearAll()
        }
        var api: APIClient?
        var login: AppLogin?
        if let url = config.serverURL {
            let session = APIClient.makeSession()
            let auth: any AuthProvider
            if config.resetState { keychain.remove(AppSessionAuth.account(for: url)) }
            AppSessionAuth.forgetAfterReinstall(serverURL: url, keychain: keychain)
            let appAuth = AppSessionAuth(serverURL: url, keychain: keychain)
            if config.appLogin { login = AppLogin(serverURL: url, session: session, auth: appAuth) }
            #if DEBUG
            // 调试版没开正式登录时用开发登录；发布版里没有开发登录的代码。
            auth = config.appLogin ? appAuth : DevSessionAuth(serverURL: url, session: session, keychain: keychain)
            #else
            auth = appAuth
            #endif
            api = APIClient(serverURL: url, auth: auth, session: session, network: network)
        }
        return AppEnvironment(config: config, network: network, api: api, cache: cache, vouchers: vouchers,
                              outbox: outbox, uploads: uploads, transfer: BackgroundTransfer(identifier: uploadSessionID),
                              login: login)
    }

    /// 图册上传的后台会话的名字（App 被系统重开后用同一个名字接上）。
    static var uploadSessionID: String { "\(Bundle.main.bundleIdentifier ?? "travelpaper").album-uploads" }
}
