import SwiftUI
import Testing
import UIKit
@testable import TravelPaper

/// 上下挨着的网址各占 44 高：可点的范围往外伸的话，下面那个会盖住上面那个的字，点上面开的是下面的。
@MainActor
@Suite struct TapAreaTests {
    private func height(stacked: Bool) throws -> CGFloat {
        let url = try #require(URL(string: "https://example.org"))
        let view = VStack(alignment: .leading, spacing: 0) {
            InlineLink(title: "示例官网", url: url, style: .secondary, stacked: stacked)
            InlineLink(title: "示例地图", url: url, style: .secondary, stacked: stacked)
        }
        return UIHostingController(rootView: view).sizeThatFits(in: CGSize(width: 300, height: 1000)).height
    }

    @Test func stackedLinksDoNotReachIntoEachOther() throws {
        #expect(try height(stacked: true) >= 2 * TPSpace.target)
    }

    /// 单独一个的样子不变：不占多出来的地方。
    @Test func aLinkInALineTakesNoExtraRoom() throws {
        #expect(try height(stacked: false) < 2 * 24)
    }
}
