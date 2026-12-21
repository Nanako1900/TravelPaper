import Foundation

/// 撤回一组改动（`POST /books/{id}/changes/{change_set_id}/revert`），每一页的「撤回」都用它。
/// 对照网页 api/changes.ts 的 useRevertChangeSet 和 features/changes/revertMessage.ts。
enum ChangeSets {
    /// 撤回整组，返回撤回提示的文字。
    static func revert(_ changeSetID: String, bookID: String, api: APIClient) async throws(APIError) -> String {
        let result = try await api.call {
            try await $0.revertChangeSet(
                path: .init(bookId: bookID, changeSetId: changeSetID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey())
            ).ok.body.json
        }
        return message(result)
    }

    enum Outcome: Equatable, Sendable {
        case reverted
        case skipped(settled: Bool)
    }

    static func outcomes(_ result: Components.Schemas.RevertResult) -> [Outcome] {
        switch result {
        case .case1(let r):
            r.results.map {
                switch $0 {
                case .RevertedOp: .reverted
                case .SkippedOp(let s): .skipped(settled: s.reason == .settled)
                }
            }
        case .case2(let r):
            r.results.map { .skipped(settled: $0.reason == .settled) }
        }
    }

    static func message(_ result: Components.Schemas.RevertResult) -> String { message(outcomes(result)) }

    /// 撤回之后说什么：全撤回了、有几处没撤回、都没撤回；跳过的里有因为账已结清的另说（revertMessage.ts）。
    static func message(_ outcomes: [Outcome]) -> String {
        let skipped = outcomes.compactMap { if case .skipped(let settled) = $0 { settled } else { nil } }
        if skipped.isEmpty { return Copy.common.revert.done }
        let settled = skipped.contains(true)
        if skipped.count == outcomes.count { return settled ? Copy.common.revert.noneSettled : Copy.common.revert.none }
        return settled ? Copy.common.revert.someSettled : Copy.common.revert.some
    }
}
