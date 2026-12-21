import Observation
import SwiftUI

/// 撤回提示（ui.md §6，reference/components/undo-toast.md）：保存或删除之后，底部出现几秒的「已保存 · 撤回」。
/// 墨底、圆角 10、14/21 白字，右边「撤回」文字按钮。默认 6 秒（网页 UNDO_TOAST_DEFAULT_MS）。
@MainActor
@Observable
final class ToastCenter {
    struct Toast: Identifiable {
        let id = UUID()
        let message: String
        var undo: (@MainActor () async -> Void)?
        var duration: Duration = .seconds(6)
    }

    private(set) var current: Toast?
    private var timer: Task<Void, Never>?
    /// 界面测试设的最短停留（`AppConfig.toastSeconds`）；平时 nil，用各自的时长。
    var minimumSeconds: Double?

    func show(_ message: String, duration: Duration = .seconds(6), undo: (@MainActor () async -> Void)? = nil) {
        let duration = minimumSeconds.map { max(duration, .seconds($0)) } ?? duration
        current = Toast(message: message, undo: undo, duration: duration)
        arm(duration)
        UIAccessibility.post(notification: .announcement, argument: message)
    }

    func dismiss() {
        timer?.cancel()
        current = nil
    }

    /// 读屏打开时提示停住，不自动消失（用户要有时间找到「撤回」）。
    private func arm(_ duration: Duration) {
        timer?.cancel()
        guard !UIAccessibility.isVoiceOverRunning else { return }
        timer = Task { [weak self] in
            try? await Task.sleep(for: duration)
            guard !Task.isCancelled else { return }
            self?.current = nil
        }
    }

    func performUndo() {
        guard let undo = current?.undo else { return }
        show(Copy.ui.undoing, duration: .seconds(15))
        Task { await undo() }
    }
}

struct UndoToastView: View {
    let toast: ToastCenter.Toast
    let onUndo: () -> Void

    var body: some View {
        HStack(spacing: 12) {
            Text(toast.message).tpFont(.control).foregroundStyle(.tp(.white))
                .frame(maxWidth: .infinity, alignment: .leading)
            if toast.undo != nil {
                Button(Copy.common.undo, action: onUndo)
                    .tpFont(.control, .semibold)
                    .foregroundStyle(.tp(.white))
                    .padding(.horizontal, 12)
                    .frame(minHeight: TPSpace.target)
            }
        }
        .padding(.leading, 16)
        .padding(.trailing, 4)
        .padding(.vertical, 4)
        .frame(minHeight: 52)
        .background(Color.tp(.ink), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .padding(.horizontal, TPSpace.page)
        .accessibilityElement(children: .contain)
    }
}

/// 把撤回提示挂在页面底部。`enabled` 为 false 时不画（书里由各个标签自己挂，提示在标签栏上面）。
struct ToastHost: ViewModifier {
    var enabled = true
    @Environment(ToastCenter.self) private var toasts

    func body(content: Content) -> some View {
        content.overlay(alignment: .bottom) {
            if enabled, let toast = toasts.current {
                UndoToastView(toast: toast) { toasts.performUndo() }
                    .padding(.bottom, 12)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .id(toast.id)
            }
        }
        .tpAnimation(TPMotion.toastIn, value: toasts.current?.id)
    }
}

extension View {
    func toastHost(enabled: Bool = true) -> some View { modifier(ToastHost(enabled: enabled)) }
}

/// 对比的一行（ui.md §6，reference/components/diff-row.md）：类型标签、标题、旧值→新值、谁改的、「恢复」。
struct DiffRow: View {
    enum Kind: Sendable { case add, remove, modify, move }

    let kind: Kind
    let title: String
    var change: String?
    var byline: String?
    var onRestore: (() -> Void)?
    var divider = true

    var body: some View {
        VStack(spacing: 0) {
            HStack(alignment: .top, spacing: 10) {
                VStack(alignment: .leading, spacing: 4) {
                    StatusTag(text: tagText, tone: tone)
                    Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    if let change { Text(change).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2)) }
                    if let byline { Text(byline).tpFont(.label).foregroundStyle(.tp(.ink3)) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if let onRestore {
                    Button(Copy.ui.diff.restore, action: onRestore).buttonStyle(.tp(.secondary))
                }
            }
            .padding(.vertical, 12)
            if divider { TPDivider() }
        }
        .accessibilityElement(children: .contain)
    }

    private var tagText: String {
        switch kind {
        case .add: Copy.ui.diff.add
        case .remove: Copy.ui.diff.remove
        case .modify: Copy.ui.diff.modify
        case .move: Copy.ui.diff.move
        }
    }

    private var tone: StatusTag.Tone {
        switch kind {
        case .add: .done
        case .remove: .removed
        case .modify, .move: .accent
        }
    }
}

/// 配图的来源（ui.md §6 配图，网页 PhotoCredit）：自己拍的不写；网上的写「来源：名字」并能点开来源页；
/// AI 生成的先写「AI 生成 · 」。
struct PhotoCredit: View {
    enum Origin: String, Sendable { case own, external, aiGenerated = "ai_generated" }

    let origin: Origin
    let sourceName: String
    let sourceURL: URL?

    var body: some View {
        if origin != .own {
            HStack(spacing: 0) {
                if origin == .aiGenerated {
                    Text(Copy.common.photoCredit.ai).tpFont(.label, .semibold).foregroundStyle(.tp(.ink2))
                    Text(Copy.common.photoCredit.separator).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                Text(Copy.common.photoCredit.source).tpFont(.label).foregroundStyle(.tp(.ink3))
                if let sourceURL, ["http", "https"].contains(sourceURL.scheme ?? "") {
                    Link(sourceName, destination: sourceURL).tpFont(.label).foregroundStyle(.tp(.accent))
                } else {
                    Text(sourceName).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
            .lineLimit(1)
        }
    }
}

/// 底部面板的内容外壳（reference/components/bottom-sheet.md）。外框用系统 `.sheet` 和高度档位；
/// 这里只排里面：标题行（左 20，下边分隔线，右边「关闭面板」）和可滚动的内容，左右 20。
/// 撤回提示也挂在这里（内容的底部、按钮的上面），面板打开时写入的提示不会被面板盖住。
struct SheetContainer<Content: View, Footer: View>: View {
    let title: String
    /// 变成 true 时滚回最上面：版本冲突的说明出现在表单最上面，按「保存」时人在表单下面，看不到它
    /// （网页的面板不长，App 的编辑面板常常要往下滚）。
    var revealTop = false
    @ViewBuilder var content: Content
    @ViewBuilder var footer: Footer
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text(title).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                Button { dismiss() } label: {
                    Image(systemName: "xmark").font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.tp(.ink2))
                        .frame(width: 44, height: 44)
                }
                .accessibilityLabel(Copy.ui.sheetClose)
            }
            .padding(.leading, TPSpace.page)
            .padding(.trailing, 8)
            .padding(.vertical, 4)
            TPDivider()
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(alignment: .leading, spacing: 16) { content }
                        .padding(.horizontal, TPSpace.page)
                        .padding(.vertical, 16)
                        .id(Self.top)
                }
                .scrollDismissesKeyboard(.interactively)
                .onChange(of: revealTop) { _, reveal in
                    if reveal { proxy.scrollTo(Self.top, anchor: .top) }
                }
            }
            // 面板盖住了根视图上的撤回提示：在面板里也挂一个，就在底部按钮的上面（同一个 ToastCenter，内容一样）。
            .toastHost()
            footer
        }
        .background(Color.tp(.surface))
    }
}

extension SheetContainer {
    static var top: String { "sheet.top" }
}

extension SheetContainer where Footer == EmptyView {
    init(title: String, @ViewBuilder content: () -> Content) {
        self.init(title: title, content: content) { EmptyView() }
    }
}

/// 路上悬浮在各页之上的「拍一张」「记一笔」（reference/components/on-the-road.md）：右下，胶囊。
struct OnTheRoadBar: View {
    var onCapture: (() -> Void)?
    let onAddExpense: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            Spacer()
            if let onCapture {
                Button(Copy.attachments.takePhoto, action: onCapture).buttonStyle(.tp(.pill))
            }
            Button(Copy.ledger.add, action: onAddExpense).buttonStyle(.tp(.pillPrimary))
        }
        .padding(.horizontal, TPSpace.page)
    }
}

#Preview("反馈") {
    VStack(spacing: 16) {
        DiffRow(kind: .modify, title: "日程 · 竹林步道", change: "时间：14:00 → 14:30", byline: "你 · 12/1 06:00",
                onRestore: {})
        DiffRow(kind: .add, title: "一条路段", byline: "小禾的 AI（Claude） · 12/1 00:00", onRestore: {})
        PhotoCredit(origin: .external, sourceName: "雾川观光协会", sourceURL: URL(string: "https://example.org"))
        PhotoCredit(origin: .aiGenerated, sourceName: "示例工具", sourceURL: nil)
        UndoToastView(toast: .init(message: "已保存", undo: {})) {}
        OnTheRoadBar(onCapture: {}, onAddExpense: {})
    }
    .padding(.vertical, 20)
    .background(Color.tp(.ground))
}
