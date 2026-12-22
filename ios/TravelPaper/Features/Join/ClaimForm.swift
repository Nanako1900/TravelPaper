import SwiftUI

/// 你是哪一位？（网页 ClaimForm）：挑一个还没人认领的名字，或者用账号的名字加入。挑的名字刚被别人认领了，
/// 说一句、重新读名单（`onTaken`）。
struct ClaimForm: View {
    let store: InviteStore
    let cover: InviteCover
    let me: String
    let onTaken: () -> Void
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env
    /// 选了谁：一个名字的标识，或者 `newChoice`（用账号的名字）。
    @State private var pick: String?
    @State private var failure: String?

    static let newChoice = "new"

    var body: some View {
        let t = Copy.join.claim.self
        let picked = cover.unclaimed.first { $0.id == pick }
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                BackLink { router.openInvite(store.token, step: .cover) }
                    .accessibilityIdentifier("claim.back")
                Text(t.loggedInAs(me)).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                VStack(alignment: .leading, spacing: 8) {
                    Text(cover.title).tpFont(.label).foregroundStyle(.tp(.ink3))
                    Text(t.title).tpFont(.title, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                    Text(t.lead).tpFont(.body).foregroundStyle(.tp(.ink2)).fixedSize(horizontal: false, vertical: true)
                }
                VStack(alignment: .leading, spacing: 16) {
                    choices
                    Text(InviteCopy.hint(picked: picked, asNew: pick == Self.newChoice, me: me))
                        .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                        .accessibilityIdentifier("claim.hint")
                    if let failure {
                        Text(failure).tpFont(.secondary).foregroundStyle(.tp(.payable))
                            .accessibilityIdentifier("claim.failure")
                    }
                    Button { submit(picked) } label: {
                        HStack(spacing: 6) {
                            if store.accepting { ProgressView().tint(.tp(.white)) }
                            Text(InviteCopy.enter(picked: picked, me: me, busy: store.accepting))
                        }
                    }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .disabled(pick == nil || store.accepting)
                    .accessibilityIdentifier("claim.submit")
                }
                Text(t.footer).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 16)
            .padding(.bottom, 40)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .background(Color.tp(.ground))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("claim.page")
        .onChange(of: failure) { _, new in
            if let new { UIAccessibility.post(notification: .announcement, argument: new) }
        }
    }

    /// 每个还没人认领的名字一张卡片，最后是「都不是，用账号的名字加入」。
    private var choices: some View {
        let t = Copy.join.claim.self
        return VStack(spacing: 8) {
            ForEach(cover.unclaimed, id: \.id) { m in
                ClaimChoice(selected: pick == m.id, name: m.name, meta: t.unclaimedMeta,
                            avatar: (m.name, m.color)) { choose(m.id) }
                    .accessibilityIdentifier("claim.pick.\(m.name)")
            }
            ClaimChoice(selected: pick == Self.newChoice, name: t.asNew(me), meta: t.asNewMeta,
                        avatar: nil) { choose(Self.newChoice) }
                .accessibilityIdentifier("claim.pick.new")
        }
    }

    private func choose(_ id: String) {
        pick = id
        UIAccessibility.post(notification: .announcement,
                             argument: InviteCopy.hint(picked: cover.unclaimed.first { $0.id == id },
                                                       asNew: id == Self.newChoice, me: me))
    }

    private func submit(_ picked: UnclaimedMember?) {
        guard pick != nil else { return }
        failure = nil
        Task {
            switch await store.accept(picked) {
            case .joined(let bookID): router.joined(book: bookID)
            case .taken:
                failure = Copy.join.claim.taken
                pick = nil
                onTaken()
            case .failed(let error):
                failure = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
        }
    }
}

/// 一个选项画成卡片（网页 Choice）：左边单选的圆（状态不只靠颜色），头像或「+」，名字和一句说明。
private struct ClaimChoice: View {
    let selected: Bool
    let name: String
    let meta: String
    let avatar: (name: String, color: Int)?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 12) {
                ZStack {
                    Circle().strokeBorder(Color.tp(selected ? .accent : .ink3), lineWidth: selected ? 6 : 1.5)
                }
                .frame(width: 20, height: 20)
                if let avatar {
                    MemberAvatar(name: avatar.name, color: avatar.color, claimed: false, ring: .surface)
                } else {
                    Text("+").tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        .frame(width: 30, height: 30)
                        .background(Circle().fill(Color.tp(.divider)))
                        .accessibilityHidden(true)
                }
                VStack(alignment: .leading, spacing: 0) {
                    Text(name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink)).multilineTextAlignment(.leading)
                    Text(meta).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                Spacer(minLength: 0)
            }
            .padding(12)
            .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
            .background(Color.tp(selected ? .accentSoft : .surface),
                        in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                    .strokeBorder(Color.tp(selected ? .accent : .lineStrong), lineWidth: 1)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
    }
}
