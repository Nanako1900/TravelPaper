import Foundation

/// 交给地图的一个地方：名字和地址（网页 Pick<Place, 'name' | 'address'>）。
struct PlaceLike: Equatable, Sendable {
    let name: String
    let address: String?
}

/// Google 地图的链接（网页 lib/maps.ts，按文档里的 Maps URLs 格式）：用户写的每个值都经过百分号编码，
/// 空格、`&`、`#`、`|`、换行和中文都破坏不了链接，也加不出参数。只拼链接，不查询。
/// 缺了终点（路段还缺起点）的链接在 Google 地图里是一张空表，所以这时都返回 nil，调用方不画这个链接。
enum Maps {
    static let maxWaypoints = 9
    private static let dir = "https://www.google.com/maps/dir/?api=1"

    /// 和 JavaScript 的 encodeURIComponent 一样：只留字母、数字和 `-_.!~*'()`。
    static func encode(_ value: String) -> String {
        var allowed = CharacterSet(charactersIn: "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
        allowed.insert(charactersIn: "-_.!~*'()")
        return value.addingPercentEncoding(withAllowedCharacters: allowed) ?? ""
    }

    private static func param(_ name: String, _ value: String) -> String { "&\(name)=\(encode(value))" }

    private static func trimmed(_ s: String?) -> String { (s ?? "").trimmingCharacters(in: .whitespacesAndNewlines) }

    /// 交给 Google 的地点：有地址时「名字 地址」，没有就是名字。
    static func placeQuery(_ place: PlaceLike) -> String {
        [trimmed(place.name), trimmed(place.address)].filter { !$0.isEmpty }.joined(separator: " ")
    }

    enum TravelMode: String, Sendable { case driving, walking, bicycling, transit }

    /// 去 `destination` 的路线。没有终点时为 nil（Google 会打开一张空表）。
    static func directionsURL(origin: String? = nil, destination: String, mode: TravelMode? = nil,
                              waypoints: [String] = []) -> URL? {
        let dest = trimmed(destination)
        guard !dest.isEmpty else { return nil }
        var url = dir
        if !trimmed(origin).isEmpty { url += param("origin", trimmed(origin)) }
        url += param("destination", dest)
        if let mode { url += param("travelmode", mode.rawValue) }
        let stops = waypoints.map { trimmed($0) }.filter { !$0.isEmpty }
        if !stops.isEmpty { url += param("waypoints", stops.prefix(maxWaypoints).joined(separator: "|")) }
        return URL(string: url)
    }

    /// 「导航」：有人贴了地图链接就用它（贴的往往是准确的门口）；没有，或者只是服务端按名字生成的搜索，就从现在的
    /// 位置坐公共交通过去。
    static func navigateURL(_ place: Components.Schemas.Place) -> URL? {
        if !isAutomaticSearch(place.mapsUrl, name: place.name), let pasted = DetailFacts.placeMapURL(place) { return pasted }
        return navigateURL(PlaceLike(name: place.name, address: place.address))
    }

    /// 从现在的位置坐公共交通到这个地方（产品设计 §5.4）。
    static func navigateURL(_ place: PlaceLike) -> URL? {
        directionsURL(destination: placeQuery(place), mode: .transit)
    }

    /// 「在地图上看这一天」：这一天的地点按顺序连成一条。多站路线不能选公共交通，所以不写方式。少于两个地点时为 nil。
    static func dayRouteURL(_ places: [PlaceLike]) -> URL? {
        let stops = places.map(placeQuery).filter { !$0.isEmpty }
        guard stops.count >= 2, let origin = stops.first, let destination = stops.last else { return nil }
        return directionsURL(origin: origin, destination: destination, waypoints: Array(stops.dropFirst().dropLast()))
    }

    static func travelMode(_ mode: Components.Schemas.LegMode) -> TravelMode {
        switch mode {
        case .walk: .walking
        case .taxi, .car: .driving
        case .bike: .bicycling
        default: .transit
        }
    }

    /// 「看这一段」：一段路，从一个地方到下一个，按这一段的方式。
    static func legURL(from: PlaceLike, to: PlaceLike, mode: Components.Schemas.LegMode) -> URL? {
        guard !placeQuery(from).isEmpty else { return nil }
        return directionsURL(origin: placeQuery(from), destination: placeQuery(to), mode: travelMode(mode))
    }

    /// 只有 http(s) 的地址会画成链接（AGENTS.md 红线 7）。
    static func safeHTTPURL(_ raw: String?) -> URL? { DetailFacts.safeHTTPURL(raw) }

    /// 贴进来的是不是 Google 地图的链接（网页 isGoogleMapsUrl）：google.…/maps…、maps.google.…、
    /// maps.app.goo.gl/…、goo.gl/maps/…。编辑日程项的「Google 地图链接」用它校验。
    static func isGoogleMapsURL(_ raw: String) -> Bool {
        guard let url = safeHTTPURL(raw) else { return false }
        let host = (url.host() ?? "").lowercased()
        let path = url.path(percentEncoded: true)
        if host == "maps.app.goo.gl" { return true }
        if host == "goo.gl" { return path.hasPrefix("/maps") }
        guard host.wholeMatch(of: #/(?:(?:www|maps)\.)?google\.(?:com|[a-z]{2})(?:\.[a-z]{2})?/#) != nil else {
            return false
        }
        return host.hasPrefix("maps.") || path.hasPrefix("/maps")
    }

    /// 是不是服务端按地点名字自动生成的搜索链接（后端 itinerary/items.go 的 mapLink：
    /// `https://www.google.com/maps/search/?api=1&query=` 加上名字，Go 的 `url.QueryEscape`，空格写成 `+`）。
    /// 按解开之后的内容比：`+` 和 `%20`、大小写的转义、参数的次序都算一样。人贴的链接只要搜的不是这个名字、
    /// 或者多了别的参数，就不是。
    static func isAutomaticSearch(_ raw: String?, name: String) -> Bool {
        guard let raw, !name.isEmpty, let url = URLComponents(string: raw), url.scheme?.lowercased() == "https",
              url.host?.lowercased() == "www.google.com", url.port == nil, url.user == nil, url.fragment == nil,
              url.path == "/maps/search/" || url.path == "/maps/search",
              let query = url.percentEncodedQuery else { return false }
        let pairs = query.split(separator: "&", omittingEmptySubsequences: false).map { pair -> [String?] in
            pair.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
                .map { $0.replacingOccurrences(of: "+", with: " ").removingPercentEncoding }
        }
        return pairs.count == 2 && pairs.contains(["api", "1"]) && pairs.contains(["query", name])
    }
}
