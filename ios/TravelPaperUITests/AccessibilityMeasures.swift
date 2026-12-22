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

    /// 记一笔选人的按钮里，头像圆圈中的那一个字：装饰，全名写在同一个按钮里，另外查。
    @MainActor
    func isInitial(_ e: any XCUIElementSnapshot) -> Bool {
        e.label.count == 1 && app.buttons.matching(NSPredicate(
            format: "identifier BEGINSWITH 'expense.payer.' OR identifier BEGINSWITH 'expense.sharer.'"))
            .allElementsBoundByIndex.contains { $0.frame.contains(e.frame) }
    }
}
