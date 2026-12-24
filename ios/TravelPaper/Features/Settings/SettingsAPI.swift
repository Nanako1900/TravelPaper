import Foundation

/// 设置页每一种写入对应的请求（网页 api/settings.ts 的 callFor），头照契约：
/// - 改书名、改日期 PATCH、改名字 PATCH：X-TP-CSRF、If-Match；
/// - 归档、取消归档、发起删除、同意删除、退出、发起移出、同意移出：再加 Idempotency-Key；
/// - 撤销删除、撤销移出：X-TP-CSRF、If-Match；加一个名字：X-TP-CSRF、Idempotency-Key；
/// - 邀请链接 PUT：只有 X-TP-CSRF（不带版本，契约 setInvite）；
/// - 恢复删掉的书：不带 If-Match（7 天内，api.md）。
enum SettingsAPI {
    typealias Sent = SettingsStore.Sent

    static func send(_ w: SettingsWrite, bookID: String,
                     api: APIClient) async throws(APIError) -> (Sent, String?) {
        switch w {
        case .renameBook, .changeDates, .archive, .unarchive, .requestDeletion, .approveDeletion, .cancelDeletion:
            return try await bookCall(w, bookID: bookID, api: api)
        case .renameMember, .leave, .requestRemoval, .approveRemoval, .cancelRemoval:
            return try await memberCall(w, bookID: bookID, api: api)
        case .addMember(let name):
            return try await api.call {
                let ok = try await $0.createMember(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init(name: Names.trim(name)))).created
                return (.member(try ok.body.json), ok.headers.xChangeSet)
            }
        case .invite(let enabled, let rotate):
            return try await api.call {
                let ok = try await $0.setInvite(path: .init(bookId: bookID),
                                                headers: .init(xTpCsrf: APIClient.csrfFromSession),
                                                body: .json(.init(enabled: enabled, rotate: rotate))).ok
                return (.invite(try ok.body.json), ok.headers.xChangeSet)
            }
        }
    }

    private static func bookCall(_ w: SettingsWrite, bookID: String,
                                 api: APIClient) async throws(APIError) -> (Sent, String?) {
        let csrf = APIClient.csrfFromSession
        switch w {
        case .renameBook(let b, let title):
            let ifMatch = APIClient.ifMatch(b.version)
            let body = Components.Schemas.BookPatch(title: title.trimmingCharacters(in: .whitespacesAndNewlines))
            return try await api.call {
                let ok = try await $0.patchBook(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                                                body: .json(body)).ok
                return (.book(try ok.body.json), ok.headers.xChangeSet)
            }
        case .changeDates(let b, let start, let end):
            let ifMatch = APIClient.ifMatch(b.version)
            return try await api.call {
                let ok = try await $0.patchBook(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                                                body: .json(.init(startDate: start, endDate: end))).ok
                return (.book(try ok.body.json), ok.headers.xChangeSet)
            }
        case .archive(let b):
            return try await archive(true, bookID: bookID, version: b.version, api: api)
        case .unarchive(let b):
            return try await archive(false, bookID: bookID, version: b.version, api: api)
        case .requestDeletion(let b):
            let ifMatch = APIClient.ifMatch(b.version)
            return try await api.call {
                let ok = try await $0.requestBookDeletion(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())).ok
                return (.book(try ok.body.json), ok.headers.xChangeSet)
            }
        case .approveDeletion(let b):
            let ifMatch = APIClient.ifMatch(b.version)
            return try await api.call {
                let ok = try await $0.approveBookDeletion(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())).ok
                return (.book(try ok.body.json), ok.headers.xChangeSet)
            }
        case .cancelDeletion(let b):
            return try await cancelDeletion(bookID: bookID, ifMatch: APIClient.ifMatch(b.version), api: api)
        default:
            return (.none, nil)
        }
    }

    private static func archive(_ archive: Bool, bookID: String, version: Int,
                                api: APIClient) async throws(APIError) -> (Sent, String?) {
        let csrf = APIClient.csrfFromSession, ifMatch = APIClient.ifMatch(version), key = APIClient.idempotencyKey()
        return try await api.call {
            if archive {
                let ok = try await $0.archiveBook(path: .init(bookId: bookID),
                                                  headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key),
                                                  body: .json(.init())).ok
                return (.book(try ok.body.json), ok.headers.xChangeSet)
            }
            let ok = try await $0.unarchiveBook(path: .init(bookId: bookID),
                                                headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key),
                                                body: .json(.init())).ok
            return (.book(try ok.body.json), ok.headers.xChangeSet)
        }
    }

    private static func memberCall(_ w: SettingsWrite, bookID: String,
                                   api: APIClient) async throws(APIError) -> (Sent, String?) {
        let csrf = APIClient.csrfFromSession
        switch w {
        case .renameMember(let m, let name):
            let ifMatch = APIClient.ifMatch(m.version)
            return try await api.call {
                let ok = try await $0.patchMember(path: .init(bookId: bookID, memberId: m.id),
                                                  headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                                                  body: .json(.init(name: Names.trim(name)))).ok
                return (.member(try ok.body.json), ok.headers.xChangeSet)
            }
        case .leave(let m):
            let ifMatch = APIClient.ifMatch(m.version)
            return try await api.call {
                let ok = try await $0.leaveBook(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())).ok
                return (.member(try ok.body.json), ok.headers.xChangeSet)
            }
        case .requestRemoval(let m):
            let ifMatch = APIClient.ifMatch(m.version)
            return try await api.call {
                let ok = try await $0.requestMemberRemoval(
                    path: .init(bookId: bookID, memberId: m.id),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())).ok
                return (.member(try ok.body.json), ok.headers.xChangeSet)
            }
        case .approveRemoval(let m):
            let ifMatch = APIClient.ifMatch(m.version)
            return try await api.call {
                let ok = try await $0.approveMemberRemoval(
                    path: .init(bookId: bookID, memberId: m.id),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())).ok
                return (.member(try ok.body.json), ok.headers.xChangeSet)
            }
        case .cancelRemoval(let m):
            let ifMatch = APIClient.ifMatch(m.version)
            return try await api.call {
                let done = try await $0.cancelMemberRemoval(path: .init(bookId: bookID, memberId: m.id),
                                                            headers: .init(xTpCsrf: csrf, ifMatch: ifMatch)).noContent
                return (.none, done.headers.xChangeSet)
            }
        default:
            return (.none, nil)
        }
    }

    /// 撤销我发起的删除（带版本），或者恢复 7 天内删掉的书（`ifMatch` 为 nil，网页 restore-book）。
    static func cancelDeletion(bookID: String, ifMatch: String?,
                               api: APIClient) async throws(APIError) -> (Sent, String?) {
        try await api.call {
            let ok = try await $0.cancelBookDeletion(path: .init(bookId: bookID),
                                                     headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch)).ok
            return (.book(try ok.body.json), ok.headers.xChangeSet)
        }
    }
}
