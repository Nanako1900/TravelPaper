import XCTest

/// 第 7 段 B：只读链接。截图照 reference/book 的 share-settings--default；
/// 流程：关掉、再打开是新的一个，旧的打不开；换一个；复制、系统分享面板；选一样能打开的再撤回；到哪天为止。
final class ShareUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let sampleToken = "sample-share-token"

    @MainActor
    func openShare(toastSeconds: String = "1") async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/book/share",
                                            "TP_TOAST_SECONDS": toastSeconds])
        waitFor(element("share.page"))
        waitFor(element("share.url"))
    }

    @MainActor
    func testShareSettingsDefault() async throws {
        try await openShare()
        XCTAssertEqual(element("share.url").value as? String, "\(Self.mockURL)/s/\(Self.sampleToken)")
        XCTAssertTrue(element("share.open").exists)
        snap("book", "share-settings--default")
        let last = text("动态和历史")
        for _ in 0..<8 where !last.exists || !last.isHittable { app.swipeUp() }
        XCTAssertTrue(last.isHittable)
        XCTAssertFalse(element("share.include.journals").exists)
    }

    /// 关掉：旧链接马上打不开；再打开是一个新链接。
    @MainActor
    func testRevokeThenCreateANewLink() async throws {
        try await openShare()
        var status = try await publicStatus(Self.sampleToken)
        XCTAssertEqual(status, 200)
        tapVisible(element("share.enabled"))
        XCTAssertTrue(element("share.url").waitForNonExistence(timeout: Self.timeout))
        status = try await publicStatus(Self.sampleToken)
        XCTAssertEqual(status, 404)
        tapVisible(element("share.enabled"))
        waitFor(element("share.url"))
        let fresh = try XCTUnwrap((element("share.url").value as? String)?.split(separator: "/").last.map(String.init))
        XCTAssertNotEqual(fresh, Self.sampleToken)
        status = try await publicStatus(fresh)
        XCTAssertEqual(status, 200)
    }

    @MainActor
    func testRotateCopyAndSend() async throws {
        try await openShare()
        let url = element("share.url")
        let before = url.value as? String
        tapVisible(element("share.copy"))
        waitFor(element("share.copied"))
        tapVisible(element("share.rotate"))
        let changed = NSPredicate(format: "value != %@", before ?? "")
        XCTAssertEqual(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: changed, object: url)],
                                      timeout: Self.timeout), .completed)
        // 换了链接：「已复制」说的是旧的那个，收起来。
        XCTAssertFalse(element("share.copied").exists)
        let status = try await publicStatus(Self.sampleToken)
        XCTAssertEqual(status, 404)
        tapVisible(element("share.send"))
        XCTAssertTrue(app.otherElements["ActivityListView"].firstMatch.waitForExistence(timeout: Self.timeout))
    }

    /// 打开「住处的名字和地址」，从提示里撤回。
    @MainActor
    func testIncludeStayNamesThenUndo() async throws {
        try await openShare(toastSeconds: "60")
        let stay = element("share.include.stay_names")
        for _ in 0..<6 where !stay.exists || !stay.isHittable { app.swipeUp() }
        tapVisible(stay)
        waitFor(button("撤回"))
        var include = try await share()["include"] as? [String: Any]
        XCTAssertEqual(include?["stay_names"] as? Bool, true)
        button("撤回").tap()
        waitFor(text("已撤回"))
        include = try await share()["include"] as? [String: Any]
        XCTAssertEqual(include?["stay_names"] as? Bool, false)
    }

    /// 到哪天为止：先填旅行最后一天，点「保存」才发；再「不设到期」。
    @MainActor
    func testSetAndClearTheExpiry() async throws {
        try await openShare()
        let field = element("share.expires")
        for _ in 0..<6 where !field.exists || !field.isHittable { app.swipeUp() }
        tapVisible(field)
        var saved = try await share()
        XCTAssertTrue(saved["expires_on"] is NSNull)
        tapVisible(element("share.expires.save"))
        waitFor(element("share.expires.clear.button"))
        saved = try await share()
        XCTAssertEqual(saved["expires_on"] as? String, "2026-12-14")
        tapVisible(element("share.expires.clear.button"))
        XCTAssertTrue(element("share.expires.clear.button").waitForNonExistence(timeout: Self.timeout))
        saved = try await share()
        XCTAssertTrue(saved["expires_on"] is NSNull)
    }

    /// 重新读没读到：不留着可能已经作废的链接，说明和「重试」。
    @MainActor
    func testAFailedRefreshDoesNotKeepShowingTheLink() async throws {
        try await openShare()
        try await reset(Mock(scenario: "error"))
        // 从标题往下拖到底：轻轻一划不够触发下拉刷新。
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.22))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.9)))
        waitFor(button("重试"))
        XCTAssertFalse(element("share.url").exists)
        try await reset(Mock())
        button("重试").tap()
        waitFor(element("share.url"))
    }

    // MARK: - 直接问假后端

    @MainActor
    func share() async throws -> [String: Any] {
        let (data, _) = try await URLSession.shared.data(from: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/share")!)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    /// 不登录的人打开这个链接会得到什么。
    @MainActor
    func publicStatus(_ token: String) async throws -> Int {
        let (_, response) = try await URLSession.shared.data(from: URL(string: "\(Self.mockURL)/api/v1/public/books/\(token)")!)
        return (response as? HTTPURLResponse)?.statusCode ?? 0
    }
}
