import XCTest

/// 系统的检查没说清是哪一处、或者在盖着的时候报的：自己从页面和截图里量（`AccessibilityAuditUITests` 用）。
extension AccessibilityPages {
    /// 真的是导航栏里的东西。只比位置不行：滚到半透明的栏后面的内容，位置也在栏里。
    @MainActor
    func inBar(_ e: any XCUIElementSnapshot) -> Bool {
        func has(_ s: any XCUIElementSnapshot) -> Bool {
            (s.elementType == e.elementType && s.label == e.label && s.frame == e.frame) || s.children.contains { has($0) }
        }
        return app.navigationBars.allElementsBoundByIndex.contains { bar in
            bar.isHittable && ((try? bar.snapshot()).map { has($0) } ?? false)
        }
    }

    /// 系统说这一屏有字对比度不够，但没说是哪一处：露出来的字全部量一遍，都够才放过。
    @MainActor
    func allTextMeasures(_ covers: Covers) -> Bool {
        guard let page = try? app.snapshot(), let shot = XCUIScreen.main.screenshot().image.cgImage else { return false }
        let screen = app.frame
        var ok = true, count = 0
        func walk(_ e: any XCUIElementSnapshot) {
            // 不能点的按钮不要求对比度（WCAG 1.4.3）；高过 80 的按钮是图片，名字只念不画。
            if e.elementType == .button, !e.isEnabled || (e.children.isEmpty && e.frame.height > 80) { return }
            let leaf = e.elementType == .staticText || (e.elementType == .button && e.children.isEmpty)
            if leaf, !e.label.isEmpty, !e.frame.isEmpty, screen.contains(e.frame), !covers.hide(e.frame) {
                count += 1
                let ratio = Contrast.measure(shot, e.frame, screen: screen.width)
                if (ratio ?? 0) < 4.5 {
                    ok = false
                    print("AUDIT 对比度不够或量不出（\(ratio.map { String(format: "%.1f", $0) } ?? "量不出")）「\(e.label)」 \(e.frame)")
                }
            }
            for child in e.children { walk(child) }
        }
        walk(page)
        return ok && count > 0
    }

    /// 系统说有个名字不是话，但没说是哪一处（图册滚动时格子换掉了）：整页的按钮和链接全部看一遍，
    /// 都有中文的词才放过；单独的文件名、标识符、空名字都不行。
    @MainActor
    func allNamesAreWords() -> Bool {
        guard let page = try? app.snapshot() else { return false }
        var ok = true, count = 0
        func walk(_ e: any XCUIElementSnapshot) {
            if [.button, .link].contains(e.elementType), !e.frame.isEmpty {
                count += 1
                if !e.label.unicodeScalars.contains(where: { (0x4E00...0x9FFF).contains($0.value) }) {
                    ok = false
                    print("AUDIT 名字里没有话「\(e.label)」 \(e.identifier) \(e.frame)")
                }
            }
            for child in e.children { walk(child) }
        }
        walk(page)
        return ok && count > 0
    }

    /// 系统说这一屏有东西太小不好点，但没说是哪一处：露出来的按钮和链接都有 44×44 才放过，
    /// 剩下的只能是「长按选中」的字（`testSelectableTextIsNotTappable`）。
    @MainActor
    func allTargetsAreLarge(_ covers: Covers) -> Bool {
        guard let page = try? app.snapshot() else { return false }
        let screen = app.frame
        var ok = true, count = 0
        func walk(_ e: any XCUIElementSnapshot) {
            if [.button, .link].contains(e.elementType), e.isEnabled, !e.frame.isEmpty, screen.contains(e.frame), !covers.hide(e.frame) {
                count += 1
                if min(e.frame.width, e.frame.height) < 43.5 {
                    ok = false
                    print("AUDIT 不到 44×44「\(e.label)」 \(e.frame)")
                }
            }
            for child in e.children { walk(child) }
        }
        walk(page)
        return ok && count > 0
    }

    /// 横着滑的卡片，露出来的那一截（不到 12 点宽就当没露出来，照样量不出）。
    @MainActor
    func onScreen(_ f: CGRect) -> CGRect {
        let screen = app.frame
        let left = max(f.minX, screen.minX), right = min(f.maxX, screen.maxX)
        return right - left >= 12 ? CGRect(x: left, y: f.minY, width: right - left, height: f.height) : f
    }

    /// 记一笔选人的按钮里，头像圆圈中的那一个字：装饰，全名写在同一个按钮里，另外查。
    @MainActor
    func isInitial(_ e: any XCUIElementSnapshot) -> Bool {
        e.label.count == 1 && app.buttons.matching(NSPredicate(
            format: "identifier BEGINSWITH 'expense.payer.' OR identifier BEGINSWITH 'expense.sharer.'"))
            .allElementsBoundByIndex.contains { $0.frame.contains(e.frame) }
    }

    /// 往下看完了还一直盖着的：专门把它挪到露出来的地方，从截图里量。挪不出来、量不够都算问题。
    @MainActor
    func settle(_ label: String) async throws -> String? {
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
}
