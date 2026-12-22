import Foundation
import Observation

/// 手记（网页 api/journal.ts、pages/book/JournalPage，产品设计 §7.4）：每个人给每一天写几句，只能写自己的。
/// 一本书一个，挂在 `BookStore.journal` 上：阅读页和手记页共用 `day(date)`，写完它就是新的。
///
/// 写只写本人的那一条（`PUT`，请求体只有 `body_md`）：已经有时带看到的版本（If-Match），还没有时不带；空着保存就是删掉。
/// 没保存的草稿按天留在内存里（`EditorDrafts`）：换一天、离开这本书再回来还在（「有改动，还没保存」），不会被后台重读冲掉。
@MainActor
@Observable
final class JournalStore {
    /// 我正在写的：框里的字，和开始写时看到的那一条（还没写过时 nil）。
    struct Draft: Equatable {
        var text: String
        var base: Journal?
    }

    enum Outcome: Equatable { case done, conflict, failed, busy }

    let bookID: String
    private(set) var drafts: [String: Draft] {
        get { env.drafts.journals[mineHere] ?? [:] }
        set { env.drafts.journals[mineHere] = newValue.isEmpty ? nil : newValue }
    }
    /// 服务端现在的我的那一条（别处刚改过：另一台设备，或者我的 AI）。
    private(set) var conflicts: [String: Journal] = [:]
    /// 正在保存哪一天。
    private(set) var saving: String?

    /// 撤回之后书里读过的都重新读（`BookStore.refreshAfterChange`）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    /// 自己写完之后书的概览重新读（离定稿改了几处）。
    @ObservationIgnored var overviewChanged: (@MainActor () async -> Void)?
    @ObservationIgnored private let mineHere: EditorDrafts.Book
    @ObservationIgnored private var days: [String: Resource<DayJournal>] = [:]
    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        mineHere = .init(owner: env.session.account?.id ?? "", id: bookID)
    }

    /// 某一天所有人的手记（`GET /books/{id}/journal/{date}`），存手机。同一天只建一个。
    func day(_ date: String) -> Resource<DayJournal> {
        if let r = days[date] { return r }
        let api = env.api, bookID = bookID
        let r = Resource(key: .journal(bookID, date), cache: env.cache) { () async throws(APIError) -> DayJournal in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listJournals(path: .init(bookId: bookID, date: date)).ok.body.json }
        }
        days[date] = r
        return r
    }

    /// 读过的每一天重新读（撤回、恢复之后）。
    func reloadLoaded() async {
        let loaded = days.values.filter { $0.value != nil }
        await withTaskGroup(of: Void.self) { group in
            for day in loaded { group.addTask { await day.load() } }
        }
    }

    // MARK: - 草稿

    func mine(_ date: String, me: String) -> Journal? { day(date).value?.entries.first { $0.memberId == me } }

    /// 框里的字：草稿，或者存着的。
    func text(_ date: String, me: String) -> String { drafts[date]?.text ?? mine(date, me: me)?.bodyMd ?? "" }

    func edit(_ date: String, text: String, me: String) {
        let base = drafts[date].map(\.base) ?? mine(date, me: me)
        // 改回了原样：没有草稿了（冲突没解决时留着，要人选；正在存别的字时也留着，存完框里还是现在的字）。
        if conflicts[date] == nil, saving != date, text == base?.bodyMd ?? "" {
            drafts[date] = nil
        } else {
            drafts[date] = Draft(text: text, base: base)
        }
    }

    func isDirty(_ date: String) -> Bool { drafts[date] != nil }

    /// 数的是存下来的样子（表格的分隔行换回连字符，会长一点）。
    static func tooLong(_ text: String) -> Bool {
        Markdown.repairTableRules(text).unicodeScalars.count > PageForm.markdownMax
    }

    // MARK: - 写

    /// 保存这一天我的手记。只有空白就是删掉。
    @discardableResult
    func save(_ date: String, me: String) async -> Outcome {
        guard saving == nil, let draft = drafts[date] else { return .busy }
        guard let api = env.api else { return fail(.network) }
        conflicts[date] = nil
        saving = date
        defer { saving = nil }
        let bookID = bookID
        let text = draft.text
        let body = text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : Markdown.repairTableRules(text)
        let ifMatch = draft.base.map { APIClient.ifMatch($0.version) }
        do {
            let raw = JSONValue.data(["body_md": body.map(JSONValue.string) ?? .null])
            let (saved, changeSet) = try await BookPagesStore.replacing("writeJournal", raw) {
                () async throws(APIError) -> (DayJournal, String?) in
                try await api.call {
                    let ok = try await $0.writeJournal(
                        path: .init(bookId: bookID, date: date),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch),
                        body: .json(.init())).ok
                    return (try ok.body.json, ok.headers.xChangeSet)
                }
            }
            day(date).set(saved)
            finish(date, sent: text, base: body == nil ? nil : saved.entries.first { $0.memberId == me })
            Haptics.success()
            env.toasts.show(body == nil ? Copy.book.journal.toastRemoved : Copy.book.journal.toastSaved,
                            undo: ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in
                await self?.refresh?()
            })
            if let overviewChanged { Task { await overviewChanged() } }
            return .done
        } catch {
            guard error.isConflict, let theirs = error.current(as: Journal.self) else {
                // 我改的那一条在别处被删掉了（带着版本去改一条没有的是 404）：草稿改成「还没写过」，再点「保存」就能存上。
                if error.code == .notFound, draft.base != nil {
                    await day(date).load()
                    if day(date).value != nil, mine(date, me: me) == nil { drafts[date]?.base = nil }
                }
                return fail(error)
            }
            if theirs.bodyMd == body {
                // 上一次其实存上了，只是没收到回答：现在的就是我写的，不用问人。
                put(theirs)
                finish(date, sent: text, base: theirs)
                env.toasts.show(Copy.book.journal.toastSaved)
                return .done
            }
            conflicts[date] = theirs
            return .conflict
        }
    }

    /// 用对方的：框里换成服务端现在的那一条。
    func useTheirs(_ date: String) {
        guard let theirs = conflicts[date] else { return }
        put(theirs)
        conflicts[date] = nil
        drafts[date] = nil
    }

    /// 还是用我的：带对方的版本再存一次框里的字。
    @discardableResult
    func useMine(_ date: String, me: String) async -> Outcome {
        guard let theirs = conflicts[date], let draft = drafts[date], saving == nil else { return .busy }
        drafts[date] = Draft(text: draft.text, base: theirs)
        let outcome = await save(date, me: me)
        // 没发成：冲突留着，还能再选。对方的那一条也被删掉了就不用选了，再点「保存」是第一次写。
        if outcome == .failed, drafts[date]?.base != nil { conflicts[date] = theirs }
        return outcome
    }

    /// 存好了：草稿没有了；保存的途中又接着写了的留着，下一次带新的版本。
    private func finish(_ date: String, sent: String, base: Journal?) {
        if let now = drafts[date], now.text != sent {
            drafts[date] = Draft(text: now.text, base: base)
        } else {
            drafts[date] = nil
        }
    }

    private func put(_ entry: Journal) {
        guard var value = day(entry.date).value else { return }
        if let i = value.entries.firstIndex(where: { $0.memberId == entry.memberId }) {
            value.entries[i] = entry
        } else {
            value.entries.append(entry)
        }
        day(entry.date).set(value)
    }

    private func fail(_ error: APIError) -> Outcome {
        env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        return .failed
    }
}
