import Foundation
import Observation

/// 我的 AI 连接（网页 api/ai.ts、pages/connect-ai/useConnectionActions.ts）：列表（每一页都取）、
/// 我的书（给书名和范围面板用），和每条连接上的写入。连接属于看的人自己，不存手机（网页 policy.ts）。
///
/// 写入：改范围（`ScopeEditor`）、「改动先等我确认」都是 PATCH（带看到的版本），成功后提示里能「撤回」（把原来的值
/// PATCH 回去）；开关的版本冲突留在那张卡片上由人选，改范围的留在面板里；断开（DELETE）马上生效，不能撤回。
@MainActor
@Observable
final class AIConnectionsStore {
    struct Conflict: Equatable {
        let current: AIConnection
        let patch: AIConnectionPatch
        let message: String
    }

    let connections: Resource<AIConnectionList>
    /// 我的旅书（书名、范围面板里列出的书）。
    let books: Resource<BookList>
    /// 正在写的那几条连接（卡片上的按钮转圈、开关不能点）。
    private(set) var busy: Set<String> = []
    /// 每条连接上「改动先等我确认」的版本冲突。
    private(set) var conflicts: [String: Conflict] = [:]
    /// 打开着的面板（改范围、断开）。每打开一次都是新的一个：晚到的回答认得出它还是不是自己那一个。
    var sheet: AISheet?

    @ObservationIgnored private let env: AppEnvironment

    init(env: AppEnvironment) {
        self.env = env
        let api = env.api
        connections = Self.list(env: env)
        books = Resource(key: .books, cache: env.cache) { () async throws(APIError) -> BookList in
            guard let api else { throw APIError.network }
            return try await HomeStore.allPages(api)
        }
    }

    /// 我的全部连接（`GET /me/ai-connections`，每页 100 条，读到末页）。不存手机。
    static func list(env: AppEnvironment) -> Resource<AIConnectionList> {
        let api = env.api
        return Resource(key: ["me", "ai-connections"], cache: env.cache) { () async throws(APIError) -> AIConnectionList in
            guard let api else { throw APIError.network }
            let items: [AIConnection] = try await TodayStore.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listAIConnections(query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return AIConnectionList(items: items, nextCursor: nil)
        }
    }

    var items: [AIConnection] { connections.value?.items ?? [] }
    /// 书名（包括 7 天内删掉的，免得「能碰」里写成「一本你已经不在的书」）。
    var titles: [String: String] {
        Dictionary((books.value?.items ?? []).map { ($0.id, $0.title) }) { first, _ in first }
    }

    func load() async {
        async let c: Void = connections.load()
        async let b: Void = books.load()
        _ = await (c, b)
    }

    // MARK: - 写入

    func setHold(_ conn: AIConnection, on: Bool) async {
        let t = Copy.ai.toast.self
        await save(conn, patch: AIConnectionPatch(holdChanges: on), message: on ? t.holdOn : t.holdOff)
    }

    /// 冲突时「用对方的」：收起说明，重新读。
    func useTheirs(_ conn: AIConnection) async {
        conflicts[conn.id] = nil
        await connections.load()
    }

    /// 冲突时「还是用我的」：按对方的版本再发我的那一份。
    func keepMine(_ conn: AIConnection) async {
        guard let c = conflicts[conn.id] else { return }
        await save(conn, patch: c.patch, message: c.message, version: c.current.version)
    }

    /// 断开：马上生效，它的令牌就不能用了。成功、失败都收起确认面板，提示里说。
    func disconnect(_ conn: AIConnection) async {
        guard !busy.contains(conn.id), let api = requireAPI() else { return }
        busy.insert(conn.id)
        defer { busy.remove(conn.id) }
        let id = conn.id, ifMatch = APIClient.ifMatch(conn.version)
        do {
            _ = try await api.call {
                try await $0.deleteAIConnection(path: .init(connectionId: id),
                                                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch))
                    .noContent
            }
            Haptics.success()
            env.toasts.show(Copy.ai.toast.disconnected(conn.clientName))
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
        await connections.load()
    }

    private func save(_ conn: AIConnection, patch: AIConnectionPatch, message: String, version: Int? = nil) async {
        // 撤回时放回去的：有冲突时是对方的那一版上的值（网页 previousOf(conflict?.current ?? conn)）。
        let on = conflicts[conn.id]?.current ?? conn
        switch await write(on, patch: patch, version: version ?? conn.version) {
        case .saved(let next):
            conflicts[conn.id] = nil
            env.toasts.show(message, undo: undo(next, back: AILogic.previous(of: on, patch: patch)))
        case .conflict(let current):
            conflicts[conn.id] = Conflict(current: current, patch: patch, message: message)
        case .failed(let text):
            say(text)
        case .notSent:
            break
        }
    }

    enum Written: Equatable {
        case saved(AIConnection)
        /// 别人先改过：服务端现在的那一份（卡片上已经换成它）。
        case conflict(AIConnection)
        case failed(String)
        /// 没发（这一条正在写），或者等的时候换了人登录：什么也不说。
        case notSent
    }

    /// 写一次，带看到的版本。只用点它的那个人的身份发。
    func write(_ on: AIConnection, patch: AIConnectionPatch, version: Int? = nil) async -> Written {
        guard !busy.contains(on.id) else { return .notSent }
        guard let api = env.api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        busy.insert(on.id)
        defer { busy.remove(on.id) }
        let sent = await SendAs.me(env.outbox) { () async -> Result<AIConnection, APIError> in
            do {
                return .success(try await Self.patch(on.id, version: version ?? on.version, patch: patch, api: api))
            } catch {
                return .failure(error.asAPIError)
            }
        }
        guard sent.stillMe else { return .notSent }
        switch sent.result {
        case .success(let next):
            Haptics.success()
            put(next)
            await connections.load()
            return .saved(next)
        case .failure(let error):
            if error.isConflict, let current = error.current(as: AIConnection.self) {
                put(current)
                return .conflict(current)
            }
            return .failed(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    /// 卡片换成现在存着的。
    private func put(_ conn: AIConnection) {
        connections.update { list in list.items = list.items.map { $0.id == conn.id ? conn : $0 } }
    }

    func say(_ text: String) { env.toasts.show(text) }

    /// 「范围已保存」。`back`：撤回时放回去的，没有就不给「撤回」。
    func saidSaved(_ next: AIConnection, back: AIConnectionPatch?) {
        env.toasts.show(Copy.ai.toast.scopeSaved, undo: back.map { undo(next, back: $0) })
    }

    /// 重新读我的旅书，要等它的结果。没读到是 nil。
    func readBooksAgain() async -> [BookListEntry]? {
        await books.load()
        return books.error == nil ? books.value?.items : nil
    }

    /// 提示里的「撤回」：把原来的值按改完之后的版本 PATCH 回去。换了人登录就不发。
    private func undo(_ next: AIConnection, back: AIConnectionPatch) -> @MainActor () async -> Void {
        let outbox = env.outbox, owner = outbox.owner()
        return { [weak self, env] in
            guard let api = env.api, outbox.owner() == owner else { return }
            let sent = await SendAs.me(outbox) { () async -> String in
                do {
                    _ = try await Self.patch(next.id, version: next.version, patch: back, api: api)
                    return Copy.ai.toast.undone
                } catch {
                    return ErrorText.text(for: error, offline: !env.network.isOnline)
                }
            }
            guard sent.stillMe else { return }
            env.toasts.show(sent.result)
            await self?.connections.load()
        }
    }

    private static func patch(_ id: String, version: Int, patch: AIConnectionPatch,
                              api: APIClient) async throws(APIError) -> AIConnection {
        let ifMatch = APIClient.ifMatch(version)
        return try await api.call {
            try await $0.patchAIConnection(path: .init(connectionId: id),
                                           headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch),
                                           body: .json(patch)).ok.body.json
        }
    }

    private func requireAPI() -> APIClient? {
        guard let api = env.api else {
            env.toasts.show(ErrorText.text(for: APIError.network, offline: true))
            return nil
        }
        return api
    }
}
