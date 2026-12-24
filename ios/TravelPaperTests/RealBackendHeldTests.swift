import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// iOS 03 第二部分 D 对着真的后端：行程还是空的，AI 的改动在等确认。
    @Suite(.serialized) @MainActor struct Held {
        /// 行程还空着，AI 的改动在等我确认：看得到；小禾看到的是在等谁；处理掉之后不带人进空的页面。
        @Test func anEmptyTripSaysWhatIsWaiting() async throws {
            let trip = try await RealTrip.make("示例之旅：等确认", phones: try await RealTrip.pair()), store = trip.store
            let ai = try await RealAI.connect(trip.me, book: trip.id)
            #expect(try await ai.add("AI 加的", to: trip.id, date: RealTrip.days[0]) == 202)
            for s in [store, trip.theirs] {
                await s.overview.load()
                await s.activity.held.load()
                #expect(HeldNotice.isEmpty(try #require(s.overview.value)))
            }
            #expect(HeldNotice.words(store.activity.heldItems, me: trip.meID, members: store.members) == .mine)
            #expect(HeldNotice.words(trip.theirs.activity.heldItems, me: trip.friendID, members: trip.theirs.members) == .theirs("阿树"))
            #expect(await trip.theirs.stillHeld(env: trip.friend.env))
            await store.activity.confirm(try #require(store.activity.heldItems.first), text: "", ops: [])
            #expect(!(await trip.theirs.stillHeld(env: trip.friend.env)))
            #expect(trip.friend.env.toasts.current?.message == "这些改动刚刚已经处理过了。")
            await trip.theirs.overview.load()
            #expect(!HeldNotice.isEmpty(try #require(trip.theirs.overview.value)))
            // 手机是几组共用的：自己连的 AI 断开，别的组数得出自己的。
            let mine = AIConnectionsStore(env: trip.me.env)
            await mine.load()
            await mine.disconnect(try #require(mine.items.first { $0.bookIds.contains(trip.id) }))
            #expect(!mine.items.contains { $0.bookIds.contains(trip.id) })
        }
    }
}
