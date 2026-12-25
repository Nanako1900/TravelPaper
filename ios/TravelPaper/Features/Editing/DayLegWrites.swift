import Foundation

/// 改这一天（网页 DayEditor + api/days.ts）和路段（网页 useLegActions + api/legs.ts）的写入。
extension ItineraryEdits {
    // MARK: - 改这一天

    /// `PATCH /days/{date}`（合并补丁，空着的写 null 清掉），带这一天的版本（从没改过的是 "0"）。
    /// 先画出来（这一天的标题、书的概览里的摘要），不成再放回。
    func saveDay(_ day: DaySummary, patch: [String: JSONValue], env: AppEnvironment) async -> Outcome {
        dayConflict = nil
        let turn = turn
        if patch.isEmpty {
            env.toasts.show(Copy.itinerary.editor.noChange)
            return .done
        }
        let resource = itinerary.day(day.date)
        let before = (resource.value, overview.value)
        put(Self.applying(patch, to: day))
        let bookID = bookID
        let raw = JSONValue.data(patch)
        let result = await perform(.saving) { (api) async throws -> (DaySummary, String?) in
            try await MergePatchBodyMiddleware.$body.withValue(raw) {
                try await api.call {
                    let ok = try await $0.patchDay(
                        path: .init(bookId: bookID, date: day.date),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(day.version)),
                        body: .json(.init())).ok
                    return (try ok.body.json, ok.headers.xChangeSet)
                }
            }
        }
        switch result {
        case .success(let (saved, changeSetID)):
            put(saved)
            done(Copy.itinerary.dayEditor.saved, changeSetID: changeSetID, dates: [day.date], env: env)
            Task { await refresh([day.date]) }
            return .done
        case .failure(let e):
            guard e != Self.ownerChanged else { return .failed }
            if let d = before.0 { resource.set(d) }
            if let o = before.1 { overview.set(o) }
            if e.isConflict, let theirs = e.current(as: DaySummary.self) {
                return ask(turn: turn, env: env) { dayConflict = DayConflict(theirs: theirs, patch: patch) }
            }
            return fail(e, turn: turn, env: env)
        }
    }

    /// 用对方的：这一天换上对方的版本（面板的表单也换成它）。
    func useTheirsDay() -> DaySummary? {
        guard let theirs = dayConflict?.theirs else { return nil }
        put(theirs)
        dayConflict = nil
        return theirs
    }

    /// 还是用我的：带对方的版本再发一次我的。
    func useMineDay(env: AppEnvironment) async -> Outcome {
        guard let c = dayConflict else { return .failed }
        return await saveDay(c.theirs, patch: c.patch, env: env)
    }

    /// 这一天的摘要放进这一天和书的概览（每天的城市、标题都在概览里）。
    private func put(_ day: DaySummary) {
        itinerary.day(day.date).update { $0.day = day }
        overview.update { o in o.days = o.days.map { $0.date == day.date ? day : $0 } }
    }

    static func applying(_ patch: [String: JSONValue], to day: DaySummary) -> DaySummary {
        var next = day
        if let city = patch["city"] { next.city = if case .string(let s) = city { s } else { nil } }
        if let title = patch["title"] { next.title = if case .string(let s) = title { s } else { nil } }
        return next
    }

    // MARK: - 路段

    /// `PUT /legs`：有就改，没有就加。改已经有的一段时带它的标识和版本（If-Match），先画出来。
    func saveLeg(_ body: [String: JSONValue], existing: Leg?, date: String, env: AppEnvironment) async -> Outcome {
        legConflict = nil
        let turn = turn
        let day = itinerary.day(date)
        let before = day.value
        if let existing {
            day.update { d in d.legs = d.legs.map { $0.id == existing.id ? LegForm.applying(body, to: existing) : $0 } }
        }
        let bookID = bookID
        let raw = JSONValue.data(body)
        let result = await perform(.saving) { (api) async throws -> (Leg, String?) in
            try await RawJSONBodyMiddleware.$override.withValue(.init(operationID: "upsertLeg", data: raw)) {
                try await api.call {
                    let output = try await $0.upsertLeg(
                        path: .init(bookId: bookID),
                        headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: existing.map { APIClient.ifMatch($0.version) }),
                        // 真正的请求体是上面的 `raw`（能写 null），这里只占个位置。
                        body: .json(.init(date: date, mode: .walk)))
                    switch output {
                    case .ok(let ok): return (try ok.body.json, ok.headers.xChangeSet)
                    case .created(let created): return (try created.body.json, created.headers.xChangeSet)
                    default: throw APIError(status: 0, code: .unknown, message: "unexpected response")
                    }
                }
            }
        }
        switch result {
        case .success(let (saved, changeSetID)):
            day.update { d in d.legs = d.legs.filter { $0.id != saved.id } + [saved] }
            done(Copy.route.legEditor.saved, changeSetID: changeSetID, dates: [date], env: env)
            Task { await refresh([date]) }
            return .done
        case .failure(let e):
            guard e != Self.ownerChanged else { return .failed }
            if let before { day.set(before) }
            // 我以为是新的一段，其实已经有了（别人刚写的，或者我上一次写上了、没等到回答）：服务端回 400 If-Match
            // （契约 IfMatchExistingLeg），里面没有现在的那一段，自己读一遍。
            if existing == nil, e.code == .invalidRequest, e.fields.contains("If-Match") {
                await day.load()
                if day.error == nil, let theirs = day.value?.legs.first(where: { LegForm.sameEnds($0, body) }) {
                    if LegForm.isSame(theirs, body) {
                        env.toasts.show(Copy.route.legEditor.saved)
                        return .done
                    }
                    return ask(turn: turn, env: env) {
                        legConflict = .save(theirs: theirs, body: LegForm.onto(theirs, mine: body, base: nil))
                    }
                }
            }
            // 「还是用我的」只带我改过的。
            return legFailed(e, turn: turn, env: env) { .save(theirs: $0, body: LegForm.onto($0, mine: body, base: existing)) }
        }
    }

    /// 删掉一段（`DELETE /legs/{id}`，带看到的版本）。先从这一天拿掉，不成再放回。
    func removeLeg(_ leg: Leg, env: AppEnvironment) async -> Outcome {
        legConflict = nil
        let turn = turn
        let day = itinerary.day(leg.date)
        let before = day.value
        day.update { d in d.legs.removeAll { $0.id == leg.id } }
        let bookID = bookID
        let result = await perform(.removing) { (api) async throws -> String? in
            try await api.call {
                try await $0.deleteLeg(
                    path: .init(bookId: bookID, legId: leg.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(leg.version)))
                    .noContent.headers.xChangeSet
            }
        }
        switch result {
        case .success(let changeSetID):
            done(Copy.route.legEditor.deleted, changeSetID: changeSetID, dates: [leg.date], env: env)
            Task { await refresh([leg.date]) }
            return .done
        case .failure(let e):
            guard e != Self.ownerChanged else { return .failed }
            if let before { day.set(before) }
            return legFailed(e, turn: turn, env: env) { .delete(theirs: $0) }
        }
    }

    /// 用对方的：这一天的这一段换成对方的（网页 setQueryData legs.map）。
    func useTheirsLeg() -> Leg? {
        guard let theirs = legConflict?.theirs else { return nil }
        itinerary.day(theirs.date).update { d in d.legs = d.legs.map { $0.id == theirs.id ? theirs : $0 } }
        legConflict = nil
        return theirs
    }

    /// 还是用我的：带对方的版本和标识再写一次，或者还是删掉。
    func useMineLeg(env: AppEnvironment) async -> Outcome {
        guard let c = legConflict else { return .failed }
        switch c {
        case .save(let theirs, var body):
            body["leg_id"] = .string(theirs.id)
            return await saveLeg(body, existing: theirs, date: theirs.date, env: env)
        case .delete(let theirs):
            return await removeLeg(theirs, env: env)
        }
    }

    private func legFailed(_ e: APIError, turn: Int, env: AppEnvironment, conflict: (Leg) -> LegConflict) -> Outcome {
        if e.isConflict, let theirs = e.current(as: Leg.self) {
            return ask(turn: turn, env: env) { legConflict = conflict(theirs) }
        }
        return fail(e, turn: turn, env: env)
    }
}
