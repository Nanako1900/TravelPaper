import Foundation

/// 账本上的写入：转账（标为已转、确认收到、已收到、撤回）、汇率、退税往前推一步。对照网页 useTransferActions、
/// RateSheet、useRefundActions：带看到的版本写（If-Match），成功后整本账重新读，「… · 撤回」撤回整组；
/// 版本冲突时两边都留着由用户选；其他错误一句中文。
extension LedgerStore {
    enum Outcome: Equatable {
        case saved
        case conflict
        case failed(String)
        /// 已经有一次写入在路上，这次没发。
        case busy
        /// 路上换了人登录：没用新的人的身份发，也不拿结果去打扰新的人。
        case ownerChanged
    }

    // MARK: - 转账

    /// 写一笔转账。`key` 是这一行（冲突、按钮的忙碌状态都挂在它上面）。
    @discardableResult
    func transfer(_ key: String, _ write: TransferWrite, env: AppEnvironment) async -> Outcome {
        guard pendingKey == nil else { return .busy }
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        transferConflict = nil
        otherReceipt = nil
        pendingKey = key
        defer { pendingKey = nil }
        let tries = env.outbox.transferTries
        let outbox = env.outbox, owner = outbox.owner()
        let attempt = TransferTries.Write(write, owner: owner, bookID: bookID)
        let seen = listed
        if tries.needsReread(bookID) {
            let text = await rereadBefore(write, attempt, env: env)
            guard outbox.owner() == owner else { return .ownerChanged }
            if let text {
                env.toasts.show(text)
                return .failed(text)
            }
        }
        do {
            let sent = try await record(write, attempt, tries, seen: seen, api: api) { @MainActor in outbox.owner() == owner }
            tries.answered(attempt)
            guard outbox.owner() == owner else { return .ownerChanged }
            guard let sent else {
                env.toasts.show(Copy.ios.ledger.transferChanged)
                return .failed(Copy.ios.ledger.transferChanged)
            }
            Haptics.success()
            showDone(write, sent, env: env)
            await reload()
            return .saved
        } catch {
            guard outbox.owner() == owner else { return .ownerChanged }
            if OutboxSync.failureOf(error) == .refused { tries.answered(attempt) }
            if error.isConflict, write.hasVersion, let theirs = error.current(as: StoredTransfer.self) {
                transferConflict = TransferConflict(key: key, write: write, theirs: LedgerTransfer(theirs))
                return .conflict
            }
            if write.isReceive, error.code == .transferAlreadySent, let waiting = error.current(as: StoredTransfer.self) {
                await reload()
                otherReceipt = OtherReceipt(asked: write.transfer, waiting: LedgerTransfer(waiting))
                return .conflict
            }
            let text = transferError(write, error, offline: !env.network.isOnline)
            // 这一句说「余额已经刷新」：重读完才知道是不是，读完再说。
            let saysFresh = error.rule == "receipt_exceeds_balance"
            if !saysFresh { env.toasts.show(text) }
            // 先重读（这时按钮还按不了），看到现在的样子再让人点：没等到回答的那次可能已经记上了。
            await reload()
            // 拒收的确定没记上；没等到回答又没重读成功的，下次点之前先读。
            tries.setNeedsReread(bookID, settlement.error != nil && OutboxSync.failureOf(error) != .refused)
            // 重读之后它已经不是原来的样子：下一次是另一次写入，不再用这个键。
            if settlement.error == nil, !stillAsSeen(write) { tries.answered(attempt) }
            guard saysFresh else { return .failed(text) }
            guard outbox.owner() == owner else { return .ownerChanged }
            let fresh = settlement.error == nil && balances.error == nil
            let told = fresh ? text : Copy.ios.ledger.receivedTooMuchStale
            env.toasts.show(told)
            return .failed(told)
        }
    }

    /// 发一次。用的是上次没等到回答的键时，服务端回的可能是上一次的结果。只有这两样都对，才是这一次记上的：
    /// - 点之前列表里没有它（`seen`）。有的话人已经看到上一次记好了，又点是另一笔（又欠了同样多）。版本也要比：
    ///   对方标过的那一笔，这次点了才确认，编号早就在列表里。
    /// - 重读一遍它还在。没有就是后来撤回了（在这台或者另一台手机上）。
    ///
    /// 不是的话换新的键再记。重读不成的不说记上了。nil：怎么结清已经变了，要人看了再点。
    private func record(_ write: TransferWrite, _ attempt: TransferTries.Write, _ tries: TransferTries,
                        seen: [LedgerTransfer], api: APIClient,
                        stillMe: @escaping @Sendable () async -> Bool) async throws(APIError) -> Sent? {
        let again = tries.isUnanswered(attempt)
        let sent = try await sendTransfer(write, key: tries.key(for: attempt), api: api, stillMe: stillMe)
        guard again, !write.hasVersion, let back = sent.saved else { return sent }
        await settlement.load()
        if let error = settlement.error { throw error }
        let earlier = seen.contains { $0.id == back.id && ($0.version ?? 0) >= back.version }
        if !earlier, listed.contains(where: { $0.id == back.id }) { return sent }
        tries.answered(attempt)
        guard stillAsSeen(write) else { return nil }
        return try await sendTransfer(write, key: tries.key(for: attempt), api: api, stillMe: stillMe)
    }

    /// 写成了说一句。还没确认的已转、自己新记的收款能撤回；确认了对方标过的一笔是终点，服务端不会撤回它，不给「撤回」。
    private func showDone(_ write: TransferWrite, _ sent: Sent, env: AppEnvironment) {
        let done = sent.saved?.status == .confirmed
        let payer = LedgerLogic.nameOf(write.transfer.from, me: overview?.value?.book.me ?? "",
                                       members: named(overview?.value?.members ?? []))
        let undo = write.isReceive ? undoReceipt(sent, env: env) : done ? nil : undo(sent.changeSet, env: env)
        env.toasts.show(TransferLogic.doneMessage(write, done: done, existing: !sent.created, payer: payer), undo: undo)
    }

    /// 刚新记的一笔收款的「撤回」。已经确认的转账不能整组撤回（服务端会跳过），按契约用带版本的删除。
    private func undoReceipt(_ sent: Sent, env: AppEnvironment) -> (@MainActor () async -> Void)? {
        guard sent.created, let saved = sent.saved, let api else { return nil }
        let write = TransferWrite.cancel(LedgerTransfer(saved), onBehalfOf: nil)
        let outbox = env.outbox, owner = outbox.owner()
        return { [weak self] in
            guard let self, outbox.owner() == owner else { return }
            do throws(APIError) {
                _ = try await sendTransfer(write, key: "", api: api) { @MainActor in outbox.owner() == owner }
                guard outbox.owner() == owner else { return }
                env.toasts.show(TransferLogic.doneMessage(write, done: false))
            } catch {
                guard outbox.owner() == owner else { return }
                env.toasts.show(transferError(write, error, offline: !env.network.isOnline))
            }
            await reload()
        }
    }

    private func transferError(_ write: TransferWrite, _ error: APIError, offline: Bool) -> String {
        guard write.isCancel, error.code == .forbidden else { return ErrorText.text(for: error, offline: offline) }
        return write.transfer.status == .confirmed && write.transfer.to == write.transfer.updatedBy
            ? Copy.ios.ledger.receivedCancelForbidden : Copy.ledger.settle.toast.cancelForbidden
    }

    /// 去确认等着的那一笔（金额不一样时）。它有自己的编号和版本，走平常的「确认收到」。
    func confirmOtherReceipt(env: AppEnvironment) async {
        guard let waiting = otherReceipt?.waiting, let id = waiting.id else { return }
        await transfer(id, .confirm(waiting, onBehalfOf: nil), env: env)
    }

    /// 上次失败后没能重读：先读一遍。读不到，或者这一笔已经不是人看到的样子了，就不发，返回要说的一句话。
    private func rereadBefore(_ write: TransferWrite, _ attempt: TransferTries.Write,
                              env: AppEnvironment) async -> String? {
        await reload()
        if let error = settlement.error { return ErrorText.text(for: error, offline: !env.network.isOnline) }
        env.outbox.transferTries.setNeedsReread(bookID, false)
        if stillAsSeen(write) { return nil }
        env.outbox.transferTries.answered(attempt)
        return Copy.ios.ledger.transferChanged
    }

    /// 现在列着的转账：建议的，和已经标记的。
    private var listed: [LedgerTransfer] { settlement.value?.transfers.compactMap(LedgerTransfer.init) ?? [] }

    /// 刚读到的怎么结清里，这一笔还是人点的时候的样子。
    private func stillAsSeen(_ write: TransferWrite) -> Bool {
        let x = write.transfer
        return listed.contains {
            $0.id == x.id && $0.version == x.version && $0.status == x.status && $0.from == x.from && $0.to == x.to
                && $0.amount == x.amount
        }
    }

    /// 冲突时「用对方的」：收起提示，列表里已经是新读到的。
    func useTheirsTransfer() async {
        transferConflict = nil
        await reload()
    }

    /// 冲突时「还是撤回」「还是确认」：按对方的版本再写一次。
    func useMineTransfer(env: AppEnvironment) async {
        guard let c = transferConflict else { return }
        await transfer(c.key, c.write.on(c.theirs), env: env)
    }

    /// 一次写成的回答。`created`：新记了一笔（201），不是改动已有的。
    private struct Sent {
        var saved: StoredTransfer?
        var changeSet: String?
        var created = false
    }

    private func sendTransfer(_ w: TransferWrite, key: String, api: APIClient,
                              stillMe: @escaping @Sendable () async -> Bool) async throws(APIError) -> Sent {
        let bookID = bookID
        let csrf = APIClient.csrfFromSession
        let x = w.transfer
        let body = Components.Schemas.NewTransfer(
            fromMemberId: x.from, toMemberId: x.to, amount: .init(amount: x.amount.amount, currency: x.amount.currency))
        switch w {
        case .receive:
            // 必须带幂等键，不能带 If-Match（带了是 400）。
            return try await api.call(stillMe: stillMe) {
                let out = try await $0.recordTransferReceived(
                    path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf, idempotencyKey: key), body: .json(body))
                switch out {
                case .created(let made): return Sent(saved: try made.body.json, changeSet: made.headers.xChangeSet, created: true)
                default:
                    let ok = try out.ok
                    return Sent(saved: try ok.body.json, changeSet: ok.headers.xChangeSet)
                }
            }
        case .mark:
            return try await api.call(stillMe: stillMe) {
                let ok = try await $0.markTransferSent(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: csrf, idempotencyKey: key),
                    body: .json(body)).created
                return Sent(saved: try ok.body.json, changeSet: ok.headers.xChangeSet, created: true)
            }
        case .confirm:
            let path = Operations.ConfirmTransfer.Input.Path(bookId: bookID, transferId: x.id ?? "")
            let ifMatch = APIClient.ifMatch(x.version ?? 0)
            return try await api.call(stillMe: stillMe) {
                let ok = try await $0.confirmTransfer(
                    path: path,
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key),
                    body: .json(.init())).ok
                return Sent(saved: try ok.body.json, changeSet: ok.headers.xChangeSet)
            }
        case .cancel:
            let path = Operations.CancelTransfer.Input.Path(bookId: bookID, transferId: x.id ?? "")
            let ifMatch = APIClient.ifMatch(x.version ?? 0)
            return try await api.call(stillMe: stillMe) {
                let done = try await $0.cancelTransfer(path: path, headers: .init(xTpCsrf: csrf, ifMatch: ifMatch)).noContent
                return Sent(changeSet: done.headers.xChangeSet)
            }
        }
    }

    // MARK: - 汇率

    enum RateOutcome: Equatable {
        case saved
        /// 别人刚改过（或者同时第一次约定）：对方的汇率。
        case conflict(Rate)
        case failed(String)
    }

    /// 约定或者改一种外币的汇率，整本书重算。已有的带 If-Match，第一次约定不带（契约 setRate）。
    func setRate(_ currency: String, rate: String, current: Rate?, env: AppEnvironment) async -> RateOutcome {
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        pendingKey = "rate-\(currency)"
        defer { pendingKey = nil }
        let bookID = bookID
        let ifMatch = current.map { APIClient.ifMatch($0.version) }
        do {
            let changeSet = try await api.call { client -> String? in
                let out = try await client.setRate(
                    path: .init(bookId: bookID, currency: currency),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch),
                    body: .json(.init(rate: rate)))
                switch out {
                case .ok(let ok): return ok.headers.xChangeSet
                case .created(let created): return created.headers.xChangeSet
                default:
                    _ = try out.ok
                    return nil
                }
            }
            Haptics.success()
            env.toasts.show(Copy.ledger.rates.toast, undo: undo(changeSet, env: env))
            await reload()
            return .saved
        } catch {
            if error.isConflict, let theirs = error.current(as: Rate.self) { return .conflict(theirs) }
            // 两个人同时第一次约定：没带 current 的 409，读一遍现在的汇率。
            if error.isConflict, current == nil {
                await rates.load()
                if let now = rates.value?.rates.first(where: { $0.currency == currency }) { return .conflict(now) }
            }
            return .failed(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    // MARK: - 退税

    /// 把一笔退税往前推一步：PATCH 这笔账的 `tax_refund`（带 If-Match），撤回提示，冲突留在这一行上。
    @discardableResult
    func refundStep(_ expense: Expense, _ step: TaxRefundLogic.Step, env: AppEnvironment) async -> Outcome {
        guard pendingKey == nil else { return .busy }
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        refundConflict = nil
        pendingKey = expense.id
        defer { pendingKey = nil }
        let bookID = bookID
        let patch = Components.Schemas.ExpensePatch(taxRefund: .init(
            status: .init(rawValue: step.status.rawValue),
            refunded: step.refunded.map { .init(amount: $0.amount, currency: $0.currency) }))
        do {
            let changeSet = try await api.call {
                try await $0.patchExpense(
                    path: .init(bookId: bookID, expenseId: expense.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(expense.version)),
                    body: .json(patch)).ok.headers.xChangeSet
            }
            Haptics.success()
            env.toasts.show(TaxRefundLogic.toast(step.status), undo: undo(changeSet, env: env))
            await reloadAfterExpenseWrite()
            return .saved
        } catch {
            if error.isConflict, let theirs = error.current(as: Expense.self) {
                refundConflict = RefundConflict(expenseID: expense.id, step: step, theirs: theirs)
                return .conflict
            }
            let text = ErrorText.text(for: error, offline: !env.network.isOnline)
            env.toasts.show(text)
            return .failed(text)
        }
    }

    func useTheirsRefund() async {
        refundConflict = nil
        await reload()
    }

    /// 「还是用我的」：在对方的版本上再推一次。
    func useMineRefund(env: AppEnvironment) async {
        guard let c = refundConflict else { return }
        await refundStep(c.theirs, c.step, env: env)
    }

    /// 写了一笔账之后（网页 useExpenseWrite）：整本账，加上预订清单（挂着这笔账的预订会显示它）。
    func reloadAfterExpenseWrite() async {
        await reload()
        await bookings?.load()
    }

    // MARK: - 撤回、导出

    /// 撤回整组改动的动作；没有改动组时为 nil（不给「撤回」）。
    func undo(_ changeSet: String?, env: AppEnvironment) -> (@MainActor () async -> Void)? {
        guard let changeSet, let api else { return nil }
        let bookID = bookID
        return { [weak self] in
            do {
                env.toasts.show(try await ChangeSets.revert(changeSet, bookID: bookID, api: api))
            } catch {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
            // 撤回改的可能不止账本（网页让这本书的全部查询重新读）。
            await self?.reloadAfterExpenseWrite()
            await self?.overview?.load()
        }
    }

    /// `GET /books/{id}/expenses.csv`：共同账和我自己的个人花费，带 BOM 的 UTF-8。
    func exportCSV() async throws(APIError) -> Data {
        guard let api else { throw APIError.network }
        let bookID = bookID
        return try await api.call {
            let body = try await $0.exportExpensesCSV(path: .init(bookId: bookID)).ok.body.csv
            return try await Data(collecting: body, upTo: 32 << 20)
        }
    }
}
