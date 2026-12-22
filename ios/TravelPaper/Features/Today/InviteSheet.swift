import SwiftUI
import UIKit

/// 邀请同行人（网页 InviteSheet）：这本书的邀请链接，发到群里。链接关了时一句说明
/// （开关在设置页，第 6 段）。邀请链接不存到手机上（网页 policy.ts）。
struct InviteSheet: View {
    let bookID: String
    @Environment(TodayStore.self) private var store
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        SheetContainer(title: Copy.today.inviteSheet.title) {
            if let state = store.invite.value {
                if let url = TodayStore.inviteURL(state, server: env.api?.serverURL) {
                    InviteLink(url: url)
                } else {
                    Text(Copy.today.inviteSheet.closed).tpFont(.body).foregroundStyle(.tp(.ink2))
                }
            } else if let error = store.invite.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.invite.load() } }
            } else {
                SkeletonBlock(height: 80)
            }
        }
        .presentationDetents([.height(280), .large])
        .presentationDragIndicator(.hidden)
        .task { await store.invite.load() }
        .accessibilityIdentifier("today.inviteSheet")
    }
}

/// 链接本身（只读）、「分享…」（系统的分享面板）和「复制链接」（网页 ShareLink）。
private struct InviteLink: View {
    let url: URL
    @State private var copied = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(Copy.today.inviteSheet.body).tpFont(.control).foregroundStyle(.tp(.ink2))
                .fixedSize(horizontal: false, vertical: true)
            Text(url.absoluteString)
                .tpFont(.secondary)
                .foregroundStyle(.tp(.ink))
                .lineLimit(1)
                .truncationMode(.tail)
                .textSelection(.enabled)
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .background(Color.tp(.ground), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                }
                .accessibilityLabel(Copy.today.inviteSheet.title)
                .accessibilityValue(url.absoluteString)
            VStack(alignment: .leading, spacing: 8) {
                FlowRow(spacing: 8) {
                    ShareLink(item: url, subject: Text(Copy.today.inviteSheet.title)) {
                        Text(Copy.ui.shareLink.share)
                    }
                    .buttonStyle(.tp(.primary))
                    Button(Copy.ui.shareLink.copy) {
                        UIPasteboard.general.url = url
                        copied = true
                        UIAccessibility.post(notification: .announcement, argument: Copy.ui.shareLink.copied)
                    }
                    .buttonStyle(.tp(.secondary))
                }
                Text(copied ? Copy.ui.shareLink.copied : "")
                    .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .accessibilityHidden(!copied)
            }
        }
    }
}
