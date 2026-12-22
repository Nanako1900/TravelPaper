import SwiftUI

/// 设置页上打开的面板：改名字、移出、退出、删除这本书。
enum SettingsSheet: Identifiable {
    case rename(Member)
    case remove(Member)
    case leave(Member)
    case delete(alone: Bool)

    var id: String {
        switch self {
        case .rename(let m): "rename-\(m.id)"
        case .remove(let m): "remove-\(m.id)"
        case .leave(let m): "leave-\(m.id)"
        case .delete: "delete"
        }
    }
}

struct SettingsSheetView: View {
    let sheet: SettingsSheet
    let close: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        switch sheet {
        case .rename(let m): RenameSheet(member: m, close: close)
        case .remove(let m): removeSheet(m)
        case .leave(let m): LeaveSheet(member: m, close: close)
        case .delete(let alone): deleteSheet(alone: alone)
        }
    }

    /// 移出：没认领的名字直接移出（能撤回）；认领过的发起申请，等另一位同行人同意。
    private func removeSheet(_ m: Member) -> some View {
        let t = Copy.settings.members.self
        let p = Copy.peopleMore.members.self
        let store = bookStore.settings
        return ConfirmSheet(title: t.removeTitle(m.name), body: m.claimed ? t.removeBody : p.removeUnclaimedBody,
                            confirm: m.claimed ? t.removeConfirm : p.removeUnclaimedConfirm, busy: store.busy,
                            close: close) {
            Task {
                let done = m.claimed ? t.removeRequested : p.removedUnclaimed(m.name)
                await store.run(.requestRemoval(m), key: "member:\(m.id)", done: done, undoable: !m.claimed)
                close()
            }
        }
    }

    /// 删除这本书？只有我一个登录过的人时马上删掉，回到我的旅书。
    private func deleteSheet(alone: Bool) -> some View {
        let t = Copy.settings.deletion.self
        let store = bookStore.settings
        let book = bookStore.book
        return ConfirmSheet(title: t.confirmTitle(book?.title ?? ""), body: alone ? t.bodyAlone : t.body,
                            confirm: alone ? t.confirmAlone : t.confirm, busy: store.busy, close: close) {
            guard let book else { return }
            Task {
                let sent = await store.run(.requestDeletion(book), key: "deletion", done: alone ? t.deleted : t.requested)
                close()
                if case .book(let after) = sent, SettingsLogic.deletedNow(after) { router.bookGone() }
            }
        }
    }
}

/// 一问一答的面板（网页 ConfirmSheet）：标题、说明、补充的几句，「取消」和确认。
struct ConfirmSheet<Extra: View>: View {
    let title: String
    let message: String
    let confirm: String
    let busy: Bool
    let close: () -> Void
    let onConfirm: () -> Void
    @ViewBuilder var extra: Extra

    init(title: String, body: String, confirm: String, busy: Bool, close: @escaping () -> Void,
         onConfirm: @escaping () -> Void, @ViewBuilder extra: () -> Extra = { EmptyView() }) {
        self.title = title
        self.message = body
        self.confirm = confirm
        self.busy = busy
        self.close = close
        self.onConfirm = onConfirm
        self.extra = extra()
    }

    var body: some View {
        SheetContainer(title: title) {
            Text(message).tpFont(.body).foregroundStyle(.tp(.ink2)).fixedSize(horizontal: false, vertical: true)
            extra
        } footer: {
            EditorFooter(error: nil) {
                HStack(spacing: 8) {
                    Button(Copy.common.cancel, action: close)
                        .buttonStyle(.tp(.secondary, fullWidth: true))
                        .accessibilityIdentifier("settings.confirm.cancel")
                    Button(action: onConfirm) {
                        HStack(spacing: 6) {
                            if busy { ProgressView().tint(.tp(.white)) }
                            Text(confirm)
                        }
                    }
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .disabled(busy)
                    .accessibilityIdentifier("settings.confirm.ok")
                }
            }
        }
        .presentationDetents([.medium, .large])
        .interactiveDismissDisabled(busy)
    }
}

/// 改名字：一个输入框（名字 1–20 个字）。能撤回；冲突时收起，说明画在那一行上。
private struct RenameSheet: View {
    let member: Member
    let close: () -> Void
    @Environment(BookStore.self) private var bookStore
    @State private var name = ""
    @State private var error: String?

    var body: some View {
        let t = Copy.settings.members.self
        let store = bookStore.settings
        SheetContainer(title: t.renameTitle) {
            TPField(label: t.nameLabel, error: error) {
                TextField("", text: $name)
                    .submitLabel(.done)
                    .onSubmit(save)
                    .accessibilityIdentifier("settings.renameField")
            }
        } footer: {
            EditorFooter(error: nil) {
                Button(action: save) {
                    HStack(spacing: 6) {
                        if store.busy { ProgressView().tint(.tp(.white)) }
                        Text(Copy.common.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(store.busy)
                .accessibilityIdentifier("settings.renameSave")
            }
        }
        .presentationDetents([.height(260), .large])
        .interactiveDismissDisabled(store.busy)
        .onAppear { name = member.name }
    }

    private func save() {
        error = SettingsLogic.nameError(name)
        guard error == nil else { return Haptics.warning() }
        let key = "member:\(member.id)"
        Task {
            let store = bookStore.settings
            let sent = await store.run(.renameMember(member, name: name), key: key,
                                       done: Copy.settings.members.renamed, undoable: true)
            if sent != nil || store.conflict?.key == key { close() }
        }
    }
}

/// 退出这本书？（网页 LeaveSheet）：没结清的账提醒（不阻止）、最后一个登录过的人退出会删掉这本书、
/// 手机里还没同步的账、我标了对方还没确认的已转（退出后在我的旅书里还能撤回）。
private struct LeaveSheet: View {
    let member: Member
    let close: () -> Void
    @Environment(BookStore.self) private var bookStore
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.settings.members.self
        let p = Copy.peopleMore.members.self
        let book = bookStore.book
        let last = book.map { SettingsLogic.lastClaimed(LedgerLogic.activeInOrder(bookStore.members), me: $0.me) } ?? false
        let marks = last ? [] : SettingsLogic.myOpenMarks(bookStore.ledger.settlement.value, me: book?.me ?? "")
        let unsent = env.outbox.mine(in: bookStore.bookID).count
        ConfirmSheet(title: t.leaveTitle, body: last ? p.leaveLastBody : t.leaveBody, confirm: t.leaveConfirm,
                     busy: bookStore.settings.busy, close: close) {
            leave(last: last, marks: marks)
        } extra: {
            UnsettledNote()
            if unsent > 0 { note(p.leaveUnsent(unsent)) }
            if !marks.isEmpty { note(p.leaveOpenMarks(marks.count)) }
        }
        .task {
            async let b: Void = bookStore.ledger.balances.load()
            async let s: Void = bookStore.ledger.settlement.load()
            _ = await (b, s)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("settings.leaveSheet")
    }

    private func note(_ text: String) -> some View {
        Text(text).tpFont(.secondary).foregroundStyle(.tp(.attention))
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionSoft), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
    }

    private func leave(last: Bool, marks: [LedgerTransfer]) {
        guard let book = bookStore.book, let money = bookStore.moneyBook else { return }
        let p = Copy.peopleMore.members.self
        let names = Dictionary(bookStore.ledger.named(bookStore.members).map { ($0.id, $0.name) }) { a, _ in a }
        Task {
            let sent = await bookStore.settings.run(.leave(member), key: "member:\(member.id)",
                                                    done: last ? p.leftDeletedToast : Copy.settings.members.leftToast)
            guard sent != nil else { return }
            close()
            let left = marks.isEmpty ? nil
                : LeftBook(bookID: book.id, title: book.title, money: money, names: names, marks: marks)
            router.left(book: book.id, marks: left)
        }
    }
}

/// 退出前：我的余额不是零时说一句（只提醒，不阻止，产品设计 §4.1）。
private struct UnsettledNote: View {
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let ledger = bookStore.ledger
        if let summary = ledger.balances.value, let money = bookStore.moneyBook {
            let net = summary.myNet.value
            if net.amount != 0, !summary.settled {
                let s = Copy.ledger.summary.self
                let sentence = net.amount > 0 ? s.othersOweMe(MoneyFormat.format(net, book: money))
                    : s.iOwe(MoneyFormat.format(MoneyValue(amount: -net.amount, currency: net.currency), book: money))
                Text(Copy.settings.members.leaveUnsettled(sentence)).tpFont(.secondary).foregroundStyle(.tp(.attention))
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.tp(.attentionSoft),
                                in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            }
        } else if ledger.balances.error == nil {
            SkeletonBlock(width: 192, height: 20)
        }
    }
}
