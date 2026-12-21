import SwiftUI

/// 根：按登录状态显示登录页、我的旅书，或者进到某一本书（设计文档 §4）。
struct RootView: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(SessionStore.self) private var session
    @State private var router = AppRouter()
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
                case .loggedOut:
                    LoginView()
                case .unreachable:
                    LoginView(unreachable: true)
                case .loggedIn(let account):
                    switch router.place {
                    case .home: HomeView(account: account)
                    case .book(let id): BookShell(bookID: id).id(id)
                    }
                }
            }
        }
        // 书里的撤回提示挂在每个标签上（在标签栏上面，网页的提示也在底部导航上面），这里只管书外面的页面。
        .toastHost(enabled: !showsBook)
        .sheet(isPresented: $router.showNewBook) { NewBookSheet() }
        .task {
            router.onLostBook = { [vouchers = env.vouchers] id in vouchers.removeBook(id) }
            await session.refresh()
        }
        // 发件箱（没网时记的账）：登录了、网络回来了、回到前台时发（网页 features/outbox/runtime.ts）。
        .onChange(of: session.account?.id) { _, id in if id != nil { Task { await env.outbox.run(force: true) } } }
        .onChange(of: env.network.systemOffline) { _, offline in if !offline { Task { await env.outbox.run(force: true) } } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await env.outbox.run() } } }
        // 图册的上传队列：换了人登录时上一个人的全部删掉；登录了、网络回来、回到前台时接着传。
        .onChange(of: session.account?.id, initial: true) { _, id in
            if let id { env.uploads.keepOnly(owner: id) }
            env.uploads.wake()
        }
        .onChange(of: env.network.systemOffline) { _, offline in if !offline { env.uploads.wake() } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { env.uploads.wake() } }
        .task { env.uploads.onBusy = { [time = UploadBackgroundTime()] busy in time.set(busy) } }
        .onChange(of: session.state) { _, state in
            if case .loggedOut = state { router.goHome() }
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
        .tint(.tp(.accent))
        // 环境放在最外层，面板和撤回提示里也拿得到。
        .environment(router)
        .environment(env.toasts)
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
