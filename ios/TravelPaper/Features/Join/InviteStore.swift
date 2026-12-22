import Foundation
import Observation

typealias InviteCover = Components.Schemas.InviteCover
typealias UnclaimedMember = Components.Schemas.UnclaimedMember

/// 一个邀请链接（网页 api/invites.ts）：封面（没登录也能读；登录后读的才带 `my_book_id`），和接受邀请
/// （认领一个名字，或者用账号的名字加入）。封面不存手机（网页 policy.ts）。
@MainActor
@Observable
final class InviteStore {
    enum Outcome: Equatable {
        /// 进来了（或者本来就在）：去这本书。
        case joined(String)
        /// 挑的名字刚被别人认领了（422 `member_already_claimed`）。
        case taken
        case failed(APIError)
    }

    /// 422 `rule_violation` 里「名字已经被认领」的规则名（网页 MEMBER_ALREADY_CLAIMED）。
    static let alreadyClaimed = "member_already_claimed"

    let token: String
    let cover: Resource<InviteCover>
    private(set) var accepting = false
    /// 封面是给谁读的（没登录是空串）：读的途中换了人，读完再读一次（`my_book_id` 跟着看的人变）。
    @ObservationIgnored private var wanted = ""
    @ObservationIgnored private var loading = false

    @ObservationIgnored private let env: AppEnvironment

    init(token: String, env: AppEnvironment) {
        self.token = token
        self.env = env
        let api = env.api
        cover = Resource(key: ["invite", token], cache: env.cache) { () async throws(APIError) -> InviteCover in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getInviteCover(path: .init(token: token)).ok.body.json }
        }
    }

    /// 读封面。不挂在页面的 `.task` 上：登录状态一变页面就换，挂着的请求会被取消，读到的就成了「没有网络」。
    func load(for account: String?) {
        wanted = account ?? ""
        guard !loading else { return }
        loading = true
        Task {
            var done: String
            repeat {
                done = wanted
                await cover.load()
            } while done != wanted
            loading = false
        }
    }

    /// 接受邀请：带 `member_id` 是认领那个名字，不带是用账号的名字加入。已经在书里时服务端直接给回身份。
    func accept(_ member: UnclaimedMember?) async -> Outcome {
        guard !accepting else { return .failed(APIError(status: 0, code: .unknown, message: "busy")) }
        guard let api = env.api else { return .failed(.network) }
        accepting = true
        defer { accepting = false }
        let token = token
        let body = Components.Schemas.AcceptInviteInput(memberId: member?.id)
        do {
            let result = try await api.call { client -> Components.Schemas.AcceptInviteResult in
                let out = try await client.acceptInvite(
                    path: .init(token: token),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(body))
                if case .created(let created) = out { return try created.body.json }
                return try out.ok.body.json
            }
            Haptics.success()
            return .joined(result.bookId)
        } catch {
            if error.code == .ruleViolation, error.rule == Self.alreadyClaimed { return .taken }
            return .failed(error)
        }
    }
}

/// 邀请封面上的几句话（网页 copy/join.ts 里带判断的 invitedBy、span、alreadyIn，导出时只有一支或没导出）。
enum InviteCopy {
    static func invitedBy(_ name: String) -> String {
        name.isEmpty ? Copy.ios.join.invitedBySomeone : Copy.join.invitedBy(name)
    }

    /// 「12/10 周四 – 12/14 周一 · 4 晚」，当天来回的是「12/10 周四 · 当天往返」。
    static func span(start: String, end: String) -> String {
        let nights = DateText.daysBetween(start, end)
        return nights > 0 ? Copy.ios.join.span(DateText.dayLabel(start), DateText.dayLabel(end), nights)
            : Copy.ios.join.spanSameDay(DateText.dayLabel(start))
    }

    /// 「阿树、小禾已经在书里了」；书里还没有登录过的人时不说。
    static func alreadyIn(_ names: [String]) -> String {
        names.isEmpty ? "" : Copy.ios.join.alreadyIn(names.joined(separator: "、"))
    }

    /// 认领那一步按钮上的字：正在进入、我是团团、以 新朋友 的身份进入。
    static func enter(picked: UnclaimedMember?, me: String, busy: Bool) -> String {
        let t = Copy.join.claim.self
        if busy { return t.entering }
        return picked.map { t.enterAs($0.name) } ?? t.enterNew(me)
    }

    /// 按钮下面那一句：认领谁会怎样、用账号的名字会怎样、还没选。
    static func hint(picked: UnclaimedMember?, asNew: Bool, me: String) -> String {
        let t = Copy.join.claim.self
        if let picked { return t.hintClaim(picked.name) }
        return asNew ? t.hintNew(me) : t.hintNone
    }
}
