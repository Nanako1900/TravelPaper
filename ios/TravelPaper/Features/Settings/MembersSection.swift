import SwiftUI

/// 同行人（网页 MembersSection，产品设计 §4.1、§4.2）：在书的人按加入次序，改名、退出（我）、移出（别人：
/// 没认领的直接移出，认领过的要另一个人同意）、等同意的申请（同意、撤销）、加一个名字、已经不在书里的。
struct SettingsMembersSection: View {
    let book: Book
    let members: [Member]
    @Binding var sheet: SettingsSheet?

    var body: some View {
        let t = Copy.settings.members.self
        let active = LedgerLogic.activeInOrder(members)
        let gone = members.filter { $0.status != .active }
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            Text(t.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3)).fixedSize(horizontal: false, vertical: true)
            Card.list {
                ForEach(Array(active.enumerated()), id: \.element.id) { i, m in
                    MemberRow(book: book, members: members, member: m,
                              canRemove: SettingsLogic.removable(active, m), sheet: $sheet)
                    if i < active.count - 1 { TPDivider() }
                }
            }
            if !book.archived {
                if SettingsLogic.showsOnlyTwo(active, me: book.me) {
                    Text(t.onlyTwo).tpFont(.label).foregroundStyle(.tp(.ink3)).fixedSize(horizontal: false, vertical: true)
                }
                AddMember()
            }
            if !gone.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text(t.gone).tpFont(.secondary, .semibold).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
                    ForEach(gone, id: \.id) { m in
                        Text("\(m.name) · \(m.status == .left ? t.left : t.removed)")
                            .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
    }
}

private struct MemberRow: View {
    let book: Book
    let members: [Member]
    let member: Member
    let canRemove: Bool
    @Binding var sheet: SettingsSheet?
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.settings.members.self
        let me = member.id == book.me
        let store = bookStore.settings
        let key = "member:\(member.id)"
        VStack(alignment: .leading, spacing: 8) {
            AdaptiveStack {
                HStack(spacing: 12) {
                    MemberAvatar(name: member.name, color: member.color, claimed: member.claimed)
                    FlowRow(spacing: 6, lineSpacing: 4, centered: true) {
                        Text(member.name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        if me { StatusTag(text: t.you, tone: .accent) }
                        if !member.claimed { StatusTag(text: t.unclaimed, tone: .neutral) }
                        if member.pendingRemoval != nil { StatusTag(text: t.pendingTag, tone: .attention) }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityElement(children: .combine)
                if !book.archived { actions(me: me) }
            }
            if let text = SettingsLogic.pendingText(member, me: book.me, members: members) {
                pendingBox(text, me: me, busy: store.pendingKey == key)
            }
            if let c = store.conflict, c.key == key {
                SettingsConflictNotice(conflict: c, book: book, members: members)
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("settings.member.\(member.name)")
    }

    private func actions(me: Bool) -> some View {
        let t = Copy.settings.members.self
        return HStack(spacing: 4) {
            Button(t.rename) { sheet = .rename(member) }
                .buttonStyle(.tp(.link)).padding(.horizontal, 8)
                .accessibilityLabel(t.renameFor(member.name))
                .accessibilityIdentifier("settings.rename.\(member.name)")
            if me {
                Button(t.leave) { sheet = .leave(member) }
                    .buttonStyle(.tp(.link)).padding(.horizontal, 8)
                    .accessibilityIdentifier("settings.leave")
            } else if member.pendingRemoval == nil {
                Button(t.remove) { sheet = .remove(member) }
                    .buttonStyle(.tp(.link)).padding(.horizontal, 8)
                    .disabled(!canRemove)
                    .accessibilityLabel(t.removeFor(member.name))
                    .accessibilityHint(canRemove ? "" : t.onlyTwo)
                    .accessibilityIdentifier("settings.remove.\(member.name)")
            }
        }
        .fixedSize()
    }

    private func pendingBox(_ text: String, me: Bool, busy: Bool) -> some View {
        let t = Copy.settings.members.self
        let store = bookStore.settings
        let mine = member.pendingRemoval?.requestedByMemberId == book.me
        let key = "member:\(member.id)"
        return VStack(alignment: .leading, spacing: 8) {
            Text(text).tpFont(.secondary).foregroundStyle(.tp(.attention))
            if !book.archived {
                if !mine && !me {
                    BusyButton(title: t.approve, kind: .accent, busy: busy) {
                        Task { await store.run(.approveRemoval(member), key: key, done: t.approved) }
                    }
                    .accessibilityIdentifier("settings.approveRemoval.\(member.name)")
                } else if mine {
                    BusyButton(title: t.cancel, busy: busy) {
                        Task { await store.run(.cancelRemoval(member), key: key, done: t.cancelled) }
                    }
                    .accessibilityIdentifier("settings.cancelRemoval.\(member.name)")
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
    }
}

/// 加一个名字（还没登录的人也可以先写名字，账照样能算）。能撤回。
private struct AddMember: View {
    @Environment(BookStore.self) private var bookStore
    @State private var name = ""
    @State private var error: String?

    var body: some View {
        let t = Copy.settings.members.self
        VStack(alignment: .leading, spacing: 8) {
            TPField(label: t.addLabel, error: error, hint: t.addHint) {
                TextField("", text: $name)
                    .submitLabel(.done)
                    .onSubmit(add)
                    .accessibilityIdentifier("settings.addName")
            }
            BusyButton(title: t.add, busy: bookStore.settings.pendingKey == "add-member", action: add)
                .accessibilityIdentifier("settings.addMember")
        }
    }

    private func add() {
        error = SettingsLogic.nameError(name)
        guard error == nil else { return Haptics.warning() }
        Task {
            let sent = await bookStore.settings.run(.addMember(name: name), key: "add-member",
                                                    done: Copy.settings.members.added, undoable: true)
            if sent != nil { name = "" }
        }
    }
}

/// 邀请链接（网页 InviteSection）：开、关、换一个新的（PUT，不带版本）。打开着时链接、「分享…」（系统的分享面板）、
/// 「复制链接」，和「换一个新链接」。归档的书只看。
struct InviteSection: View {
    let book: Book
    @Environment(BookStore.self) private var bookStore
    @Environment(AppEnvironment.self) private var env
    @State private var copied = false

    var body: some View {
        let t = Copy.settings.invite.self
        let store = bookStore.settings
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            if let state = store.invite.value {
                Card {
                    VStack(alignment: .leading, spacing: 12) {
                        let on = SettingsLogic.inviteEnabled(state)
                        TPSwitch(title: t.`switch`, hint: on ? t.on : t.off, isOn: Binding(
                            get: { on }, set: { next in set(enabled: next) }))
                            .disabled(book.archived || store.pendingKey == "invite")
                            .accessibilityIdentifier("settings.invite.switch")
                        if let url = SettingsLogic.inviteURL(state, server: env.api?.serverURL) {
                            link(url)
                        }
                    }
                }
            } else if let error = store.invite.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.invite.load() } }
            } else {
                SkeletonBlock(height: 88)
            }
        }
        .padding(.horizontal, TPSpace.page)
    }

    private func link(_ url: URL) -> some View {
        let t = Copy.settings.invite.self
        let s = Copy.ui.shareLink.self
        return VStack(alignment: .leading, spacing: 12) {
            Text(url.absoluteString)
                .tpFont(.secondary).foregroundStyle(.tp(.ink))
                .lineLimit(1).truncationMode(.middle)
                .textSelection(.enabled)
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .background(Color.tp(.ground), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                }
                .accessibilityLabel(t.url)
                .accessibilityValue(url.absoluteString)
                .accessibilityIdentifier("settings.invite.url")
            FlowRow(spacing: 8) {
                ShareLink(item: url, subject: Text(t.heading)) { Text(s.share) }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityIdentifier("settings.invite.share")
                Button(copied ? s.copied : s.copy) {
                    UIPasteboard.general.setItems([[UIPasteboard.typeAutomatic: url]], options: [.localOnly: true])
                    copied = true
                    UIAccessibility.post(notification: .announcement, argument: s.copied)
                }
                .buttonStyle(.tp(.secondary))
                .accessibilityIdentifier("settings.invite.copy")
            }
            if !book.archived {
                AdaptiveStack {
                    BusyButton(title: t.rotate, busy: bookStore.settings.pendingKey == "invite") {
                        set(enabled: true, rotate: true)
                    }
                    .accessibilityIdentifier("settings.invite.rotate")
                    Text(t.rotateHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                .padding(.top, 8)
            }
        }
        .onChange(of: url) { copied = false }
    }

    private func set(enabled: Bool, rotate: Bool = false) {
        let t = Copy.settings.invite.self
        Task {
            await bookStore.settings.run(.invite(enabled: enabled, rotate: rotate), key: "invite",
                                         done: rotate ? t.rotated : enabled ? t.opened : t.closed)
        }
    }
}
