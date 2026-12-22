import SwiftUI

/// 空状态（ui.md §6，reference/components/empty-state.md）：一句话，加两个入口「让 AI 填」「加一项」。
/// 动态、回收站这类只是记录的页面只有一句话（`plain`）。
struct EmptyState: View {
    let message: String
    var onAskAI: (() -> Void)?
    var onAdd: (() -> Void)?

    var body: some View {
        if onAskAI == nil && onAdd == nil {
            Text(message).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            Card(dashed: true) {
                Text(message).tpFont(.control).foregroundStyle(.tp(.ink2))
                HStack(spacing: 8) {
                    if let onAskAI { Button(Copy.common.askAi, action: onAskAI).buttonStyle(.tp(.accentOutline)) }
                    if let onAdd { Button(Copy.common.addOne, action: onAdd).buttonStyle(.tp(.secondary)) }
                }
                .padding(.top, 12)
            }
        }
    }
}

/// 出错（ui.md §7，reference/components/error-state.md）：「没能加载出来。」加一句中文说明和「重试」。
struct ErrorState: View {
    /// 标题（网页 ErrorState 的 title），默认「没加载出来」。
    var title = Copy.errorCopy.loadFailed
    let error: Error
    var offline = false
    let retry: () -> Void

    var body: some View {
        Card {
            Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
            Text(ErrorText.text(for: error, offline: offline))
                .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                .padding(.top, 12)
            Button(Copy.common.retry, action: retry)
                .buttonStyle(.tp(.secondary))
                .padding(.top, 12)
        }
        .accessibilityElement(children: .contain)
    }
}

/// 归档横幅（reference/components/banner.md）：琥珀浅底，13/19 琥珀字，上下 10、左右 20，下边一条边线。
struct ArchivedBanner: View {
    /// 底色画到状态栏后面（标签的根页）；推入的页面在导航栏下面，不往上画。
    var underStatusBar = true

    var body: some View {
        Text(Copy.common.archivedBanner)
            .tpFont(.secondary)
            .foregroundStyle(.tp(.attention))
            .padding(.vertical, 10)
            .padding(.horizontal, TPSpace.page)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionFaint), ignoresSafeAreaEdges: underStatusBar ? .all : [])
            .overlay(alignment: .bottom) { Rectangle().fill(Color.tp(.line)).frame(height: 1) }
            .accessibilityAddTraits(.isStaticText)
    }
}

/// 版本冲突（ui.md §7，reference/components/conflict-notice.md）：谁刚改过这条、现在的样子，由用户决定用哪个。
struct ConflictNotice: View {
    let by: String?
    let theirs: String
    var useTheirsTitle = Copy.errorCopy.useTheirs
    var keepMineTitle = Copy.errorCopy.useMine
    let useTheirs: () -> Void
    let keepMine: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(by.map(Copy.errorCopy.conflictBy) ?? Copy.errorCopy.conflictTitle)
                .tpFont(.control, .semibold)
            Text("\(Copy.errorCopy.conflictTheirs)\(Copy.ui.diff.colon)\(theirs)")
                .tpFont(.secondary)
            HStack(spacing: 8) {
                Button(useTheirsTitle, action: useTheirs).buttonStyle(.tp(.secondary))
                Button(keepMineTitle, action: keepMine).buttonStyle(.tp(.secondary))
            }
        }
        .foregroundStyle(.tp(.attention))
        .padding(.vertical, 10)
        .padding(.horizontal, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        // 网页是 role="alert"：出现时读屏马上念（焦点还在刚按的「保存」上，说明在别处）。
        .onAppear {
            UIAccessibility.post(notification: .announcement,
                                 argument: "\(by.map(Copy.errorCopy.conflictBy) ?? Copy.errorCopy.conflictTitle) \(theirs)")
        }
    }
}

/// 加载骨架（ui.md §7，reference/components/skeleton.md）：中性底的块，不用整页转圈。
struct SkeletonBlock: View {
    var width: CGFloat?
    var height: CGFloat
    var radius: CGFloat = TPRadius.skeleton

    var body: some View {
        RoundedRectangle(cornerRadius: radius, style: .continuous)
            .fill(Color.tp(.muted))
            .frame(width: width, height: height)
            .frame(maxWidth: width == nil ? .infinity : nil, alignment: .leading)
    }
}

/// 整页骨架的外壳：读屏只念一次「正在加载」。
struct SkeletonPage<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 0) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Copy.common.loading)
    }
}

/// 页面里的小节标题（17/24 粗），右边可以有一句旁注（13/19 墨 3），见 page-header.md 4。
struct SectionHeader: View {
    let title: String
    var aside: String?

    var body: some View {
        AdaptiveStack(alignment: .firstTextBaseline, spacing: 8, verticalSpacing: 0) {
            Text(title).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
            Spacer(minLength: 8)
            if let aside { Text(aside).tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
        }
    }
}

/// 显示的是存在手机上的旧内容时，页顶一行说明（网页 app/FreshnessNote）。
struct FreshnessNote: View {
    let savedAt: Date
    let refreshing: Bool
    let now: Date
    var retry: (() -> Void)?

    var body: some View {
        HStack(spacing: 8) {
            Text(refreshing ? Copy.ui.freshness.refreshing(age) : Copy.ui.freshness.offline(age))
                .tpFont(.label)
                .foregroundStyle(.tp(.ink3))
            if !refreshing, let retry {
                Button(Copy.ui.freshness.retry, action: retry).tpFont(.label, .semibold).foregroundStyle(.tp(.accent))
                    .buttonStyle(.inlineTapTarget)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    var age: String { Self.ageText(since: savedAt, now: now) }

    /// "刚才" / " 5 分钟前" / " 3 小时前" / " 2 天前"（网页 freshness.ts 的 ageText）。
    static func ageText(since: Date, now: Date) -> String {
        let minutes = Int(now.timeIntervalSince(since) / 60)
        if minutes < 1 { return Copy.ui.freshness.justNow }
        if minutes < 60 { return Copy.ui.freshness.minutes(minutes) }
        let hours = minutes / 60
        return hours < 24 ? Copy.ui.freshness.hours(hours) : Copy.ui.freshness.days(hours / 24)
    }
}

#Preview("状态") {
    ScrollView {
        VStack(alignment: .leading, spacing: 16) {
            EmptyState(message: "这一天还空着。让你的 AI 按行程填好，或者自己加一项。", onAskAI: {}, onAdd: {})
            EmptyState(message: "回收站是空的。")
            ErrorState(error: APIError(status: 500, code: .internal, message: "")) {}
            ArchivedBanner()
            ConflictNotice(by: "小禾", theirs: "星原手作工坊 · 小禾 负责 · 待订", useTheirs: {}, keepMine: {})
            SkeletonBlock(width: 112, height: 18)
            SectionHeader(title: "预订清单", aside: "还有 4 件没订")
        }
        .padding(20)
    }
    .background(Color.tp(.ground))
}
