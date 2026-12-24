import Foundation
import Testing
@testable import TravelPaper

/// 行程是空的、AI 的改动在等确认（iOS 03 第二部分 D）。
@Suite @MainActor struct HeldNoticeTests {
    static func overview(items: Int) throws -> BookOverview {
        let day: DaySummary = try decodeSchema(#"{"date":"2026-12-10","version":0,"drift":0,"item_count":\#(items)}"#)
        return .init(book: try decodeSchema(TripDatesTests.bookJSON()), members: [], days: [day],
                     counts: try decodeSchema(EditCompleteTests.counts))
    }

    func sets(_ who: [String]) throws -> [ChangeSetEntry] {
        try who.enumerated().map { i, id in
            var cs: ChangeSetEntry = try ChangeSample.decode(ChangeSample.set("h\(i)", status: "held"))
            cs.actor.memberId = id
            return cs
        }
    }

    @Test func onlyAnEmptyTripShowsIt() throws {
        #expect(HeldNotice.isEmpty(try Self.overview(items: 0)))
        #expect(!HeldNotice.isEmpty(try Self.overview(items: 1)))
    }

    /// 别人的 AI 改的我确认不了：不说「等你确认」，说在等谁。
    @Test func saysWhoItWaitsFor() throws {
        let members = try LedgerSample.members(LedgerSample.member("a", "阿树", order: 1), LedgerSample.member("h", "小禾", order: 2))
        #expect(HeldNotice.words([], me: "a", members: members) == nil)
        #expect(HeldNotice.words(try sets(["h", "a"]), me: "a", members: members) == .mine)
        #expect(HeldNotice.words(try sets(["h", "h"]), me: "a", members: members) == .theirs("小禾"))
    }

    func store(_ t: FakeTransport) -> (BookStore, AppEnvironment) {
        let env = LedgerSafetyTests().env(t)
        return (BookStore(bookID: "b", env: env), env)
    }

    /// 点的时候已经处理掉、撤回了：不进去，说一句，提示跟着消失。
    @Test func aSettledOneDoesNotOpenAnEmptyPage() async throws {
        let t = FakeTransport(), (book, env) = store(t)
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([ChangeSample.set("h", status: "held")])))
        await book.activity.held.load()
        #expect(book.activity.heldItems.count == 1)
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([])))
        #expect(!(await book.stillHeld(env: env)))
        #expect(env.toasts.current?.message == "这些改动刚刚已经处理过了。" && book.activity.heldItems.isEmpty)
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/books/b") == true }, "行程要重读：可能是刚生效的")
    }

    @Test func oneStillWaitingOpens() async throws {
        let t = FakeTransport(), (book, env) = store(t)
        t.reply("listChanges", .init(status: 200, body: ChangeSample.list([ChangeSample.set("h", status: "held")])))
        #expect(await book.stillHeld(env: env))
        #expect(env.toasts.current == nil)
    }

    @Test func offlineStaysAndSaysWhy() async throws {
        let t = FakeTransport(), (book, env) = store(t)
        t.failWith = URLError(.notConnectedToInternet)
        env.network.setSystemOffline(true)
        #expect(!(await book.stillHeld(env: env)))
        #expect(env.toasts.current?.message == Copy.offline.needsNetwork)
    }
}
