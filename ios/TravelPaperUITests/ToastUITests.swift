import XCTest

/// 撤回提示占自己的一段地方：不盖住标签栏、悬浮的按钮和面板底部的按钮，盖住过的按钮能滚到它上面来点。
/// 截图存到 ios/Screenshots/toast/（没有参考图：网页的提示盖在内容上面）。
final class ToastUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func expectClear(_ e: XCUIElement, _ what: String, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(e.exists, "\(what) 不在", file: file, line: line)
        XCTAssertTrue(e.isHittable, "\(what) 点不到", file: file, line: line)
        XCTAssertFalse(e.frame.intersects(toast.frame), "\(what) \(e.frame) 和提示 \(toast.frame) 叠着", file: file, line: line)
    }

    /// 等提示的进场动画停下来：两次量到的位置一样。
    @MainActor
    func waitForToast(_ message: String, file: StaticString = #filePath, line: UInt = #line) {
        waitFor(text(message), file: file, line: line)
        var last = CGRect.null
        for _ in 0..<20 where toast.frame != last {
            last = toast.frame
            _ = toast.waitForNonExistence(timeout: 0.3)
        }
    }

    /// 路上的今天页：提示在标签栏和悬浮的「拍一张」「记一笔」之间，按钮让到它上面。
    @MainActor
    func testTheFloatingButtonsMoveAboveTheToast() async throws {
        try await launch(Mock(tripDay: "1 16:00"),
                         extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"])
        let capture = waitFor(button("拍一张"))
        let before = capture.frame
        tapVisible(capture)
        waitForToast("放进待整理了")
        expectClear(capture, "拍一张")
        expectClear(button("记一笔"), "记一笔")
        for tab in ["今天", "行程", "账本", "图册", "旅书"] { expectClear(app.tabBars.buttons[tab], tab) }
        XCTAssertLessThan(capture.frame.maxY, before.minY, "按钮没有让开")
        snap("toast", "today--on-the-road")
    }

    /// 出发前的账本：删掉一笔之后，「记一笔」还点得到。
    @MainActor
    func testTheLedgerButtonMovesAboveTheToast() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "ledger"])
        waitFor(element("ledger.summary"))
        let row = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'ledger.expense.'")).firstMatch
        scroll(to: row, 12)
        tapVisible(row)
        waitFor(text("改这笔账"))
        tapVisible(element("expense.delete"))
        waitForToast("已删除")
        expectClear(button("记一笔"), "记一笔")
        for tab in ["今天", "账本"] { expectClear(app.tabBars.buttons[tab], tab) }
        snap("toast", "ledger--deleted")
    }

    /// 标签里和推入的页面：滑到最底下，最后一行在提示上面。
    @MainActor
    func testTheEndOfAPageScrollsAboveTheToast() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(text("还有 9 天出发"))
        let all = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看全部'")).firstMatch
        scroll(to: all, 6)
        tapVisible(all)
        let row = element("bookings.row.办电话卡")
        scroll(to: row, 8)
        tapVisible(row.buttons["我来订"])
        waitForToast("已认领")
        for _ in 0..<6 { app.swipeUp() }
        let rows = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'bookings.row.'"))
        let bottom = rows.allElementsBoundByIndex.map(\.frame.maxY).max() ?? .infinity
        XCTAssertLessThanOrEqual(bottom, toast.frame.minY, "最后一行 \(bottom) 在提示 \(toast.frame) 下面")
        snap("toast", "bookings--end")
    }

    /// 面板里：提示在底部「保存」的上面；内容最下面的按钮能滚到提示上面。
    @MainActor
    func testInASheetTheFooterAndTheLastButtonStayReachable() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(text("还有 9 天出发"))
        let all = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看全部'")).firstMatch
        scroll(to: all, 6)
        tapVisible(all)
        let row = element("bookings.row.办电话卡")
        scroll(to: row, 8)
        tapVisible(row.buttons["我来订"])
        waitForToast("已认领")
        tapVisible(button("改「办电话卡」"))
        waitFor(element("booking.save"))
        waitForToast("已认领")
        expectClear(element("booking.save"), "保存")
        app.swipeUp()
        let last = element("booking.delete")
        scroll(to: last, 4)
        expectClear(last, "删掉")
        expectClear(element("booking.save"), "保存")
        snap("toast", "booking-editor--claimed")
    }

    /// 大图：移动之后，下面的「移动」「存到手机」还点得到。
    @MainActor
    func testTheViewerButtonsMoveAboveTheToast() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "album"])
        let tile = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看大图：IMG_1001.HEIC'")).firstMatch
        tapVisible(waitFor(tile))
        waitFor(element("album.viewer.move")).tap()
        waitFor(text("把 1 张移到"))
        button("未归类").tap()
        element("album.dest.submit").tap()
        waitForToast("已移动 1 张")
        for id in ["album.viewer.download", "album.viewer.save", "album.viewer.move"] { expectClear(element(id), id) }
        snap("toast", "album-viewer--moved")
    }
}
