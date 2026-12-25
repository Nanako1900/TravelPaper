import XCTest

/// 第 4 段 A：图册（照片墙、大图、多选、改归属、删除与恢复、行程里的入口）。每个状态截一张图，
/// 文件名和设置照 reference/album/*.md（frontend/scripts/visual-spec/states.mjs 里同名的状态：都在出发前，
/// 时钟是默认的 12/1 10:00；加载骨架用 slow 场景）。整页的状态只截第一屏，往下的部分用断言检查。
final class AlbumUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func open(_ mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "album"])
    }

    /// 照片墙是懒加载的：字最大时滑下去才有那一格，先等页头。
    @MainActor
    func open(largest: Bool) async throws {
        try await open()
        if largest {
            app.terminate()
            app.launchArguments = TodayFirstUITests.largest
            app.launch()
        }
        waitFor(button("从相册选"))
    }

    /// 墙上的一张（读屏念「看大图：文件名，谁拍的，…」，选择时「选中 文件名，…」）。
    @MainActor
    func tile(_ name: String, selecting: Bool = false) -> XCUIElement {
        let prefix = selecting ? "选中 \(name)" : "看大图：\(name)"
        return app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", prefix + "，")).firstMatch
    }

    @MainActor
    @discardableResult
    func scrollTo(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        scroll(to: e, 12)
        XCTAssertTrue(e.isHittable, "\(e) 滑不到", file: file, line: line)
        return e
    }

    /// 按住往下拖，正好把 `e` 拖回到 `y`（不带惯性，不会拉出下拉刷新）。
    @MainActor
    func dragBack(_ e: XCUIElement, to y: CGFloat) {
        let delta = y - e.frame.minY
        guard delta > 1 else { return }
        let window = app.windows.firstMatch
        let from = window.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3))
        from.press(forDuration: 0.1, thenDragTo: from.withOffset(CGVector(dx: 0, dy: delta)), withVelocity: 300,
                   thenHoldForDuration: 0.3)
    }

    @MainActor
    func waitForWall() {
        waitFor(tile("IMG_1001.HEIC"), 15)
        waitFor(text("15 张 · 已用 71.8 MB，共 20 GB"))
    }

    // MARK: - 参考图的九个状态

    @MainActor
    func testByDay() async throws {
        try await open()
        waitForWall()
        waitFor(text("第1天 · 12/10 周四"))
        XCTAssertTrue(text("按拍摄时间自动归到那一天").exists || element("album.upload.destination").exists)
        XCTAssertTrue(text("IMG_2050.HEIC").exists, "上次没传完的一张")
        XCTAssertTrue(button("选择").exists)
        snap("album", "album--by-day")

        // 往下：每一天，没有预览的格子写格式和文件名，未归类在最后，下载原图和我删掉的。
        let raw = scrollTo(tile("DSC_0420.DNG"))
        XCTAssertTrue(raw.label.contains("阿树 拍的"))
        XCTAssertTrue(text("没有预览").exists)
        scrollTo(tile("IMG_1033.HEIC"))
        XCTAssertTrue(text("预览生成中").exists)
        scrollTo(text("未归类"))
        scrollTo(element("album.download.all"))
        XCTAssertTrue(text("我删掉的 · 1 张").exists)
        // 我删掉的那张不在墙上。
        XCTAssertFalse(tile("IMG_2015.HEIC").exists)
    }

    @MainActor
    func testByPlace() async throws {
        try await open()
        waitForWall()
        button("按景点").tap()
        waitFor(text("到雾川站"))
        XCTAssertTrue(text("入住河畔旅舍").exists)
        snap("album", "album--by-place")
        scrollTo(text("老街散步"))
        scrollTo(text("没归到景点"))
    }

    @MainActor
    func testOneDay() async throws {
        try await open()
        waitForWall()
        element("album.chip.2026-12-10").tap()
        waitFor(button("下载这一天"), 15)
        XCTAssertFalse(text("第2天 · 12/11 周五").exists)
        XCTAssertTrue(text("第1天 · 12/10 周四").exists)
        // 在某一天里选的照片默认传到这一天。
        XCTAssertTrue(element("album.upload.destination").label.contains("第1天 · 12/10 周四"))
        snap("album", "album--one-day")
    }

    @MainActor
    func testViewer() async throws {
        try await open()
        waitForWall()
        tapVisible(tile("IMG_1001.HEIC"))
        waitFor(text("小禾 拍的"))
        waitFor(text("1 / 15"))
        XCTAssertTrue(text("拍摄于 12/10 14:41 · 归在 第1天 · 12/10 周四 · 到雾川站").exists)
        XCTAssertTrue(text("原图 HEIC · 1.9 MB · IMG_1001.HEIC").exists)
        XCTAssertTrue(element("album.viewer.download").exists)
        XCTAssertTrue(element("album.viewer.save").exists)
        XCTAssertTrue(element("album.viewer.move").exists)
        // 别人传的：没有删除。
        XCTAssertFalse(element("album.viewer.delete").exists)
        XCTAssertFalse(button("上一张").isEnabled)
        sleep(2)
        snap("album", "album--viewer")

        button("下一张").tap()
        waitFor(text("2 / 15"))
        waitFor(text("阿树 拍的"))
        XCTAssertTrue(element("album.viewer.delete").exists, "自己传的可以删")
        // 左右滑也换一张。
        app.swipeRight()
        waitFor(text("1 / 15"))
        element("album.viewer.close").tap()
        waitFor(tile("IMG_1001.HEIC"))
    }

    @MainActor
    func testViewerNoPreview() async throws {
        try await open()
        waitForWall()
        scrollTo(tile("DSC_0420.DNG")).tap()
        waitFor(text("11 / 15"))
        waitFor(text("这个格式出不了预览，可以下载原图。"))
        XCTAssertTrue(text("原图 DNG · 25.3 MB · DSC_0420.DNG").exists)
        XCTAssertTrue(element("album.viewer.delete").exists)
        snap("album", "album--viewer-no-preview")
    }

    /// 放进阅读页（B）：默认是照片自己归到的那一项，确认前写明谁拍的、外面看不看得到、会留着；放好后阅读页里有它，
    /// 撤回后没有了。默认字号和最大字号各走一遍。
    @MainActor
    func testPutAPhotoInTheReader() async throws {
        for largest in [false, true] {
            let suffix = largest ? "--largest" : ""
            try await open(largest: largest)
            let photo = tile("IMG_1004.JPG")
            scroll(to: photo, 14)
            tapVisible(photo)
            // 小禾拍的，归在 老街散步；我（阿树）也能放。
            tapVisible(waitFor(element("album.viewer.reader")))
            let item = waitFor(element("readerPhoto.item.老街散步"))
            XCTAssertTrue(item.isSelected)
            XCTAssertTrue(element("readerPhoto.who").label.contains("小禾 拍的"))
            snap("album", "album--reader-photo\(suffix)")
            // 换到住宿：没打开「住处的名字和地址」，外面看不到。
            for (choice, says) in [("入住河畔旅舍", "外面的人看不到这张"), ("老街散步", "拍到住处的也一样")] {
                let chip = element("readerPhoto.item.\(choice)")
                scroll(to: chip, 6)
                tapVisible(chip)
                XCTAssertTrue(chip.isSelected)
                element("readerPhoto.submit").tap()
                let alert = waitFor(app.alerts.firstMatch)
                for words in ["这张是小禾拍的。", says, "以后在图册里删掉原图，阅读页这张还在。"] {
                    XCTAssertTrue(alert.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", words)).firstMatch.exists, words)
                }
                XCTAssertTrue(alert.label.contains(choice), alert.label)
                snap("album", "album--reader-photo-confirm-\(choice == "老街散步" ? "item" : "stay")\(suffix)")
                alert.buttons[choice == "老街散步" ? "放进去" : "取消"].tap()
            }
            waitFor(text("已放进阅读页"), 15)
            XCTAssertTrue(element("readerPhoto.sheet").waitForNonExistence(timeout: Self.timeout))
            snap("album", "album--reader-photo-done\(suffix)")
            element("album.viewer.close").tap()
            app.tabBars.buttons["旅书"].tap()
            let shown = app.images["老街散步"].firstMatch
            scroll(to: shown, 20)
            XCTAssertTrue(shown.exists, "阅读页里没有这张")
            if largest { continue }
            snap("album", "album--reader-photo-in-reader")
            tapVisible(toast.buttons["撤回"])
            waitFor(text("已撤回"))
            XCTAssertTrue(shown.waitForNonExistence(timeout: Self.timeout), "撤回后阅读页还有这张")
        }
    }

    /// 放不成的三种都说清楚，不会像放好了一样：大图还没生成好、出不了大图、对方刚改过同一天。
    @MainActor
    func testAPhotoThatCannotGoInTheReader() async throws {
        func choose(_ name: String) {
            let photo = tile(name)
            scrollTo(photo)
            tapVisible(photo)
            tapVisible(waitFor(element("album.viewer.reader")))
            waitFor(element("readerPhoto.onTheDay"))
        }
        func put() {
            element("readerPhoto.submit").tap()
            waitFor(app.alerts.firstMatch).buttons["放进去"].tap()
        }
        func close() {
            app.buttons["关闭面板"].firstMatch.tap()
            XCTAssertTrue(element("readerPhoto.sheet").waitForNonExistence(timeout: Self.timeout))
            element("album.viewer.close").tap()
        }
        // 对方刚改过同一天：先说，再点一次才放。
        for largest in [true, false] {
            try await open(largest: largest)
            choose("IMG_1001.HEIC")
            tapVisible(element("readerPhoto.onTheDay"))
            XCTAssertTrue(element("readerPhoto.onTheDay").isSelected)
            try await changeDay("2026-12-10", version: 0)
            put()
            waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '刚改过这里，这张还没放进去'")).firstMatch)
            XCTAssertFalse(text("已放进阅读页").exists)
            snap("album", "album--reader-photo-changed\(largest ? "--largest" : "")")
            put()
            waitFor(text("已放进阅读页"))
        }
        element("album.viewer.close").tap()

        choose("DSC_0420.DNG")
        waitFor(text("这张出不了大图，放不进阅读页。"))
        XCTAssertFalse(element("readerPhoto.submit").isEnabled)
        close()

        choose("IMG_1033.HEIC")
        put()
        waitFor(text("大图还没生成好，这张还没放进去。过一会儿再试。"))
        close()
    }

    /// 别人在另一台手机上改了这一天。
    @MainActor
    private func changeDay(_ date: String, version: Int) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/days/\(date)")!)
        request.httpMethod = "PATCH"
        request.setValue("\"\(version)\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/merge-patch+json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(#"{"title":"雾川的第一天"}"#.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    /// 在大图上删自己的一张：先问，说明放进阅读页的会留着；「取消」不删。
    @MainActor
    func testDeletingSaysTheReaderKeepsItsCopy() async throws {
        for (n, (answer, largest)) in [("取消", true), ("取消", false), ("删除", false)].enumerated() {
            if n < 2 { try await open(largest: largest) }
            let mine = tile("IMG_2001.HEIC")
            scroll(to: mine, 12)
            tapVisible(mine)
            tapVisible(waitFor(element("album.viewer.delete")))
            let alert = waitFor(app.alerts.firstMatch)
            XCTAssertEqual(alert.label, "删除这张照片？")
            XCTAssertTrue(alert.staticTexts.matching(NSPredicate(format: "label CONTAINS '已经放进阅读页的是单独的一份，会留着。'")).firstMatch.exists)
            if n < 2 { snap("album", "album--delete-confirm\(largest ? "--largest" : "")") }
            alert.buttons[answer].tap()
            if n < 2 {
                XCTAssertTrue(alert.waitForNonExistence(timeout: Self.timeout))
                XCTAssertFalse(toast.exists)
                element("album.viewer.close").tap()
            }
        }
        waitFor(text("已删除 1 张"))
    }

    @MainActor
    func testMoveSheet() async throws {
        try await open()
        waitForWall()
        tapVisible(tile("IMG_1001.HEIC"))
        waitFor(element("album.viewer.move")).tap()
        waitFor(text("把 1 张移到"))
        waitFor(text("哪个景点"))
        waitFor(button("到雾川站"))
        XCTAssertTrue(button("第1天 12/10").isSelected)
        XCTAssertTrue(button("到雾川站").isSelected)
        sleep(1)
        snap("album", "album--move-sheet")

        // 移到未归类：这一张跟着走（未归类在最后），墙上说已移动。
        button("未归类").tap()
        element("album.dest.submit").tap()
        waitFor(text("已移动 1 张"))
        waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "归在 未归类")).firstMatch)
    }

    @MainActor
    func testSelect() async throws {
        try await open()
        waitForWall()
        let usage = element("album.usage")
        let top = usage.frame.minY
        element("album.select").tap()
        waitFor(text("点照片来选"))
        // 第一行在浮着的标签栏后面：点的时候界面测试会把它滚上来。截图前滚回顶上（和网页的图一样）。
        tapVisible(tile("IMG_1001.HEIC", selecting: true))
        tapVisible(tile("IMG_2001.HEIC", selecting: true))
        dragBack(usage, to: top)
        waitFor(text("已选 2 张"))
        XCTAssertTrue(text("只能删除自己传的照片").exists)
        XCTAssertFalse(element("album.select.delete").isEnabled)
        XCTAssertTrue(tile("IMG_1001.HEIC", selecting: true).isSelected)
        snap("album", "album--select")
    }

    @MainActor
    func testEmpty() async throws {
        try await launch()
        waitFor(element("home.newBook")).tap()
        let title = waitFor(element("newBook.title"))
        title.tap()
        title.typeText("周末小旅")
        pickDate("出发", day: 19)
        pickDate("回来", day: 20)
        element("newBook.submit").tap()
        waitFor(text("开好了"))
        button("打开空白的行程").tap()
        waitFor(app.tabBars.buttons["图册"]).tap()
        waitFor(text("还没有照片。拍了照就传上来，大家都能看到原图。"))
        XCTAssertTrue(text("0 张 · 已用 1 KB，共 20 GB").exists)
        XCTAssertFalse(button("选择").exists)
        snap("album", "album--empty")
    }

    @MainActor
    func testLoading() async throws {
        try await open(.init(scenario: "slow"))
        waitFor(element("album.upload.library"))
        XCTAssertFalse(tile("IMG_1001.HEIC").exists)
        snap("album", "album--loading")
    }

    // MARK: - 行为

    /// 删除自己的两张：已删除 · 撤回 → 已恢复（网页 AlbumPage.test「deletes my photos with 撤回」）。
    @MainActor
    func testDeleteMineWithUndo() async throws {
        try await open()
        waitForWall()
        element("album.select").tap()
        tapVisible(tile("IMG_2001.HEIC", selecting: true))
        tapVisible(tile("IMG_2002.HEIC", selecting: true))
        waitFor(text("已选 2 张"))
        element("album.select.delete").tap()
        let alert = waitFor(app.alerts.firstMatch)
        XCTAssertEqual(alert.label, "删除 2 张照片？")
        alert.buttons["删除"].tap()
        waitFor(text("已删除 2 张"))
        let gone = tile("IMG_2001.HEIC", selecting: true)
        XCTAssertTrue(gone.waitForNonExistence(timeout: 10))
        button("撤回").tap()
        waitFor(text("已恢复 2 张"), 15)
        waitFor(tile("IMG_2001.HEIC", selecting: true))
    }

    /// 上次没传完的「放弃」：这一行没有了（网页「lists my unfinished registration from last time」）。
    @MainActor
    func testGiveUpUnfinished() async throws {
        try await open()
        waitForWall()
        let row = waitFor(text("IMG_2050.HEIC"))
        button("放弃 IMG_2050.HEIC").tap()
        XCTAssertTrue(row.waitForNonExistence(timeout: 10))
        XCTAssertFalse(text("上次没传完").exists)
    }

    /// 我删掉的：展开、恢复，它回到墙上。
    @MainActor
    func testRestoreDeleted() async throws {
        try await open()
        waitForWall()
        scrollTo(element("album.deleted")).tap()
        let restore = scrollTo(button("恢复"))
        restore.tap()
        waitFor(text("已恢复 1 张"))
        XCTAssertTrue(element("album.deleted").waitForNonExistence(timeout: 10))
    }

    /// 行程里的入口：这一天的照片 → 图册标签只看那一天；这里的照片 → 推入只看那个景点，返回回到那一项，
    /// 传照片传到那里（网页「shows 这一天的照片 on a day and 这里的照片 on an item」）。
    @MainActor
    func testEntriesFromItinerary() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "itinerary"])
        let dayLink = scrollTo(button("这一天的照片 6 张"))
        dayLink.tap()
        waitFor(button("下载这一天"), 15)
        XCTAssertTrue(app.tabBars.buttons["图册"].isSelected)
        XCTAssertTrue(element("album.chip.2026-12-10").isSelected)

        app.tabBars.buttons["行程"].tap()
        let row = element("itinerary.item.老街散步")
        scrollTo(row).tap()
        let here = scrollTo(button("这里的照片 3 张"))
        here.tap()
        waitFor(button("下载这个景点"), 15)
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "看大图：")).count, 3)
        XCTAssertTrue(element("album.upload.destination").label.contains("老街散步"))
        XCTAssertTrue(element("album.chip.item").isSelected)
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(element("item.title"))
    }
}
