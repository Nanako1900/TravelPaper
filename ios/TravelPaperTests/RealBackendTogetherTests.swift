import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 两个人同时改（NNK-47、NNK-51）：对着真的服务端，两边改的都在。
    @Suite(.serialized) @MainActor struct Together {
        /// 小禾标了「海关已确认」、改了退回方式，阿树同时改店名：都留着，不再是 422 存不上。
        @Test func aRefundConfirmedByTheOtherPersonStaysConfirmed() async throws {
            let trip = try await RealTrip.make("示例之旅：同时改", phones: try await RealTrip.pair())
            let made = try trip.expense("4620", "药妆") {
                ($0.taxRefund, $0.trStore, $0.trIncluded, $0.trEstimate) = (true, "雾川药妆", "4620", "420")
                $0.trDate = RealTrip.days[0]
            }
            await made.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            let e = try #require(made.saved?.expense), path = "\(trip.path)/expenses/\(e.id)"
            let mine = ExpenseSheetModel(request: .edit(e), book: try #require(trip.store.book), members: trip.store.members,
                                         today: RealTrip.days[0])
            try await trip.friend.call(.patch, path, ["tax_refund": .object(
                ["status": .string("customs_confirmed"), "refund_method": .string("信用卡")])], version: e.version)
            mine.values.trStore = "星原药妆"
            await mine.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(mine.conflict != nil)
            await mine.useMine(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(mine.error == nil && mine.conflict == nil)
            let refund = try await trip.friend.call(.get, path)["tax_refund"]
            #expect(refund["store"].text == "星原药妆" && refund["status"].text == "customs_confirmed")
            #expect(refund["refund_method"].text == "信用卡")
        }

        /// 同时新写同一段路：小禾选了巴士，阿树只填分钟。
        @Test func aLegBothAddedKeepsTheOtherPersonsMode() async throws {
            let trip = try await RealTrip.make("示例之旅：同时改", phones: try await RealTrip.pair()), date = RealTrip.days[0]
            let a = try await trip.item("老街"), b = try await trip.item("码头")
            let target = LegTarget(date: date, fromItemID: a.id, toItemID: b.id, leg: nil)
            await trip.theirs.itinerary.day(date).load()
            let theirs = try #require(LegForm.upsertBody(LegFormValues(mode: .bus, line: "2 路", cost: "230"), target: target, currency: "JPY"))
            #expect(await trip.theirs.edits.saveLeg(theirs, existing: nil, date: date, env: trip.friend.env) == .done)
            let mine = try #require(LegForm.upsertBody(LegFormValues(minutes: "16"), target: target, currency: "JPY"))
            #expect(await trip.store.edits.saveLeg(mine, existing: nil, date: date, env: trip.me.env) == .conflict)
            #expect(await trip.store.edits.useMineLeg(env: trip.me.env) == .done)
            await trip.theirs.itinerary.day(date).load()
            let leg = try #require(trip.theirs.itinerary.day(date).value?.legs.first)
            #expect(leg.mode == .bus && leg.minutes == 16 && leg.line == "2 路" && leg.cost?.amount == 230)
        }
    }
}
