import Foundation
import Testing
@testable import TravelPaper

/// 主题令牌逐个核对 docs/design/ui.md §3 与 frontend/src/styles/index.css（设计文档 §5 第 1 道保证）。
/// 两份文件任何一份改了而 App 没跟，这里就失败。
@Suite struct ThemeTests {
    static let repo = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
        .deletingLastPathComponent()

    static func read(_ path: String) throws -> String {
        try String(contentsOf: repo.appending(path: path), encoding: .utf8)
    }

    /// index.css 的 `--color-name: #rrggbb;`
    static func cssColors() throws -> [String: UInt32] {
        let css = try read("frontend/src/styles/index.css")
        var out: [String: UInt32] = [:]
        let regex = try Regex(#"(--color-[a-z0-9-]+):\s*#([0-9a-fA-F]{6})\s*;"#)
        for m in css.matches(of: regex) {
            let name = String(m.output[1].substring ?? "")
            out[name] = UInt32(String(m.output[2].substring ?? ""), radix: 16)
        }
        return out
    }

    @Test func everyColorMatchesIndexCSS() throws {
        let css = try Self.cssColors()
        for token in TPColor.allCases {
            let expected = try #require(css[token.cssName], "\(token.cssName) missing in index.css")
            #expect(token.hex == expected, "\(token.cssName)")
        }
    }

    @Test func everyCSSColorHasAToken() throws {
        let names = Set(TPColor.allCases.map(\.cssName))
        for name in try Self.cssColors().keys {
            #expect(names.contains(name), "index.css has \(name) but Theme has no token for it")
        }
    }

    /// ui.md §3 的表：每个出现的十六进制色都要在令牌里。
    @Test func uiMdColorsAreAllTokens() throws {
        let md = try Self.read("docs/design/ui.md")
        let section = md.components(separatedBy: "## 3. 颜色")[1].components(separatedBy: "## 4.")[0]
        let hexes = section.matches(of: try Regex(#"#([0-9A-Fa-f]{6})"#)).compactMap {
            UInt32(String($0.output[1].substring ?? ""), radix: 16)
        }
        #expect(hexes.count >= 15)
        let tokens = Set(TPColor.allCases.map(\.hex))
        for hex in hexes { #expect(tokens.contains(hex), "ui.md color \(String(hex, radix: 16)) has no token") }
    }

    @Test func textSizesMatchIndexCSS() throws {
        let css = try Self.read("frontend/src/styles/index.css")
        for style in TPTextStyle.allCases {
            guard let name = style.cssName else { continue }
            let size = try #require(css.firstMatch(of: try Regex("\(name):\\s*(\\d+)px;")))
            let line = try #require(css.firstMatch(of: try Regex("\(name)--line-height:\\s*(\\d+)px;")))
            #expect(Int(size.output[1].substring ?? "") == Int(style.size), "\(name)")
            #expect(Int(line.output[1].substring ?? "") == Int(style.lineHeight), "\(name) line height")
        }
    }

    @Test func shapesAndSpacingMatchIndexCSS() throws {
        let css = try Self.read("frontend/src/styles/index.css")
        func px(_ name: String) throws -> CGFloat {
            let m = try #require(css.firstMatch(of: try Regex("\(name):\\s*(\\d+)px;")))
            return CGFloat(Int(m.output[1].substring ?? "") ?? -1)
        }
        #expect(try px("--radius-card") == TPRadius.card)
        #expect(try px("--radius-control") == TPRadius.control)
        #expect(try px("--radius-tag") == TPRadius.tag)
        #expect(try px("--radius-pill") == TPRadius.pill)
        #expect(try px("--spacing-page") == TPSpace.page)
        #expect(try px("--spacing-card") == TPSpace.card)
        #expect(try px("--spacing-gap") == TPSpace.gap)
        #expect(try px("--spacing-target") == TPSpace.target)
    }

    @Test func memberColorWraps() {
        #expect(TPColor.member(0) == .member0)
        #expect(TPColor.member(9) == .member1)
        #expect(TPColor.member(-1) == .member7)
    }
}

/// 会换行的一排（`FlowRow`）。
@Suite struct FlowRowTests {
    /// 放的时候给的宽就是量出来的宽，小数差一点点也还是一行（原来会变成两行，压在下面的字上）。
    @Test func theWidthItMeasuredStillHoldsOneLine() {
        let widths: [CGFloat] = [175.66666666666666, 50.33333333333333]
        let whole = widths[0] + 6 + widths[1]
        #expect(FlowRow.lines(widths, spacing: 6, width: 318) == [0..<2])
        #expect(FlowRow.lines(widths, spacing: 6, width: whole - 0.01) == [0..<2])
        #expect(FlowRow.lines(widths, spacing: 6, width: whole - 1) == [0..<1, 1..<2])
    }

    @Test func wrapsAndGivesAWideOneItsOwnLine() {
        #expect(FlowRow.lines([100, 100, 100], spacing: 10, width: 220) == [0..<2, 2..<3])
        #expect(FlowRow.lines([500, 40], spacing: 10, width: 220) == [0..<1, 1..<2])
        #expect(FlowRow.lines([], spacing: 10, width: 220).isEmpty)
    }
}
