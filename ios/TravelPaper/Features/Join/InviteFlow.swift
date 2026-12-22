import SwiftUI

/// 邀请链接打开的全屏流程（设计文档 §4，网页 pages/join）：封面 `/join/:token`，登录回来后认领 `/join/:token/claim`。
/// 没登录也能看封面；「用 Nanako 登录并加入」先去登录页，登录后回到这里的认领那一步（`AppRouter.loggedIn`）。
struct InviteFlow: View {
    let token: String
    let step: AppRouter.InviteStep
    /// 登录的账号（没登录时 nil：只能看封面）。
    let account: Account?
    @Environment(AppEnvironment.self) private var env
    @State private var store: InviteStore?

    var body: some View {
        Group {
            if let store {
                if step == .claim, let account {
                    ClaimStep(store: store, account: account)
                } else {
                    JoinCover(store: store, loggedIn: account != nil)
                }
            } else {
                CoverSkeleton()
            }
        }
        .background(Color.tp(.ground))
        .task(id: token) {
            let invite = InviteStore(token: token, env: env)
            store = invite
            invite.load(for: account?.id)
        }
        // 登录了、换了人：封面重新读（`my_book_id` 跟着看的人变）。
        .onChange(of: account?.id) { _, id in store?.load(for: id) }
    }
}

/// 封面（网页 JoinPage）：谁邀请的、去哪、哪几天、谁已经在书里，和一个主要按钮。
private struct JoinCover: View {
    let store: InviteStore
    let loggedIn: Bool
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        InviteResource(store: store) { cover in
            GeometryReader { geo in
                ScrollView {
                    VStack(alignment: .leading, spacing: 0) {
                        VStack(alignment: .leading, spacing: 32) {
                            if loggedIn {
                                BackLink(title: Copy.join.backHome) { router.goHome() }
                                    .accessibilityIdentifier("join.backHome")
                            }
                            InviteCoverCard(cover: cover)
                        }
                        Spacer(minLength: 40)
                        action(cover)
                    }
                    .padding(.horizontal, TPSpace.page)
                    .padding(.top, loggedIn ? 16 : 64)
                    // 底下留 40（网页），其中 34 是系统的底部安全区。
                    .padding(.bottom, 8)
                    .frame(minHeight: geo.size.height, alignment: .top)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("join.page")
    }

    @ViewBuilder private func action(_ cover: InviteCover) -> some View {
        let t = Copy.join.self
        if !loggedIn, !env.config.canLogIn {
            Text(Copy.ios.login.notYet).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                .accessibilityIdentifier("join.noLogin")
        } else if !loggedIn {
            VStack(alignment: .leading, spacing: 12) {
                Button(t.loginAndJoin) { router.wantsLogin = true }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .accessibilityIdentifier("join.login")
                Text(t.loginNote).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
        } else if let bookID = cover.myBookId {
            VStack(alignment: .leading, spacing: 12) {
                Text(t.joinedNote).tpFont(.body).foregroundStyle(.tp(.ink2))
                Button(t.enter) { router.open(book: bookID) }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .accessibilityIdentifier("join.enter")
            }
        } else {
            Button(t.join) { router.openInvite(store.token, step: .claim) }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .accessibilityIdentifier("join.join")
        }
    }
}

/// 认领名字（网页 ClaimPage）：已经在书里直接进书；没有待认领的名字就用账号的名字加入（只在刚到时）；
/// 否则问「你是哪一位？」。
private struct ClaimStep: View {
    let store: InviteStore
    let account: Account
    @Environment(AppRouter.self) private var router
    /// 选的时候最后一个名字被人抢先认领了：仍然让人选（只剩「都不是」），不自动加入。
    @State private var raced = false

    var body: some View {
        InviteResource(store: store) { cover in
            if let bookID = cover.myBookId {
                CoverSkeleton().onAppear { router.open(book: bookID) }
            } else if cover.unclaimed.isEmpty && !raced {
                AutoJoin(store: store)
            } else {
                ClaimForm(store: store, cover: cover, me: account.displayName) {
                    raced = true
                    Task { await store.cover.load() }
                }
            }
        }
    }
}

/// 没有可认领的名字：已经在封面上点了加入，就用账号的名字加入，不再问（产品设计 §4.1 第 4 步）。
private struct AutoJoin: View {
    let store: InviteStore
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env
    @State private var failure: APIError?

    var body: some View {
        Group {
            if let failure {
                ErrorState(title: Copy.join.claim.joinFailed, error: failure, offline: !env.network.isOnline) {
                    Task { await join() }
                }
                .padding(.horizontal, TPSpace.page).padding(.top, 64)
                .frame(maxHeight: .infinity, alignment: .top)
            } else {
                CoverSkeleton()
            }
        }
        .task { await join() }
    }

    private func join() async {
        failure = nil
        switch await store.accept(nil) {
        case .joined(let bookID): router.joined(book: bookID)
        case .taken: failure = APIError(status: 422, code: .ruleViolation, message: "taken")
        case .failed(let error): failure = error
        }
    }
}

/// 读封面：骨架、404 是「这个邀请链接用不了了」、别的错误重试。
private struct InviteResource<Content: View>: View {
    let store: InviteStore
    @ViewBuilder var content: (InviteCover) -> Content
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        if let cover = store.cover.value {
            content(cover)
        } else if let error = store.cover.error {
            if error.code == .notFound {
                InviteClosed()
            } else {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.cover.load() } }
                    .padding(.horizontal, TPSpace.page).padding(.top, 64)
                    .frame(maxHeight: .infinity, alignment: .top)
            }
        } else {
            CoverSkeleton()
        }
    }
}

/// 封面的内容（网页 InviteCoverCard）。
struct InviteCoverCard: View {
    let cover: InviteCover

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(Copy.common.appName).tpFont(.label).foregroundStyle(.tp(.ink3)).kerning(1)
            VStack(alignment: .leading, spacing: 8) {
                Text(InviteCopy.invitedBy(cover.invitedBy)).tpFont(.body).foregroundStyle(.tp(.ink2))
                Text(cover.title).tpFont(.title, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(InviteCopy.span(start: cover.startDate, end: cover.endDate))
                    .tpFont(.body, digits: true).foregroundStyle(.tp(.ink2))
            }
            if !cover.members.isEmpty {
                HStack(spacing: 12) {
                    MemberAvatarStack(people: cover.members.enumerated().map {
                        .init(id: String($0.offset), name: $0.element.name, color: $0.element.color, claimed: true)
                    })
                    Text(InviteCopy.alreadyIn(cover.members.map(\.name))).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 这个邀请链接用不了了（关了、换了、地址不完整）。
private struct InviteClosed: View {
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.join.closed.self
        VStack(alignment: .leading, spacing: 16) {
            Text(Copy.common.appName).tpFont(.label).foregroundStyle(.tp(.ink3)).kerning(1)
            Text(t.title).tpFont(.title, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
            Text(t.body).tpFont(.body).foregroundStyle(.tp(.ink2))
            Button(t.home) { router.goHome() }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .padding(.top, 16)
                .accessibilityIdentifier("join.closedHome")
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 64)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("join.closed")
    }
}

/// 像封面一样排的骨架：小字、谁邀请的、书名、日期、头像、按钮。
struct CoverSkeleton: View {
    var body: some View {
        SkeletonPage {
            SkeletonBlock(width: 48, height: 16)
            SkeletonBlock(width: 160, height: 20).padding(.top, 16)
            SkeletonBlock(width: 224, height: 32).padding(.top, 16)
            SkeletonBlock(width: 192, height: 20).padding(.top, 16)
            SkeletonBlock(width: 128, height: 32).padding(.top, 16)
            SkeletonBlock(height: 44).padding(.top, 48)
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 64)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// 「‹ 返回」这样的文字链接（网页 BackLink）：蓝字，左边一个箭头，高 44。
struct BackLink: View {
    var title = Copy.common.back
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 2) {
                Image(systemName: "chevron.left").font(.system(size: 15, weight: .semibold)).frame(width: 18, height: 18)
                Text(title).tpFont(.control, .medium)
            }
            .foregroundStyle(.tp(.accent))
            .frame(minHeight: TPSpace.target)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.leading, -4)
    }
}
