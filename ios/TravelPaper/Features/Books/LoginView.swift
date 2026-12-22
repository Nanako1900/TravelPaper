import SwiftUI

/// 没登录时的入口（ui.md §1 `/` 未登录，reference/foundation/login--default）。
/// 「用 Nanako 登录」走正式登录（设计文档 §3，后端 B9）。调试版另有开发登录的卡片，只连本机后端。
struct LoginView: View {
    var unreachable = false
    /// 从邀请的封面来登录的：左上「返回」回到封面（登录后回到这个邀请的认领那一步）。
    var onBack: (() -> Void)?
    @Environment(AppEnvironment.self) private var env
    @Environment(SessionStore.self) private var session
    @State private var name = ""
    @State private var nameError: String?
    @State private var submitError: String?
    @State private var busy = false
    @State private var loginNote: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                if let onBack {
                    BackLink(action: onBack)
                        .padding(.top, -48)
                        .padding(.bottom, 4)
                        .accessibilityIdentifier("login.back")
                }
                VStack(alignment: .leading, spacing: 16) {
                    Text(Copy.common.appName).tpFont(.label).foregroundStyle(.tp(.ink3)).kerning(1)
                    Text(Copy.home.loggedOut.lead).tpFont(.display, .bold).foregroundStyle(.tp(.ink))
                        .accessibilityAddTraits(.isHeader)
                    Text(Copy.home.loggedOut.body).tpFont(.body).foregroundStyle(.tp(.ink2))
                    // 这台手机上有人没同步的账：说一句，不说是谁、几笔（网页 LoggedOut）。
                    if env.outbox.othersWaiting {
                        Text(Copy.offline.loggedOutPending).tpFont(.secondary).foregroundStyle(.tp(.attention))
                            .accessibilityIdentifier("login.othersWaiting")
                    }
                    if env.uploads.othersWaiting || env.attachments.othersWaiting {
                        Text(Copy.ios.uploads.othersWaiting).tpFont(.secondary).foregroundStyle(.tp(.attention))
                            .accessibilityIdentifier("login.othersPhotos")
                    }
                    if unreachable {
                        ErrorState(error: session.lastError ?? APIError.network, offline: !env.network.isOnline) {
                            Task { await session.refresh() }
                        }
                    }
                }
                Spacer(minLength: 40)
                VStack(alignment: .leading, spacing: 24) {
                    VStack(alignment: .leading, spacing: 8) {
                        // 一种能用的登录都没有（发布版、后端 B9 还没上线）：不放点了没用的按钮，只说一句。
                        if env.config.canLogIn {
                            Button(Copy.home.loggedOut.login, action: logIn)
                                .buttonStyle(.tp(.primary, fullWidth: true))
                                .disabled(busy)
                                .accessibilityIdentifier("login.nanako")
                        }
                        if let note = env.config.canLogIn ? loginNote : Copy.ios.login.notYet {
                            Text(note).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                                .accessibilityIdentifier("login.note")
                        }
                    }
                    if env.config.devLogin { devLoginCard }
                }
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 64)
            .padding(.bottom, 40)
            .frame(minHeight: 780, alignment: .top)
        }
        .background(Color.tp(.ground))
        .scrollDismissesKeyboard(.interactively)
    }

    private var devLoginCard: some View {
        Card {
            Text(Copy.home.devLogin.heading).tpFont(.secondary, .semibold).foregroundStyle(.tp(.ink2))
            TPField(label: Copy.home.devLogin.name, error: nameError) {
                TextField("", text: $name)
                    .textContentType(.name)
                    .submitLabel(.go)
                    .onSubmit(submit)
                    .accessibilityIdentifier("login.devName")
            }
            .padding(.top, 12)
            if let submitError {
                Text(submitError).tpFont(.secondary).foregroundStyle(.tp(.payable)).padding(.top, 8)
            }
            Button(Copy.home.devLogin.submit, action: submit)
                .buttonStyle(.tp(.secondary, fullWidth: true))
                .disabled(busy)
                .padding(.top, 12)
                .accessibilityIdentifier("login.devSubmit")
        }
    }

    /// 用 Nanako 登录。调试版只开着开发登录时还不能用，照实说。
    private func logIn() {
        guard let login = env.login else {
            loginNote = Copy.ios.login.notYet
            return
        }
        guard !busy else { return }
        busy = true
        loginNote = nil
        Task {
            defer { busy = false }
            do throws(AppLoginError) {
                try await session.logIn(with: login)
            } catch {
                loginNote = error.text(offline: !env.network.isOnline)
                if let loginNote { AccessibilityNotification.Announcement(loginNote).post() }
            }
        }
    }

    private func submit() {
        switch Names.problem(name) {
        case .required, .invalid: nameError = Copy.home.devLogin.nameRequired; return
        case .tooLong: nameError = Copy.home.devLogin.nameTooLong; return
        case nil: nameError = nil
        }
        busy = true
        submitError = nil
        Task {
            defer { busy = false }
            do {
                try await session.devLogin(name: Names.trim(name))
            } catch {
                submitError = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
        }
    }
}
