import SwiftUI

/// 只读链接（网页 pages/share/ShareSettingsPage，产品设计 §7.5）：开、关、换一个新链接，复制、系统分享、用浏览器打开，
/// 显示哪一版、到哪天为止、可以打开的几样，和一直包含、永远不会出现的。归档的书照样能改。
struct ShareSettingsPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var useTheirsCount = 0

    var body: some View {
        let s = Copy.book.share.self
        let store = bookStore.share
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(title: s.title)
                Text(s.intro).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                    .padding(.horizontal, TPSpace.page).padding(.vertical, 16)
                BookGate { overview in
                    Group {
                        // 重新读没读到时不留着旧的（网页也是）：那个链接可能已经关掉或者换过了，不能让人照着发出去。
                        if let error = store.settings.error {
                            ErrorState(error: error, offline: !env.network.isOnline) { Task { await load() } }
                        } else {
                            ResourceView(resource: store.settings, scope: .part) {
                                BookPagesSkeleton(heights: [128, 192])
                            } content: { share in
                                content(share, overview: overview)
                            }
                        }
                    }
                    .padding(.horizontal, TPSpace.page)
                }
            }
            .padding(.bottom, 28)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh { await load() }
        .task { await load() }
        .onDisappear { store.dismissConflict() }
        .accessibilityIdentifier("share.page")
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let s: Void = bookStore.share.settings.load()
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, s, m)
    }

    private func content(_ share: ShareSettings, overview: BookOverview) -> some View {
        let s = Copy.book.share.self
        let store = bookStore.share
        return VStack(alignment: .leading, spacing: 16) {
            if overview.book.archived { Text(s.archived).tpFont(.secondary).foregroundStyle(.tp(.ink2)) }
            if let c = store.conflict {
                ConflictNotice(by: bookStore.ledger.named(overview.members)
                                   .first { $0.id == c.theirs.updatedByMemberId }?.name,
                               theirs: ShareLogic.theirs(c.theirs),
                               useTheirs: { store.useTheirs(); useTheirsCount += 1 },
                               keepMine: { Task { await store.useMine() } })
                    .disabled(store.busy)
                    .accessibilityIdentifier("share.conflict")
            }
            Card {
                VStack(alignment: .leading, spacing: 16) {
                    TPSwitch(title: s.enabled, hint: s.enabledHint, isOn: Binding(
                        get: { share.enabled }, set: { on in Task { await store.run(ShareLogic.enabled(on), on: share) } }))
                        .disabled(store.busy)
                        .accessibilityIdentifier("share.enabled")
                    if share.enabled {
                        ShareLinkBox(share: share)
                    } else {
                        Text(s.off).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                }
            }
            // 用对方的：选了没存的日期也不要了。
            Card { ShareOptions(share: share, book: overview.book).id(useTheirsCount) }
            Card {
                VStack(alignment: .leading, spacing: 16) {
                    SectionHeader(title: s.optional)
                    ForEach(ShareLogic.Part.allCases, id: \.self) { part in
                        TPSwitch(title: part.title, hint: part.hint, isOn: Binding(
                            get: { part.isOn(share.include) },
                            set: { on in Task { await store.run(ShareLogic.include(part, on), on: share) } }))
                            .disabled(store.busy)
                            .accessibilityIdentifier("share.include.\(part.rawValue)")
                    }
                }
            }
            Card { ShareLists() }
        }
    }
}

/// 链接打开着时：地址、「分享…」（系统分享面板）、「复制链接」、「打开看看」（系统浏览器）、「换一个新链接」。
private struct ShareLinkBox: View {
    let share: ShareSettings
    @Environment(BookStore.self) private var bookStore
    @Environment(\.openURL) private var openURL
    @State private var copied = false

    var body: some View {
        let s = Copy.book.share.self
        let store = bookStore.share
        VStack(alignment: .leading, spacing: 12) {
            if let url = ShareLogic.url(share) { address(url) }
            VStack(alignment: .leading, spacing: 4) {
                TPDivider().padding(.bottom, 8)
                BusyButton(title: s.rotate, busy: store.pending == ShareLogic.rotate) {
                    Task { await store.run(ShareLogic.rotate, on: share) }
                }
                .disabled(store.busy)
                .accessibilityIdentifier("share.rotate")
                Text(s.rotateHint).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
        }
        .onChange(of: share.url) { copied = false }
    }

    @ViewBuilder private func address(_ url: URL) -> some View {
        let s = Copy.book.share.self
        let u = Copy.ui.shareLink.self
        VStack(alignment: .leading, spacing: 6) {
            Text(s.link).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
            Text(url.absoluteString)
                .tpFont(.emphasis).foregroundStyle(.tp(.ink))
                .lineLimit(1).truncationMode(.tail)
                .textSelection(.enabled)
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                }
                .accessibilityLabel(s.link)
                .accessibilityValue(url.absoluteString)
                .accessibilityIdentifier("share.url")
        }
        AdaptiveStack(spacing: 8) {
            // 自己给预览：不让分享面板拿着链接去读那一页。
            ShareLink(item: url, subject: Text(s.title), preview: SharePreview(s.title)) { Text(u.share) }
                .buttonStyle(.tp(.primary))
                .accessibilityIdentifier("share.send")
            Button(u.copy) { copy(url) }
                .buttonStyle(.tp(.secondary))
                .accessibilityIdentifier("share.copy")
        }
        if copied {
            Text(u.copied).tpFont(.secondary).foregroundStyle(.tp(.ink3)).accessibilityIdentifier("share.copied")
        }
        Button { openURL(url) } label: {
            Text(s.open).tpFont(.body).foregroundStyle(.tp(.accent))
                .frame(minHeight: TPSpace.target)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(.isLink)
        .accessibilityIdentifier("share.open")
    }

    /// 只放在这台手机的剪贴板上（不经过通用剪贴板传到别的设备），和邀请链接一样。
    private func copy(_ url: URL) {
        UIPasteboard.general.setItems([[UIPasteboard.typeAutomatic: url]], options: [.localOnly: true])
        copied = true
        UIAccessibility.post(notification: .announcement, argument: Copy.ui.shareLink.copied)
    }
}

/// 显示哪一版、到哪天为止。
private struct ShareOptions: View {
    let share: ShareSettings
    let book: Book
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    /// 选了还没存的日期。选好再点「保存」：日历上每点一下就发的话，路过一个过去的日期旧链接就当场作废了。
    @State private var date = ""
    @State private var held = HeldEdit<ShareSettings>()

    var body: some View {
        let s = Copy.book.share.self
        let store = bookStore.share
        let saved = share.expiresOn ?? ""
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                Text(s.mode).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                FlowRow(spacing: 8) {
                    chip(.live, s.modeLive, allowed: true)
                    chip(.final, s.modeFinal, allowed: book.baseline != nil)
                }
                if share.mode.isKnown {
                    Text(share.mode == .live ? s.modeLiveHint : s.modeFinalHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                if book.baseline == nil {
                    Text(s.modeFinalNone).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
            VStack(alignment: .leading, spacing: 6) {
                OptionalDateField(label: s.expires, date: $date, fallback: suggested, identifier: "share.expires")
                    .disabled(store.busy)
                Text(s.expiresHint).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
            if date != saved {
                BusyButton(title: Copy.common.save, busy: store.pending == ShareLogic.expires(date)) {
                    Task { await store.run(ShareLogic.expires(date), on: held.target(server: saved, source: share)) }
                }
                .disabled(store.busy)
                .accessibilityIdentifier("share.expires.save")
            } else if share.expiresOn != nil || share.expiresAt != nil {
                BusyButton(title: s.expiresClear, busy: store.pending == ShareLogic.expires(nil)) {
                    Task { await store.run(ShareLogic.expires(nil), on: share) }
                }
                .disabled(store.busy)
                .accessibilityIdentifier("share.expires.clear.button")
            }
        }
        // 服务端的日期变了就换上；选了还没存的不动，保存时带选的时候看着的那一版。
        .onChange(of: share.expiresOn, initial: true) { _, new in
            date = held.sync(date, server: new ?? "", source: share)
        }
    }

    /// 点「选日期」先填的一天：旅行最后一天，已经过了就是今天。
    private var suggested: String {
        max(book.endDate, DateText.today(in: book.timezone, now: env.clock.now()))
    }

    private func chip(_ mode: ShareSettings.ModePayload, _ title: String, allowed: Bool) -> some View {
        let store = bookStore.share
        return ChoiceChip(title: title, selected: share.mode == mode, weight: .regular, radio: true) {
            guard share.mode != mode else { return }
            Task { await store.run(ShareLogic.mode(mode), on: share) }
        }
        .disabled(store.busy || !allowed)
        .opacity(allowed ? 1 : 0.5)
        .accessibilityIdentifier("share.mode.\(mode.rawValue)")
    }
}

/// 一直包含的，永远不会出现的。
private struct ShareLists: View {
    var body: some View {
        let s = Copy.book.share.self
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 0) {
                Text(s.always).tpFont(.body, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(s.alwaysList).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            VStack(alignment: .leading, spacing: 0) {
                Text(s.never).tpFont(.body, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                ForEach(ShareLogic.neverList, id: \.self) { line in
                    HStack(alignment: .firstTextBaseline, spacing: 0) {
                        Text("•").tpFont(.secondary).frame(width: 20).accessibilityHidden(true)
                        Text(line).tpFont(.secondary)
                    }
                    .foregroundStyle(.tp(.ink2))
                }
            }
        }
    }
}
