import SwiftUI

/// 根：按登录状态显示登录页、我的旅书，或者进到某一本书（设计文档 §4）。
struct RootView: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(SessionStore.self) private var session
    @State private var router = AppRouter()
    @State private var foreground = Foreground(minimumAway: AppConfig.load().foregroundSeconds ?? Foreground.minimumAway)
    @Environment(\.scenePhase) private var scenePhase

    /// 正在一本书里（书里的撤回提示由各个标签自己挂）。
    private var showsBook: Bool {
        guard env.api != nil, case .loggedIn = session.state, case .book = router.place else { return false }
        return true
    }

    var body: some View {
        @Bindable var router = router
        Group {
            if env.api == nil {
                ServerMissingView()
            } else {
                switch session.state {
                case .checking:
                    HomeSkeleton()
                case .loggedOut, .unreachable:
                    loggedOut
                case .loggedIn(let account):
                    switch router.place {
                    case .home: HomeView(account: account)
                    case .book(let id): BookShell(bookID: id).id(id)
                    case .invite(let token, let step): InviteFlow(token: token, step: step, account: account)
                    }
                }
            }
        }
        // 书里的撤回提示挂在每个标签上（在标签栏上面，网页的提示也在底部导航上面），这里只管书外面的页面。
        .toastHost(enabled: !showsBook)
        .sheet(isPresented: $router.showNewBook) { NewBookSheet() }
        .task { await start() }
        // 发件箱（没网时记的账）：登录了、网络回来了、回到前台时发（网页 features/outbox/runtime.ts）。
        .onChange(of: session.account?.id) { _, id in if id != nil { Task { await env.outbox.run(force: true) } } }
        .onChange(of: env.network.systemOffline) { _, offline in if !offline { Task { await env.outbox.run(force: true) } } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await env.outbox.run() } } }
        // 图册和附件的待传队列：换了人登录时上一个人的停下（留着，不显示不发）；登录了、网络回来、回到前台时接着传。
        .onChange(of: session.account?.id, initial: true) { env.wakeUploads() }
        .onChange(of: env.network.systemOffline) { _, offline in if !offline { env.wakeUploads() } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { env.wakeUploads() } }
        // 回到前台：今天是哪天、「现在」马上更新，正在看的页面重读（`pageRefresh`）。开着时「现在」每分钟往前走。
        .onChange(of: scenePhase) { _, phase in foreground.phaseChanged(to: phase, clock: env.clock) }
        .task(id: scenePhase == .background) { if scenePhase != .background { await env.clock.run() } }
        .task { env.uploads.onBusy = { [time = UploadBackgroundTime()] busy in time.set(busy) } }
        // 通用链接（applinks，设计文档 §3：邀请链接 /join/:token 打开 App）和别的打开 App 的地址：照网页的路由去那一页。
        .onOpenURL { url in open(url) }
        .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
            if let url = activity.webpageURL { open(url) }
        }
        .onChange(of: session.state) { old, state in sessionChanged(from: old, to: state) }
        #if DEBUG
        .overlay(alignment: .topLeading) {
            if ProcessInfo.processInfo.environment["TP_FRAME_LOG"] != nil {
                FrameMeter().frame(width: 44, height: 20)
            }
        }
        #endif
        .tint(.tp(.accent))
        // 环境放在最外层，面板和撤回提示里也拿得到。
        .environment(router)
        .environment(env.toasts)
        .environment(foreground)
        #if DEBUG
        .modifier(ShownLinks())
        #endif
    }
}

#if DEBUG
/// 界面测试（`TP_SHOW_LINKS=1`）：要在别的 App 里打开的网址不真的打开，写在提示里，测试看得到是哪一个。
private struct ShownLinks: ViewModifier {
    @Environment(AppEnvironment.self) private var env

    func body(content: Content) -> some View {
        if ProcessInfo.processInfo.environment["TP_SHOW_LINKS"] == "1" {
            content.environment(\.openURL, OpenURLAction { url in
                env.toasts.show(url.absoluteString)
                return .handled
            })
        } else {
            content
        }
    }
}
#endif

extension RootView {
    /// 启动：接上退出 / 丢了一本书时的清理，调试版打开 `TP_OPEN_LINK` 的地址，再看登录状态。
    fileprivate func start() async {
        router.onLostBook = { [vouchers = env.vouchers] id in vouchers.removeBook(id) }
        // 我退出了一本书：之后它的每个请求都是 404，手机上存的这本书（离线副本、凭证）都删掉（网页 removeQueries）。
        router.onLeftBook = { [vouchers = env.vouchers, cache = env.cache] id in
            vouchers.removeBook(id)
            cache.removeAll(under: .book(id))
        }
        #if DEBUG
        // 界面测试打开一个链接（和通用链接走同一条路）：TP_OPEN_LINK=http://127.0.0.1:5318/join/<token>。
        if let link = ProcessInfo.processInfo.environment["TP_OPEN_LINK"], link.contains("/"),
           let url = URL(string: link) {
            open(url)
        }
        #endif
        await session.refresh()
    }

    /// 登录状态变了：退出时书里的位置不要了（看着的邀请留着），登录后回到邀请或去没登录时打开的链接。
    fileprivate func sessionChanged(from old: SessionStore.State, to state: SessionStore.State) {
        if case .loggedOut = state {
            router.loggedOut()
            // 上一个人的提示（和它的「撤回」）不留给下一个人。
            env.toasts.dismiss()
        }
        if case .loggedIn = state, old != state { router.loggedIn() }
        #if DEBUG
        // 界面测试直接打开某一本书：TP_OPEN_BOOK=<书的 id>，可以再用 TP_OPEN_TAB=itinerary 指定标签。
        let launch = ProcessInfo.processInfo.environment
        if case .loggedIn = state, let id = launch["TP_OPEN_BOOK"] {
            router.open(book: id, tab: launch["TP_OPEN_TAB"].flatMap(BookTab.init(rawValue:)) ?? .today)
            // TP_OPEN_LINK=activity / history：再推入那一页。
            switch launch["TP_OPEN_LINK"] {
            case "activity": router.follow(.activity(held: false))
            case "history": router.follow(.history)
            default: break
            }
        }
        #endif
    }

    /// 没登录（或者连不上）：在看邀请的封面时留在封面上，点了「登录并加入」才去登录页（登录页能回到封面）。
    @ViewBuilder fileprivate var loggedOut: some View {
        let unreachable = session.state == .unreachable
        if case .invite(let token, _) = router.place {
            if router.wantsLogin || unreachable {
                LoginView(unreachable: unreachable) { router.wantsLogin = false }
            } else {
                InviteFlow(token: token, step: .cover, account: nil)
            }
        } else {
            LoginView(unreachable: unreachable)
        }
    }

    /// 打开一个站点地址：自己站点的才认（服务器的主机，或者 Associated Domains 配的那个）。只读分享页交给系统浏览器；
    /// 认不出的回到我的旅书，说找不到这一页。
    fileprivate func open(_ url: URL) {
        guard let link = DeepLink.parse(url, hosts: env.config.linkHosts) else {
            if env.config.linkHosts.contains(url.host()?.lowercased() ?? "") {
                router.homeNotice = .notFound
                router.goHome()
            }
            return
        }
        if case .share(let page) = link {
            UIApplication.shared.open(page)
            return
        }
        router.handle(link, loggedIn: session.account != nil)
    }
}

/// 我的旅书的骨架：问候和标题、开一本、一本书、连接 AI 卡片（reference/foundation/home--loading）。
struct HomeSkeleton: View {
    var body: some View {
        SkeletonPage {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 8) {
                    SkeletonBlock(width: 80, height: 13, radius: 999)
                    SkeletonBlock(width: 112, height: 28)
                }
                Spacer()
                SkeletonBlock(width: 76, height: 44, radius: TPRadius.control)
            }
            .padding(.top, 16)
            VStack(spacing: 16) {
                SkeletonBlock(height: 123, radius: TPRadius.card)
                SkeletonBlock(height: 97, radius: TPRadius.card)
            }
            .padding(.top, 16)
        }
        .padding(.horizontal, TPSpace.page)
        .frame(maxHeight: .infinity, alignment: .top)
        .background(Color.tp(.ground))
    }
}

/// 发布版没有配置服务器地址（Signing.local.xcconfig 没填）。
struct ServerMissingView: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(Copy.common.appName).tpFont(.label).foregroundStyle(.tp(.ink3))
            Text(Copy.ios.server.missing).tpFont(.body).foregroundStyle(.tp(.ink2))
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 64)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color.tp(.ground))
    }
}
