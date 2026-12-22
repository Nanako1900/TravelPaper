import Foundation

/// 怎么结清里的一笔转账（契约 Transfer 的两种：还没入库的建议，和已转、已收到的记录），摊平成一个结构。
struct LedgerTransfer: Hashable, Sendable {
    /// `unknown`：这一版不认识的状态，只显示谁给谁多少，不给按钮。
    enum Status: String, Sendable { case suggested, sent, confirmed, unknown }

    let id: String?
    let from: String
    let to: String
    let amount: MoneyValue
    let status: Status
    let version: Int?
    let updatedBy: String?

    /// 不认识的一种转账，连谁给谁多少都读不出时是 nil（那一行不画）。
    init?(_ t: Components.Schemas.Transfer) {
        switch t {
        case .case1(let s):
            self.init(id: nil, from: s.fromMemberId, to: s.toMemberId, amount: s.amount.value, status: .suggested,
                      version: nil, updatedBy: nil)
        case .StoredTransfer(let s): self.init(s)
        case .UnknownVariant(let v):
            guard let from = v.text("from_member_id"), let to = v.text("to_member_id"),
                  let money = v.object("amount"), let amount = money["amount"] as? Int,
                  let currency = money["currency"] as? String else { return nil }
            self.init(id: v.text("id"), from: from, to: to, amount: MoneyValue(amount: amount, currency: currency),
                      status: .unknown, version: nil, updatedBy: nil)
        }
    }

    init(_ s: StoredTransfer) {
        self.init(id: s.id, from: s.fromMemberId, to: s.toMemberId, amount: s.amount.value,
                  status: s.status == .confirmed ? .confirmed : .sent, version: s.version, updatedBy: s.updatedByMemberId)
    }

    init(id: String?, from: String, to: String, amount: MoneyValue, status: Status, version: Int?, updatedBy: String?) {
        self.id = id
        self.from = from
        self.to = to
        self.amount = amount
        self.status = status
        self.version = version
        self.updatedBy = updatedBy
    }

    /// 同一个人给同一个人（一对人之间最多建议一笔）。
    func samePeople(_ other: LedgerTransfer) -> Bool { from == other.from && to == other.to }

    /// 一行的标识：记录用自己的 id，建议用位置和两个人（网页 SettleSection 的 keyOf）。
    func key(_ index: Int) -> String { id ?? "suggested-\(index)-\(from)-\(to)" }
}

/// 一次转账写入（网页 api/ledger.ts 的 TransferWrite）。`onBehalfOf` 只影响说法（「已替团团标为已转」）。
enum TransferWrite: Hashable, Sendable {
    /// 标为已转：付款人自己，或者替一个没人认领、已经退出的付款人。
    case mark(LedgerTransfer, onBehalfOf: String?)
    /// 确认收到：收款人自己，或者替一个没有账号、已经不在书里的收款人。
    case confirm(LedgerTransfer, onBehalfOf: String?)
    /// 撤回一笔没人确认的已转，或者撤回自己标的一步结清、自己记的收款。
    case cancel(LedgerTransfer, onBehalfOf: String?)
    /// 收款人本人直接记「已收到」（契约 recordTransferReceived）：付款人不用先标。
    case receive(LedgerTransfer)

    var transfer: LedgerTransfer {
        switch self {
        case .mark(let t, _), .confirm(let t, _), .cancel(let t, _), .receive(let t): t
        }
    }

    var onBehalfOf: String? {
        switch self {
        case .mark(_, let n), .confirm(_, let n), .cancel(_, let n): n
        case .receive: nil
        }
    }

    /// 同样的操作，换成对方的版本（冲突时「还是…」）。
    func on(_ transfer: LedgerTransfer) -> TransferWrite {
        switch self {
        case .mark(_, let n): .mark(transfer, onBehalfOf: n)
        case .confirm(_, let n): .confirm(transfer, onBehalfOf: n)
        case .cancel(_, let n): .cancel(transfer, onBehalfOf: n)
        case .receive: .receive(transfer)
        }
    }

    var isCancel: Bool { if case .cancel = self { true } else { false } }
    var isReceive: Bool { if case .receive = self { true } else { false } }
    /// 带着看到的版本写，会有版本冲突。标为已转和「已收到」是新记一笔，没有版本。
    var hasVersion: Bool {
        switch self {
        case .confirm, .cancel: true
        case .mark, .receive: false
        }
    }
}

/// 谁能对一笔转账做什么（网页 SettleSection 的 RowAction、MarkAction，契约 markTransferSent / confirmTransfer /
/// cancelTransfer 0.7.0）：
/// - 标为已转：付款人；付款人没账号或者不在书里了时谁都可以，收款人是这样的人时一步就结清。
/// - 确认收到：收款人；收款人没账号或者不在书里了时谁都可以。
/// - 撤回已转：付款人或者标的人；付款人不在书里了时谁都可以。
/// - 撤回一步结清：只有标的人。页面只在这笔没改过（版本 1、`updated_by_member_id`）时知道是谁标的。
/// - 已收到：收款人自己，付款人标没标都行（iOS 03 第二部分 C）。新记下的是一步结清，记的人能撤回；
///   碰上对方已经标过的同样一笔，是替那一笔确认，不能撤回。
enum TransferLogic {
    struct Action: Hashable {
        enum Style: Hashable { case accent, secondary }
        let title: String
        let write: TransferWrite
        let style: Style
    }

    /// 一行下面写什么、有哪些按钮。
    struct Row: Hashable {
        /// 「等团团标为已转」：轮不到我。
        var waiting: String?
        /// 按钮上面的小字（替谁标、为什么一步结清）。
        var hints: [String] = []
        var actions: [Action] = []
    }

    /// 没认领的名字，或者已经不在书里的人。
    static func away(_ m: Member?) -> Bool { m.map { !$0.claimed || $0.status != .active } ?? false }
    static func departed(_ m: Member?) -> Bool { m.map { $0.status != .active } ?? false }

    static func row(_ x: LedgerTransfer, me: String, members: [Member], archived: Bool) -> Row {
        guard !archived else { return Row() }
        let from = members.first { $0.id == x.from }
        let to = members.first { $0.id == x.to }
        switch x.status {
        case .suggested: return mark(x, me: me, from: from, to: to, members: members)
        case .confirmed:
            guard x.version == 1, x.updatedBy == me else { return Row() }
            if x.to == me {
                return Row(hints: [Copy.ios.ledger.receivedHint],
                           actions: [Action(title: Copy.ios.ledger.receivedCancel, write: .cancel(x, onBehalfOf: nil),
                                            style: .secondary)])
            }
            return Row(hints: [Copy.peopleMore.settle.cancelOneStepHint],
                       actions: [Action(title: Copy.ledger.settle.cancelSent, write: .cancel(x, onBehalfOf: nil),
                                        style: .secondary)])
        case .sent: return sent(x, me: me, from: from, to: to)
        case .unknown: return Row()
        }
    }

    private static func mark(_ x: LedgerTransfer, me: String, from: Member?, to: Member?, members: [Member]) -> Row {
        if x.to == me {
            return Row(actions: [Action(title: Copy.ios.ledger.received, write: .receive(x), style: .accent)])
        }
        let t = Copy.ledger.settle.self
        let forOther = from.map { $0.id != me && away($0) } ?? false
        guard x.from == me || forOther else {
            return Row(waiting: t.waitMark(LedgerLogic.nameOf(x.from, me: me, members: members)))
        }
        var row = Row()
        if forOther, let from {
            row.hints.append(from.status == .active ? t.markForHint(from.name) : t.markForLeftHint(from.name))
        }
        if away(to), let to {
            row.hints.append(to.status == .active ? t.oneStep(to.name) : t.oneStepLeft(to.name))
        }
        let by = forOther ? from?.name : nil
        row.actions = [Action(title: by.map(t.markFor) ?? t.markSent, write: .mark(x, onBehalfOf: by), style: .accent)]
        return row
    }

    private static func sent(_ x: LedgerTransfer, me: String, from: Member?, to: Member?) -> Row {
        let more = Copy.peopleMore.settle.self
        let confirmFor = x.to != me && away(to) ? to : nil
        let mine = x.from == me || x.updatedBy == me
        let cancelFor = !mine && departed(from) ? from : nil
        var row = Row()
        if let c = confirmFor {
            row.hints.append(c.status == .active ? more.confirmForUnclaimedHint(c.name) : more.confirmForHint(c.name))
        }
        if let c = cancelFor { row.hints.append(more.cancelForHint(c.name)) }
        if x.to == me || confirmFor != nil {
            row.actions.append(Action(title: confirmFor.map { more.confirmFor($0.name) } ?? Copy.ledger.settle.confirm,
                                      write: .confirm(x, onBehalfOf: confirmFor?.name), style: .accent))
        }
        if mine || cancelFor != nil {
            row.actions.append(Action(title: cancelFor.map { more.cancelFor($0.name) } ?? Copy.ledger.settle.cancelSent,
                                      write: .cancel(x, onBehalfOf: cancelFor?.name), style: .secondary))
        }
        return row
    }

    /// 写成之后的提示（网页 useTransferActions 的 doneMessage）。`done`：这笔已经结清（一步结清）；
    /// `existing`：「已收到」确认的是 `payer` 名下早就标过的一笔，不是新记的。
    static func doneMessage(_ w: TransferWrite, done: Bool, existing: Bool = false, payer: String = "") -> String {
        let t = Copy.ledger.settle.toast.self
        let more = Copy.peopleMore.settle.self
        switch w {
        case .mark(_, let by): return done ? t.markDone : by.map(t.markFor) ?? t.mark
        case .confirm(_, let by): return by.map(more.toastConfirmFor) ?? t.confirm
        case .cancel(let x, _) where x.status == .confirmed && x.updatedBy == x.to: return Copy.ios.ledger.receivedCancelled
        case .cancel(_, let by): return by.map(more.toastCancelFor) ?? t.cancel
        case .receive: return existing ? Copy.ios.ledger.receivedExisting(payer) : Copy.ios.ledger.receivedNew
        }
    }

    /// 行右边的状态：已收到（绿）、已转等谁确认（琥珀）。
    static func status(_ x: LedgerTransfer, me: String, members: [Member]) -> StatusTag? {
        switch x.status {
        case .suggested: nil
        case .confirmed: StatusTag(text: Copy.ledger.settle.confirmed, tone: .done)
        case .sent: StatusTag(text: Copy.ledger.settle.waitConfirm(LedgerLogic.nameOf(x.to, me: me, members: members)),
                              tone: .attention)
        case .unknown: StatusTag(text: Copy.ios.unknown.value)
        }
    }
}
