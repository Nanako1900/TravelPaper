import Foundation

/// 日程项的写入（网页 api/items.ts + useItemActions）：加一项、改、删、挪。
extension ItineraryEdits {
    /// 加一项（`POST /items`，带幂等键）。服务端按时间把它放进这一天（没写时间的最后），回来就按它的位置画上。
    /// `key`：面板里没加上、什么都没改又点一次「加上」时是同一个（`ItemEditorSheet`）：上一次服务端其实收到了的话
    /// 取回第一次的结果，不会多出一项。
    func add(_ body: [String: JSONValue], date: String, key: String = APIClient.idempotencyKey(),
             env: AppEnvironment) async -> Item? {
        let bookID = bookID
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
            _ = fail(e, env: env)
            return nil
        }
    }

    /// 改一项：只发改了的字段；什么都没改就说「没有改动」（网页 save）。
    func save(_ item: Item, fields: [String: JSONValue], env: AppEnvironment) async -> Outcome {
        let patch = ItemForm.diff(item, fields)
        if patch.isEmpty {
            itemConflict = nil
            env.toasts.show(Copy.itinerary.editor.noChange)
            return .done
        }
        return await send(item, patch: patch, env: env)
    }

    /// `PATCH /items/{id}`（合并补丁，能写 null），带看到的版本。先画出来，不成再放回。
    func send(_ item: Item, patch: [String: JSONValue], env: AppEnvironment) async -> Outcome {
        itemConflict = nil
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
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(item.version)),
                        body: .json(.init())).ok
                    return (try ok.body.json, ok.headers.xChangeSet)
                }
            }
        }
        switch result {
        case .success(let (saved, changeSetID)):
            day.update { $0 = ItineraryLogic.replacing(saved, in: $0) }
            done(Copy.itinerary.editor.saved, changeSetID: changeSetID, dates: [item.date], env: env)
            Task { await refresh([item.date]) }
            return .done
        case .failure(let e):
            if let before { day.set(before) }
            return failed(e, env: env) { .save(theirs: $0, patch: patch) }
        }
    }

    /// 删掉一项（`DELETE`，带看到的版本）。等服务端说好了才从这一天拿掉（详情页在它下面，先拿掉会先退回去）。
    func remove(_ item: Item, env: AppEnvironment) async -> Outcome {
        itemConflict = nil
        let bookID = bookID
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
            return failed(e, env: env) { .delete(theirs: $0) }
        }
    }

    /// 挪动（`POST …/move`，带看到的版本和幂等键）。同一天里先按新的次序画出来；挪到别的天，成功后从这一天拿掉。
    /// `inSheet`：在编辑面板里挪的，冲突留给面板选；在时间线上拖的、读屏的「上移」，冲突时换上最新的并说一句。
    func move(_ item: Item, to target: MoveTarget, inSheet: Bool = true, env: AppEnvironment) async -> Outcome {
        itemConflict = nil
        let day = itinerary.day(item.date)
        let before = day.value
        if target.date == item.date {
            day.update { $0.items = Moves.applying(target, to: item, in: $0.items) }
        }
        let bookID = bookID
        let result = await perform(.moving) { (api) async throws -> (Item, String?) in
            try await api.call {
                let ok = try await $0.moveItem(
                    path: .init(bookId: bookID, itemId: item.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(item.version),
                                   idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(target)).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        }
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
            if let before { day.set(before) }
            if !inSheet {
                if e.status == 0 && e.message == Self.busyError.message { return .failed }
                if e.isConflict, let theirs = e.current(as: Item.self), theirs.id == item.id {
                    day.update { $0 = ItineraryLogic.replacing(theirs, in: $0) }
                }
                env.toasts.show(ErrorText.text(for: e, offline: !env.network.isOnline))
                return .failed
            }
            return failed(e, env: env) { .move(theirs: $0, target: target) }
        }
    }

    /// 挪到另一天：排在那一天最后一项之后（那一天没读过就先读一次，网页 moveToDay）。
    func moveToDay(_ item: Item, date: String, inSheet: Bool = true, env: AppEnvironment) async -> Outcome {
        guard busy == nil else { return .failed }
        let target = itinerary.day(date)
        busy = .moving
        await target.load()
        busy = nil
        guard let items = target.value?.items else {
            let outcome = fail(target.error ?? .network, env: env)
            if !inSheet, let error { env.toasts.show(error) }
            return outcome
        }
        return await move(item, to: Moves.toDay(item, date: date, targetItems: items), inSheet: inSheet, env: env)
    }

    /// 用对方的：这一天换上对方的版本，面板里的表单也换成它（返回给面板）。
    func useTheirsItem() -> Item? {
        guard let theirs = itemConflict?.theirs else { return nil }
        itinerary.day(theirs.date).update { $0 = ItineraryLogic.replacing(theirs, in: $0) }
        itemConflict = nil
        return theirs
    }

    /// 还是用我的：在对方的版本上再做一次（只发我改了的字段，对方改的别的字段留着）。
    func useMineItem(env: AppEnvironment) async -> Outcome {
        guard let conflict = itemConflict else { return .failed }
        switch conflict {
        case .save(let theirs, let patch): return await send(theirs, patch: patch, env: env)
        case .delete(let theirs): return await remove(theirs, env: env)
        case .move(let theirs, let target): return await move(theirs, to: target, env: env)
        }
    }

    /// 没写成：版本冲突且服务端给了现在的这一项时留给人选；其他的说原因。
    private func failed(_ e: APIError, env: AppEnvironment, conflict: (Item) -> ItemConflict) -> Outcome {
        if e.isConflict, let theirs = e.current(as: Item.self) {
            itemConflict = conflict(theirs)
            return .conflict
        }
        return fail(e, env: env)
    }
}
