import SwiftUI
import Testing
@testable import TravelPaper

/// 什么也没画的视图（`Group` 或者 `body` 里只有一个不成立的 `if`）上挂的 `.task`、`.onAppear` 不会运行：
/// 「没读到就不画」的那几块，读要挂在一直画着的东西上。退税提醒见界面测试 `TodayFirstUITests`。
@Suite(.serialized) @MainActor struct EmptyHostTests {
    /// 真的放进一个窗口里，跑到 `done` 或者两秒。
    private func show(_ view: some View, until done: () -> Bool) async throws {
        let scene = try #require(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let window = UIWindow(windowScene: scene)
        window.rootViewController = UIHostingController(rootView: view)
        window.makeKeyAndVisible()
        for _ in 0..<40 where !done() { try await Task.sleep(for: .milliseconds(50)) }
        window.isHidden = true
    }

    nonisolated static let photo = #"{"id":"p1",\#(Sample.stamp),"role":"photo","mime":"image/png","size":3,"filename":"湖.png","taken_at":null,"uploaded_by_member_id":"m1","visibility":"book","target":{"type":"item","id":"x"},"photo":{"source_name":"阿树","source_url":null,"origin":"own","author":"阿树","license":null},"urls":{"content":"/api/v1/books/b/attachments/p1/content","thumb":"/api/v1/books/b/attachments/p1/thumb"}}"#

    /// 上次打开这一项时配图没读到（弱网、服务器忙）：再进来要再读，不能一直没有图。
    @Test func photosThatFailedAreReadAgainWhenTheItemIsOpenedAgain() async throws {
        let t = FakeTransport(), env = LedgerSafetyTests().env(t), store = BookStore(bookID: "b", env: env)
        let item = try EditSample.item(EditSample.itemJSON("x", title: "湖边", sort: "a", extra: #","photo_ids":["p1"]"#))
        let overview = BookOverview(book: try EditCompleteTests.book(), members: [], days: [], counts: try decodeSchema(EditCompleteTests.counts))
        let detail: DayDetail = try decodeSchema(EditSample.day([EditSample.itemJSON("x", title: "湖边", sort: "a")]))
        let photo = store.itinerary.attachment("p1")
        t.reply("getAttachment", .init(status: 503, body: nil))
        await photo.load()
        #expect(photo.value == nil && photo.error != nil)
        t.respond = { _, op in op == "getAttachment" ? .init(status: 200, body: Self.photo) : nil }
        let page = ScrollView { ItemDetail(overview: overview, detail: detail, item: item) { _ in } }
            .environment(env).environment(store).environment(AppRouter()).environment(env.toasts)
        try await show(page) { photo.value != nil }
        #expect(photo.value?.id == "p1", "没读到过一次就再也不读了")
    }
}
