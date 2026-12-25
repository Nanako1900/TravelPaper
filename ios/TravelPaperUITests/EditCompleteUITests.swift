import XCTest

/// iOS 03 第二部分 B：日程编辑的预估花费、链接、住宿和交通，换类型，改旅行日期。
/// 截图存到 `Screenshots/editing/`，最大字号的带 `--largest`。
final class EditCompleteUITests: TPUITestCase {
    static let book = TodayUITests.book
    static func item(_ n: Int, on date: String) -> String {
        "/days/\(date)/items/0195f000-0000-7000-8000-000000000\(String(0x200 + n, radix: 16))"
    }
    static let inn = item(2, on: "2026-12-10"), walk = item(3, on: "2026-12-10"), train = item(10, on: "2026-12-12"), undecided = item(22, on: "2026-12-13")

    @MainActor
    func open(_ path: String, _ mock: Mock = Mock(), largest: Bool = false) async throws {
        try await reset(mock)
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.clock(for: mock), "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1",
            "TP_TOAST_SECONDS": Self.toastSeconds, "TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)\(path)",
        ]
        app.launchArguments = largest ? ReceiptUITests.largest : []
        app.launch()
    }

    @MainActor
    func openEditor(_ path: String, largest: Bool = false) async throws {
        try await open(path, largest: largest)
        waitFor(element("item.title"))
        waitFor(app.navigationBars.buttons.matching(NSPredicate(format: "label BEGINSWITH '编辑 '")).firstMatch).tap()
        waitFor(element("editor.title"))
    }

    /// 拖到它整个露在标题和底部的按钮（键盘、标签栏）之间。差多少拖多少，不会来回摆。
    /// 只看位置：面板里系统的日期选择器一直说自己点不到（`isHittable`）。
    @MainActor
    @discardableResult
    func reveal(_ id: String, _ times: Int = 30) -> XCUIElement {
        let e = waitFor(element(id)), height = app.frame.height
        let footer = element("sheet.footer"), keyboard = app.keyboards.firstMatch
        for _ in 0..<times {
            // 面板底部的按钮在最大的字时叠成两行，比平常高得多：按它真的在哪算。没有面板的页面留出标签栏。
            let covers = [footer, keyboard].filter(\.exists).map(\.frame.minY)
            let bottom = min(covers.min() ?? height, height * 0.87) - 10, top = height * 0.14
            let frame = e.frame
            let off = frame.minY < top ? top + 20 - frame.minY : frame.maxY > bottom ? max(bottom - 20 - frame.maxY, top + 20 - frame.minY) : 0
            guard off != 0 else { break }
            // 从看得见的那一块的边上开始拖，一次最多拖三成高。
            let step = max(-0.3, min(0.3, off / height)), from = off > 0 ? 0.18 : min(0.55, bottom / height - 0.03)
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: from))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: from + step)),
                       withVelocity: .default, thenHoldForDuration: 0.1)
            if e.frame == frame { break } // 到底了
        }
        // 还在滑的时候点一下只会让它停住，点不中东西。
        for _ in 0..<10 {
            let frame = e.frame
            Thread.sleep(forTimeInterval: 0.25)
            if e.frame == frame { break }
        }
        return e
    }

    @MainActor
    func press(_ e: XCUIElement) {
        if e.isHittable { e.tap() } else { e.coordinate(withNormalizedOffset: CGVector(dx: 0.25, dy: 0.5)).tap() }
    }

    @MainActor
    func type(_ id: String, _ text: String) {
        let field = reveal(id)
        // 点右边：光标落在最后，才能把原来的都删掉。
        field.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        if let old = field.value as? String, !old.isEmpty, old != "--:--" {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: old.count))
        }
        field.typeText(text + "\n")
    }

    /// 系统的日历里点一天，再收起来。
    @MainActor
    func pick(_ id: String, day: Int) {
        press(reveal(id))
        let cell = app.buttons.matching(NSPredicate(format: "label CONTAINS %@ OR label CONTAINS %@", "12月\(day)日", "December \(day)")).firstMatch
        waitFor(cell).tap()
        app.buttons["PopoverDismissRegion"].firstMatch.tap()
        XCTAssertTrue(cell.waitForNonExistence(timeout: Self.timeout), "日历没有收起")
    }

    @MainActor
    func choose(_ id: String, _ title: String) {
        press(reveal(id))
        waitFor(app.buttons[title].firstMatch).tap()
    }

    @MainActor
    func shot(_ name: String, _ largest: Bool) { snap("editing", largest ? "\(name)--largest" : name) }

    // MARK: - 住宿

    @MainActor
    func testStayFieldsAndMovingTheCheckInDay() async throws {
        for largest in [false, true] {
            try await openEditor(Self.inn, largest: largest)
            reveal("editor.checkOut")
            shot("edit--stay", largest)
            pick("editor.checkIn", day: 11)
            let note = reveal("editor.moveNote")
            XCTAssertEqual(note.label, "保存后这一项会挪到 12/11 周五，退房日是 12/13 周日，住 2 晚。")
            shot("edit--stay-move", largest)
            element("editor.submit").tap()
            waitFor(text("已保存，这一项在 12/11 周五"))
        }
        toast.buttons["撤回"].tap()
        waitFor(text("已撤回"))
    }

    @MainActor
    func testTheCheckOutDayMustBeInTheTrip() async throws {
        try await openEditor(Self.inn)
        pick("editor.checkOut", day: 16)
        element("editor.submit").tap()
        waitFor(text("要在这趟旅行里：12/10 周四 到 12/14 周一"))
        XCTAssertTrue(element("editor.submit").exists)
    }

    /// 「挪到另一天」也先说清退房日。
    @MainActor
    func testMovingAStayToAnotherDaySaysTheCheckOutDay() async throws {
        for largest in [false, true] {
            try await openEditor(Self.inn, largest: largest)
            XCTAssertEqual(reveal("editor.dayMoveNote").label, "挪过去以后，入住日是 12/11 周五，退房日是 12/13 周日。")
            choose("editor.toDay", "12/14 周一")
            XCTAssertEqual(reveal("editor.dayMoveNote").label, "挪过去以后退房日是 12/16 周三，超出了这趟旅行。先把退房日改早，或者在设置里改旅行日期。")
            XCTAssertFalse(element("editor.moveToDay").isEnabled)
            shot("edit--stay-day-outside", largest)
        }
    }

    // MARK: - 换类型

    @MainActor
    func testChangingTheTypeAsksFirst() async throws {
        for largest in [false, true] {
            try await openEditor(Self.inn, largest: largest)
            choose("editor.type", "吃")
            let alert = waitFor(app.alerts.firstMatch)
            XCTAssertTrue(alert.label.contains("换成「吃」？"), alert.label)
            let said = alert.staticTexts.allElementsBoundByIndex.map(\.label).joined(separator: "\n")
            for part in ["入住：12/10 周四", "退房：12/12 周六", "房型：三人间", "确认号：RS-2048"] { XCTAssertTrue(said.contains(part), said) }
            shot("edit--change-type", largest)
            alert.buttons["取消"].tap()
            XCTAssertEqual(reveal("editor.type").value as? String, "住")
            XCTAssertTrue(element("editor.checkOut").exists, "取消了还是换掉了")
        }
        choose("editor.type", "吃")
        waitFor(app.alerts.firstMatch).buttons["换类型"].tap()
        XCTAssertTrue(element("editor.checkOut").waitForNonExistence(timeout: Self.timeout))
        element("editor.submit").tap()
        waitFor(text("已保存"))
    }

    /// 放了几个备选的住宿：选了别的类型就说清怎么办，类型不变。
    @MainActor
    func testAStayWithOptionsSaysWhyItsTypeCannotChange() async throws {
        for largest in [false, true] {
            try await openEditor(Self.undecided, largest: largest)
            choose("editor.type", "吃")
            let why = NSPredicate(format: "label BEGINSWITH '这一项放了几个备选'")
            waitFor(app.staticTexts.matching(why).firstMatch)
            XCTAssertFalse(app.alerts.firstMatch.exists)
            XCTAssertEqual(reveal("editor.type").value as? String, "住")
            shot("edit--type-options", largest)
        }
    }

    // MARK: - 交通、花费、链接

    @MainActor
    func testTransportFields() async throws {
        for largest in [false, true] {
            try await openEditor(Self.train, largest: largest)
            XCTAssertEqual(reveal("editor.transport.number").value as? String, "星风 3 号")
            shot("edit--transport", largest)
        }
        try await openEditor(Self.train)
        type("editor.transport.number", "星风 5 号")
        type("editor.transport.seats", "3 车 5A")
        element("editor.submit").tap()
        waitFor(text("已保存"))
        let shown = app.staticTexts.matching(NSPredicate(format: "label CONTAINS '星风 5 号'")).firstMatch
        scroll(to: shown, 6)
        waitFor(shown)
    }

    @MainActor
    func testEstimateAndLinksThenAConflictShowsBothSides() async throws {
        for largest in [false, true] {
            try await openEditor(Self.walk, largest: largest)
            type("editor.estimate.min", "1000")
            press(reveal("editor.link.add"))
            type("editor.link.url.0", "example.org")
            element("editor.submit").tap()
            waitFor(text("写完整的网址，以 https:// 或 http:// 开头"))
            type("editor.link.url.0", "https://example.org/mine")
            reveal("editor.estimate.min")
            shot("edit--estimate-links", largest)
            try await patchItem(Self.walk, #"{"estimate":{"min":3000,"max":5000,"currency":"JPY"},"estimate_per_person":true,"links":[{"label":"官网","url":"https://example.org/theirs"}]}"#)
            element("editor.submit").tap()
            waitFor(element("editor.conflict"))
            let said = app.staticTexts.matching(NSPredicate(format: "label CONTAINS '你填的链接'")).firstMatch.label
            for part in ["预估花费：JP¥3,000–5,000 每人", "链接：官网（https://example.org/theirs）", "你填的链接：example.org（https://example.org/mine）"] {
                XCTAssertTrue(said.contains(part), said)
            }
            shot("edit--conflict", largest)
        }
        button("还是用我的").tap()
        waitFor(text("已保存"))
    }

    /// 像另一个人在别处改了这一项。
    @MainActor
    func patchItem(_ path: String, _ body: String) async throws {
        let url = "\(Self.mockURL)/api/v1/books/\(Self.book)/items/\(path.split(separator: "/").last!)"
        let (data, _) = try await URLSession.shared.data(from: URL(string: url)!)
        let item = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        var request = URLRequest(url: URL(string: url)!)
        request.httpMethod = "PATCH"
        request.setValue("\"\(item?["version"] as? Int ?? 0)\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(body.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    // MARK: - 旅行日期

    @MainActor
    func testChangingTheTripDatesListsWhatIsOutside() async throws {
        for largest in [false, true] {
            try await open("/settings", largest: largest)
            waitFor(element("settings.page"))
            reveal("settings.saveDates")
            shot("settings--dates", largest)
            pick("settings.end", day: 12)
            press(reveal("settings.saveDates"))
            let said = waitFor(element("settings.outside"))
            XCTAssertEqual(said.label, "没有改成 12/10 周四 到 12/12 周六：下面这几天还有内容在新的日期之外。先挪走或删掉，再来改。")
            XCTAssertTrue(element("settings.outside.2026-12-13").exists && element("settings.outside.2026-12-14").exists)
            reveal("settings.outside.2026-12-13")
            shot("settings--dates-outside", largest)
        }
        // 点一天去看它。
        element("settings.outside.2026-12-13").tap()
        waitFor(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '12/13 周日 · '")).firstMatch)
    }

    @MainActor
    func testMakingTheTripLongerCanBeTakenBack() async throws {
        try await open("/settings")
        waitFor(element("settings.page"))
        pick("settings.end", day: 16)
        press(reveal("settings.saveDates"))
        waitFor(text("已改旅行日期"))
        toast.buttons["撤回"].tap()
        waitFor(text("已撤回"))
        XCTAssertFalse(element("settings.outside").exists)
    }
}
