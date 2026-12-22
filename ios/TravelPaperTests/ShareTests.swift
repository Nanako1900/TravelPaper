import Foundation
import HTTPTypes
import SwiftData
import Testing
@testable import TravelPaper

enum ShareSample {
    static func json(enabled: Bool = true, mode: String = "live", expires: String? = nil, stay: Bool = false,
                     ledger: Bool = false, version: Int = 2, url: String? = "https://travel.example.invalid/s/sample") -> String {
        let link = enabled ? url.map { "\"\($0)\"" } ?? "null" : "null"
        let day = expires.map { "\"\($0)\"" } ?? "null"
        return """
        {"enabled":\(enabled),"mode":"\(mode)","expires_at":null,"expires_on":\(day),
         "include":{"stay_names":\(stay),"ledger":\(ledger),"tax_refunds":false,"journals":false},
         "token":\(enabled ? "\"sample\"" : "null"),"url":\(link),"version":\(version),
         "updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"b"}
        """
    }

    static func settings(enabled: Bool = true, mode: String = "live", expires: String? = nil, stay: Bool = false,
                         version: Int = 2, url: String = "https://travel.example.invalid/s/sample") throws -> ShareSettings {
        try decodeSchema(json(enabled: enabled, mode: mode, expires: expires, stay: stay, version: version, url: url))
    }
}

/// pages/share/ShareSettingsPage.test、useShareActions.ts。
@Suite @MainActor struct ShareStoreTests {
    let t = FakeTransport()

    func make() -> (ShareStore, AppEnvironment) {
        let env = EditBSample.env(t)
        return (ShareStore(bookID: "b", env: env), env)
    }

    var writes: [(HTTPRequest, String?)] { t.requests.filter { $0.0.method == .put } }

    @Test func aSwitchSendsOnlyItselfAndUndoPutsItBackOnTheNewVersion() async throws {
        let (store, env) = make()
        t.reply("setShare", .init(status: 200, body: ShareSample.json(stay: true, version: 3)))
        #expect(await store.run(ShareLogic.include(.stayNames, true), on: try ShareSample.settings()) == .done)
        let (request, body) = try #require(writes.first)
        #expect(request.path == "/api/v1/books/b/share")
        #expect(EditBSample.header(request, "If-Match") == "\"2\"")
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(body == #"{"include":{"stay_names":true}}"#)
        #expect(store.settings.value?.include.stayNames == true)
        #expect(env.toasts.current?.message == Copy.book.share.saved)
        t.reply("setShare", .init(status: 200, body: ShareSample.json(version: 4)))
        await env.toasts.current?.undo?()
        #expect(writes.last?.1 == #"{"include":{"stay_names":false}}"#)
        #expect(writes.last.flatMap { EditBSample.header($0.0, "If-Match") } == "\"3\"")
        #expect(env.toasts.current?.message == Copy.common.revert.done && env.toasts.current?.undo == nil)
    }

    /// 服务端多出一种这一版不认识的显示方式：能换成认识的，但不给撤回（写不回去）。
    @Test func aModeThisVersionDoesNotKnowIsNotWrittenBack() throws {
        let before = try ShareSample.settings(mode: "frozen")
        #expect(before.mode == .unknownValue)
        #expect(ShareLogic.undo(before, ShareLogic.mode(.live)) == nil)
        #expect(ShareLogic.undo(before, ShareLogic.include(.ledger, true)) != nil)
        #expect(ShareLogic.undo(try ShareSample.settings(), ShareLogic.mode(.final)) == ShareLogic.mode(.live))
    }

    @Test func anUndoThatHitsAConflictSaysSo() async throws {
        let (store, env) = make()
        t.reply("setShare", .init(status: 200, body: ShareSample.json(stay: true, version: 3)))
        _ = await store.run(ShareLogic.include(.stayNames, true), on: try ShareSample.settings())
        t.reply("setShare", .init(status: 409, body: EditBSample.conflict(ShareSample.json(version: 9))))
        await env.toasts.current?.undo?()
        #expect(store.conflict?.theirs.version == 9)
        #expect(env.toasts.current?.message != Copy.book.share.saved && env.toasts.current?.undo == nil)
    }

    @Test func theFirstSaveEverUsesVersionZero() async throws {
        let (store, _) = make()
        t.reply("setShare", .init(status: 200, body: ShareSample.json(version: 1)))
        #expect(await store.run(ShareLogic.enabled(true), on: try ShareSample.settings(enabled: false, version: 0)) == .done)
        #expect(writes.first.flatMap { EditBSample.header($0.0, "If-Match") } == "\"0\"")
        #expect(writes.first?.1 == #"{"enabled":true}"#)
    }

    @Test func turningOffAndRotatingCannotBeUndone() async throws {
        let (store, env) = make()
        t.reply("setShare", .init(status: 200, body: ShareSample.json(version: 3, url: "https://travel.example.invalid/s/new")))
        _ = await store.run(ShareLogic.rotate, on: try ShareSample.settings())
        #expect(writes.last?.1 == #"{"rotate":true}"#)
        #expect(env.toasts.current?.message == Copy.book.share.rotated && env.toasts.current?.undo == nil)
        t.reply("setShare", .init(status: 200, body: ShareSample.json(enabled: false, version: 4)))
        _ = await store.run(ShareLogic.enabled(false), on: try ShareSample.settings(version: 3))
        #expect(env.toasts.current?.message == Copy.book.share.turnedOff && env.toasts.current?.undo == nil)
        #expect(store.settings.value.flatMap(ShareLogic.url) == nil)
    }

    @Test func aConflictMergesOnlyMyKeysOnTheirVersion() async throws {
        let (store, _) = make()
        t.reply("setShare", .init(status: 409, body: EditBSample.conflict(ShareSample.json(ledger: true, version: 8))))
        #expect(await store.run(ShareLogic.mode(.final), on: try ShareSample.settings()) == .conflict)
        #expect(store.conflict?.theirs.version == 8)
        t.reply("setShare", .init(status: 200, body: ShareSample.json(mode: "final", ledger: true, version: 9)))
        #expect(await store.useMine() == .done)
        #expect(writes.last?.1 == #"{"mode":"final"}"#)
        #expect(writes.last.flatMap { EditBSample.header($0.0, "If-Match") } == "\"8\"")
        #expect(store.settings.value?.include.ledger == true && store.conflict == nil)
    }

    @Test func takingTheirsShowsTheirs() async throws {
        let (store, _) = make()
        t.reply("setShare", .init(status: 409, body: EditBSample.conflict(ShareSample.json(enabled: false, version: 8))))
        _ = await store.run(ShareLogic.rotate, on: try ShareSample.settings())
        store.useTheirs()
        #expect(store.settings.value?.version == 8 && store.settings.value?.enabled == false)
    }

    @Test func aFailureIsSaidWithoutTheBackendsWordsAndKeepsTheConflictChoice() async throws {
        let (store, env) = make()
        t.reply("setShare", .init(status: 409, body: EditBSample.conflict(ShareSample.json(version: 8))))
        _ = await store.run(ShareLogic.enabled(false), on: try ShareSample.settings())
        t.reply("setShare", PagesSample.error(500, "internal"))
        #expect(await store.useMine() == .failed)
        #expect(store.conflict?.theirs.version == 8)
        #expect(env.toasts.current?.message.contains("secret") == false)
    }

    /// 链接就是钥匙：读过、写过都不落在离线缓存里。
    @Test func theLinkIsNeverWrittenToTheOfflineStore() async throws {
        let (store, env) = make()
        env.cache.put(try decodeSchema(#"{"id":"u1","display_name":"阿树","avatar_url":null,"csrf_token":"x"}"#) as Me, for: .me)
        #expect(env.cache.owner == "u1")
        t.reply("getShare", .init(status: 200, body: ShareSample.json()))
        await store.settings.load()
        #expect(store.settings.value?.url != nil)
        #expect(!CachePolicy.shouldPersist(.share("b")))
        let rows = try env.cache.containerForTests.mainContext.fetch(FetchDescriptor<CachedAnswer>())
        #expect(rows.count == 1 && rows.allSatisfy { !String(decoding: $0.data, as: UTF8.self).contains("/s/") })
    }
}

@Suite struct ShareLogicTests {
    @Test func undoPutsBackOnlyWhatChanged() throws {
        let before = try ShareSample.settings(expires: "2026-12-20", stay: true)
        #expect(ShareLogic.undo(before, ShareLogic.expires(nil)) == ["expires_on": .string("2026-12-20")])
        #expect(ShareLogic.undo(before, ShareLogic.mode(.final)) == ["mode": .string("live")])
        #expect(ShareLogic.undo(before, ShareLogic.include(.stayNames, false)) == ["include": .object(["stay_names": .bool(true)])])
        #expect(ShareLogic.undo(before, ShareLogic.rotate) == nil)
        #expect(ShareLogic.undo(before, ShareLogic.enabled(true)) == nil)
        let never = try ShareSample.settings()
        #expect(ShareLogic.undo(never, ShareLogic.expires("2026-12-20")) == ["expires_on": .null])
        #expect(ShareLogic.expires("") == ["expires_on": .null])
    }

    @Test func thereIsNoSwitchForJournals() {
        #expect(ShareLogic.Part.allCases.map(\.rawValue) == ["stay_names", "ledger", "tax_refunds"])
        #expect(ShareLogic.Part.allCases.allSatisfy { !$0.title.isEmpty && !$0.hint.isEmpty })
    }

    @Test func theNeverListIsComplete() {
        #expect(ShareLogic.neverList.count == 9 && ShareLogic.neverList.allSatisfy { !$0.isEmpty })
        #expect(LIfPresent("book.share.neverList.9") == nil)
    }

    @Test func onlyAnOpenWebAddressIsALink() throws {
        #expect(ShareLogic.url(try ShareSample.settings())?.path() == "/s/sample")
        #expect(ShareLogic.url(try ShareSample.settings(enabled: false)) == nil)
        #expect(ShareLogic.url(try ShareSample.settings(url: "javascript:alert(1)")) == nil)
    }
}
