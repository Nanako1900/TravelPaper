import SwiftUI

/// 刚退出一本书时（网页 pages/home/LeftMarks）：我标了已转、对方还没确认的，每一笔能「撤回」
/// （openapi cancelTransfer：付款人退出后仍可以按标识和版本撤回自己的标记）。这本书别的回答都是 404，
/// 所以这里的 404 是已经处理过了（对方确认了或者已经撤回），照实说，不当成出错。
struct LeftMarksSection: View {
    let left: LeftBook
    let reloadBooks: () async -> Void
    @Environment(AppEnvironment.self) private var env
    @State private var outcome: [String: Outcome] = [:]
    @State private var pending: String?

    enum Outcome { case withdrawn, gone }

    var body: some View {
        let t = Copy.peopleMore.leftBook.self
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: t.heading(left.title))
            Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            Card.list {
                ForEach(Array(left.marks.enumerated()), id: \.offset) { i, mark in
                    row(mark)
                    if i < left.marks.count - 1 { TPDivider() }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home.leftMarks")
    }

    private func row(_ x: LedgerTransfer) -> some View {
        let t = Copy.peopleMore.leftBook.self
        let to = left.names[x.to] ?? t.someone
        let done = x.id.flatMap { outcome[$0] }
        return VStack(alignment: .leading, spacing: 8) {
            AdaptiveStack {
                HStack(spacing: 4) {
                    Text(t.line(to)).tpFont(.body)
                    MoneyText(value: x.amount, book: left.money)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if done == .withdrawn {
                    StatusTag(text: t.withdrawn, tone: .done)
                } else if done == nil {
                    StatusTag(text: t.waiting, tone: .attention)
                }
            }
            if done == .gone { Text(t.gone).tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
            if done == nil {
                BusyButton(title: t.withdraw, busy: pending == x.id) { withdraw(x) }
                    .disabled(pending != nil)
                    .accessibilityLabel(t.withdrawFor(to))
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, 16)
    }

    private func withdraw(_ x: LedgerTransfer) {
        guard let id = x.id, let api = env.api else { return }
        pending = id
        let bookID = left.bookID, ifMatch = APIClient.ifMatch(x.version ?? 0)
        Task {
            defer { pending = nil }
            do {
                _ = try await api.call {
                    try await $0.cancelTransfer(path: .init(bookId: bookID, transferId: id),
                                                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch))
                        .noContent
                }
                outcome[id] = .withdrawn
                env.toasts.show(Copy.peopleMore.leftBook.withdrawnToast)
            } catch {
                if error.asAPIError.code == .notFound {
                    outcome[id] = .gone
                    await reloadBooks()
                } else {
                    env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
                }
            }
        }
    }
}

/// 最近删除（网页 pages/home/DeletedBooks）：7 天内删掉的书，每本能「恢复」（DELETE /deletion，不带 If-Match）。
struct DeletedBooksSection: View {
    let books: [BookListEntry]
    let reloadBooks: () async -> Void
    @Environment(AppEnvironment.self) private var env
    @State private var restoring: String?

    var body: some View {
        let t = Copy.home.deleted.self
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: t.heading)
            Card.list {
                ForEach(Array(books.enumerated()), id: \.element.id) { i, book in
                    AdaptiveStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(book.title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                            Text(t.until(until(book))).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        BusyButton(title: t.restore, busy: restoring == book.id) { restore(book) }
                            .disabled(restoring != nil)
                            .accessibilityLabel(t.restoreFor(book.title))
                            .accessibilityIdentifier("home.restore.\(book.title)")
                    }
                    .padding(.vertical, 12)
                    .padding(.horizontal, 16)
                    if i < books.count - 1 { TPDivider() }
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("home.deleted")
    }

    private func until(_ book: BookListEntry) -> String {
        guard let at = book.deletedAt else { return "" }
        return DateText.monthDay(DateText.addDays(DateText.date(of: at, timeZone: book.timezone), 7))
    }

    private func restore(_ book: BookListEntry) {
        guard let api = env.api else { return }
        restoring = book.id
        Task {
            defer { restoring = nil }
            do {
                _ = try await SettingsAPI.cancelDeletion(bookID: book.id, ifMatch: nil, api: api)
                Haptics.success()
                env.toasts.show(Copy.home.deleted.restored)
                await reloadBooks()
            } catch {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
        }
    }
}
