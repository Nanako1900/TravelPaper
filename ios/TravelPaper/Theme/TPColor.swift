import SwiftUI

/// 颜色令牌，名字和值逐项取自 docs/design/ui.md §3 与 frontend/src/styles/index.css 的 `--color-*`。
/// 页面里只用这些名字，不写色值。`TPColorTests` 逐个核对它们和两份文件一致。
enum TPColor: String, CaseIterable, Sendable {
    // 面
    case ground          // 底色：页面背景
    case surface         // 面：卡片、输入框
    case line            // 边线：卡片的边
    case lineStrong      // 边线（强）：输入框、次要按钮
    case divider         // 分隔线：卡片里的分隔
    case muted           // 中性标签的底
    // 墨
    case ink             // 墨：正文、主要按钮、深色卡片
    case ink2            // 墨 2：次要文字
    case ink3            // 墨 3：说明、时间、来源
    case onInkMuted      // 深色卡片上的次要文字
    // 强调：链接、应收、选中
    case accent
    case accentStrong
    case accentSoft
    // 要处理（只用于「要处理」）
    case attention
    case attentionSoft
    case attentionFaint
    // 办完了（只用于「办完了」）
    case done
    case doneSoft
    case doneLine
    // 应付
    case payable
    // 删除
    case removed
    case removedSoft
    // 同行人头像的底，按 Member.color 取
    case member0, member1, member2, member3, member4, member5, member6, member7
    case white

    /// CSS 里的令牌名，例如 `--color-ink-2`。
    var cssName: String {
        let kebab = rawValue.replacingOccurrences(of: "([a-z])([A-Z0-9])", with: "$1-$2", options: .regularExpression)
        return "--color-" + kebab.lowercased()
    }

    /// 0xRRGGBB
    var hex: UInt32 {
        switch self {
        case .ground: 0xF5F6F8
        case .surface: 0xFFFFFF
        case .line: 0xE1E5EA
        case .lineStrong: 0xC9CED6
        case .divider: 0xEEF1F5
        case .muted: 0xE6E9EE
        case .ink: 0x14181F
        case .ink2: 0x3D4552
        case .ink3: 0x5B6472
        case .onInkMuted: 0xC9CED6
        case .accent: 0x1D4ED8
        case .accentStrong: 0x163BA8
        case .accentSoft: 0xEDF2FF
        case .attention: 0x7A4B00
        case .attentionSoft: 0xFFEFC7
        case .attentionFaint: 0xFFF6DD
        case .done: 0x14532D
        case .doneSoft: 0xDDF3E4
        case .doneLine: 0x9BD3AE
        case .payable: 0xA14A07
        case .removed: 0x8A3A00
        case .removedSoft: 0xFDEBDD
        case .member0: 0x1D4ED8
        case .member1: 0x0F766E
        case .member2: 0x9A3412
        case .member3: 0x6D28D9
        case .member4: 0xBE185D
        case .member5: 0x4D7C0F
        case .member6: 0x0E7490
        case .member7: 0x92400E
        case .white: 0xFFFFFF
        }
    }

    var color: Color {
        Color(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255
        )
    }

    /// 同行人头像的底色。`Member.color` 是 0–7，超出时取模（网页 lib/avatar.ts 同样做法）。
    static func member(_ index: Int) -> TPColor {
        let all: [TPColor] = [.member0, .member1, .member2, .member3, .member4, .member5, .member6, .member7]
        return all[((index % all.count) + all.count) % all.count]
    }
}

extension Color {
    static func tp(_ token: TPColor) -> Color { token.color }
}

extension ShapeStyle where Self == Color {
    static func tp(_ token: TPColor) -> Color { token.color }
}
