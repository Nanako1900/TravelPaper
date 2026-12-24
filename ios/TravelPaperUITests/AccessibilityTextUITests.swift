import XCTest

/// 每一页从上到下，屏幕上的每一段字：和底的对比度够 4.5（WCAG 1.4.3，从截图里量），没有和别的字叠在一起。
/// 平常大小的字。量不出也算问题；盖在栏后面的，往下看完还没露出来过就挪出来再量。
final class AccessibilityTextUITests: AccessibilityPages {
    private struct Piece: Equatable {
        let label: String
        let frame: CGRect
        let inBar: Bool
        /// 框扣完是空的（`TextFit.textFrame`）：量不了，算问题。
        var lost = false
    }

    @MainActor
    private func measure(_ names: [String]) async throws {
        continueAfterFailure = true
        var found: [String] = []
        for name in names { found += try await measure(try XCTUnwrap(Self.pages.first { $0.name == name })) }
        for line in found { print("TEXT \(line)") }
        XCTAssertEqual(found, [])
    }

    @MainActor
    private func measure(_ page: Page) async throws -> [String] {
        try await open(page, largest: false)
        var bad: [String] = [], done: Set<String> = [], owed: Set<String> = [], count = 0
        for n in 1...page.screens {
            if n > 1 { scrollOn() }
            try await Task.sleep(for: .seconds(1))
            guard let (seen, shot) = try still() else {
                bad.append("\(page.name)-\(n) 停不下来")
                continue
            }
            bad += seen.filter(\.lost).map { "\(page.name)-\(n) 框扣完是空的，量不了「\($0.label)」 \($0.frame)" }
            let all = seen.filter { !$0.lost }
            let covers = Covers(app, atTop: n == 1)
            let out = all.filter { $0.inBar || !covers.hide($0.frame) }
            for one in out {
                done.insert(one.label)
                count += 1
                if let why = poor(shot, one.frame) { bad.append("\(page.name)-\(n) \(why)「\(one.label)」 \(one.frame)") }
            }
            bad += overlaps(out).map { "\(page.name)-\(n) \($0)" }
            owed.formUnion(all.map(\.label))
        }
        for label in owed.subtracting(done).sorted() {
            if let why = try await settle(label) { bad.append("\(page.name) 一直盖着（\(why)）「\(label)」") }
        }
        print("TEXT \(page.name) 量了 \(count) 段")
        if count == 0 { bad.append("\(page.name) 一段字也没有") }
        return bad
    }

    /// 页面停住时的字和截图：截图前后位置一样才算数。
    @MainActor
    private func still() throws -> ([Piece], CGImage)? {
        for _ in 0..<5 {
            let before = try pieces()
            let shot = XCUIScreen.main.screenshot().image.cgImage
            if let shot, try pieces() == before { return (before, shot) }
            Thread.sleep(forTimeInterval: 0.5)
        }
        return nil
    }

    /// 屏幕上画着的字。不算：不能点的按钮（WCAG 1.4.3 不要求）、图片按钮的名字（只念不画）、
    /// 头像圈里的那一个字（装饰，名字在旁边）、标签栏和键盘（系统的）。
    @MainActor
    private func pieces() throws -> [Piece] {
        let screen = app.frame
        var out: [Piece] = []
        func walk(_ e: any XCUIElementSnapshot, in parent: (any XCUIElementSnapshot)?, inBar: Bool) {
            if [.tabBar, .keyboard, .statusBar].contains(e.elementType) { return }
            if [.button, .link].contains(e.elementType), !e.isEnabled { return }
            if ["表单控制柄", "Sheet Grabber"].contains(e.label) { return } // 系统面板上面的短横
            let inBar = inBar || e.elementType == .navigationBar || Covers.floating.contains(e.identifier)
                || (e.elementType == .button && e.label == "记一笔")
            let button = [.button, .link].contains(e.elementType) && e.children.isEmpty && e.frame.height <= 80
            let text = e.elementType == .staticText && !e.children.contains { $0.elementType == .staticText }
            let label = e.label.trimmingCharacters(in: .whitespacesAndNewlines)
            // 方的框里写不下一个名字：头像（`MemberAvatar`），圈里只画第一个字，名字在旁边。
            let avatar = text && abs(e.frame.width - e.frame.height) < 0.5
            if text || button, !avatar, label.count > 1, !e.frame.isEmpty, e.frame.minY >= screen.minY, e.frame.maxY <= screen.maxY {
                guard e.textFrame != nil else {
                    out.append(Piece(label: label, frame: e.frame, inBar: inBar, lost: true))
                    return
                }
                // 露出来的一截自己扣没了（横着滑的卡片只露一点边）的，和原来一样不量。
                let seen = TextFit.textFrame(onScreen(e.frame), identifier: e.identifier) ?? .null
                // 横着滑的卡片只露出一角：按钮的字在中间，可能一个也没露出来。同样的按钮在露全的那张卡片上量过。
                if button, seen.width < e.frame.width { return }
                // 按钮的框是能点的地方，字在中间。
                if seen.minX >= screen.minX, seen.maxX <= screen.maxX {
                    let whole = button || (parent?.elementType == .button && parent?.frame == e.frame)
                    out.append(Piece(label: label, frame: whole && (40...80).contains(seen.height) ? seen.insetBy(dx: 0, dy: 10) : seen, inBar: inBar))
                }
            }
            for child in e.children { walk(child, in: e, inBar: inBar) }
        }
        walk(try app.snapshot(), in: nil, inBar: false)
        return out
    }

    @MainActor
    private func poor(_ shot: CGImage, _ frame: CGRect) -> String? {
        guard let ratio = Contrast.measure(shot, frame, screen: app.frame.width) else { return "量不出" }
        return ratio >= 4.5 ? nil : String(format: "对比度只有 %.1f", ratio)
    }

    /// 两段字的框叠在一起（上下、左右都超过 5 点）。
    private func overlaps(_ all: [Piece]) -> [String] {
        all.indices.flatMap { i in
            all[(i + 1)...].compactMap { other in
                let both = all[i].frame.intersection(other.frame)
                guard !both.isNull, both.width > 5, both.height > 5, all[i].label != other.label else { return nil }
                return "叠在一起：「\(all[i].label)」\(all[i].frame) 和「\(other.label)」\(other.frame)"
            }
        }
    }

    /// 横着滑的卡片，露出来的那一截（不到 12 点宽就当没露出来，照样量不出）。
    @MainActor
    private func onScreen(_ f: CGRect) -> CGRect {
        let screen = app.frame
        let left = max(f.minX, screen.minX), right = min(f.maxX, screen.maxX)
        return right - left >= 12 ? CGRect(x: left, y: f.minY, width: right - left, height: f.height) : f
    }

    /// 往下看完了还一直盖着的：专门把它挪到露出来的地方，从截图里量。挪不出来、量不够都算问题。
    @MainActor
    private func settle(_ label: String) async throws -> String? {
        func frame() throws -> CGRect? {
            func find(_ e: any XCUIElementSnapshot) -> CGRect? {
                if [.staticText, .button, .link].contains(e.elementType), e.label == label, !e.frame.isEmpty {
                    // 按钮的框是能点的地方，字在中间。
                    return e.elementType != .staticText && e.frame.height >= 40 ? e.frame.insetBy(dx: 0, dy: 10) : e.frame
                }
                for child in e.children {
                    if let f = find(child) { return f }
                }
                return nil
            }
            return find(try app.snapshot())
        }
        for _ in 0..<8 {
            guard let before = try frame() else { return "找不到了" }
            let covers = Covers(app)
            guard covers.hide(before) else {
                let shot = XCUIScreen.main.screenshot().image.cgImage
                guard try frame() == before else { continue }
                guard let shot, let ratio = Contrast.measure(shot, onScreen(before), screen: app.frame.width) else { return "量不出" }
                return ratio >= 4.5 ? nil : String(format: "量出来只有 %.1f", ratio)
            }
            let up = before.minY < covers.top + 16
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: up ? 0.3 : 0.5))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: up ? 0.5 : 0.3)))
            try await Task.sleep(for: .seconds(1))
        }
        return "挪不出来 \(try frame() ?? .zero)"
    }

    @MainActor func testOutsideTheBook() async throws { try await measure(Self.outsideTheBookPages) }
    @MainActor func testReading() async throws { try await measure(Self.readingPages) }
    @MainActor func testLedger() async throws { try await measure(Self.ledgerPages) }
    @MainActor func testAlbumAndInbox() async throws { try await measure(Self.albumAndInboxPages) }
    @MainActor func testEditing() async throws { try await measure(Self.editingPages) }
    @MainActor func testActivityHistorySettings() async throws { try await measure(Self.activityHistorySettingsPages) }
    @MainActor func testBook() async throws { try await measure(Self.bookPages) }
}
