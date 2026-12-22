import SwiftUI
import UIKit

/// 推入的页面用系统导航栏（返回手势、大标题）。标题照 ui.md 的页面标题：
/// 大标题 24/32 粗（网页 `--text-title`），收起后 17 半粗；底色是页面底色，没有分隔线。
@MainActor
enum Appearance {
    static func apply() {
        let bar = UINavigationBarAppearance()
        bar.configureWithOpaqueBackground()
        bar.backgroundColor = UIColor(Color.tp(.ground))
        bar.shadowColor = .clear
        let ink = UIColor(Color.tp(.ink))
        let large = UIFontMetrics(forTextStyle: .title2).scaledFont(for: .systemFont(ofSize: 24, weight: .bold))
        let inline = UIFontMetrics(forTextStyle: .headline).scaledFont(for: .systemFont(ofSize: 17, weight: .semibold))
        bar.largeTitleTextAttributes = [.font: large, .foregroundColor: ink]
        bar.titleTextAttributes = [.font: inline, .foregroundColor: ink]
        let nav = UINavigationBar.appearance()
        nav.standardAppearance = bar
        nav.scrollEdgeAppearance = bar
        nav.compactAppearance = bar
        nav.tintColor = UIColor(Color.tp(.accent))
    }
}
