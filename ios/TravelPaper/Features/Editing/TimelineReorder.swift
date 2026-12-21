import SwiftUI

/// 在时间线上直接挪（产品设计 §5.8「长按拖动调整顺序，可以拖到另一天」）：长按拖到另一条上放下，
/// 或者拖到日期条的另一天；长按的菜单和读屏的动作里有「上移」「下移」「编辑」。都走同一个 `POST …/move`
/// （`ItineraryEdits.move`，先按新的次序画出来，不成再放回并说一句）。归档的书没有这些。
struct ReorderRow: ViewModifier {
    let item: Item
    let items: [Item]
    let enabled: Bool
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var targeted = false

    func body(content: Content) -> some View {
        if enabled {
            let t = Copy.itinerary.move.self
            let up = Moves.neighbour(item, in: items, .up)
            let down = Moves.neighbour(item, in: items, .down)
            content
                .overlay {
                    if targeted {
                        RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                            .strokeBorder(Color.tp(.accent), lineWidth: 2)
                            .padding(.horizontal, -8)
                            .allowsHitTesting(false)
                    }
                }
                .draggable(ItemDrag.payload(item)) {
                    Text(item.title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        .padding(12)
                        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control))
                }
                .dropDestination(for: String.self) { payloads, _ in
                    guard let id = payloads.first.flatMap(ItemDrag.id), let dragged = items.first(where: { $0.id == id }),
                          let target = Moves.drop(dragged, on: item, in: items) else { return false }
                    send(dragged, target)
                    return true
                } isTargeted: { targeted = $0 }
                .contextMenu {
                    if let up { Button(t.up, systemImage: "arrow.up") { send(item, up) } }
                    if let down { Button(t.down, systemImage: "arrow.down") { send(item, down) } }
                    Button(Copy.itemDetail.edit, systemImage: "pencil") {
                        router.follow(.editItem(date: item.date, id: item.id))
                    }
                }
                // 第一条没有「上移」、最后一条没有「下移」（读屏不列出点了没反应的动作）。
                .accessibilityActions {
                    if let up { Button(t.up) { send(item, up) } }
                    if let down { Button(t.down) { send(item, down) } }
                }
        } else {
            content
        }
    }

    private func send(_ item: Item, _ target: MoveTarget) {
        Task { await bookStore.edits.move(item, to: target, inSheet: false, env: env) }
    }
}

/// 拖着的是哪一项：带个前缀的文字，别的 App 拖进来的文字不会被当成一项。
enum ItemDrag {
    static let prefix = "travelpaper-item:"

    static func payload(_ item: Item) -> String { prefix + item.id }

    static func id(_ payload: String) -> String? {
        payload.hasPrefix(prefix) ? String(payload.dropFirst(prefix.count)) : nil
    }
}
