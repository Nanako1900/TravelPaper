import Foundation

typealias AlbumPhoto = Components.Schemas.AlbumPhoto
typealias AlbumPhotoList = Components.Schemas.AlbumPhotoList

extension AlbumPhoto: Identifiable {}

/// 照片墙怎么分组：按天，或者每天里再按景点（网页 grouping.ts 的 AlbumView）。
enum AlbumView: String, Hashable, Sendable {
    case day, place
}

/// 图册在看哪些照片（网页 `?date=` / `?item=&date=` / `?unsorted=1` 和 `?by=place`，grouping.ts 的 AlbumScope）。
/// 网页在地址里，App 里图册标签的在 `AppRouter.albumScope`，从日程项推入的那一页自己带着。
struct AlbumScope: Hashable, Sendable {
    var date: String?
    var itemID: String?
    var unsorted = false
    var view: AlbumView = .day

    /// 网页 scopeOf：景点优先于它的那一天，「未归类」只在单独时算；日期要是 YYYY-MM-DD。
    init(date: String? = nil, itemID: String? = nil, unsorted: Bool = false, view: AlbumView = .day) {
        let validDate = date.flatMap { DateText.parse($0) != nil && $0.count == 10 ? $0 : nil }
        self.date = validDate
        self.itemID = itemID.flatMap { $0.isEmpty ? nil : $0 }
        self.unsorted = unsorted && date == nil && itemID == nil
        self.view = view
    }

    var isAll: Bool { date == nil && itemID == nil && !unsorted }

    /// 列表的筛选：一个景点（它决定了是哪天），否则某一天，否则未归类，否则全部（网页 filterOf）。
    var filter: AlbumFilter {
        if let itemID { return AlbumFilter(itemID: itemID) }
        if let date { return AlbumFilter(date: date) }
        if unsorted { return AlbumFilter(unsorted: true) }
        return AlbumFilter()
    }

    /// 在这里选的照片默认传到哪：就是这里；在整个图册里按拍摄时间（网页 defaultDestination）。
    var defaultPlace: AlbumPlace {
        if let itemID, let date { return .item(date: date, itemID: itemID) }
        if let date { return .day(date) }
        return .auto
    }
}

/// 列表的筛选（契约 listAlbumPhotos、downloadAlbum 的查询参数；网页 filterQuery）。
struct AlbumFilter: Hashable, Sendable {
    var date: String?
    var itemID: String?
    var unsorted = false

    /// 查询参数，也是缓存键的一段（网页 keys.albumPhotos 的 filter）。
    var query: [String: String] {
        var q: [String: String] = [:]
        if let date { q["date"] = date }
        if let itemID { q["item_id"] = itemID }
        if unsorted { q["unsorted"] = "true" }
        return q
    }

    var keyPart: String {
        let pairs = query.sorted { $0.key < $1.key }.map { "\"\($0.key)\":\"\($0.value)\"" }
        return "{" + pairs.joined(separator: ",") + "}"
    }

    var queryItems: [URLQueryItem] {
        query.sorted { $0.key < $1.key }.map { URLQueryItem(name: $0.key, value: $0.value) }
    }
}

/// 照片放到哪：按拍摄时间（只在上传时）、未归类（只在改归属时）、某一天、某一天的某个景点（网页 grouping.ts 的 Place）。
enum AlbumPlace: Hashable, Sendable {
    case auto
    case unsorted
    case day(String)
    case item(date: String, itemID: String)

    /// 从照片现在的归属来（网页 placeOfDestination）：没有日期就是「按拍摄时间」。
    init(date: String?, itemID: String?) {
        if let itemID, let date { self = .item(date: date, itemID: itemID) } else if let date { self = .day(date) } else {
            self = .auto
        }
    }

    /// 改归属面板一打开选中的：照片现在的归属；没有日期的是「未归类」（改归属里没有「按拍摄时间」）。
    static func current(of photo: AlbumPhoto?) -> AlbumPlace {
        guard let photo, photo.date != nil else { return .unsorted }
        return AlbumPlace(date: photo.date, itemID: photo.itemId)
    }

    var date: String? {
        switch self {
        case .day(let d), .item(let d, _): d
        case .auto, .unsorted: nil
        }
    }

    /// 契约的 AlbumDestination 的 JSON（网页 destinationOfPlace）：景点决定它的那一天；未归类两项都写 null。
    /// 生成的类型写不出 null，所以直接拼 JSON。按拍摄时间是空的（只在上传时用，登记时不带日期）。
    var destinationJSON: [String: Any] {
        switch self {
        case .item(let date, let itemID): ["item_id": itemID, "date": date]
        case .day(let date): ["date": date]
        case .unsorted: ["date": NSNull(), "item_id": NSNull()]
        case .auto: [:]
        }
    }
}

/// 一天里的一个景点（`itemID` 为 nil：这一天、没归到景点的）。
struct AlbumPlaceGroup: Hashable, Sendable {
    let itemID: String?
    var photos: [AlbumPhoto]
}

/// 一天（`date` 为 nil：未归类）。
struct AlbumDayGroup: Hashable, Sendable {
    let date: String?
    var photos: [AlbumPhoto]
    var places: [AlbumPlaceGroup]
}

enum AlbumLogic {
    /// 网页 groupPhotos：照服务端的次序（日期、拍摄时间、登记时间；没日期的在最后）分到每一天，
    /// 每天里再按这一天日程的次序分到景点（`itemOrder`：项 → 在这一天的位置；不认识的排在后面，没归到景点的最后）。
    static func group(_ photos: [AlbumPhoto], itemOrder: [String: Int]) -> [AlbumDayGroup] {
        var days: [AlbumDayGroup] = []
        var index: [String: Int] = [:]
        for p in photos {
            let key = p.date ?? ""
            if let i = index[key] {
                days[i].photos.append(p)
            } else {
                index[key] = days.count
                days.append(AlbumDayGroup(date: p.date, photos: [p], places: []))
            }
        }
        // 没有日期的放最后，不管它是什么次序来的（稳定排序）。
        days = days.filter { $0.date != nil } + days.filter { $0.date == nil }
        return days.map { day in
            var d = day
            d.places = places(day.photos, itemOrder: itemOrder)
            return d
        }
    }

    private static func places(_ photos: [AlbumPhoto], itemOrder: [String: Int]) -> [AlbumPlaceGroup] {
        var groups: [AlbumPlaceGroup] = []
        var index: [String?: Int] = [:]
        for p in photos {
            if let i = index[p.itemId] {
                groups[i].photos.append(p)
            } else {
                index[p.itemId] = groups.count
                groups.append(AlbumPlaceGroup(itemID: p.itemId, photos: [p]))
            }
        }
        func rank(_ id: String?) -> Int {
            guard let id else { return Int.max }
            return itemOrder[id] ?? (Int.max - 1)
        }
        // 稳定：同样的位置保持出现的次序。
        return groups.enumerated().sorted { a, b in
            let ra = rank(a.element.itemID), rb = rank(b.element.itemID)
            return ra != rb ? ra < rb : a.offset < b.offset
        }.map(\.element)
    }

    /// 「HEIC」「DNG」：文件自己的扩展名，给没有预览的格子（网页 fileKind）。
    static func fileKind(_ name: String) -> String {
        guard let dot = name.lastIndex(of: ".") else { return "?" }
        let ext = name[name.index(after: dot)...]
        guard (1...6).contains(ext.count), ext.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber) }) else { return "?" }
        return ext.uppercased()
    }

    /// 只有传的人能删（网页 canDelete）。
    static func canDelete(_ photos: [AlbumPhoto], me: String) -> Bool {
        !photos.isEmpty && photos.allSatisfy { $0.uploadedByMemberId == me }
    }

    /// 网页 formatBytes：十进制（和服务端的上限一样，api.md：GB、MB 是十进制）。
    static func formatBytes(_ bytes: Int) -> String {
        if bytes >= 1_000_000_000 { return "\(trim(Double(bytes) / 1e9)) GB" }
        if bytes < 100_000 { return "\(max(1, Int((Double(bytes) / 1000).rounded()))) KB" }
        let v = Double(bytes) / 1_000_000
        return v >= 100 ? "\(Int(v.rounded())) MB" : "\(trim(v)) MB"
    }

    /// 一位小数，去掉末尾的 .0（网页 Number(v.toFixed(1))）。
    private static func trim(_ v: Double) -> String {
        let s = String(format: "%.1f", v)
        return s.hasSuffix(".0") ? String(s.dropLast(2)) : s
    }

    /// 一次最多处理 200 张（契约 AlbumMove、AlbumBatch 的 maxItems）。
    static let batchSize = 200
    /// 一张下载凭据最多 10000 张（契约 AlbumSelection）。
    static let maxSelection = 10_000

    static func chunks<T>(_ items: [T], of size: Int = batchSize) -> [[T]] {
        stride(from: 0, to: items.count, by: size).map { Array(items[$0..<min($0 + size, items.count)]) }
    }
}

/// 照片墙排成一串块（一天的标题、一个景点的标题、一格一格的照片），放进一个懒加载的竖排里：
/// 滚得再长也只建出看得见的那几块（网页 PhotoWall 的 section / h2 / h3 / grid）。
struct AlbumWallBlock: Identifiable, Hashable, Sendable {
    enum Kind: Hashable, Sendable {
        /// 「第1天 · 12/10 周四」和张数；`date` 为 nil 是未归类。
        case day(date: String?, count: Int)
        /// 一天里的一个景点和张数；`itemID` 为 nil 是「没归到景点」。
        case place(itemID: String?, count: Int)
        case grid([AlbumPhoto])
    }

    let id: String
    let kind: Kind
    /// 和上一块之间的距离（网页 gap-5 = 20 一天和一天之间，gap-2 = 8 标题和格子，gap-1.5 = 6 景点标题和格子）。
    let top: CGFloat
}

extension AlbumLogic {
    /// `flat`：只看一个景点时不写每天的标题（网页 PhotoWall 的 flat）。按景点只在有日期的那几天分，未归类照常。
    static func blocks(_ groups: [AlbumDayGroup], view: AlbumView, flat: Bool) -> [AlbumWallBlock] {
        var out: [AlbumWallBlock] = []
        for (i, g) in groups.enumerated() {
            let key = g.date ?? "unsorted"
            let first: CGFloat = i == 0 ? 0 : 20
            if !flat { out.append(.init(id: "d|\(key)", kind: .day(date: g.date, count: g.photos.count), top: first)) }
            if view == .place, g.date != nil {
                for (j, p) in g.places.enumerated() {
                    let place = p.itemID ?? "none"
                    let top: CGFloat = flat && i == 0 && j == 0 ? 0 : 8
                    out.append(.init(id: "p|\(key)|\(place)", kind: .place(itemID: p.itemID, count: p.photos.count), top: top))
                    out.append(.init(id: "g|\(key)|\(place)", kind: .grid(p.photos), top: 6))
                }
            } else {
                out.append(.init(id: "g|\(key)", kind: .grid(g.photos), top: flat ? first : 8))
            }
        }
        return out
    }
}

/// 图册怎么称呼日子、景点和人（网页 useAlbumNames）。景点的名字来自每一天的日程，退出的人从全部同行人里找名字。
struct AlbumNames: Sendable {
    /// 这本书的每一天（日期）。
    let dates: [String]
    /// 项 → （名字，在那一天里的位置）。
    let items: [String: (title: String, order: Int)]
    /// 成员 → 名字（含已经退出的）。
    let members: [String: String]
    let timezone: String

    init(dates: [String], days: [DayDetail], members: [Member], timezone: String) {
        self.dates = dates
        var items: [String: (title: String, order: Int)] = [:]
        for day in days {
            for (i, item) in day.items.enumerated() { items[item.id] = (item.title, i) }
        }
        self.items = items
        self.members = Dictionary(members.map { ($0.id, $0.name) }, uniquingKeysWith: { a, _ in a })
        self.timezone = timezone
    }

    var itemOrder: [String: Int] { items.mapValues(\.order) }

    /// 「第2天 · 12/11 周五」；不在行程里的日子只写日期。
    func day(_ date: String) -> String {
        guard let i = dates.firstIndex(of: date) else { return DateText.dayLabel(date) }
        return Copy.album.group.day(i + 1, DateText.dayLabel(date))
    }

    /// 项的名字；项删掉了为 nil。
    func place(_ itemID: String) -> String? { items[itemID]?.title }

    func member(_ id: String) -> String { members[id] ?? Copy.album.viewer.left }

    /// 「第2天 · 12/11 周五 · 雾川博物馆」，或者「未归类」。
    func `where`(_ photo: AlbumPhoto) -> String {
        guard let date = photo.date else { return Copy.album.viewer.unsorted }
        if let id = photo.itemId, let title = place(id) { return "\(day(date)) · \(title)" }
        return day(date)
    }

    /// 上传面板里「传到 …」：按拍摄时间自动归到那一天 / 未归类 / 第1天 · 12/10 周四 / 第1天 · 12/10 周四 · 老街散步。
    func placeLabel(_ place: AlbumPlace) -> String {
        switch place {
        case .auto: Copy.album.upload.auto
        case .unsorted: Copy.album.dest.unsorted
        case .day(let date): day(date)
        case .item(let date, let itemID): Copy.album.upload.destPlace(day(date), self.place(itemID) ?? "")
        }
    }

    /// 筛选胶囊和改归属面板里的每一天：「第1天 12/10」。
    var dayChoices: [(date: String, label: String)] {
        dates.enumerated().map { ($0.element, Copy.album.filter.day($0.offset + 1, DateText.monthDay($0.element))) }
    }

    /// 「拍摄于 12/10 14:41」或「不知道拍摄时间」。
    func taken(_ photo: AlbumPhoto) -> String {
        photo.takenAt.map { Copy.album.viewer.taken(DateText.timestamp($0, timeZone: timezone)) } ?? Copy.album.viewer.noTime
    }

    /// 读屏念的一张照片（网页只念「看大图：文件名」）：文件名，谁拍的，什么时候，归在哪。
    func tileLabel(_ photo: AlbumPhoto, selecting: Bool) -> String {
        let action = selecting ? Copy.album.tile.select(photo.filename) : Copy.album.tile.open(photo.filename)
        return Copy.ios.album.tileLabel(action, Copy.album.viewer.by(member(photo.uploadedByMemberId)), taken(photo),
                                        Copy.album.viewer.where, self.where(photo))
    }
}

/// 图册里带判断的文案（网页 album.select.count、album.entry.*）：其他分支在 copy-ios.json。
enum AlbumCopy {
    /// album.select.count：一张都没选时「点照片来选」。
    static func selected(_ n: Int) -> String { n > 0 ? Copy.ios.album.selectCount(n) : Copy.ios.album.selectNone }
}

/// 下载回来的文件叫什么：`Content-Disposition` 里的 `filename*=UTF-8''…`（优先）或 `filename="…"`，
/// 去掉路径和控制字符；没有或不能用时用 `fallback`。
enum ContentDisposition {
    static func filename(_ header: String?, fallback: String) -> String {
        guard let header else { return safe(fallback) ?? "download" }
        var plain: String?
        var extended: String?
        for raw in header.split(separator: ";") {
            let part = raw.trimmingCharacters(in: .whitespaces)
            if part.lowercased().hasPrefix("filename*=") {
                let value = String(part.dropFirst("filename*=".count))
                // charset'language'percent-encoded
                let pieces = value.split(separator: "'", maxSplits: 2, omittingEmptySubsequences: false)
                if pieces.count == 3, pieces[0].lowercased() == "utf-8" {
                    extended = String(pieces[2]).removingPercentEncoding
                }
            } else if part.lowercased().hasPrefix("filename=") {
                var value = String(part.dropFirst("filename=".count))
                if value.hasPrefix("\""), value.hasSuffix("\""), value.count >= 2 { value = String(value.dropFirst().dropLast()) }
                plain = value
            }
        }
        return extended.flatMap(safe) ?? plain.flatMap(safe) ?? safe(fallback) ?? "download"
    }

    /// 能当文件名用的样子：只取最后一段，去掉控制字符，不能是空、「.」或「..」。
    static func safe(_ name: String) -> String? {
        let last = name.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? ""
        let cleaned = String(String.UnicodeScalarView(last.unicodeScalars.filter {
            !CharacterSet.controlCharacters.contains($0) && $0.properties.generalCategory != .format
        })).trimmingCharacters(in: .whitespaces)
        guard !cleaned.isEmpty, cleaned != ".", cleaned != ".." else { return nil }
        return cleaned
    }
}
