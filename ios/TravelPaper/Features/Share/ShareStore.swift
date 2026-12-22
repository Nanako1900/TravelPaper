import Foundation
import Observation

/// 只读链接的设置（网页 api/share.ts、pages/share/useShareActions.ts，产品设计 §7.5）。一本书一个，挂在 `BookStore.share` 上。
///
/// 链接本身就是钥匙：谁拿到谁能看。只在内存里（`CacheKey.share` 不在白名单，和网页 policy.ts 一样），不进日志。
/// 写入带设置自己的版本（If-Match，从没保存过是 "0"）和 X-TP-CSRF，契约里没有幂等键。归档的书照样能改（契约 setShare）。
@MainActor
@Observable
final class ShareStore {
    struct Conflict: Equatable {
        let patch: ShareLogic.Patch
        let theirs: ShareSettings
    }

    enum Outcome: Equatable { case done, conflict, failed, busy }

    let bookID: String
    let settings: Resource<ShareSettings>
    /// 正在写的补丁（换新链接的按钮据此转圈）。
    private(set) var pending: ShareLogic.Patch?
    private(set) var conflict: Conflict?

    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        let api = env.api
        settings = Resource(key: .share(bookID), cache: env.cache) { () async throws(APIError) -> ShareSettings in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getShare(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    var busy: Bool { pending != nil }

    /// 改几样。`undoing`：这次本身是撤回（不再给「撤回」）。
    @discardableResult
    func run(_ patch: ShareLogic.Patch, on current: ShareSettings, undoing: Bool = false) async -> Outcome {
        guard pending == nil else { return .busy }
        guard let api = env.api else { return fail(.network) }
        conflict = nil
        pending = patch
        defer { pending = nil }
        let bookID = bookID, ifMatch = APIClient.ifMatch(current.version)
        do {
            let saved = try await BookPagesStore.replacing("setShare", JSONValue.data(patch)) {
                () async throws(APIError) -> ShareSettings in
                try await api.call {
                    try await $0.setShare(path: .init(bookId: bookID),
                                          headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch),
                                          // 真正的请求体是 `patch`（能写 null），这里只占个位置。
                                          body: .json(.init())).ok.body.json
                }
            }
            settings.set(saved)
            Haptics.success()
            if undoing {
                env.toasts.show(Copy.common.revert.done)
            } else {
                env.toasts.show(ShareLogic.done(patch), undo: undoAction(ShareLogic.undo(current, patch), on: saved))
            }
            return .done
        } catch {
            if error.isConflict, let theirs = error.current(as: ShareSettings.self) {
                conflict = Conflict(patch: patch, theirs: theirs)
                // 页面马上换成服务端现在的：旧的链接可能已经换掉了，不能让人照着发出去。
                settings.set(theirs)
                // 从提示里撤回时人可能已经不在这一页了：也说一句，不让「正在撤回」悄悄消失。
                if undoing { env.toasts.show(ErrorText.text(for: error, offline: false)) }
                return .conflict
            }
            return fail(error)
        }
    }

    /// 提示里的「撤回」：把原来的值写回去。撤不回的（开关链接、换链接）没有。
    private func undoAction(_ back: ShareLogic.Patch?, on saved: ShareSettings) -> (@MainActor () async -> Void)? {
        guard let back else { return nil }
        // 不用 weak：离开这本书之后提示还在，点「撤回」要真的撤回（提示走了就放开）。
        return { await self.run(back, on: saved, undoing: true) }
    }

    /// 用对方的：页面上已经是服务端现在的设置，丢掉我的。
    func useTheirs() { conflict = nil }

    /// 还是用我的：同样的补丁带对方的版本再发，对方改的别的几样留着。
    @discardableResult
    func useMine() async -> Outcome {
        guard let c = conflict else { return .busy }
        let outcome = await run(c.patch, on: c.theirs)
        if outcome == .failed { conflict = c }
        return outcome
    }

    func dismissConflict() { conflict = nil }

    private func fail(_ error: APIError) -> Outcome {
        env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        return .failed
    }
}
