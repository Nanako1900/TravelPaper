import SwiftUI

/// 今天页的页头（网页 TodayHeader）：左上「我的旅书」和书名；右上同行人头像、「设置」、「邀请」。
/// `onImage`：压在封面上时字变白，右上两个变成磨砂胶囊。归档的书没有「邀请」。
struct TodayHeader: View {
    let book: Book
    let members: [Member]
    var onImage = false
    @Environment(AppRouter.self) private var router
    @State private var inviteOpen = false

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                // 44 的点击区，只占它替换的那一小行的位置。
                Button { router.goHome() } label: {
                    HStack(spacing: 2) {
                        Image(systemName: "chevron.left")
                            .font(.system(size: 11, weight: .semibold))
                            .frame(width: 14, height: 14)
                            .accessibilityHidden(true)
                        Text(Copy.today.allBooks).tpFont(.label, .medium)
                    }
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .foregroundStyle(onImage ? Color.tp(.white) : Color.tp(.ink2))
                .onImageShadow(onImage)
                .padding(.vertical, -13)
                .padding(.leading, -4)
                .accessibilityIdentifier("today.allBooks")
                Text(book.title)
                    .tpFont(.emphasis, .semibold)
                    .foregroundStyle(onImage ? Color.tp(.white) : Color.tp(.ink))
                    .onImageShadow(onImage)
                    .lineLimit(1)
                    .accessibilityAddTraits(.isHeader)
            }
            Spacer(minLength: 0)
            HStack(spacing: 10) {
                MemberAvatarStack(people: members.filter { $0.status == .active }.map {
                    .init(id: $0.id, name: $0.name, color: $0.color, claimed: $0.claimed)
                })
                Button { router.follow(.settings) } label: {
                    if onImage { GlassPill(text: Copy.today.settings) } else { Text(Copy.today.settings) }
                }
                .buttonStyle(.tp(.link))
                .padding(.horizontal, onImage ? 0 : 4)
                .accessibilityLabel(Copy.today.settingsLabel)
                if !book.archived {
                    if onImage {
                        Button { inviteOpen = true } label: { GlassPill(text: Copy.today.invite) }
                            .buttonStyle(.plain)
                            .frame(minHeight: TPSpace.target)
                            .accessibilityIdentifier("today.invite")
                    } else {
                        Button(Copy.today.invite) { inviteOpen = true }
                            .buttonStyle(.tp(.pill))
                            .accessibilityIdentifier("today.invite")
                    }
                }
            }
            .fixedSize()
        }
        .padding(.top, 16)
        .padding(.horizontal, TPSpace.page)
        .sheet(isPresented: $inviteOpen) { InviteSheet(bookID: book.id) }
    }
}

/// 封面上的磨砂胶囊（网页 .tp-glass）：浅色玻璃上的墨字，任何照片上都看得清。
/// 「减少透明度」打开时是不透明的白底。
struct GlassPill: View {
    let text: String
    var small = false
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        Text(text)
            .tpFont(small ? .label : .control, small ? .medium : .semibold)
            .foregroundStyle(.tp(.ink))
            .lineLimit(1)
            .padding(.horizontal, small ? 12 : 14)
            .frame(minHeight: small ? 28 : 32)
            .background {
                if reduceTransparency {
                    Capsule().fill(Color.tp(.surface))
                } else {
                    Capsule().fill(.ultraThinMaterial)
                    Capsule().fill(Color.tp(.surface).opacity(0.76))
                }
            }
            .overlay { Capsule().strokeBorder(Color.tp(.white).opacity(0.6), lineWidth: 0.5) }
            .shadow(color: .black.opacity(0.14), radius: 1, y: 1)
    }
}

extension View {
    /// 直接写在封面上的白字带一点阴影（网页 .tp-on-image）。
    @ViewBuilder func onImageShadow(_ on: Bool) -> some View {
        if on {
            shadow(color: .black.opacity(0.45), radius: 1, y: 1).shadow(color: .black.opacity(0.3), radius: 7)
        } else {
            self
        }
    }
}
