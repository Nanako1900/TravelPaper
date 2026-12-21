import SwiftUI

/// 和你有关（产品设计 §4.4，网页 AttentionCard）：只看这本书的提醒，每一条点进它的页面；
/// 待整理的文件合成一行。没有提醒时整块不出现；读不到时一句说明。
struct AttentionCard: View {
    let overview: BookOverview
    /// 页面已经有自己的「待整理」卡片时，提醒里不再列它。
    var withoutInbox = false
    @Environment(TodayStore.self) private var store
    @Environment(AppRouter.self) private var router

    var body: some View {
        let book = overview.book
        let mine = (store.attention.value?.items ?? []).filter {
            $0.target.bookId == book.id && !(withoutInbox && $0.kind == .inboxPending)
        }
        let items = TodayLogic.mergeAttention(mine)
        if store.attention.value == nil, store.attention.error != nil {
            Text(Copy.today.attention.failed)
                .tpFont(.secondary)
                .foregroundStyle(.tp(.ink3))
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 20)
        } else if !items.isEmpty {
            TodaySection(title: Copy.today.attention.heading, identifier: "today.attention") {
                Card.list(background: .attentionFaint) {
                    VStack(spacing: 0) {
                        ForEach(Array(items.enumerated()), id: \.offset) { index, item in
                            if index > 0 { TPDivider() }
                            Button { router.follow(TodayLogic.attentionLink(item)) } label: {
                                Text(TodayLogic.attentionText(item) {
                                    TodayLogic.name(of: $0, me: book.me, members: overview.members)
                                })
                                .tpFont(.control, .medium)
                                .foregroundStyle(.tp(.attention))
                                .multilineTextAlignment(.leading)
                                .padding(.horizontal, 16)
                                .padding(.vertical, 12)
                                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityAddTraits(.isLink)
                        }
                    }
                }
            }
            .transition(.opacity)
        }
    }
}

/// 待整理：有东西等着的时候才出现（网页 InboxCard）。
struct InboxCard: View {
    let count: Int
    @Environment(AppRouter.self) private var router

    var body: some View {
        if count > 0 {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(Copy.today.inbox.title(count)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        .accessibilityAddTraits(.isHeader)
                    Text(Copy.today.inbox.body).tpFont(.label).foregroundStyle(.tp(.ink3))
                    RowLink(title: Copy.today.inbox.askAi, style: .secondary) { router.follow(.connectAI) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button(Copy.today.inbox.go) { router.follow(.inbox) }
                    .buttonStyle(.tp(.primary))
                    .accessibilityIdentifier("today.inbox.go")
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
            .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                    .strokeBorder(Color.tp(.line), lineWidth: 1)
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 20)
        }
    }
}
