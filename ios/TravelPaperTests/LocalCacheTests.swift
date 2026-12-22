import Foundation
import Testing
@testable import TravelPaper

/// 对照网页 app/localCache/localCache.test.ts 与 policy.ts。
@Suite @MainActor struct LocalCacheTests {
    struct Value: Codable, Equatable, Sendable { var id: String; var csrf_token: String? }

    func cache(now: @escaping @MainActor () -> Date = { Date() }) -> LocalCache {
        let c = LocalCache.make(inMemory: true)
        return LocalCache(container: c.containerForTests, now: now)
    }

    @Test func policyIsAnAllowList() {
        #expect(CachePolicy.shouldPersist(.me))
        #expect(CachePolicy.shouldPersist(.attention))
        #expect(CachePolicy.shouldPersist(.books))
        #expect(CachePolicy.shouldPersist(.book("b")))
        #expect(CachePolicy.shouldPersist(.book("b", "day", "2026-12-10")))
        #expect(CachePolicy.shouldPersist(.book("b", "ledger", "balances")))
        #expect(CachePolicy.shouldPersist(.book("b", "changes", "feed")))
        #expect(CachePolicy.shouldPersist(.book("b", "album", "photos")))
        #expect(!CachePolicy.shouldPersist(.book("b", "album", "uploads")))
        #expect(!CachePolicy.shouldPersist(.book("b", "changes", "trash")))
        #expect(!CachePolicy.shouldPersist(.book("b", "inbox")))
        #expect(!CachePolicy.shouldPersist(.book("b", "attachments", "x")))
        #expect(!CachePolicy.shouldPersist(.book("b", "share")))
        #expect(!CachePolicy.shouldPersist(["me", "ai"]))
        #expect(!CachePolicy.shouldPersist(["public", "token"]))
        #expect(!CachePolicy.shouldPersist(["books", "x"]))
        // 今天页用到的键（第 2 段）。
        #expect(CachePolicy.shouldPersist(.day("b", "2026-12-11")))
        #expect(CachePolicy.shouldPersist(.bookings("b")))
        #expect(CachePolicy.shouldPersist(.settlement("b")))
        #expect(CachePolicy.shouldPersist(.taxRefunds("b")))
        #expect(CachePolicy.shouldPersist(.expenses("b")))
        #expect(!CachePolicy.shouldPersist(.invite("b")))
        #expect(!CachePolicy.shouldPersist(.attachment("b", "a")))
        // 行程用到的键（第 2 段 B）：缺什么只是提示，不存；图册的计数存着，离线也能显示。
        #expect(!CachePolicy.shouldPersist(.completeness("b", "2026-12-10")))
        #expect(CachePolicy.shouldPersist(.albumSummary("b")))
        // 账本和退税用到的键（第 3 段 A）：账本的每一份和全部同行人都存（网页 policy.ts 的 ledger、members）；
        // 别人的个人花费服务端本来就不给，存下的只有本人看得到的。
        #expect(CachePolicy.shouldPersist(.rates("b")))
        #expect(CachePolicy.shouldPersist(.budget("b")))
        #expect(CachePolicy.shouldPersist(.members("b")))
        #expect(CachePolicy.shouldPersist(.expensePages("b", "{}")))
        #expect(CachePolicy.shouldPersist(.expensePages("b", LedgerFilters(refund: "any").keyPart)))
        #expect(!CachePolicy.shouldPersist(["book", "b", "expenses"]))
        // 图册（第 4 段 A）：照片的列表（每种筛选）和计数存着，离线也能看墙；我没传完的、我删掉的不存（网页 policy.ts）。
        #expect(CachePolicy.shouldPersist(.albumPhotos("b", AlbumFilter().keyPart)))
        #expect(CachePolicy.shouldPersist(.albumPhotos("b", AlbumFilter(date: "2026-12-10").keyPart)))
        #expect(!CachePolicy.shouldPersist(.albumMine("b", "uploading")))
        #expect(!CachePolicy.shouldPersist(.albumMine("b", "deleted")))
        // 动态和历史（第 6 段 A）：改动组的第一页、等确认的组、各版存着；回收站、对比、一组的明细不存（网页 policy.ts）。
        #expect(CachePolicy.shouldPersist(.changeFeed("b")))
        #expect(CachePolicy.shouldPersist(.heldChanges("b")))
        #expect(CachePolicy.shouldPersist(.snapshots("b")))
        #expect(!CachePolicy.shouldPersist(.trash("b")))
        #expect(!CachePolicy.shouldPersist(.compare("b", CompareParams().keyPart(from: "s1"))))
        #expect(!CachePolicy.shouldPersist(.book("b", "changes", "set", "cs1")))
    }

    @Test func storesOnlyForAKnownPersonAndDropsSecrets() {
        let c = cache()
        c.put(Value(id: "b1"), for: .books)
        #expect((c.get(.books) as Cached<Value>?) == nil, "nobody logged in yet: nothing stored")
        c.put(Value(id: "me1", csrf_token: "secret"), for: .me)
        let me: Cached<Value>? = c.get(.me)
        #expect(me?.value.id == "me1")
        #expect(me?.value.csrf_token == nil, "csrf_token never reaches storage")
        c.put(Value(id: "b1"), for: .books)
        #expect((c.get(.books) as Cached<Value>?)?.value.id == "b1")
    }

    @Test func anotherPersonClearsEverything() {
        let c = cache()
        c.put(Value(id: "me1"), for: .me)
        c.put(Value(id: "b1"), for: .books)
        c.put(Value(id: "me2"), for: .me)
        #expect((c.get(.books) as Cached<Value>?) == nil)
        #expect((c.get(.me) as Cached<Value>?)?.value.id == "me2")
    }

    @Test func dropsAnswersOlderThanSevenDays() {
        var now = Date(timeIntervalSince1970: 1_800_000_000)
        let c = cache { now }
        c.put(Value(id: "me1"), for: .me)
        c.put(Value(id: "b1"), for: .books)
        now = now.addingTimeInterval(7 * 24 * 3600 + 1)
        #expect((c.get(.books) as Cached<Value>?) == nil)
    }

    @Test func ignoresKeysOutsideThePolicy() {
        let c = cache()
        c.put(Value(id: "me1"), for: .me)
        c.put(Value(id: "x"), for: .book("b", "inbox"))
        #expect((c.get(.book("b", "inbox")) as Cached<Value>?) == nil)
    }

    @Test func savedAtIsReported() {
        let at = Date(timeIntervalSince1970: 1_800_000_000)
        let c = cache { at }
        c.put(Value(id: "me1"), for: .me)
        #expect((c.get(.me) as Cached<Value>?)?.savedAt == at)
    }
}

@Suite @MainActor struct ResourceTests {
    struct V: Codable, Equatable, Sendable { var n: Int }

    @Test func showsCachedThenFresh() async {
        let cache = LocalCache.make(inMemory: true)
        cache.put(LocalCacheTests.Value(id: "me"), for: .me)
        cache.put(V(n: 1), for: .books)
        let r = Resource<V>(key: .books, cache: cache) { () async throws(APIError) -> V in V(n: 2) }
        await r.load()
        #expect(r.value == V(n: 2))
        #expect(r.savedAt == nil)
        #expect((cache.get(.books) as Cached<V>?)?.value == V(n: 2))
    }

    @Test func keepsCachedWhenOffline() async {
        let cache = LocalCache.make(inMemory: true)
        cache.put(LocalCacheTests.Value(id: "me"), for: .me)
        cache.put(V(n: 1), for: .books)
        let r = Resource<V>(key: .books, cache: cache) { () async throws(APIError) -> V in throw APIError.network }
        await r.load()
        #expect(r.value == V(n: 1))
        #expect(r.savedAt != nil)
        #expect(r.error?.code == .network)
    }

    @Test func noAccessDropsTheCopy() async {
        let cache = LocalCache.make(inMemory: true)
        cache.put(LocalCacheTests.Value(id: "me"), for: .me)
        cache.put(V(n: 1), for: .book("b"))
        let r = Resource<V>(key: .book("b"), cache: cache) { () async throws(APIError) -> V in
            throw APIError(status: 404, code: .notFound, message: "")
        }
        await r.load()
        #expect(r.value == nil)
        #expect((cache.get(.book("b")) as Cached<V>?) == nil)
    }
}
