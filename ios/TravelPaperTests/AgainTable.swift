import Foundation
import Testing
@testable import TravelPaper

/// 「上一次没等到回答，再点一次」的情形表。假服务端（`AgainTests`）和真后端（`RealBackendTests/Again`）用同一张。
/// 每一格都要：App 说记上了，服务端就正好比人看到过的多一笔；没说记上（包括「请核对」），服务端就一笔也没多。
enum AgainTable {
    enum Last: String, CaseIterable, Sendable { case recorded = "记上了，回答丢了", notRecorded = "没记上" }

    /// 再点之前发生了什么。`Unseen`：这台手机没有重读，人看到的还是旧的。
    enum Between: String, CaseIterable, Sendable {
        case nothing = "什么都没有", refreshed = "页面刷新了"
        case removedHere = "这台撤回或删掉", removedThere = "另一台撤回或删掉"
        case removedThereUnseen = "另一台撤回或删掉，这台没刷新"
        case again = "又欠了（花了）同样多", againUnseen = "又欠了同样多，这台没刷新"
        case againConfirmed = "对方确认了上一笔，又欠了同样多"

        var removes: Bool { [.removedHere, .removedThere, .removedThereUnseen].contains(self) }
    }

    enum Transfer: String, CaseIterable, Sendable { case receive = "已收到", mark = "标为已转" }
    /// `direct`、`stored`：把等着的那笔撤回，再原样记一次（有网直接发 / 没网先存着再发）。
    /// `pending`：不撤回，让发件箱自己把等着的那笔再发一次。
    enum Expense: String, CaseIterable, Sendable { case direct = "记一笔，直接发", stored = "记一笔，存着再发", pending = "等着的那笔再发" }

    enum Said: Sendable { case saved, notSaved, noButton }

    struct TransferCell: Sendable, CustomTestStringConvertible {
        let op: Transfer, last: Last, between: Between
        /// App 怎么说；最后服务端有几笔。
        let said: Said, count: Int
        var testDescription: String { "\(op.rawValue) · \(last.rawValue) · \(between.rawValue)" }
    }

    struct ExpenseCell: Sendable, CustomTestStringConvertible {
        let op: Expense, last: Last, between: Between
        let count: Int
        /// 记上过又被删掉、人也没有重新记：不自己加回去，转成「请核对」。
        var asks: Bool { op == .pending && between.removes }
        var testDescription: String { "\(op.rawValue) · \(last.rawValue) · \(between.rawValue)" }
    }

    static let transfers: [TransferCell] = Transfer.allCases.flatMap { op in
        Last.allCases.flatMap { last in
            Between.allCases.compactMap { between in
                transfer(op, last, between).map { TransferCell(op: op, last: last, between: between, said: $0.0, count: $0.1) }
            }
        }
    }

    /// nil：不可能出现。没记上就没有东西可以撤回、可以确认；「对方确认」只有标为已转才有，收款记下就是确认过的。
    private static func transfer(_ op: Transfer, _ last: Last, _ between: Between) -> (Said, Int)? {
        switch (last, between) {
        case (.recorded, .nothing): (.notSaved, 1) // 先重读，看到已经记好了，请人看一眼再点
        case (.recorded, .refreshed): (.noButton, 1) // 建议已经没有了
        case (.recorded, .removedHere), (.recorded, .removedThere), (.recorded, .removedThereUnseen): (.saved, 1)
        // 同额的一笔还在等对方确认时，服务端不让再标一笔：说没标上。
        case (.recorded, .again): op == .receive ? (.saved, 2) : (.notSaved, 1)
        // 人没看到上一次记好了：这次认的就是它，建议里还剩新欠的那一份。
        case (.recorded, .againUnseen): (.saved, 1)
        case (.recorded, .againConfirmed): op == .mark ? (.saved, 2) : nil
        case (.notRecorded, .nothing), (.notRecorded, .refreshed): (.saved, 1)
        // 两份合成一条建议，金额不一样了：点的是新的那条。没刷新时点的还是旧金额，请人看一眼再点。
        case (.notRecorded, .again): (.saved, 1)
        case (.notRecorded, .againUnseen): (.notSaved, 0)
        case (.notRecorded, _): nil
        }
    }

    static let expenses: [ExpenseCell] = Expense.allCases.flatMap { op in
        Last.allCases.flatMap { last in
            Between.allCases.compactMap { between in
                expense(op, last, between).map { ExpenseCell(op: op, last: last, between: between, count: $0) }
            }
        }
    }

    /// 账没有「等对方确认」。`again` 和 `againUnseen`：记一笔本来就是又花了一笔，直接发、存着再发时和「刷新了」「什么都没有」
    /// 是同一件事，不另列；等着的那笔不撤回、另记一笔一样的才是新的一格（看没看到都一样，只列 `again`）。
    private static func expense(_ op: Expense, _ last: Last, _ between: Between) -> Int? {
        switch (last, between) {
        case (_, .againConfirmed), (_, .againUnseen): nil
        case (_, .again): op == .pending ? 2 : nil
        case (_, .nothing): 1
        // 上一次的那笔人看到了，又记一次是另一笔；等着的那笔就是它自己。
        case (.recorded, .refreshed): op == .pending ? 1 : 2
        case (.recorded, _): op == .pending ? 0 : 1
        case (.notRecorded, .refreshed): 1
        case (.notRecorded, _): nil
        }
    }
}
