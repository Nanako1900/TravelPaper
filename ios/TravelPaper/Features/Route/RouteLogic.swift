import Foundation

/// 一天里两站之间的空当（网页 routeSequence.ts 的 Gap）。`from`/`to` 为 nil 是那晚的住处。
struct RouteGap: Equatable, Sendable, Identifiable {
    let id: String
    let from: Item?
    let to: Item?
    let leg: Leg?
}

/// 这一天排成站和站之间的空当。
struct RouteLayout: Equatable, Sendable {
    /// 从前一晚住的地方到第一项。
    var start: RouteGap?
    /// 相邻两项之间各一个。
    var between: [RouteGap]
    /// 从最后一项回今晚住的地方。
    var end: RouteGap?
}

/// 网页 pages/route/routeSequence.ts 和 bookingSites.ts。地图链接在 `Maps`。
enum RouteLogic {
    private static func findLeg(_ legs: [Leg], from: Item?, to: Item?) -> Leg? {
        legs.first { $0.fromItemId == from?.id && $0.toItemId == to?.id }
    }

    /// 首尾两个空当只在有住处可出发、可回去，或者已经写了那一段时才有。
    static func build(items: [Item], legs: [Leg], morning: String?, night: String?) -> RouteLayout {
        guard let first = items.first, let last = items.last else { return RouteLayout(start: nil, between: [], end: nil) }
        let startLeg = findLeg(legs, from: nil, to: first)
        let endLeg = findLeg(legs, from: last, to: nil)
        let between = zip(items, items.dropFirst()).map { from, to in
            RouteGap(id: "\(from.id)-\(to.id)", from: from, to: to, leg: findLeg(legs, from: from, to: to))
        }
        return RouteLayout(
            start: startLeg != nil || morning != nil ? RouteGap(id: "stay-\(first.id)", from: nil, to: first, leg: startLeg) : nil,
            between: between,
            end: endLeg != nil || night != nil ? RouteGap(id: "\(last.id)-stay", from: last, to: nil, leg: endLeg) : nil
        )
    }

    /// 「看这一段」：路段自己的链接安全又齐全时用它，否则用两头的地点拼一条；两头有一头不知道在哪就没有。
    static func gapMapsURL(_ gap: RouteGap, morning: PlaceLike?, night: PlaceLike?) -> URL? {
        if let own = gap.leg?.mapsUrl, DetailFacts.isCompleteMapsURL(own, needsOrigin: true) {
            return DetailFacts.safeHTTPURL(own)
        }
        let from = gap.from.map { $0.place.map(Self.like) } ?? morning
        let to = gap.to.map { $0.place.map(Self.like) } ?? night
        guard let from, let to, let leg = gap.leg else { return nil }
        return Maps.legURL(from: from, to: to, mode: leg.mode)
    }

    /// 这一天按顺序的地点，给「在地图上看这一天」。
    static func dayPlaces(_ items: [Item]) -> [PlaceLike] {
        items.compactMap { $0.place.map(like) }
    }

    static func like(_ place: Components.Schemas.Place) -> PlaceLike { PlaceLike(name: place.name, address: place.address) }

    // MARK: - 官方订票网站（网页 bookingSites.ts，临时的：规则接口来了之后删掉）

    struct BookingSite: Equatable, Sendable {
        let name: String
        let url: URL
    }

    /// 网站名是运营方自己的叫法，照写。
    static func bookingSite(_ rule: String?) -> BookingSite? {
        switch rule {
        case "jp.smartex": BookingSite(name: "smartEX", url: URL(string: "https://smart-ex.jp/")!)
        case "jp.ekinet": BookingSite(name: "えきねっと", url: URL(string: "https://www.eki-net.com/")!)
        default: nil
        }
    }
}
