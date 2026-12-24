import Foundation

/// 没等到回答的转账写入：不知道服务端记上没有。再点一次时用同一个幂等键（api.md「幂等」），不会标两次；
/// 而且先重读一遍怎么结清，让人看着现在的样子再点。放在 `Outbox` 上，离开这本书再回来还在。
@MainActor
final class TransferTries {
    /// 同一次写入：谁、哪本书、做什么、哪一笔的哪一版（建议没有编号，用两个人和金额）。
    struct Write: Hashable {
        let owner: String?
        let bookID: String
        let action: String
        let id: String?
        let version: Int?
        let from: String
        let to: String
        let amount: Int
        let currency: String

        init(_ w: TransferWrite, owner: String?, bookID: String) {
            let x = w.transfer
            self.owner = owner
            self.bookID = bookID
            action = switch w {
            case .mark: "mark"
            case .confirm: "confirm"
            case .cancel: "cancel"
            case .receive: "receive"
            }
            id = x.id
            version = x.version
            from = x.from
            to = x.to
            amount = x.amount.amount
            currency = x.amount.currency
        }
    }

    private var keys: [Write: (key: String, at: Date)] = [:]
    /// 失败之后还没重读成功的书。
    private var stale: Set<String> = []

    /// 这一次写入的键：上次没等到回答的接着用（服务端记得一天，过了就换新的）。
    func key(for write: Write, now: Date = Date()) -> String {
        if let old = keys[write], now.timeIntervalSince(old.at) < OutboxSync.replayWindow { return old.key }
        let key = APIClient.idempotencyKey()
        keys[write] = (key, now)
        return key
    }

    /// 上次发过、没等到回答：再发用的还是那个键。
    func isUnanswered(_ write: Write) -> Bool { keys[write] != nil }

    /// 有了回答（记上了，或者被拒收）：下一次是另一次写入。
    func answered(_ write: Write) { keys[write] = nil }

    func needsReread(_ bookID: String) -> Bool { stale.contains(bookID) }
    func setNeedsReread(_ bookID: String, _ needs: Bool) {
        if needs { stale.insert(bookID) } else { stale.remove(bookID) }
    }
}
