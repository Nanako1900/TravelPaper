import SwiftUI

/// 根：按登录状态显示登录页、我的旅书，或者进到某一本书。
struct RootView: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(SessionStore.self) private var session

    var body: some View {
        Group {
            switch session.state {
            case .checking:
                Color.tp(.ground)
            case .loggedOut, .unreachable:
                Text(Copy.home.loggedOut.lead)
            case .loggedIn(let account):
                Text(Copy.home.greeting(account.displayName))
            }
        }
        .task { await session.refresh() }
    }
}
