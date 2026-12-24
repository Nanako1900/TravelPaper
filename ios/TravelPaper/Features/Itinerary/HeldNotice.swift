import SwiftUI

/// 行程还是空的，但 AI 填好的内容在等确认（iOS 03 第二部分 D）：在行程页直接说，点进去是动态里「等确认」那一块。
/// 只有让 AI 改的那个人能确认，别人看到的是在等谁。点的时候先重新读一遍：这期间已经处理掉的，说一句并重读行程，
/// 不把人带到一个没有东西可确认的页面。
struct HeldNotice: View {
    let overview: BookOverview
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var checking = false

    /// 整趟旅行一项日程都没有。
    static func isEmpty(_ overview: BookOverview) -> Bool { overview.days.allSatisfy { $0.itemCount == 0 } }

    enum Words: Equatable { case mine, theirs(String) }

    /// 说什么：有我能确认的就说我的；都是别人的，说在等谁。没有等确认的是 nil。
    static func words(_ held: [ChangeSetEntry], me: String, members: [Member]) -> Words? {
        if held.contains(where: { $0.actor.memberId == me }) { return .mine }
        var names: [String] = []
        for cs in held {
            let name = LedgerLogic.nameOf(cs.actor.memberId, me: me, members: members)
            if !names.contains(name) { names.append(name) }
        }
        return names.isEmpty ? nil : .theirs(names.joined(separator: Copy.activity.phrase.fieldSeparator))
    }

    var body: some View {
        let t = Copy.ios.held.self
        if !overview.book.archived, Self.isEmpty(overview),
           let words = Self.words(bookStore.activity.heldItems, me: overview.book.me, members: bookStore.ledger.named(overview.members)) {
            VStack(alignment: .leading, spacing: 8) {
                switch words {
                case .mine: Text(t.mine).tpFont(.control)
                case .theirs(let name): Text(t.theirs(name)).tpFont(.control)
                }
                Button { Task { await open() } } label: {
                    HStack(spacing: 6) {
                        if checking { ProgressView() }
                        Text(words == .mine ? t.review : t.look)
                    }
                }
                .buttonStyle(.tp(.secondary))
                .disabled(checking)
                .accessibilityIdentifier("itinerary.held.open")
            }
            .foregroundStyle(.tp(.attention))
            .padding(TPSpace.card)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionSoft), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 16)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("itinerary.held")
        }
    }

    private func open() async {
        checking = true
        defer { checking = false }
        if await bookStore.stillHeld(env: env) { router.follow(.activity(held: true)) }
    }
}

extension BookStore {
    /// 点「去确认」时现在还有没有等确认的。没读到（没网）说原因；已经处理掉了就说一句，并把书里的重新读一遍。
    func stillHeld(env: AppEnvironment) async -> Bool {
        let held = activity.held
        await held.load()
        if let error = held.error {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            return false
        }
        guard activity.heldItems.isEmpty else { return true }
        env.toasts.show(Copy.ios.held.gone)
        await refreshAfterChange()
        return false
    }
}
