import Foundation

/// 一笔账按份数拆成每个人的份额（网页 features/ledger/engine/allocate.ts 和 shares.ts 的 allocate、splitWeights、
/// owedShares、paidShares，architecture.md §4.7 的取整规则）。
///
/// 只用来**显示**一笔账里某个人的份额（明细按人筛选时的「…的份额」和合计，网页 pages/ledger/listMath.ts），
/// 以及第 3 段 B 部分对还没发出去的账做估算（网页 features/outbox/estimate.ts）。
/// 余额、结算、预算一律用服务端的回答，这里不算（AGENTS.md 红线 8，任务书第 3 段）。
enum LedgerShares {
    /// 把 `total` 个最小单位按 `weights` 的比例分开（按加入次序排好）。每份先向下取整，剩下的单位从第一份起
    /// 一份一个地给有份的人。各份加起来总等于 `total`；同样的输入总得到同样的结果。负数按绝对值分再取负。
    static func allocate(_ total: Int, _ weights: [Int]) -> [Int] {
        if total < 0 { return allocate(-total, weights).map { $0 == 0 ? 0 : -$0 } }
        let w = weights.map { max(0, $0) }
        let sum = w.reduce(0, +)
        guard sum > 0 else { return weights.map { _ in 0 } }
        // total 和权重都可能接近 2^53，乘积用 128 位算（网页用 BigInt）。商不会超过 total。
        var parts = w.map { x -> Int in
            let product = total.multipliedFullWidth(by: x)
            return sum.dividingFullWidth((high: product.high, low: product.low)).quotient
        }
        var left = total - parts.reduce(0, +)
        var i = 0
        while left > 0 {
            if w[i] > 0 {
                parts[i] += 1
                left -= 1
            }
            i = (i + 1) % parts.count
        }
        return parts
    }

    /// 按加入次序排的同行人标识（不认识的放最后，按标识排），余数总落在同样的人身上。
    static func inJoinOrder(_ ids: [String], members: [Member]) -> [String] {
        let order = Dictionary(members.map { ($0.id, $0.order) }, uniquingKeysWith: { a, _ in a })
        var seen = Set<String>()
        let unique = ids.filter { seen.insert($0).inserted }
        return unique.sorted { a, b in
            let oa = order[a] ?? Int.max, ob = order[b] ?? Int.max
            return oa != ob ? oa < ob : a < b
        }
    }

    /// 每个人在一笔账里的权重：equal、subset 每人 1（equal 没写人时是全体 `everyone`），shares 是份数，
    /// exact 是写的原币金额，personal 只有付款人自己。
    static func splitWeights(_ split: Components.Schemas.Split, payers: [Components.Schemas.Payer],
                             everyone: [String]) -> [String: Int] {
        var w: [String: Int] = [:]
        switch split.mode {
        case .equal:
            for id in split.parts.isEmpty ? everyone : split.parts.map(\.memberId) { w[id] = 1 }
        case .subset:
            for p in split.parts { w[p.memberId] = 1 }
        case .shares:
            for p in split.parts where (p.shares ?? 0) > 0 { w[p.memberId] = p.shares }
        case .exact:
            for p in split.parts where (p.amount ?? 0) > 0 { w[p.memberId] = p.amount }
        case .personal:
            if let p = payers.first { w[p.memberId] = 1 }
        case .unknownValue:
            break // 不认识的分法：不猜每个人多少，只显示服务端给的数
        }
        return w
    }

    /// 按权重分 `total`，按加入次序。只有有权重的人出现在结果里。
    static func splitByWeight(_ total: Int, _ weights: [String: Int], members: [Member]) -> [String: Int] {
        let ids = inJoinOrder(Array(weights.keys), members: members)
        let parts = allocate(total, ids.map { weights[$0] ?? 0 })
        return Dictionary(uniqueKeysWithValues: zip(ids, parts))
    }

    /// 谁该出这笔里的多少（`total` 是换算、扣掉退税之后的结算货币金额）。还没发出去的账（第 3 段 B）没有 `Expense`，
    /// 直接给分法和付款人。
    static func owedShares(split: Components.Schemas.Split, payers: [Components.Schemas.Payer], total: Int,
                           members: [Member], everyone: [String]) -> [String: Int] {
        splitByWeight(total, splitWeights(split, payers: payers, everyone: everyone), members: members)
    }

    static func owedShares(_ expense: Expense, total: Int, members: [Member], everyone: [String]) -> [String: Int] {
        owedShares(split: expense.split, payers: expense.payers, total: total, members: members, everyone: everyone)
    }

    /// 谁垫了这笔里的多少：按各付款人付的原币比例分 `total`（退回来的退税记在付款人身上）。
    static func paidShares(payers: [Components.Schemas.Payer], total: Int, members: [Member]) -> [String: Int] {
        var w: [String: Int] = [:]
        for p in payers { w[p.memberId, default: 0] += p.amount }
        return splitByWeight(total, w, members: members)
    }
}
