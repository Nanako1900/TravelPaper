import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 「上一次没等到回答，再点一次」对着真的后端走一遍整张表（`AgainTable`，和假服务端的 `AgainTests` 是同一张）。
    @Suite(.serialized) @MainActor struct Again {
        /// 一格开一本书，几十本：用另一个人登录，不把阿树的「我的旅书」第一页占满（别的组要在里面找示例之旅）。
        private static var me: RealPhone?

        private func book() async throws -> RealTrip {
            let me: RealPhone
            if let shared = Self.me { me = shared } else { me = try await RealPhone.signedIn("阿岚") }
            Self.me = me
            return try await RealTrip.make("示例之旅：再点一次", phones: (me: me, friend: try await RealTrip.pair().friend))
        }

        // MARK: - 转账

        @Test(arguments: AgainTable.transfers) func transfer(_ cell: AgainTable.TransferCell) async throws {
            let trip = try await book(), env = trip.me.env, ledger = trip.store.ledger, receiving = cell.op == .receive
            func spend() async throws {
                try await (receiving ? trip.me : trip.friend).call(.post, "\(trip.path)/expenses", [
                    "amount": .object(["amount": .int(9000), "currency": .string("CNY")]), "category": .string("food")])
            }
            func ours(_ x: LedgerTransfer) -> Bool {
                receiving ? x.from == trip.friendID && x.to == trip.meID : x.from == trip.meID && x.to == trip.friendID
            }
            func listed() -> [LedgerTransfer] { (ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init) ?? []).filter(ours) }
            func stored() async throws -> [JSONValue] {
                try await trip.friend.call(.get, "\(trip.path)/settlement")["transfers"].array.filter { $0["id"].text != nil }
            }
            func write(_ x: LedgerTransfer) -> TransferWrite { receiving ? .receive(x) : .mark(x, onBehalfOf: nil) }
            func removeElsewhere() async throws {
                // 同一个人的另一台手机。
                let x = try #require(try await stored().first)
                try await trip.me.call(.delete, "\(trip.path)/transfers/\(x["id"].text ?? "")", version: x["version"].int)
            }

            try await spend()
            await ledger.loadPage(filters: LedgerFilters())
            try await RealBackend.next(cell.last == .recorded ? .lose : .refuse, "POST", receiving ? "/received$" : "/transfers$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await ledger.transfer("k", write(try #require(listed().first)), env: env) != .saved)
            try await RealBackend.reset()
            #expect(try await stored().count == (cell.last == .recorded ? 1 : 0))

            switch cell.between {
            case .nothing: break
            case .refreshed: await ledger.reload()
            case .removedHere:
                await ledger.reload()
                #expect(await ledger.transfer("k", .cancel(try #require(listed().first { $0.id != nil }), onBehalfOf: nil), env: env) == .saved)
            case .removedThere:
                await ledger.reload()
                try await removeElsewhere()
                await ledger.reload()
            case .removedThereUnseen: try await removeElsewhere()
            case .again:
                await ledger.reload()
                try await spend()
                await ledger.reload()
            case .againUnseen: try await spend()
            case .againConfirmed:
                await ledger.reload()
                let x = try #require(try await stored().first)
                try await trip.friend.call(.post, "\(trip.path)/transfers/\(x["id"].text ?? "")/confirm", [:], version: x["version"].int)
                try await spend()
                await ledger.reload()
            }

            let seen = listed().filter { $0.id != nil }.count, had = try await stored().count
            guard let button = listed().first(where: { $0.id == nil }) else {
                #expect(cell.said == .noButton && had == cell.count)
                return
            }
            env.toasts.dismiss()
            let out = await ledger.transfer("k", write(button), env: env), now = try await stored().count
            #expect((out == .saved) == (cell.said == .saved), "\(out)")
            #expect(now == cell.count)
            #expect(now == (out == .saved ? seen + 1 : had), "说的和服务端对不上")
            let good = receiving ? Copy.ios.ledger.receivedNew : TransferLogic.doneMessage(write(button), done: false)
            #expect((env.toasts.current?.message == good) == (out == .saved), "\(env.toasts.current?.message ?? "没有提示")")
        }

        // MARK: - 记一笔

        @Test(arguments: AgainTable.expenses) func expense(_ cell: AgainTable.ExpenseCell) async throws {
            let trip = try await book(), env = trip.me.env, outbox = env.outbox, ledger = trip.store.ledger
            await ledger.reload()
            func record() async throws -> ExpenseSheetModel {
                let model = try trip.expense("1200", "午饭")
                await model.submit(ledger: ledger, env: env) {}
                return model
            }
            func removeElsewhere() async throws {
                let e = try #require(try await trip.expenses().first)
                try await trip.me.call(.delete, "\(trip.path)/expenses/\(e["id"].text ?? "")", version: e["version"].int)
            }
            try await RealBackend.next(cell.last == .recorded ? .lose : .refuse, "POST", "/expenses$")
            let key = try #require(try await record().queued?.key)
            #expect(try await trip.expenses().count == (cell.last == .recorded ? 1 : 0))

            if cell.between != .nothing, cell.between != .removedThereUnseen { await ledger.reload() }
            switch cell.between {
            case .removedHere:
                guard case .saved = await ledger.deleteExpense(try #require(ledger.expenses.value?.items.first), env: env) else {
                    Issue.record("没删掉"); return
                }
                await ledger.reload()
            case .removedThere:
                try await removeElsewhere()
                await ledger.reload()
            case .removedThereUnseen: try await removeElsewhere()
            default: break
            }

            let seen = ledger.listedExpenses.count
            if cell.op == .pending {
                if cell.between == .again { #expect(try await record().saved != nil) }
            } else {
                #expect(outbox.withdraw(key) == .removed)
                if cell.op == .stored { await trip.me.offline(true) }
                let model = try await record()
                #expect(cell.op == .stored ? model.queued != nil : model.saved != nil)
                if cell.op == .stored { await trip.me.offline(false) }
            }
            await outbox.run(force: true)
            if cell.asks {
                #expect(outbox.mine(in: trip.id).map(\.state) == [.check] && outbox.mine(in: trip.id).first?.removed == true)
                #expect(outbox.discard(key))
            }
            await eventuallyReal("都发出去") { outbox.mine(in: trip.id).isEmpty }
            let now = try await trip.expenses().count
            #expect(now == cell.count, "服务端有 \(now) 笔")
            if cell.op != .pending { #expect(now == seen + 1, "说的和服务端对不上") }
        }

        /// 我记的一笔其实到了、回答丢了；小禾在她手机上当成记重了删掉；我的手机联上网自动同步：不加回去，等我决定。
        /// 关掉重开还在等；点了再记，只多一笔，小票跟着；点丢掉，一笔也没有。
        @Test(arguments: [true, false]) func whatAFriendRemovedIsNotAddedBack(_ again: Bool) async throws {
            let me = try await RealPhone.signedIn("阿岚"), friend = try await RealTrip.pair().friend
            let trip = try await RealTrip.make("示例之旅：删掉的", phones: (me: me, friend: friend))
            try await RealBackend.next(.lose, "POST", "/expenses$")
            let model = try trip.expense("1200", "午饭")
            model.receipt = ReceiptFile(data: SamplePhotos.make(width: 320, height: 240, rgb: (210, 170, 120), type: .jpeg)!, name: "小票.jpg", type: "image/jpeg")
            await model.submit(ledger: trip.store.ledger, env: me.env) {}
            let key = try #require(model.queued?.key), e = try #require(try await friend.list("\(trip.path)/expenses").first)
            try await friend.call(.delete, "\(trip.path)/expenses/\(e["id"].text ?? "")", version: e["version"].int)
            // 断网时又记了一笔，排在后面；网络回来自动同步。
            await me.offline(true)
            await (try trip.expense("1300", "晚饭")).submit(ledger: trip.store.ledger, env: me.env) {}
            await me.offline(false)
            await eventuallyReal("后面那笔发出去") { me.env.outbox.mine(in: trip.id).count == 1 }
            func names() async throws -> [String?] { try await friend.list("\(trip.path)/expenses").map { $0["description"].text } }
            #expect(try await names() == ["晚饭"], "删了又冒出来")

            try await me.relaunch()
            await me.env.outbox.run(force: true)
            let item = try #require(me.env.outbox.mine(in: trip.id).first)
            #expect(item.key == key && item.state == .check && item.removed == true && item.receipt != nil)
            #expect(try await names() == ["晚饭"])

            if again { me.env.outbox.retry(key) } else { #expect(me.env.outbox.discard(key)) }
            await me.env.outbox.run(force: true)
            await eventuallyReal("都发出去") { me.env.outbox.mine(in: trip.id).isEmpty }
            await me.env.outbox.run(force: true)
            let all = try await friend.list("\(trip.path)/expenses"), lunch = all.filter { $0["description"].text == "午饭" }
            #expect(all.count == (again ? 2 : 1) && lunch.count == (again ? 1 : 0))
            if again { #expect(lunch.first?["attachment_ids"].array.count == 1, "小票没跟过去") }
        }

        /// 小禾标过的一笔（列表里早就有它），我点「已收到」确认了它、回答丢了：再点认的还是它，不另记一笔。
        @Test func confirmingWhatThePayerMarkedIsNotRecordedTwice() async throws {
            let trip = try await book(), ledger = trip.store.ledger
            for i in 0..<2 {
                try await trip.me.call(.post, "\(trip.path)/expenses", [
                    "amount": .object(["amount": .int(9000), "currency": .string("CNY")]), "category": .string("food")])
                if i == 0 {
                    try await trip.friend.call(.post, "\(trip.path)/transfers", [
                        "from_member_id": .string(trip.friendID), "to_member_id": .string(trip.meID),
                        "amount": .object(["amount": .int(3000), "currency": .string("CNY")])])
                }
            }
            await ledger.reload()
            func listed() -> [LedgerTransfer] {
                (ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init) ?? []).filter { $0.from == trip.friendID && $0.to == trip.meID }
            }
            let owed = try #require(listed().first { $0.id == nil })
            #expect(owed.amount.amount == 3000 && listed().contains { $0.status == .sent })
            try await RealBackend.next(.lose, "POST", "/received$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await ledger.transfer("k", .receive(owed), env: trip.me.env) != .saved)
            try await RealBackend.reset()
            #expect(await ledger.transfer("k", .receive(owed), env: trip.me.env) == .saved)
            #expect(listed().filter { $0.id != nil }.map(\.status) == [.confirmed], "多记了一笔")
            #expect(trip.me.env.toasts.current?.message == Copy.ios.ledger.receivedExisting("小禾"))
        }
    }
}
