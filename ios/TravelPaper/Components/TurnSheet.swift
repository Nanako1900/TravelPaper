import SwiftUI

/// 面板的这一次打开。存的途中能用右上的 ✕ 关掉面板、马上打开另一项，晚到的回答要认得出现在开着的是不是自己那一个：
/// 不是就不收起它，没存上的改用提示说（记账面板的 `LedgerStore.expenseSheetTurn` 是同一个做法）。
@MainActor
final class SheetTurn {
    private let stillOpen: () -> Bool
    private let shut: () -> Void

    init(stillOpen: @escaping () -> Bool, shut: @escaping () -> Void) {
        self.stillOpen = stillOpen
        self.shut = shut
    }

    var isOpen: Bool { stillOpen() }

    /// 收起这个面板；已经不是它了就不动。
    func close() {
        if stillOpen() { shut() }
    }
}

extension EnvironmentValues {
    /// 这个面板的这一次打开；不在 `turnSheet` 里的（预览）是 nil。
    @Entry var sheetTurn: SheetTurn?
}

@MainActor
extension Optional where Wrapped == SheetTurn {
    var isOpen: Bool { self?.isOpen ?? true }

    /// 没写成的原因：面板还开着写在面板里，关掉了用提示说。
    func tell(_ text: String, env: AppEnvironment, inSheet: (String) -> Void) {
        if isOpen { inSheet(text) } else { env.toasts.show(text) }
    }
}

extension View {
    /// 和 `.sheet(item:)` 一样，能写东西的面板用它：`content` 多拿到一个 `SheetTurn`，写完用它收起，不直接把 `item` 设成 nil。
    /// `closed`：面板一开始收起就叫（不等动画走完），整本书一份的冲突和错误在这里清掉。
    func turnSheet<Item: Identifiable, Sheet: View>(
        item: Binding<Item?>, onDismiss: (() -> Void)? = nil, closed: @escaping () -> Void = {},
        @ViewBuilder content: @escaping (Item, SheetTurn) -> Sheet
    ) -> some View {
        modifier(TurnSheet(item: item, onDismiss: onDismiss, closed: closed, sheet: content))
    }
}

/// 收起过几次。
@MainActor
private final class SheetTurns {
    var count = 0
    /// 这一次收起已经说过了。
    var told = false
}

private struct TurnSheet<Item: Identifiable, Sheet: View>: ViewModifier {
    @Binding var item: Item?
    let onDismiss: (() -> Void)?
    let closed: () -> Void
    let sheet: (Item, SheetTurn) -> Sheet
    @State private var turns = SheetTurns()

    func body(content: Content) -> some View {
        content
            .sheet(item: Binding(get: { item }, set: { if let next = $0 { item = next } else { shut() } }),
                   onDismiss: onDismiss) { shown in
                TurnHost(turn: turn(shown.id)) { sheet(shown, $0) }.id(shown.id)
            }
            // 不是从这里收起的（跟着链接去了别处）：一样算收起了。
            .onChange(of: item?.id) { old, new in
                if new != nil { turns.told = false } else if old != nil, !turns.told { left() }
            }
    }

    private func turn(_ id: Item.ID) -> SheetTurn {
        let mine = turns.count
        return SheetTurn(stillOpen: { turns.count == mine && item?.id == id }, shut: shut)
    }

    private func shut() {
        guard item != nil else { return }
        item = nil
        left()
    }

    private func left() {
        turns.count += 1
        turns.told = true
        closed()
    }
}

/// 打开时的那个 `SheetTurn` 一直留到收起。
private struct TurnHost<Sheet: View>: View {
    @State private var turn: SheetTurn
    private let sheet: (SheetTurn) -> Sheet

    init(turn: SheetTurn, @ViewBuilder sheet: @escaping (SheetTurn) -> Sheet) {
        _turn = State(initialValue: turn)
        self.sheet = sheet
    }

    var body: some View { sheet(turn).environment(\.sheetTurn, turn) }
}
