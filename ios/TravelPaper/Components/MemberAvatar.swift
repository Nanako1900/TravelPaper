import SwiftUI

/// 同行人头像（ui.md §6，reference/components/member-avatar.md）：30×30 圆形，名字的第一个字（12/17 半粗白字），
/// 底色按 `Member.color`，外圈 2 像素底色。还没认领的半透明（0.6）。叠放时每个往左压 8。
struct MemberAvatar: View {
    let name: String
    let color: Int
    var claimed = true
    var size: CGFloat = 30
    var ring: TPColor = .ground

    var body: some View {
        Text(Self.initial(name))
            .tpFont(.label, .semibold)
            // 圆的大小不变，里面的一个字也不再放大，否则伸出圆外、叠在一起；名字写在旁边或者读得出来。
            .dynamicTypeSize(...DynamicTypeSize.xLarge)
            .foregroundStyle(.tp(.white))
            .frame(width: size, height: size)
            .background(Circle().fill(Color.tp(TPColor.member(color))))
            .overlay(Circle().strokeBorder(Color.tp(ring), lineWidth: 2))
            .opacity(claimed ? 1 : 0.6)
            .accessibilityLabel(claimed ? name : Copy.ui.avatarLabelUnclaimed(name))
    }

    /// 名字的第一个字（按字符，不拆代理对）。
    static func initial(_ name: String) -> String {
        name.trimmingCharacters(in: .whitespaces).first.map(String.init) ?? "?"
    }
}

/// 叠放的一组头像，最多显示 `limit` 个，其余写「还有 N 位」给读屏。
struct MemberAvatarStack: View {
    struct Person: Identifiable, Hashable {
        let id: String
        let name: String
        let color: Int
        let claimed: Bool
    }

    let people: [Person]
    var limit = 4
    /// 头像外圈的颜色：放在什么底上就用什么色（页头是底色，卡片里是面）。
    var ring: TPColor = .ground

    var body: some View {
        HStack(spacing: -8) {
            ForEach(people.prefix(limit)) { p in
                MemberAvatar(name: p.name, color: p.color, claimed: p.claimed, ring: ring)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

#Preview("头像") {
    MemberAvatarStack(people: [
        .init(id: "1", name: "阿树", color: 0, claimed: true),
        .init(id: "2", name: "小禾", color: 1, claimed: true),
        .init(id: "3", name: "团团", color: 2, claimed: false),
    ])
    .padding(20)
}
