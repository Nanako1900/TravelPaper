import Foundation

typealias MoveTarget = Components.Schemas.MoveTarget

/// 挪动日程项（网页 pages/itinerary/moves.ts、ItemMoveControls）：上移、下移、拖到别的位置、挪到另一天，
/// 都变成同一个 `POST …/items/{id}/move` 的目标——排在哪一项后面（nil 是第一条）。
enum Moves {
    enum Direction: Sendable { case up, down }

    /// 上移一格落在上面第二项之后（或者第一条），下移一格落在下一项之后。到头了是 nil。
    static func neighbour(_ item: Item, in dayItems: [Item], _ dir: Direction) -> MoveTarget? {
        guard let i = dayItems.firstIndex(where: { $0.id == item.id }) else { return nil }
        switch dir {
        case .up:
            guard i > 0 else { return nil }
            return MoveTarget(date: item.date, afterItemId: i >= 2 ? dayItems[i - 2].id : nil)
        case .down:
            guard i + 1 < dayItems.count else { return nil }
            return MoveTarget(date: item.date, afterItemId: dayItems[i + 1].id)
        }
    }

    /// 拖到某一条上放下：占住那一条的位置（往下拖排在它后面，往上拖排在它前面）。放回原处是 nil。
    static func drop(_ item: Item, on target: Item, in dayItems: [Item]) -> MoveTarget? {
        guard item.id != target.id,
              let from = dayItems.firstIndex(where: { $0.id == item.id }),
              let to = dayItems.firstIndex(where: { $0.id == target.id }) else { return nil }
        if to > from { return MoveTarget(date: item.date, afterItemId: target.id) }
        let before = to > 0 ? dayItems[to - 1].id : nil
        return MoveTarget(date: item.date, afterItemId: before)
    }

    /// 挪到另一天：排在那一天最后一项之后（网页 moveToDay）。
    static func toDay(_ item: Item, date: String, targetItems: [Item]) -> MoveTarget {
        MoveTarget(date: date, afterItemId: targetItems.last { $0.id != item.id }?.id)
    }

    /// 先画出来的样子：这一天里的次序按目标换好（挪到别的天就从这一天拿掉）。
    static func applying(_ target: MoveTarget, to item: Item, in items: [Item]) -> [Item] {
        var rest = items.filter { $0.id != item.id }
        guard target.date == item.date else { return rest }
        let at = target.afterItemId.flatMap { id in rest.firstIndex { $0.id == id }.map { $0 + 1 } } ?? 0
        rest.insert(item, at: min(at, rest.count))
        return rest
    }

    /// 一项放进一天：按服务端排好的 `sort`（新加的、挪过来的）。
    static func inserting(_ item: Item, into items: [Item]) -> [Item] {
        var rest = items.filter { $0.id != item.id }
        let at = rest.firstIndex { $0.sort > item.sort } ?? rest.count
        rest.insert(item, at: at)
        return rest
    }
}
