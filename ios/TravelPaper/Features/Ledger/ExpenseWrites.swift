import Foundation

/// 一笔账的写入（网页 api/expenses.ts 的 writeExpense、features/ledger/useExpenseActions.ts、sheet/useReceiptUpload.ts）：
/// 记一笔带幂等键（没网时进发件箱，`Outbox.createOrQueue`）；改一笔只发改了的、带看到的版本（If-Match）；
/// 删一笔带 If-Match。版本冲突时把对方的版本交回去由人选；其他错误一句中文。写完整本账和预订清单重新读。
extension LedgerStore {
    enum ExpenseOutcome: Equatable {
        /// 记上了（新的一笔）。`key`：它的幂等键，小票也用它。
        case created(Expense, changeSetID: String?, key: String)
        /// 先存在手机上了（发件箱里这一笔的键）。
        case queued(String)
        /// 改好了或者删掉了（删掉时没有 `Expense`）。
        case saved(Expense?, changeSetID: String?)
        /// 别人刚改过：服务端现在的版本。
        case conflict(Expense)
        case failed(String)
        /// 等回答的时候换了人：什么也不说（结果记在原来那个人的那一笔上）。
        case ownerChanged
    }

    /// 记一笔。拍了小票的话，没网时小票跟着账一起存在手机上（不超过 10 MB）。
    /// `seen`：打开面板那一刻明细里有哪些账（`listedExpenses`）。
    func createExpense(_ body: ExpenseFields, receipt: ReceiptFile?, seen: Set<String> = [],
                       env: AppEnvironment) async -> ExpenseOutcome {
        do {
            switch try await env.outbox.createOrQueue(bookID: bookID, body: body, receipt: receipt, seen: seen) {
            case .created(let e, let cs, let key):
                Task { await reloadAfterExpenseWrite() }
                return .created(e, changeSetID: cs, key: key)
            case .queued(let key):
                return .queued(key)
            case .notKept(let unsure):
                return .failed(unsure ? Copy.ios.outbox.notKeptUnsure : Copy.ios.outbox.notKept)
            case .ownerChanged:
                return .ownerChanged
            }
        } catch {
            return .failed(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    /// 改一笔：`patch` 是只含改了的字段的合并补丁（`ExpenseForm.editPatch`）。
    func editExpense(_ e: Expense, patch: [String: JSONValue], env: AppEnvironment) async -> ExpenseOutcome {
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        let bookID = bookID
        let data = JSONValue.data(patch)
        do {
            let (saved, cs) = try await MergePatchBodyMiddleware.$body.withValue(data) {
                try await api.call {
                    let ok = try await $0.patchExpense(
                        path: .init(bookId: bookID, expenseId: e.id),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(e.version)),
                        // 真正的请求体是上面的 `data`（能写 null），这里只占个位置。
                        body: .json(.init())).ok
                    return (try ok.body.json, ok.headers.xChangeSet)
                }
            }
            Task { await reloadAfterExpenseWrite() }
            return .saved(saved, changeSetID: cs)
        } catch {
            return failure(error.asAPIError, env: env)
        }
    }

    /// 删一笔（进回收站，可以撤回）。
    func deleteExpense(_ e: Expense, env: AppEnvironment) async -> ExpenseOutcome {
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        let bookID = bookID
        do {
            let cs = try await api.call {
                try await $0.deleteExpense(
                    path: .init(bookId: bookID, expenseId: e.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(e.version)))
                    .noContent.headers.xChangeSet
            }
            Task { await reloadAfterExpenseWrite() }
            return .saved(nil, changeSetID: cs)
        } catch {
            return failure(error, env: env)
        }
    }

    private func failure(_ error: APIError, env: AppEnvironment) -> ExpenseOutcome {
        if error.isConflict, let theirs = error.current(as: Expense.self) { return .conflict(theirs) }
        return .failed(ErrorText.text(for: error, offline: !env.network.isOnline))
    }

    /// 把记一笔时拍的小票传到这笔账上，加进它的改动组（一次撤回两样一起撤）。成功是 nil，否则一句中文。
    /// `key` 是这笔账的键：重试多少次小票的键都一样。
    func uploadReceipt(_ file: ReceiptFile, key: String, expenseID: String, changeSetID: String?,
                       env: AppEnvironment) async -> String? {
        if let error = await env.outbox.uploadReceipt(file, key: key, bookID: bookID, expenseID: expenseID,
                                                      changeSetID: changeSetID) {
            return ErrorText.text(for: error, offline: !env.network.isOnline)
        }
        Task { await reloadAfterExpenseWrite() }
        return nil
    }

    /// `GET /books/{id}/expenses/{eid}`：标为已订时记到账本的那一笔，打开面板核对分摊。
    func fetchExpense(_ id: String) async throws(APIError) -> Expense {
        guard let api else { throw APIError.network }
        let bookID = bookID
        return try await api.call { try await $0.getExpense(path: .init(bookId: bookID, expenseId: id)).ok.body.json }
    }
}
