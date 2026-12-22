import XCTest

/// 第 4 段 B：选照片和上传（设计文档 §7）。
/// - 参考图 `album--upload-queue`（网页 states.mjs：「从相册选」选两张画出来的示例图，传完）：两张图的名字要和网页一样，
///   系统的选择器给不了这两个名字，所以这一张用调试版的 `TP_PICKER_SAMPLES` 把画出来的两张交给同一个入口
///   （`AlbumStore.presentPicker` → `add`，和选择器选好之后走的是同一段）。
/// - 做完的标准：真的系统选择器（PHPicker），选相册里的十张示例图（`scripts/build.sh` 在跑测试前放进模拟器的相册，
///   `scripts/sample-photos.swift` 画的，没有人），传到一半按 Home 切到后台，再回来；十张都在、各一条，
///   直接问假后端也正好多了这十张。
final class AlbumUploadUITests: TPUITestCase {
    static let book = AlbumUITests.book
    /// 相册里的原文件名去掉扩展名（选择器给的是名字加上它交出的文件的扩展名，这里是 `.jpeg`）。
    static let samples = (1...10).map { String(format: "tp-sample-%02d", $0) }

    static func stem(_ s: String) -> String? {
        s.range(of: #"tp-sample-\d\d"#, options: .regularExpression).map { String(s[$0]) }
    }

    @MainActor
    func open(_ extra: [String: String] = [:], mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "album"].merging(extra) { $1 })
        waitFor(text("15 张 · 已用 71.8 MB，共 20 GB"), 20)
    }

    @MainActor
    func usage(_ count: Int) -> XCUIElement {
        app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "\(count) 张 · 已用")).firstMatch
    }

    @MainActor
    func testUploadQueue() async throws {
        try await open(["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210;示例-山.png:210,170,120"])
        element("album.upload.library").tap()
        waitFor(text("已传 2 / 2 张"), 30)
        waitFor(usage(17), 15)
        XCTAssertTrue(text("示例-湖.png").exists)
        XCTAssertTrue(text("示例-山.png").exists)
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == %@", "已传好")).count, 2)
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == %@", "1 KB")).count, 2)
        XCTAssertTrue(button("清掉已传完的").exists)
        XCTAssertTrue(text("IMG_2050.HEIC").exists, "上次没传完的那一张还在下面")
        snap("album", "album--upload-queue")

        // 清掉已传完的：队列收起，照片在墙上（未归类）。
        button("清掉已传完的").tap()
        XCTAssertTrue(text("已传 2 / 2 张").waitForNonExistence(timeout: 5))
        unsortedChip().tap()
        waitFor(app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "看大图：示例-湖.png，")).firstMatch, 15)
    }

    /// 「从相册选」打开的是系统的照片选择器；取消就收起，什么也不传。
    @MainActor
    func testLibraryOpensTheSystemPicker() async throws {
        try await open()
        element("album.upload.library").tap()
        let grid = app.images.matching(identifier: "PXGGridLayout-Info").firstMatch
        waitFor(grid, 20)
        app.buttons["Cancel"].firstMatch.tap()
        XCTAssertTrue(grid.waitForNonExistence(timeout: 10))
        XCTAssertFalse(element("album.queue").exists)
    }

    /// 点选择器里的一张。选择器在另一个进程里画，有的系统版本上界面测试算不出它的点击位置
    /// （CI 上见过 "hit point {-1, -1}"），这时按坐标点它的中心；第一次遇到时把界面树打到日志里，方便查。
    @MainActor
    private func pick(_ tile: XCUIElement) {
        if tile.isHittable {
            tile.tap()
            return
        }
        if !loggedPickerTree {
            loggedPickerTree = true
            print("选择器里的格子点不到，界面树：\n\(app.debugDescription)")
        }
        let frame = tile.frame
        XCTAssertTrue(app.frame.contains(CGPoint(x: frame.midX, y: frame.midY)), "\(tile) 不在屏幕上")
        tile.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    }

    private var loggedPickerTree = false

    /// 做完的标准：选十张上传，中途把 App 切到后台再回来，十张都在且各一条。
    @MainActor
    func testTenPickedPhotosArriveOnceEachAcrossTheBackground() async throws {
        try await open(mock: Mock(photosHeldAfter: 3))
        element("album.upload.library").tap()
        // 相册里最新的十张是示例图（拍摄于 2026-12-11，比模拟器自带的照片都新，排在最前面）。
        let grid = app.images.matching(identifier: "PXGGridLayout-Info")
        waitFor(grid.firstMatch, 20)
        for i in 0..<10 { pick(grid.element(boundBy: i)) }
        let done = app.buttons.matching(NSPredicate(format: "label IN %@", ["Done", "完成", "Add", "添加"])).firstMatch
        XCTAssertTrue(done.isEnabled)
        done.tap()

        // 传到一半：假后端收下三张，后面的扣着，切到后台以后才放行（在后台里接着传）。
        let summary = element("album.queue.summary")
        waitFor(summary, 20)
        let started = NSPredicate(format: "label == '已传 3 / 10 张'")
        let midway = XCTNSPredicateExpectation(predicate: started, object: summary)
        XCTAssertEqual(XCTWaiter.wait(for: [midway], timeout: 60), .completed, "没等到传到一半：\(summary.label)")
        XCUIDevice.shared.press(.home)
        XCTAssertTrue(app.wait(for: .runningBackground, timeout: 20) || app.state == .runningBackgroundSuspended)
        try await letPhotosThrough()
        try await Task.sleep(for: .seconds(5))
        app.activate()

        waitFor(text("已传 10 / 10 张"), 120)
        for name in Self.samples {
            XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", name + ".")).count, 1,
                           "\(name) 在队列里一行")
        }
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == %@", "已传好")).count, 10)
        waitFor(usage(25), 20)

        // 假后端：正好多了这十张，每张一条。
        let names = try await serverFilenames()
        XCTAssertEqual(names.count, 25)
        for name in Self.samples {
            XCTAssertEqual(names.filter { Self.stem($0) == name }.count, 1, "\(name) 在服务端一条")
        }

        // 墙上：未归类里每张都在。
        button("清掉已传完的").tap()
        unsortedChip().tap()
        var seen = Set<String>()
        for _ in 0..<8 {
            for tile in app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "看大图：tp-sample-")).allElementsBoundByIndex {
                if let stem = Self.stem(tile.label) { seen.insert(stem) }
            }
            if seen.count == 10 { break }
            app.swipeUp()
        }
        XCTAssertEqual(seen, Set(Self.samples))
    }

    /// 筛选胶囊的「未归类」在一排的最右边：先把这一排往左滑。
    @MainActor
    func unsortedChip() -> XCUIElement {
        let row = app.scrollViews["看哪些照片"].firstMatch
        waitFor(row)
        row.swipeLeft()
        row.swipeLeft()
        return waitFor(element("album.chip.unsorted"))
    }

    @MainActor
    private func letPhotosThrough() async throws {
        var request = URLRequest(url: try XCTUnwrap(URL(string: "\(Self.mockURL)/__mock/photos")))
        request.httpMethod = "POST"
        request.httpBody = Data(#"{"held":false}"#.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    /// 假后端里这本书现在的照片（全部，只要文件名）。
    @MainActor
    func serverFilenames() async throws -> [String] {
        var names: [String] = []
        var cursor: String?
        repeat {
            var url = URLComponents(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/album/photos")!
            url.queryItems = [URLQueryItem(name: "limit", value: "100")] + (cursor.map { [URLQueryItem(name: "cursor", value: $0)] } ?? [])
            let (data, response) = try await URLSession.shared.data(from: url.url!)
            XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
            let page = try JSONSerialization.jsonObject(with: data) as? [String: Any] ?? [:]
            names += (page["items"] as? [[String: Any]] ?? []).compactMap { $0["filename"] as? String }
            cursor = page["next_cursor"] as? String
        } while cursor != nil
        return names
    }
}
