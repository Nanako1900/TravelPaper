import Foundation
import Observation
import UIKit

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
    /// 附件（拍一张、选文件）的待传队列（整个 App 一个，各处的 `AttachmentUploads` 看自己那一处的）。
    let attachments: AttachmentQueue
    /// 开着的各处上传（传好一份时告诉它们）。
    let attachmentListeners = AttachmentListeners()
    /// 没有配置服务器（发布版没填 Signing.local.xcconfig）时为 nil，界面显示说明。
    let api: APIClient?
    /// 正式登录（`config.appLogin` 开着才有）。
    let login: AppLogin?
    let images: ImageLoader
    let toasts = ToastCenter()
    /// 页面和手记里没保存的字（只在内存里）。
    let drafts = EditorDrafts()

    init(config: AppConfig, network: NetworkState, api: APIClient?, cache: LocalCache, vouchers: Vouchers? = nil,
         outbox: OutboxStore? = nil, uploads: UploadStore? = nil, attachments: AttachmentStore? = nil,
         transfer: (any FileTransfer)? = nil, login: AppLogin? = nil) {
        self.login = login
        self.config = config
        self.clock = config.makeClock()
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
        let attachments = AttachmentQueue(store: attachments ?? AttachmentStore.make(inMemory: true),
                                          deps: .live(api: api, network: network))
        attachments.owner = { [weak session] in session?.account?.id }
        self.attachments = attachments
        // 退出、登录过期：没传完的停下，原件留着等同一个人再登录（iOS 03 第 2 条）。要删的只有人确认过的（`signOut`）。
        session.onClearLocal = { [images, uploads] in
            uploads.pause(except: nil)
            Task { await images.clear() }
        }
        session.onSignOut = { [drafts] in drafts.clear() }
        session.onAccount = { [drafts, outbox] in
            drafts.keepOnly(owner: $0)
            outbox.loggedIn()
        }
        attachments.onDone = { [weak self] in await self?.attachmentDone($0) }
        // 上一次启动留下的、已经不在队列里的后台传输停掉；还在传的由队列按名字接上。
        Task { uploads.start(running: await transfer.runningTags(), stop: { transfer.cancel($0) }) }
    }

    /// 登录了、换了人、网络回来了、回到前台、手机解锁了：不是现在这个人的停下，这个人的接着传。
    func wakeUploads() {
        // 刚打开、还不知道是谁登录时不停：系统在后台接着传的那几张还在路上。
        if let me = session.account?.id { uploads.pause(except: me) }
        uploads.wake()
        attachments.wake()
    }

    /// 手机重启后第一次解锁：之前读不出来的（清单、发件箱、离线缓存、登录凭据）再读一次。
    func unlocked() async {
        wakeUploads()
        if session.state == .unreachable { await session.refresh() }
        await outbox.run()
    }

    /// 一个人还没传完、没同步的（退出登录前一起提醒）。
    func unsent(of owner: String) -> Unsent {
        Unsent(photos: attachments.count(owner: owner) + uploads.unsent(owner: owner).count,
               expenses: outbox.count(owner: owner))
    }

    /// 人确认了退出登录：提醒里说到的照片、文件和账都删掉。先删照片（不用等服务端回答，也不再往外传）。
    func signOut(_ owner: String) async {
        attachments.discardOwner(owner)
        uploads.discardOwner(owner)
        await session.logout()
        outbox.discardOwner(owner)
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
        let attachments = AttachmentStore.make(inMemory: config.inMemoryStore)
        if config.resetState {
            uploads.clearAll()
            attachments.clearAll()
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
        let env = AppEnvironment(config: config, network: network, api: api, cache: cache, vouchers: vouchers,
                                 outbox: outbox, uploads: uploads, attachments: attachments,
                                 transfer: BackgroundTransfer(identifier: uploadSessionID), login: login)
        env.attachments.onBusy = { [time = UploadBackgroundTime()] busy in time.set(busy) }
        // 手机重启后还没解锁时系统可能在后台把 App 叫起来，那时清单读不出来：一解锁就再读。App 一直在，不用取消。
        NotificationCenter.default.addObserver(forName: UIApplication.protectedDataDidBecomeAvailableNotification,
                                               object: nil, queue: .main) { [weak env] _ in
            MainActor.assumeIsolated { _ = Task { await env?.unlocked() } }
        }
        return env
    }

    /// 图册上传的后台会话的名字（App 被系统重开后用同一个名字接上）。
    static var uploadSessionID: String { "\(Bundle.main.bundleIdentifier ?? "travelpaper").album-uploads" }
}

/// 还没到服务端的（退出登录会丢掉的）。
struct Unsent: Equatable {
    var photos = 0
    var expenses = 0

    var isEmpty: Bool { photos == 0 && expenses == 0 }

    /// 提醒里的那一句：照片和账一起说。
    var warning: String {
        if photos == 0 { return Copy.offline.logout.warn(expenses) }
        if expenses == 0 { return Copy.ios.uploads.signOutPhotos(photos) }
        return Copy.ios.uploads.signOutBoth(photos, expenses)
    }
}
