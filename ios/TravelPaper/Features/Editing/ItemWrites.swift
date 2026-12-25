import Foundation

/// 日程项的写入（网页 api/items.ts + useItemActions）：加一项、改、删、挪。
extension ItineraryEdits {
    /// 加一项（`POST /items`，带幂等键）。服务端按时间把它放进这一天（没写时间的最后），回来就按它的位置画上。
    /// `key`：面板里没加上、什么都没改又点一次「加上」时是同一个（`ItemEditorSheet`）：上一次服务端其实收到了的话
    /// 取回第一次的结果，不会多出一项。
    func add(_ body: [String: JSONValue], date: String, key: String = APIClient.idempotencyKey(),
             env: AppEnvironment) async -> Item? {
        let bookID = bookID, turn = turn
        let raw = JSONValue.data(body)
        let result = await perform(.saving) { (api) async throws -> (Item, String?) in
            try await RawJSONBodyMiddleware.$override.withValue(.init(operationID: "createItem", data: raw)) {
                try await api.call {
                    let created = try await $0.createItem(
                        path: .init(bookId: bookID),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: key),
                        // 真正的请求体是上面的 `raw`（能写 null），这里只占个位置。
                        body: .json(.init(date: date, title: ""))).created
                    return (try created.body.json, created.headers.xChangeSet)
                }
            }
        }
        switch result {
        case .success(let (item, changeSetID)):
            itinerary.day(date).update { $0.items = Moves.inserting(item, into: $0.items) }
            done(Copy.itinerary.editor.added, changeSetID: changeSetID, dates: [date], env: env)
            Task { await refresh([date]) }
            return item
        case .failure(let e):
            _ = fail(e, turn: turn, env: env)
            return nil
        }
    }

    /// 改一项：只发和 `base` 不同的字段；什么都没改就说「没有改动」。改了入住日的还要挪，那是另一个请求
    /// （`ItemForm.nextStep`）：每存好一步就把服务端现在的这一项告诉面板（`stepped`），第二步没成时说清哪一半已经存了，
    /// 再点「保存」从新的版本接着存剩下的，不会再挪一次。两步在同一组改动里，「撤回」一起撤。
    func save(_ base: Item, _ values: ItemFormValues, activeIDs: [String], env: AppEnvironment,
              stepped: (Item) -> Void = { _ in }) async -> Outcome {
        // 从头到尾是同一个人：两步之间换了人登录，第二步不发。
        let turn = turn
        return await SendAs.me(outbox) {
            await steps(base, values, activeIDs: activeIDs, turn: turn, env: env, stepped: stepped)
        }.result
    }

    private func steps(_ base: Item, _ values: ItemFormValues, activeIDs: [String], turn: Int, env: AppEnvironment,
                       stepped: (Item) -> Void) async -> Outcome {
        itemConflict = nil
        unanswered = false
        // 存到哪一步了自己带着：面板关掉时 `half` 会清掉，第二步还要加进同一组改动。
        var soFar = half?.itemID == base.id ? half : nil
        /// 面板还开着就留给它：再点「保存」从这里接着。
        func keep() { if turn == self.turn { half = soFar } }
        keep()
        // `previous`：最后一步之前它在哪天。
        var item = base, sent = 0, previous = base.date
        while sent < 2, let step = ItemForm.nextStep(item, values, activeIDs: activeIDs) {
            let result = await send(step, item, wanted: values, activeIDs: activeIDs, half: &soFar)
            keep()
            guard case .success(let (saved, changeSet)) = result else {
                if case .failure(let e) = result {
                    return stopped(e, half: soFar, dates: [base.date, item.date], turn: turn, env: env)
                }
                return .failed
            }
            sent += 1
            previous = item.date
            place(saved, from: item.date)
            var next = soFar ?? Half(itemID: base.id)
            // 前面有一步不在任何一组里，或者不在这一组里：「撤回」撤不到它。
            if next.changeSet != changeSet, soFar != nil { next.missed = true }
            next.changeSet = changeSet
            if case .move(let date) = step { next.movedTo = date }
            soFar = next
            keep()
            item = saved
            stepped(saved)
        }
        guard let all = soFar else {
            env.toasts.show(Copy.itinerary.editor.noChange)
            return .done
        }
        soFar = nil
        keep()
        let dates = Array(Set([base.date, item.date]))
        done(Self.savedText(all, lastMoved: item.date != previous), changeSetID: all.changeSet, dates: dates, env: env)
        Task { await refresh(dates) }
        return .done
    }

    /// 存好了说什么。「撤回」只撤得到最后一步时，说清撤不到的是哪一半。
    private static func savedText(_ all: Half, lastMoved: Bool) -> String {
        let t = Copy.ios.editor.self
        let partly = all.missed && all.changeSet != nil
        guard let day = all.movedTo.map(DateText.dayLabel) else { return partly ? t.undoOnlyLast : Copy.itinerary.editor.saved }
        guard partly else { return t.savedAndMoved(day) }
        return lastMoved ? t.undoOnlyMove(day) : t.undoOnlyRest(day)
    }

    /// 没存成。前一步已经存好的话，说清哪一半存了、哪一半没有。面板已经关掉的用提示说，不叫人再点「保存」。
    private func stopped(_ e: APIError, half: Half?, dates: [String], turn: Int, env: AppEnvironment) -> Outcome {
        guard !Self.isQuiet(e) else { return .failed }
        let theirs = e.isConflict ? e.current(as: Item.self) : nil
        guard turn == self.turn else {
            env.toasts.show(Self.lateText(half, theirs == nil ? ErrorText.text(for: e, offline: !env.network.isOnline) : nil))
            if half != nil { Task { await refresh(dates) } }
            return theirs == nil ? .failed : .conflict
        }
        unanswered = OutboxSync.failureOf(e) == .retry
        if let theirs { itemConflict = .save(theirs: theirs) }
        if let half {
            let why = theirs == nil ? ErrorText.text(for: e, offline: !env.network.isOnline) : Copy.ios.editor.partConflict
            error = half.movedTo.map { Copy.ios.editor.partMoved(DateText.dayLabel($0), why) } ?? Copy.ios.editor.partSaved(why)
            Task { await refresh(dates) }
        } else if theirs == nil {
            return fail(e, turn: turn, env: env)
        }
        return theirs == nil ? .failed : .conflict
    }

    /// 面板关掉以后才知道没存上。`why` 是 nil：别人先改过。
    private static func lateText(_ half: Half?, _ why: String?) -> String {
        guard let half else { return why ?? Copy.errorCopy.conflictLate }
        let t = Copy.ios.editor.self, why = why ?? t.lateConflict
        return half.movedTo.map { t.latePartMoved(DateText.dayLabel($0), why) } ?? t.latePartSaved(why)
    }

    /// 发一步。上一次其实存好了、回答丢了的：这次会是版本冲突，而服务端现在的就是我要的样子——算存好了，不拿自己的改动问人。
    /// `half`：前一步存好了的，和它在哪一组改动里。
    private func send(_ step: ItemForm.Step, _ item: Item, wanted: ItemFormValues, activeIDs: [String],
                      half: inout Half?) async -> Result<(Item, String?), APIError> {
        let result: Result<(Item, String?), APIError> = switch step {
        case .patch(let patch): await sendPatch(item, patch, group: half?.changeSet)
        case .move(let date): await sendMove(item, to: date, group: half?.changeSet)
        }
        // 前一步那组改动这期间被人撤回了，不能再往里加：另起一组。
        if case .failure(let e) = result, e.rule == "change_set_not_appendable", let old = half, old.changeSet != nil {
            half = Half(itemID: old.itemID, movedTo: old.movedTo, missed: true)
            return await send(step, item, wanted: wanted, activeIDs: activeIDs, half: &half)
        }
        guard case .failure(let e) = result, e.isConflict, let now = e.current(as: Item.self), now.id == item.id,
              now.version == item.version + 1, now.updatedByMemberId == overview.value?.book.me else { return result }
        let there = switch step {
        case .patch: ItemForm.diff(now, ItemForm.fields(wanted, activeIDs: activeIDs, on: now.date)).isEmpty && now.date == item.date
        // 挪动也比别的栏：另一台手机上挪到同一天、又改了退房日的，不是这一次挪的。
        case .move(let date): now.date == date && ItemForm.sameFormFields(now, ItemForm.shifted(item, to: date), activeIDs: activeIDs)
        }
        guard there else { return result }
        return .success((now, await SendAs.isStillMe() ? await lostGroup(now, known: half?.changeSet) : nil))
    }

    /// 回答丢了的那一步在哪组改动里（响应头跟着丢了），接着存的加进同一组，「撤回」才能一起撤。
    /// 带着组发的就是那一组；另起的一组和这一项的这一版是同一刻记下的，在动态里找得到。找不到是 nil。
    private func lostGroup(_ now: Item, known: String?) async -> String? {
        if let known { return known }
        guard let api else { return nil }
        let bookID = bookID
        let recent = try? await api.call {
            try await $0.listChanges(path: .init(bookId: bookID), query: .init(limit: 20)).ok.body.json
        }
        return recent?.items.first { set in
            set.createdAt == now.updatedAt && set.status == .applied && set.actor.via == .web
                && set.actor.memberId == now.updatedByMemberId
                && set.ops.contains { $0.entity == .item && $0.entityId == now.id }
        }?.id
    }

    /// `PATCH /items/{id}`（合并补丁，能写 null），带看到的版本。先画出来，不成再放回。
    private func sendPatch(_ item: Item, _ patch: [String: JSONValue],
                           group: String?) async -> Result<(Item, String?), APIError> {
        let day = itinerary.day(item.date)
        let before = day.value
        day.update { $0 = ItineraryLogic.replacing(ItemForm.applying(patch, to: item), in: $0) }
        let bookID = bookID
        let raw = JSONValue.data(patch)
        let result = await perform(.saving) { (api) async throws -> (Item, String?) in
            try await MergePatchBodyMiddleware.$body.withValue(raw) {
                try await api.call {
                    let ok = try await $0.patchItem(
                        path: .init(bookId: bookID, itemId: item.id),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(item.version),
                                       xChangeSet: group),
                        body: .json(.init())).ok
                    return (try ok.body.json, ok.headers.xChangeSet)
                }
            }
        }
        if case .failure(let e) = result, e != Self.ownerChanged, let before { day.set(before) }
        return result
    }

    /// 改入住日：挪到那一天，排在那一天最后一项之后（和「挪到另一天」一样）。
    private func sendMove(_ item: Item, to date: String, group: String?) async -> Result<(Item, String?), APIError> {
        guard busy == nil else { return .failure(Self.busyError) }
        let day = itinerary.day(date)
        busy = .saving
        await day.load()
        busy = nil
        guard await SendAs.isStillMe() else { return .failure(Self.ownerChanged) }
        guard let items = day.value?.items else { return .failure(day.error ?? .network) }
        return await postMove(item, to: Moves.toDay(item, date: date, targetItems: items), group: group, .saving)
    }

    /// `POST …/move`，带看到的版本和幂等键。没等到回答时留着键：原样再挪用同一个。
    private func postMove(_ item: Item, to target: MoveTarget, group: String? = nil,
                          _ what: Busy = .moving) async -> Result<(Item, String?), APIError> {
        let move = Move(itemID: item.id, version: item.version, target: target, group: group)
        let key = unansweredMove.flatMap { $0.move == move ? $0.key : nil } ?? APIClient.idempotencyKey()
        let bookID = bookID
        let result = await perform(what) { (api) async throws -> (Item, String?) in
            try await api.call {
                let ok = try await $0.moveItem(
                    path: .init(bookId: bookID, itemId: item.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(item.version),
                                   xChangeSet: group, idempotencyKey: key),
                    body: .json(target)).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        }
        if case .failure(let e) = result, !Self.isQuiet(e), e.status == 0 || e.status >= 500 {
            unansweredMove = (move, key)
        } else {
            unansweredMove = nil
        }
        return result
    }

    /// 服务端回来的这一项放回它那一天（挪走了的，从原来那天拿掉）。
    private func place(_ item: Item, from date: String) {
        if item.date == date {
            itinerary.day(date).update { $0 = ItineraryLogic.replacing(item, in: $0) }
        } else {
            itinerary.day(date).update { d in d.items.removeAll { $0.id == item.id } }
            itinerary.day(item.date).update { $0.items = Moves.inserting(item, into: $0.items) }
        }
    }

    /// 删掉一项（`DELETE`，带看到的版本）。等服务端说好了才从这一天拿掉（详情页在它下面，先拿掉会先退回去）。
    func remove(_ item: Item, env: AppEnvironment) async -> Outcome {
        itemConflict = nil
        let bookID = bookID, turn = turn
        let result = await perform(.removing) { (api) async throws -> String? in
            try await api.call {
                try await $0.deleteItem(
                    path: .init(bookId: bookID, itemId: item.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(item.version)))
                    .noContent.headers.xChangeSet
            }
        }
        switch result {
        case .success(let changeSetID):
            itinerary.day(item.date).update { d in d.items.removeAll { $0.id == item.id } }
            done(Copy.itinerary.editor.deleted, changeSetID: changeSetID, dates: [item.date], env: env)
            Task {
                await refresh([item.date])
                await itinerary.album.load()
            }
            return .done
        case .failure(let e):
            return failed(e, turn: turn, env: env) { .delete(theirs: $0) }
        }
    }

    /// 挪动（`POST …/move`，带看到的版本和幂等键）。同一天里先按新的次序画出来；挪到别的天，成功后从这一天拿掉。
    /// `inSheet`：在编辑面板里挪的，冲突留给面板选；在时间线上拖的、读屏的「上移」，冲突时换上最新的并说一句。
    /// `turn`：点的时候是第几次打开（挪到另一天先要读那一天），不写就是现在。
    func move(_ item: Item, to target: MoveTarget, inSheet: Bool = true, turn: Int? = nil,
              env: AppEnvironment) async -> Outcome {
        itemConflict = nil
        let turn = turn ?? self.turn
        let day = itinerary.day(item.date)
        let before = day.value
        if target.date == item.date {
            day.update { $0.items = Moves.applying(target, to: item, in: $0.items) }
        }
        let result = await postMove(item, to: target)
        switch result {
        case .success(let (moved, changeSetID)):
            if moved.date == item.date {
                day.update { $0.items = Moves.inserting(moved, into: $0.items) }
            } else {
                day.update { d in d.items.removeAll { $0.id == moved.id } }
                itinerary.day(moved.date).update { $0.items = Moves.inserting(moved, into: $0.items) }
            }
            let away = target.date != item.date
            done(away ? Copy.itinerary.move.movedTo(DateText.dayLabel(target.date)) : Copy.itinerary.move.moved,
                 changeSetID: changeSetID, dates: [item.date, target.date], env: env)
            Task { await refresh([item.date, target.date]) }
            return .done
        case .failure(let e):
            if e != Self.ownerChanged, let before { day.set(before) }
            if !inSheet {
                if Self.isQuiet(e) { return .failed }
                if e.isConflict, let theirs = e.current(as: Item.self), theirs.id == item.id {
                    day.update { $0 = ItineraryLogic.replacing(theirs, in: $0) }
                }
                env.toasts.show(ErrorText.text(for: e, offline: !env.network.isOnline))
                return .failed
            }
            return failed(e, turn: turn, env: env) { .move(theirs: $0, target: target) }
        }
    }

    /// 挪到另一天：排在那一天最后一项之后（那一天没读过就先读一次，网页 moveToDay）。
    func moveToDay(_ item: Item, date: String, inSheet: Bool = true, env: AppEnvironment) async -> Outcome {
        await SendAs.me(outbox) { await readThenMove(item, date: date, inSheet: inSheet, env: env) }.result
    }

    private func readThenMove(_ item: Item, date: String, inSheet: Bool, env: AppEnvironment) async -> Outcome {
        guard busy == nil else { return .failed }
        let target = itinerary.day(date), turn = turn
        busy = .moving
        await target.load()
        busy = nil
        guard await SendAs.isStillMe() else { return .failed }
        guard let items = target.value?.items else {
            let why = target.error ?? .network
            if inSheet { return fail(why, turn: turn, env: env) }
            env.toasts.show(ErrorText.text(for: why, offline: !env.network.isOnline))
            return .failed
        }
        return await move(item, to: Moves.toDay(item, date: date, targetItems: items), inSheet: inSheet, turn: turn, env: env)
    }

    /// 用对方的：这一天换上对方的版本，面板里的表单也换成它（返回给面板）。
    func useTheirsItem() -> Item? {
        guard let theirs = itemConflict?.theirs else { return nil }
        itinerary.day(theirs.date).update { $0 = ItineraryLogic.replacing(theirs, in: $0) }
        itemConflict = nil
        return theirs
    }

    /// 还是删掉、还是挪：在对方的版本上再做一次。存的那种由面板来做（`ItemForm.merged` 之后再 `save`）。
    func useMineItem(env: AppEnvironment) async -> Outcome {
        switch itemConflict {
        case .save, nil: return .failed
        case .delete(let theirs): return await remove(theirs, env: env)
        case .move(let theirs, let target): return await move(theirs, to: target, env: env)
        }
    }

    /// 没写成：版本冲突且服务端给了现在的这一项时留给人选；其他的说原因。
    private func failed(_ e: APIError, turn: Int, env: AppEnvironment, conflict: (Item) -> ItemConflict) -> Outcome {
        if e.isConflict, let theirs = e.current(as: Item.self) {
            return ask(turn: turn, env: env) { itemConflict = conflict(theirs) }
        }
        return fail(e, turn: turn, env: env)
    }
}
