import Foundation

/// 撤回一组改动（`POST /books/{id}/changes/{change_set_id}/revert`），每一页的「撤回」都用它。
/// 对照网页 api/changes.ts 的 useRevertChangeSet 和 features/changes/revertMessage.ts。
enum ChangeSets {
    /// 撤回整组，返回撤回提示的文字。
    static func revert(_ changeSetID: String, bookID: String, api: APIClient) async throws(APIError) -> String {
        message(try await revertOps(changeSetID, opIDs: nil, bookID: bookID, api: api).outcomes)
    }

    /// 一次撤回的结果：每一处撤回了还是跳过了，以及撤回本身的改动组（响应头 `X-Change-Set`，全跳过时没有）。
    struct Reverted: Equatable, Sendable {
        let results: [OpOutcome]
        let changeSet: String?

        var outcomes: [Outcome] { results.map(\.outcome) }
        var revertedCount: Int { results.filter { $0.outcome == .reverted }.count }
        var skippedIDs: [String] { results.filter { $0.outcome != .reverted }.map(\.opID) }
    }

    struct OpOutcome: Equatable, Sendable {
        let opID: String
        let outcome: Outcome
    }

    /// 撤回整组（`opIDs` 为 nil）或其中几处（网页 useRevertOps）。撤回本身也是一组改动，可以再撤回。
    static func revertOps(_ changeSetID: String, opIDs: [String]?, bookID: String,
                          api: APIClient) async throws(APIError) -> Reverted {
        let (result, header) = try await api.call {
            let ok = try await $0.revertChangeSet(
                path: .init(bookId: bookID, changeSetId: changeSetID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                body: .json(.init(opIds: opIDs))
            ).ok
            return (try ok.body.json, ok.headers.xChangeSet)
        }
        return Reverted(results: opOutcomes(result), changeSet: header)
    }

    enum Outcome: Equatable, Sendable {
        case reverted
        case skipped(settled: Bool)
    }

    /// 不认识的结果不算撤回了，也不说是因为结清（契约以后新增的 outcome）。
    static func outcomes(_ result: Components.Schemas.RevertResult) -> [Outcome] {
        switch result {
        case .case1(let r):
            r.results.map {
                switch $0 {
                case .RevertedOp: .reverted
                case .SkippedOp(let s): .skipped(settled: s.reason == .settled)
                case .UnknownVariant: .skipped(settled: false)
                }
            }
        case .case2(let r):
            r.results.map { .skipped(settled: $0.reason == .settled) }
        }
    }

    static func message(_ result: Components.Schemas.RevertResult) -> String { message(outcomes(result)) }

    static func opOutcomes(_ result: Components.Schemas.RevertResult) -> [OpOutcome] {
        switch result {
        case .case1(let r):
            r.results.compactMap {
                switch $0 {
                case .RevertedOp(let op): OpOutcome(opID: op.opId, outcome: .reverted)
                case .SkippedOp(let s): OpOutcome(opID: s.opId, outcome: .skipped(settled: s.reason == .settled))
                case .UnknownVariant(let v): v.text("op_id").map { OpOutcome(opID: $0, outcome: .skipped(settled: false)) }
                }
            }
        case .case2(let r):
            r.results.map { OpOutcome(opID: $0.opId, outcome: .skipped(settled: $0.reason == .settled)) }
        }
    }

    /// 撤回之后说什么：全撤回了、有几处没撤回、都没撤回；跳过的里有因为账已结清的另说（revertMessage.ts）。
    static func message(_ outcomes: [Outcome]) -> String {
        let skipped = outcomes.compactMap { if case .skipped(let settled) = $0 { settled } else { nil } }
        if skipped.isEmpty { return Copy.common.revert.done }
        let settled = skipped.contains(true)
        if skipped.count == outcomes.count { return settled ? Copy.common.revert.noneSettled : Copy.common.revert.none }
        return settled ? Copy.common.revert.someSettled : Copy.common.revert.some
    }
}
