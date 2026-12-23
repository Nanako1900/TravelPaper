import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 账本对着真的后端（iOS 03 第二部分 C）：收款人直接记收款，退税的两个口径。
    @Suite(.serialized) @MainActor struct Receipts {
        /// 新的一本书，两台手机共用。书名不叫「示例之旅」：读示例书的那组按书名找。
        private func newBook() async throws -> RealTrip {
            try await RealTrip.make("示例之旅：收款", phones: try await RealTrip.pair())
        }

        /// 我付了 90.00 元，小禾该给我 `owed`。
        private func trip() async throws -> (RealTrip, LedgerTransfer) {
            let trip = try await newBook()
            try await trip.me.call(.post, "\(trip.path)/expenses", [
                "amount": .object(["amount": .int(9000), "currency": .string("CNY")]), "category": .string("food")])
            await trip.store.ledger.loadPage(filters: LedgerFilters())
            return (trip, try #require(transfers(trip.store).first { $0.from == trip.friendID && $0.to == trip.meID }))
        }

        private func transfers(_ store: BookStore) -> [LedgerTransfer] {
            store.ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init) ?? []
        }

        private func receive(_ trip: RealTrip, _ x: LedgerTransfer) async -> LedgerStore.Outcome {
            await trip.store.ledger.transfer("k", .receive(x), env: trip.me.env)
        }

        /// 小禾在自己手机上标已转。
        private func mark(_ trip: RealTrip, _ amount: Int) async throws {
            try await trip.friend.call(.post, "\(trip.path)/transfers", [
                "from_member_id": .string(trip.friendID), "to_member_id": .string(trip.meID),
                "amount": .object(["amount": .int(amount), "currency": .string("CNY")])])
        }

        /// 付款人（小禾）看到的「收到了」提醒有几条。
        private func reminders(_ trip: RealTrip) async throws -> Int {
            try await trip.friend.list("/me/attention?book_id=\(trip.id)").filter { $0["kind"].text == "transfer_received" }.count
        }

        @Test func aReceiptIsRecordedOnceRemindsThePayerAndCanBeTakenBack() async throws {
            let (trip, owed) = try await trip()
            let ours = { transfers(trip.store).filter { $0.status == .confirmed } }
            // 没送到，也没能重读；网回来再点：用同一个键记上，只有一笔。
            try await RealBackend.next(.refuse, "POST", "/received$")
            #expect(await receive(trip, owed) != .saved)
            #expect(ours().isEmpty)
            #expect(await receive(trip, owed) == .saved)
            #expect(ours().count == 1 && trip.me.env.toasts.current?.message == Copy.ios.ledger.receivedNew)
            #expect(try await reminders(trip) == 1)
            #expect(await trip.me.undo() == Copy.ios.ledger.receivedCancelled)
            #expect(ours().isEmpty)
            #expect(try await reminders(trip) == 0, "撤回以后付款人那边的提醒也没有了")

            // 记上了、回答丢了，重读也没读到；再点：读到已经记好了，说一句，不再记。
            try await RealBackend.next(.lose, "POST", "/received$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await receive(trip, owed) != .saved)
            try await RealBackend.reset()
            #expect(await receive(trip, owed) == .failed(Copy.ios.ledger.transferChanged))
            #expect(ours().count == 1)
            #expect(try await RealBackend.seen("POST", "/received$").isEmpty)
            // 从那一行撤回。
            let row = TransferLogic.row(try #require(ours().first), me: trip.meID, members: trip.store.members, archived: false)
            let cancel = try #require(row.actions.first)
            #expect(cancel.title == Copy.ios.ledger.receivedCancel)
            #expect(await trip.store.ledger.transfer("k", cancel.write, env: trip.me.env) == .saved)
            #expect(ours().isEmpty)
        }

        /// 记上了（标上了）、回答丢了、重读也没成；网好了页面刷新出来，撤回；再点一次是另一笔。
        @Test(arguments: [true, false]) func doingItAgainAfterTakingItBackIsRecorded(_ receiving: Bool) async throws {
            let (trip, owed) = try await trip(), ledger = trip.store.ledger
            var x = owed
            if !receiving {
                // 换成我付给小禾的那一笔。
                try await trip.friend.call(.post, "\(trip.path)/expenses", [
                    "amount": .object(["amount": .int(30000), "currency": .string("CNY")]), "category": .string("food")])
                await ledger.reload()
                x = try #require(transfers(trip.store).first { $0.from == trip.meID && $0.to == trip.friendID })
            }
            let write: TransferWrite = receiving ? .receive(x) : .mark(x, onBehalfOf: nil)
            let recorded = { transfers(trip.store).filter { $0.id != nil } }
            try await RealBackend.next(.lose, "POST", receiving ? "/received$" : "/transfers$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await ledger.transfer("k", write, env: trip.me.env) != .saved)
            try await RealBackend.reset()
            await ledger.reload()
            #expect(await ledger.transfer("k", .cancel(try #require(recorded().first), onBehalfOf: nil), env: trip.me.env) == .saved)
            #expect(recorded().isEmpty && transfers(trip.store).contains(x))
            #expect(await ledger.transfer("k", write, env: trip.me.env) == .saved)
            #expect(recorded().count == 1, "说记下了，服务端一笔也没有")
        }

        /// 同一个键发两次（第一次的回答丢了）：服务端只有一笔，第二次回第一次的结果。
        @Test func theSameKeyTwiceIsOneReceipt() async throws {
            let (trip, owed) = try await trip()
            let write = TransferTries.Write(.receive(owed), owner: trip.me.env.outbox.owner(), bookID: trip.id)
            let key = trip.me.env.outbox.transferTries.key(for: write)
            func post() async throws -> Int {
                try await trip.me.api.call {
                    let out = try await $0.recordTransferReceived(
                        path: .init(bookId: trip.id), headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: key),
                        body: .json(.init(fromMemberId: owed.from, toMemberId: owed.to,
                                          amount: .init(amount: owed.amount.amount, currency: owed.amount.currency))))
                    if case .created = out { return 201 }
                    return 0
                }
            }
            #expect(try await post() == 201)
            // App 手里还是旧的一页、旧的键：回答和第一次一样。
            #expect(await receive(trip, owed) == .saved)
            #expect(transfers(trip.store).filter { $0.status == .confirmed }.count == 1)
        }

        @Test func whatThePayerAlreadyMarkedIsConfirmedAndCannotBeTakenBack() async throws {
            let (trip, owed) = try await trip()
            try await mark(trip, owed.amount.amount)
            #expect(await receive(trip, owed) == .saved)
            #expect(trip.me.env.toasts.current?.undo == nil)
            #expect(trip.me.env.toasts.current?.message == Copy.ios.ledger.receivedExisting("小禾"))
            let done = try #require(transfers(trip.store).first { $0.status == .confirmed })
            #expect(transfers(trip.store).count { $0.status == .confirmed } == 1)
            #expect(TransferLogic.row(done, me: trip.meID, members: trip.store.members, archived: false).actions.isEmpty)
            #expect(try await reminders(trip) == 1)
        }

        @Test func anotherAmountWaitingIsShownThenConfirmed() async throws {
            let (trip, owed) = try await trip()
            try await mark(trip, 1000)
            #expect(await receive(trip, owed) == .conflict)
            let other = try #require(trip.store.ledger.otherReceipt)
            #expect(other.waiting.amount.amount == 1000 && other.waiting.id != nil)
            await trip.store.ledger.confirmOtherReceipt(env: trip.me.env)
            #expect(trip.store.ledger.otherReceipt == nil)
            #expect(transfers(trip.store).contains { $0.id == other.waiting.id && $0.status == .confirmed })
        }

        @Test func moreThanWhatIsStillOwedIsRefused() async throws {
            let (trip, owed) = try await trip()
            // 小禾后来付了一笔，欠的变少了；我手里还是旧的一页。
            try await trip.friend.call(.post, "\(trip.path)/expenses", [
                "amount": .object(["amount": .int(3000), "currency": .string("CNY")]), "category": .string("food")])
            #expect(await receive(trip, owed) == .failed("超过了现在还欠的数，没有记。余额已经刷新，核对一下。"))
            #expect(transfers(trip.store).allSatisfy { $0.status == .suggested })
        }

        @Test func refundsInTwoViewsAndSharedExpensesWithoutARate() async throws {
            let trip = try await newBook()
            func buy(_ amount: Int, _ currency: String, store: String, status: String, personal: Bool = false) async throws {
                try await trip.me.call(.post, "\(trip.path)/expenses", [
                    "amount": .object(["amount": .int(amount), "currency": .string(currency)]), "category": .string("shop"),
                    "date": .string(RealTrip.days[0]),
                    "split": .object(["mode": .string(personal ? "personal" : "equal"),
                                      "parts": .array(personal ? [.object(["member_id": .string(trip.meID)])] : [])]),
                    "tax_refund": .object([
                        "status": .string(status), "passport_member_id": .string(trip.meID), "store": .string(store),
                        "purchase_date": .string(RealTrip.days[0]), "tax_rate": .string("0.10"),
                        "tax_included": .object(["amount": .int(amount), "currency": .string(currency)]),
                        "estimated_refund": .object(["amount": .int(amount / 11), "currency": .string(currency)])])])
            }
            try await trip.me.call(.put, "\(trip.path)/rates/JPY", ["rate": .string("0.05")])
            try await buy(22000, "JPY", store: "示例百货", status: "pending_customs", personal: true)
            try await buy(4400, "JPY", store: "示例药妆", status: "pending_customs")
            try await buy(55000, "KRW", store: "示例免税店", status: "customs_confirmed")
            try await buy(55000, "KRW", store: "示例免税店二", status: "pending_customs")
            let ledger = trip.store.ledger
            await ledger.loadPage(filters: LedgerFilters())
            await ledger.taxRefunds.load()
            let list = RefundEstimate.list(try #require(ledger.balances.value).refundSummary)
            #expect(list.map(\.inTransit.amount) == [10000, 0], "个人买的只在我的里")
            #expect(list.map(\.below.amount) == [2000, 2000])
            #expect(list.map(\.missingRate) == [1, 1] && list.map(\.unknownThreshold) == [1, 1])
            #expect(ledger.taxRefunds.value.map { RefundEstimate.list($0.refundSummary) } == list, "账本和退税清单是同一套数")
            // 「怎么结清」旁边的是另一个数：两笔韩元的共同账都缺汇率。
            #expect(LedgerLogic.unconverted(ledger.expenses.value?.items ?? []) == 2)
        }
    }
}
