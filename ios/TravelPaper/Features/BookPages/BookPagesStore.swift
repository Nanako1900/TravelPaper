import Foundation
import Observation

/// 自由页面（网页 api/pages.ts、pages/book/usePageActions.ts，产品设计 §7.3）：列表和上面的写入。
/// 一本书一个，挂在 `BookStore.pages` 上：阅读页和「自由页面」共用 `list`，写完它就是新的；离开页面后「撤回」还能用。
///
/// 改、挪、删带人看到的版本（If-Match），加、挪带 Idempotency-Key，都带 X-TP-CSRF。成功后「… · 撤回」；
/// 版本冲突留在那一行上由人选；别的错误返回给页面说（面板底部，或者一句提示）。
@MainActor
@Observable
final class BookPagesStore {
    enum Write: Equatable {
        case create([String: JSONValue])
        case edit(Page, patch: [String: JSONValue])
        /// 挪到 `after` 那一页后面（nil：最前）。
        case move(Page, after: String?)
        case delete(Page)

        var page: Page? {
            switch self {
            case .create: nil
            case .edit(let p, _), .move(let p, _), .delete(let p): p
            }
        }

        /// 同一个写入，换成对方的版本。
        func on(_ theirs: Page) -> Write {
            switch self {
            case .create: self
            case .edit(_, let patch): .edit(theirs, patch: patch)
            case .move(_, let after): .move(theirs, after: after)
            case .delete: .delete(theirs)
            }
        }

        var done: String {
            switch self {
            case .create: Copy.book.pages.toast.create
            case .edit: Copy.book.pages.toast.edit
            case .move: Copy.book.pages.toast.move
            case .delete: Copy.book.pages.toast.delete
            }
        }
    }

    struct Conflict: Equatable {
        let write: Write
        let theirs: Page
    }

    enum Outcome: Equatable {
        case done
        /// 冲突在 `conflict` 上，页面在那一行上画。
        case conflict
        /// 没写成：为什么（中文）。
        case failed(String)
        /// 上一个还在写。
        case busy
    }

    let bookID: String
    /// 全部页面，按次序（`GET /books/{id}/pages`），存手机。
    let list: Resource<PageList>
    /// 正在写的（按钮转圈，都不能点）。
    private(set) var pending: Write?
    /// 还没选的冲突，一页最多一个（在别的页面上接着写，这里的不会丢）。
    private(set) var conflicts: [Conflict] = []
    /// 最近的一个。
    var conflict: Conflict? { conflicts.last }

    /// 撤回之后书里读过的都重新读（`BookStore.refreshAfterChange`）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    /// 自己的写入之后书的概览重新读（离定稿改了几处）。
    @ObservationIgnored var overviewChanged: (@MainActor () async -> Void)?
    /// 上一次没成的写入和它的幂等键：一模一样再来一次时用同一个键（服务端其实收到了的话不会加出两页）；内容变了就换。
    @ObservationIgnored private var unanswered: (write: Write, key: String)?
    @ObservationIgnored private let mineHere: EditorDrafts.Book
    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        mineHere = .init(owner: env.session.account?.id ?? "", id: bookID)
        let api = env.api
        list = Resource(key: .pages(bookID), cache: env.cache) { () async throws(APIError) -> PageList in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listPages(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    var busy: Bool { pending != nil }

    func conflict(on pageID: String) -> Conflict? { conflicts.first { $0.theirs.id == pageID } }

    // MARK: - 草稿

    /// 上次没写完就离开了的（登录过期、跟着链接走了、冲突还没选）：再打开这一页时接着写。
    func draft(_ page: Page?) -> EditorDrafts.PageDraft? { env.drafts.pages[mineHere]?[page?.id ?? ""] }

    /// 编辑面板里每改一下记一次；和打开时一样就没有草稿。
    func keep(_ values: PageForm.Values, of page: Page?) {
        guard values != PageForm.Values(page) else { return forget(page?.id) }
        env.drafts.pages[mineHere, default: [:]][page?.id ?? ""] = .init(page: page, values: values)
    }

    /// 存好了，或者人自己关掉了面板。冲突还没选时留着。
    func forget(_ pageID: String?) {
        if let pageID, conflict(on: pageID) != nil { return }
        env.drafts.pages[mineHere]?[pageID ?? ""] = nil
    }

    // MARK: - 写

    /// 写一次。写完（成不成都）列表重新读。
    @discardableResult
    func run(_ write: Write) async -> Outcome {
        guard pending == nil else { return .busy }
        guard let api = env.api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        conflicts.removeAll { $0.theirs.id == write.page?.id }
        pending = write
        defer { pending = nil }
        do {
            let changeSet = try await sendOnce(write, api: api)
            unanswered = nil
            if case .move = write {} else { forget(write.page?.id) }
            Haptics.success()
            env.toasts.show(write.done, undo: ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in
                await self?.refresh?()
            })
            await list.load()
            if let overviewChanged { Task { await overviewChanged() } }
            return .done
        } catch {
            if error.isConflict, write.page != nil, let theirs = error.current(as: Page.self) {
                conflicts.append(Conflict(write: write, theirs: theirs))
                await list.load()
                return .conflict
            }
            // 没有回答时留着旧的列表（再读也读不到）；别的（例如这一页已经被删掉）读一次新的。
            if error.code != .network { await list.load() }
            return .failed(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    /// 用对方的：丢掉我的，列表换成最新的。
    func useTheirs(_ pageID: String? = nil) async {
        guard let c = pageID.map(conflict(on:)) ?? conflict else { return }
        conflicts.removeAll { $0 == c }
        if case .edit = c.write { forget(c.theirs.id) }
        await list.load()
    }

    /// 还是用我的：同一个写入带对方的版本再发。
    @discardableResult
    func useMine(_ pageID: String? = nil) async -> Outcome {
        guard let c = pageID.map(conflict(on:)) ?? conflict else { return .busy }
        let outcome = await run(c.write.on(c.theirs))
        // 没发成（例如没网）：冲突留着，写的不丢，还能再选。
        if case .failed = outcome, conflict(on: c.theirs.id) == nil { conflicts.append(c) }
        return outcome
    }

    /// 发一次。加一页用的是上次没等到回答的键时，服务端回的可能是上一次的结果，而那一页后来被撤回了（在「动态」里、
    /// 在别的手机上）：重新读一遍列表，它不在就换新的键真的加。列表没读到的不说加上了。
    private func sendOnce(_ write: Write, api: APIClient) async throws(APIError) -> String? {
        let old = unanswered.flatMap { $0.write == write ? $0.key : nil }, key = old ?? APIClient.idempotencyKey()
        unanswered = (write, key)
        let sent = try await send(write, key: key, api: api)
        guard old != nil, let made = sent.created else { return sent.changeSet }
        await list.load()
        if let error = list.error { throw error }
        if list.value?.items.contains(where: { $0.id == made }) == true { return sent.changeSet }
        let fresh = APIClient.idempotencyKey()
        unanswered = (write, fresh)
        return try await send(write, key: fresh, api: api).changeSet
    }

    /// `created`：新加的那一页。
    private func send(_ write: Write, key: String,
                      api: APIClient) async throws(APIError) -> (changeSet: String?, created: String?) {
        let bookID = bookID, csrf = APIClient.csrfFromSession
        switch write {
        case .create(let body):
            let raw = JSONValue.data(body)
            return try await Self.replacing("createPage", raw) { () async throws(APIError) -> (String?, String?) in
                try await api.call {
                    let made = try await $0.createPage(path: .init(bookId: bookID),
                                            headers: .init(xTpCsrf: csrf, idempotencyKey: key),
                                            // 真正的请求体是上面的 `raw`（能写 null），这里只占个位置。
                                            body: .json(.init(title: ""))).created
                    return (made.headers.xChangeSet, try made.body.json.id)
                }
            }
        case .edit(let page, let patch):
            let raw = JSONValue.data(patch), ifMatch = APIClient.ifMatch(page.version)
            do {
                return (try await MergePatchBodyMiddleware.$body.withValue(raw) {
                    try await api.call {
                        try await $0.patchPage(path: .init(bookId: bookID, pageId: page.id),
                                               headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                                               body: .json(.init())).ok.headers.xChangeSet
                    }
                }, nil)
            } catch { throw error.asAPIError }
        case .move(let page, let after):
            let raw = JSONValue.data(["after_page_id": after.map(JSONValue.string) ?? .null])
            let ifMatch = APIClient.ifMatch(page.version)
            return (try await Self.replacing("movePage", raw) { () async throws(APIError) -> String? in
                try await api.call {
                    try await $0.movePage(path: .init(bookId: bookID, pageId: page.id),
                                          headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key),
                                          body: .json(.init())).ok.headers.xChangeSet
                }
            }, nil)
        case .delete(let page):
            let ifMatch = APIClient.ifMatch(page.version)
            return (try await api.call {
                try await $0.deletePage(path: .init(bookId: bookID, pageId: page.id),
                                        headers: .init(xTpCsrf: csrf, ifMatch: ifMatch)).noContent.headers.xChangeSet
            }, nil)
        }
    }

    /// 用拼好的 JSON 换掉这个操作的请求体（生成的类型写不出 null）。页面、手记、只读链接都用。
    static func replacing<T: Sendable>(_ operationID: String, _ raw: Data,
                                       _ call: () async throws(APIError) -> T) async throws(APIError) -> T {
        do {
            return try await RawJSONBodyMiddleware.$override.withValue(.init(operationID: operationID, data: raw)) {
                try await call()
            }
        } catch { throw error.asAPIError }
    }
}
