import XCTest

/// 第 5 段 A：手动编辑行程（日程项、这一天、路段）。截图的文件名和设置照 reference/editing/*.md
/// （frontend/scripts/visual-spec/states.mjs 里 'editing' 的同名状态：都是默认的时钟 12/1 10:00、第一天）。
/// 另有几条主要流程：加一项、按时间排进去、改时间、删掉再撤回、上移下移、挪到另一天、长按菜单挪、改一段路、版本冲突。
/// 拖着挪（`.draggable`）XCUITest 在模拟器里拖不起来（长按后不进入拖动），只在真机清单里验。
final class EditingUITests: TPUITestCase {
    static let book = TodayUITests.book
    /// 入住河畔旅舍（网页规格里的 item(2)）。
    static let stay = "0195f000-0000-7000-8000-000000000202"

    @MainActor
    func openItinerary() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(app.tabBars.buttons["行程"]).tap()
        waitFor(text("12/10 周四 · 到雾川"))
    }

    @MainActor
    func row(_ title: String) -> XCUIElement { element("itinerary.item.\(title)") }

    /// 行程里点一项进详情，再点右上的「编辑」。
    @MainActor
    func openEditor(_ title: String, file: StaticString = #filePath, line: UInt = #line) {
        let r = row(title)
        scroll(to: r, 4)
        tapVisible(r, file: file, line: line)
        waitFor(element("item.title"), file: file, line: line)
        waitFor(app.navigationBars.buttons["编辑 \(title)"], file: file, line: line).tap()
        waitFor(text("改这一条"), file: file, line: line)
    }

    /// 时间线上各项的次序（按读屏标识里的标题）。
    @MainActor
    func titles() -> [String] {
        app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'itinerary.item.'"))
            .allElementsBoundByIndex.map { String($0.identifier.dropFirst("itinerary.item.".count)) }
    }

    @MainActor
    func type(_ id: String, _ text: String, replace: Bool = false) {
        let field = waitFor(element(id))
        tapVisible(field)
        if replace, let old = field.value as? String, !old.isEmpty {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: old.count))
        }
        field.typeText(text)
    }

    /// 收起键盘（截图不带键盘，和网页参考图一样）：点面板的标题。
    @MainActor
    func hideKeyboard(_ title: String) {
        if app.keyboards.count > 0 { text(title).tap() }
        _ = app.keyboards.firstMatch.waitForNonExistence(timeout: 5)
    }

    // MARK: - 参考图

    @MainActor
    func testNewItemSheet() async throws {
        try await openItinerary()
        waitFor(element("itinerary.addItem")).tap()
        waitFor(text("加一项"))
        waitFor(element("editor.title"))
        XCTAssertTrue(element("editor.time.none").isSelected)
        XCTAssertTrue(button("加上").exists)
        XCTAssertFalse(button("删掉这一条").exists)
        snap("editing", "item-editor--new")
    }

    @MainActor
    func testStaySheet() async throws {
        try await openItinerary()
        openEditor("入住河畔旅舍")
        XCTAssertEqual(element("editor.title").value as? String, "入住河畔旅舍")
        XCTAssertEqual(element("editor.start").value as? String, "15:30")
        XCTAssertTrue(element("editor.time.exact").isSelected)
        XCTAssertTrue(button("删掉这一条").exists)
        snap("editing", "item-editor--stay")
        // 往下：地点、谁去、两个开关、位置。
        let moveToDay = element("editor.moveToDay")
        scroll(to: moveToDay, 6)
        waitFor(moveToDay)
        XCTAssertTrue(element("editor.who.阿树").exists)
        XCTAssertTrue(element("editor.up").exists)
    }

    @MainActor
    func testDaySheet() async throws {
        try await openItinerary()
        waitFor(button("改这一天")).tap()
        waitFor(element("dayEditor.city"))
        XCTAssertEqual(element("dayEditor.city").value as? String, "雾川")
        XCTAssertEqual(element("dayEditor.title").value as? String, "到雾川")
        snap("editing", "day-editor--default")
        // 改标题，保存：这一天的标题跟着变，撤回回到原来的。
        type("dayEditor.title", "雾川第一天", replace: true)
        element("dayEditor.save").tap()
        waitFor(text("12/10 周四 · 雾川第一天"))
        waitFor(text("已保存"))
        button("撤回").tap()
        waitFor(text("12/10 周四 · 到雾川"))
    }

    @MainActor
    func testLegSheetAndEdit() async throws {
        try await openItinerary()
        let link = element("itinerary.route")
        scroll(to: link, 5)
        tapVisible(link)
        waitFor(element("route.page"))
        let edit = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '改这一段'")).firstMatch
        tapVisible(edit)
        waitFor(text("这一段怎么走"))
        XCTAssertEqual(element("legEditor.minutes").value as? String, "10")
        XCTAssertTrue(button("删掉这一段").exists)
        snap("editing", "leg-editor--default")
        // 改成 20 分钟，保存：这一天怎么走上马上是新的。
        type("legEditor.minutes", "20", replace: true)
        tapVisible(element("legEditor.save"))
        waitFor(text("已保存"))
        waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '约 20 分钟'")).firstMatch)
    }

    @MainActor
    func testSavedToast() async throws {
        try await openItinerary()
        openEditor("入住河畔旅舍")
        type("editor.title", "入住河畔旅舍（改）", replace: true)
        element("editor.submit").tap()
        waitFor(text("已保存"))
        waitFor(button("撤回"))
        XCTAssertTrue(element("item.title").waitForExistence(timeout: 5))
        waitFor(app.staticTexts["入住河畔旅舍（改）"])
        snap("editing", "itinerary--saved-toast")
        // 撤回：回到原来的名字。
        button("撤回").tap()
        waitFor(app.staticTexts["入住河畔旅舍"])
    }

    // MARK: - 流程

    @MainActor
    func testAddItemAtItsTimeThenUndo() async throws {
        try await openItinerary()
        let before = titles()
        waitFor(element("itinerary.addItem")).tap()
        type("editor.title", "放行李")
        element("editor.time.exact").tap()
        type("editor.start", "1600")
        element("editor.submit").tap()
        waitFor(text("已加上"))
        // 按时间排进去：16:00 在 15:30 入住之后。
        waitFor(row("放行李"))
        let after = titles()
        XCTAssertEqual(after.count, before.count + 1)
        let stay = try XCTUnwrap(after.firstIndex(of: "入住河畔旅舍"))
        XCTAssertEqual(after.firstIndex(of: "放行李"), stay + 1)
        button("撤回").tap()
        XCTAssertTrue(row("放行李").waitForNonExistence(timeout: Self.timeout))
    }

    @MainActor
    func testUntimedItemGoesLast() async throws {
        try await openItinerary()
        waitFor(element("itinerary.addItem")).tap()
        type("editor.title", "便利店买水")
        element("editor.submit").tap()
        waitFor(text("已加上"))
        waitFor(row("便利店买水"))
        XCTAssertEqual(titles().last, "便利店买水")
    }

    @MainActor
    func testValidationInChinese() async throws {
        try await openItinerary()
        waitFor(element("itinerary.addItem")).tap()
        element("editor.time.period").tap()
        type("editor.placeURL", "https://evil.example/x")
        element("editor.submit").tap()
        waitFor(text("写一下做什么"))
        XCTAssertTrue(text("写一下时段").exists)
        XCTAssertTrue(text("这不是 Google 地图的链接").exists)
        // 没发出去，面板还在。
        XCTAssertTrue(text("加一项").exists)
    }

    @MainActor
    func testEditTimeShowsInTheDay() async throws {
        try await openItinerary()
        openEditor("老街散步")
        element("editor.time.period").tap()
        type("editor.period", "中午")
        element("editor.submit").tap()
        waitFor(text("已保存"))
        // 回到这一天：中午排在 18:00 之后，下面说实际在哪个钟点之前（timeOrder.ts）。
        app.navigationBars.buttons.firstMatch.tap()
        let hint = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '中午的安排，实际在'")).firstMatch
        scroll(to: hint, 4)
        waitFor(hint)
    }

    @MainActor
    func testDeleteAndUndo() async throws {
        try await openItinerary()
        openEditor("老街散步")
        let delete = element("editor.delete")
        tapVisible(delete)
        // 详情退回这一天，这一条不在了；撤回之后回来。
        waitFor(text("已删掉"))
        XCTAssertTrue(row("老街散步").waitForNonExistence(timeout: Self.timeout))
        button("撤回").tap()
        waitFor(row("老街散步"))
    }

    @MainActor
    func testMoveDownAndUp() async throws {
        try await openItinerary()
        XCTAssertEqual(titles().first, "到雾川站")
        openEditor("到雾川站")
        let up = element("editor.up"), down = element("editor.down")
        scroll(to: down, 6)
        XCTAssertFalse(up.isEnabled)
        down.tap()
        waitFor(text("已挪动"))
        let enabled = NSPredicate(format: "isEnabled == true")
        XCTAssertEqual(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: enabled, object: up)], timeout: Self.timeout),
                       .completed)
        app.buttons["关闭面板"].firstMatch.tap()
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(row("到雾川站"))
        XCTAssertEqual(titles().prefix(2), ["入住河畔旅舍", "到雾川站"])
    }

    @MainActor
    func testMoveToAnotherDay() async throws {
        try await openItinerary()
        openEditor("老街散步")
        let go = element("editor.moveToDay")
        scroll(to: go, 6)
        // 默认选的是下一天（12/11 周五）。
        tapVisible(go)
        waitFor(text("已挪到 12/11 周五"))
        XCTAssertTrue(row("老街散步").waitForNonExistence(timeout: Self.timeout))
        element("itinerary.dateStrip").buttons.element(boundBy: 1).tap()
        waitFor(text("12/11 周五 · 雾川一日"))
        waitFor(row("老街散步"))
        XCTAssertEqual(titles().last, "老街散步")
    }

    @MainActor
    func testReorderWithVoiceOverAction() async throws {
        try await openItinerary()
        let first = waitFor(row("到雾川站"))
        // 读屏的「下移」动作（长按菜单里也有）。
        first.press(forDuration: 1.2)
        let menuDown = app.buttons["下移"].firstMatch
        waitFor(menuDown).tap()
        waitFor(text("已挪动"))
        XCTAssertEqual(titles().prefix(2), ["入住河畔旅舍", "到雾川站"])
    }

    @MainActor
    func testConflictShowsTheirVersion() async throws {
        try await openItinerary()
        openEditor("老街散步")
        // 面板开着的时候，另一边把这一项改了（版本变了）。
        try await patchItem(title: "老街散步", body: #"{"title":"老街和码头"}"#)
        type("editor.note", "带伞")
        // 人在表单下面按「保存」（地点、谁去、位置都在下面）：冲突的说明在最上面，面板要滚回去让人看到它。
        hideKeyboard("改这一条")
        let sheet = app.scrollViews.containing(.any, identifier: "editor.title").firstMatch
        for _ in 0..<3 { sheet.swipeUp() }
        XCTAssertFalse(element("editor.title").isHittable)
        element("editor.submit").tap()
        let conflict = waitFor(element("editor.conflict"))
        let shown = expectation(for: NSPredicate(format: "isHittable == true"), evaluatedWith: conflict)
        await fulfillment(of: [shown], timeout: Self.timeout)
        waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '老街和码头'")).firstMatch)
        // 用对方的：表单换成对方的版本，我写的备注没了。
        button("用对方的").tap()
        XCTAssertTrue(element("editor.conflict").waitForNonExistence(timeout: 5))
        XCTAssertEqual(element("editor.title").value as? String, "老街和码头")
    }

    /// 存的途中关掉面板、打开另一个（E-7）：晚到的回答不收起后来的面板，前一项的冲突不出现在上面，另说一句。
    @MainActor
    func testALateAnswerLeavesTheNextSheetAlone() async throws {
        try await openItinerary()
        for conflict in [false, true] {
            openEditor("老街散步")
            type("editor.note", "带伞")
            if conflict { try await patchItem(title: "老街散步", body: #"{"highlight":false}"#) }
            try await mock(.hold, "/items/[^/]+$", method: "PATCH")
            element("editor.submit").tap()
            button("关闭面板").tap()
            XCTAssertTrue(element("editor.title").waitForNonExistence(timeout: Self.timeout))
            app.navigationBars.buttons.firstMatch.tap()
            let edit = waitFor(button("改这一天"))
            scroll(to: edit, 4)
            tapVisible(edit)
            type("dayEditor.title", "写到一半")
            let typed = element("dayEditor.title").value as? String
            try await mock(.hold)
            waitFor(text(conflict ? "刚才的改动没有保存，有人先改过。" : "已保存"))
            // 收起有动画：等它走完再看。
            try await Task.sleep(for: .seconds(1))
            XCTAssertTrue(element("dayEditor.title").exists, "后来打开的面板被收起了")
            XCTAssertEqual(element("dayEditor.title").value as? String, typed)
            XCTAssertFalse(button("还是用我的").exists, "前一项的冲突落到了后来的面板上")
            button("关闭面板").tap()
            XCTAssertTrue(element("dayEditor.title").waitForNonExistence(timeout: Self.timeout))
        }
    }

    /// 回到前台重读正在看的一天（iOS 03 第 8 条）；开着的面板里填到一半的字还在。
    @MainActor
    func testReturningRereadsTheDayAndKeepsWhatIsBeingTyped() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "itinerary", "TP_FOREGROUND_SECONDS": "0"])
        waitFor(text("12/10 周四 · 到雾川"))
        waitFor(element("itinerary.addItem")).tap()
        type("editor.title", "买伞")
        try await patchItem(title: "老街散步", body: #"{"title":"老街和码头"}"#)
        XCUIDevice.shared.press(.home)
        XCTAssertTrue(app.wait(for: .runningBackground, timeout: Self.timeout) || app.state == .runningBackgroundSuspended)
        app.activate()
        waitFor(element("editor.title"))
        XCTAssertEqual(element("editor.title").value as? String, "买伞")
        button("关闭面板").tap()
        waitFor(row("老街和码头"))
    }

    /// 直接在假后端里改一项（像另一个人改的），只改标题。
    @MainActor
    func patchItem(title: String, body: String) async throws {
        let base = "\(Self.mockURL)/api/v1/books/\(Self.book)"
        let (data, _) = try await URLSession.shared.data(from: URL(string: "\(base)/days/2026-12-10")!)
        let day = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        let items = day?["items"] as? [[String: Any]] ?? []
        let item = try XCTUnwrap(items.first { $0["title"] as? String == title })
        var request = URLRequest(url: URL(string: "\(base)/items/\(item["id"] as? String ?? "")")!)
        request.httpMethod = "PATCH"
        request.setValue("\"\(item["version"] as? Int ?? 0)\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(body.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200, "改 \(title)")
    }
}
