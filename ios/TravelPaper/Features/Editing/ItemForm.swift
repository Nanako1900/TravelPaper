import Foundation

typealias ItemType = Components.Schemas.ItemType

/// 编辑面板里时间的四种写法（网页 itemForm.ts 的 TIME_KINDS）。
enum TimeKind: String, CaseIterable, Sendable {
    case exact, range, period, none

    var title: String { Copy.itinerary.editor.timeKinds[rawValue] }
}

/// 编辑面板里能填的字段（网页 itemForm.ts 的 ItemFormValues）。都是输入框里的文字，保存时再变成契约的字段。
struct ItemFormValues: Equatable, Sendable {
    var title = ""
    var type: ItemType = .sight
    var timeKind: TimeKind = .none
    var start = ""
    var end = ""
    var label = ""
    var note = ""
    var placeName = ""
    var placeAddress = ""
    var placeURL = ""
    /// 勾上的人（同行人的标识）。
    var participants: [String] = []
    var needsBooking = false
    var highlight = false
    /// 这一版不认识的时间写法（契约以后新增的）：表单里显示成「不写时间」，没选别的就原样留着、不发。
    var unknownTime: ItemTime?
}

/// 出错的是哪一栏（错误写在那一栏下面）。
enum ItemField: String, Hashable, Sendable {
    case title, start, end, label, note, placeName, placeURL, participants
}

/// 编辑日程项的表单（网页 pages/itinerary/itemForm.ts，产品设计 §5.8）：值、校验（一次说出全部问题）、
/// 变成契约的字段、只发改了的字段的合并补丁。纯函数，有单元测试（ItemFormTests，照 itemForm.test.ts）。
enum ItemForm {
    static let types: [ItemType] = [.sight, .food, .transport, .stay, .shop, .other]
    /// 时段的几个常用写法（网页 datalist）。
    static let periodPresets = (0..<5).map { Copy.itinerary.editor.periodPresets[String($0)] }

    static let titleMax = 80
    static let periodMax = 10
    static let noteMax = 2000
    static let placeNameMax = 120

    /// 一项现在的样子（改的时候），或者空白的（新的一项：玩、不写时间、所有人都去）。
    static func values(_ item: Item?, activeIDs: [String]) -> ItemFormValues {
        guard let item else { return ItemFormValues(participants: activeIDs) }
        var v = ItemFormValues(title: item.title, type: item._type)
        switch item.time {
        case .case1(let t): v.timeKind = .exact; v.start = t.start
        case .case2(let t): v.timeKind = .range; v.start = t.start; v.end = t.end
        case .case3(let t): v.timeKind = .period; v.label = t.label
        case .case4: v.timeKind = .none
        case .UnknownVariant: v.unknownTime = item.time
        }
        v.note = item.note ?? ""
        v.placeName = item.place?.name ?? ""
        v.placeAddress = item.place?.address ?? ""
        // 服务端按名字自动生成的链接当成没填：存回去的话，改了名字它还指着旧的地方。
        v.placeURL = item.place.flatMap { Maps.isAutomaticSearch($0.mapsUrl, name: $0.name) ? nil : $0.mapsUrl } ?? ""
        v.participants = item.participantIds.isEmpty ? activeIDs : item.participantIds
        v.needsBooking = item.needsBooking
        v.highlight = item.highlight
        return v
    }

    /// 输入的钟点 → `HH:MM`：「9:05」「0905」「21」「21：00」都认；认不出是 nil。
    /// 网页用浏览器的时间选择框，值总是 `HH:MM`；App 用文字框，所以先把常见的写法整理好。
    static func clock(_ text: String) -> String? {
        let s = text.trimmingCharacters(in: .whitespaces)
            .replacingOccurrences(of: "：", with: ":")
            .replacingOccurrences(of: ".", with: ":")
        let parts: [Substring]
        if s.contains(":") {
            parts = s.split(separator: ":", omittingEmptySubsequences: false)
        } else if s.count == 3 || s.count == 4 {
            parts = [s.dropLast(2), s.suffix(2)]
        } else {
            parts = [Substring(s), "00"]
        }
        guard parts.count == 2, (1...2).contains(parts[0].count), parts[1].count == 2,
              parts.allSatisfy({ $0.allSatisfy(\.isASCIIDigit) }),
              let h = Int(parts[0]), let m = Int(parts[1]), h < 24, m < 60 else { return nil }
        return String(format: "%02d:%02d", h, m)
    }

    /// 全部问题，一次说出（网页 itemSchema 的 superRefine）。空的是没问题。
    static func validate(_ v: ItemFormValues) -> [ItemField: String] {
        let t = Copy.itinerary.editor.self
        var errors: [ItemField: String] = [:]
        func issue(_ field: ItemField, _ message: String) { if errors[field] == nil { errors[field] = message } }
        let title = trim(v.title), label = trim(v.label)
        let placeName = trim(v.placeName), placeURL = trim(v.placeURL)
        if title.isEmpty { issue(.title, t.titleRequired) }
        if title.count > titleMax { issue(.title, t.titleTooLong) }
        if (v.timeKind == .exact || v.timeKind == .range) && clock(v.start) == nil { issue(.start, t.timeRequired) }
        if v.timeKind == .range && clock(v.end) == nil { issue(.end, t.endRequired) }
        if v.timeKind == .period && label.isEmpty { issue(.label, t.periodRequired) }
        if v.timeKind == .period && label.count > periodMax { issue(.label, t.periodTooLong) }
        if v.note.count > noteMax { issue(.note, t.noteTooLong) }
        if placeName.isEmpty && !(trim(v.placeAddress).isEmpty && placeURL.isEmpty) { issue(.placeName, t.placeNameRequired) }
        if placeName.count > placeNameMax { issue(.placeName, t.placeNameTooLong) }
        if !placeURL.isEmpty && !Maps.isGoogleMapsURL(placeURL) { issue(.placeURL, t.placeLinkInvalid) }
        if v.participants.isEmpty { issue(.participants, t.whoRequired) }
        return errors
    }

    /// 时间（契约 ItemTime）。只在校验过之后调用。
    static func time(_ v: ItemFormValues) -> ItemTime {
        switch v.timeKind {
        case .exact: .case1(.init(kind: .exact, start: clock(v.start) ?? v.start))
        case .range: .case2(.init(kind: .range, start: clock(v.start) ?? v.start, end: clock(v.end) ?? v.end))
        case .period: .case3(.init(kind: .period, label: trim(v.label)))
        case .none: v.unknownTime ?? .case4(.init(kind: .none))
        }
    }

    /// 人手改的那几个字段，按契约的名字（网页 toItemFields）。都勾上 = `[]`（所有人，包括以后加入的）。
    static func fields(_ v: ItemFormValues, activeIDs: [String]) -> [String: JSONValue] {
        let everyone = activeIDs.allSatisfy { v.participants.contains($0) }
        let placeName = trim(v.placeName), address = trim(v.placeAddress)
        let url = Maps.isAutomaticSearch(trim(v.placeURL), name: placeName) ? "" : trim(v.placeURL)
        let note = trim(v.note)
        let place: JSONValue = placeName.isEmpty ? .null : .object([
            "name": .string(placeName),
            "address": address.isEmpty ? .null : .string(address),
            "maps_url": url.isEmpty ? .null : .string(url),
        ])
        return [
            "title": .string(trim(v.title)),
            "type": .string(v.type.rawValue),
            "time": JSONValue(encoding: time(v)),
            "note": note.isEmpty ? .null : .string(note),
            "place": place,
            "participant_ids": .array(everyone ? [] : activeIDs.filter { v.participants.contains($0) }.map(JSONValue.string)),
            "needs_booking": .bool(v.needsBooking),
            "highlight": .bool(v.highlight),
        ]
    }

    /// 新的一项的请求体（网页 `{ ...fields, date }`）。服务端按时间放到这一天里（没写时间的排最后）。
    static func createBody(_ v: ItemFormValues, activeIDs: [String], date: String) -> [String: JSONValue] {
        var body = fields(v, activeIDs: activeIDs)
        body["date"] = .string(date)
        return body
    }

    /// 只发改了的字段（合并补丁，网页 diffItem）。按值比，服务端的键序、写没写 null 都不算改动。
    /// 换了类型时，旧类型才有的交通或住宿信息一起清掉（服务端不收类型和信息对不上的，item_type_details_mismatch）。
    static func diff(_ item: Item, _ fields: [String: JSONValue]) -> [String: JSONValue] {
        var item = item
        if let place = item.place, Maps.isAutomaticSearch(place.mapsUrl, name: place.name) { item.place?.mapsUrl = nil }
        guard case .object(let stored) = JSONValue(encoding: item) else { return fields }
        var patch: [String: JSONValue] = [:]
        for (key, value) in fields where (stored[key] ?? .null).withoutNulls != value.withoutNulls {
            patch[key] = value
        }
        if case .string(let type) = patch["type"] {
            if type != ItemType.transport.rawValue && item.transport != nil { patch["transport"] = .null }
            if type != ItemType.stay.rawValue && item.stay != nil { patch["stay"] = .null }
        }
        return patch
    }

    /// 两个版本里面板管的字段（做什么、时间、类型、备注、地点、谁去、要预订、重点）是不是一样
    /// （只差配图、版本这些面板不管的）。
    static func sameFormFields(_ a: Item, _ b: Item, activeIDs: [String]) -> Bool {
        fields(values(a, activeIDs: activeIDs), activeIDs: activeIDs).mapValues(\.withoutNulls)
            == fields(values(b, activeIDs: activeIDs), activeIDs: activeIDs).mapValues(\.withoutNulls)
    }

    /// 先画出来的样子：把改的字段放到这一项上（保存时这一天和详情马上变，服务端不同意再放回）。
    static func applying(_ fields: [String: JSONValue], to item: Item) -> Item {
        var next = item
        for (key, value) in fields {
            switch (key, value) {
            case ("title", .string(let s)): next.title = s
            case ("type", .string(let s)): next._type = ItemType(rawValue: s) ?? next._type
            case ("time", let t): if let time = t.decoded(as: ItemTime.self) { next.time = time }
            case ("note", .string(let s)): next.note = s
            case ("note", .null): next.note = nil
            case ("place", .null): next.place = nil
            case ("place", let p): next.place = p.decoded(as: Components.Schemas.Place.self)
            case ("participant_ids", let ids): next.participantIds = ids.decoded(as: [String].self) ?? next.participantIds
            case ("needs_booking", .bool(let b)): next.needsBooking = b
            case ("highlight", .bool(let b)): next.highlight = b
            case ("transport", .null): next.transport = nil
            case ("stay", .null): next.stay = nil
            default: break
            }
        }
        return next
    }

    /// 冲突时对方的版本怎么写：「17:30 老街和码头」（网页 ItemEditor 的 theirsText 和 editor.theirs）。
    static func theirs(_ item: Item) -> String {
        let f = item.time.formatted
        let clock = f.secondary.map { "\(f.primary)–\($0)" } ?? f.primary
        return clock.isEmpty ? item.title : Copy.itinerary.editor.theirs(clock, item.title)
    }

    static func trim(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }
}

extension JSONValue {
    /// 比较用：对象里值为 null 的键去掉（服务端写 null 和不写是一回事）。
    var withoutNulls: JSONValue {
        switch self {
        case .object(let o): .object(o.compactMapValues { $0 == .null ? nil : $0.withoutNulls })
        case .array(let a): .array(a.map(\.withoutNulls))
        default: self
        }
    }

    /// 把这个值解成一个契约类型（解不出是 nil）。
    func decoded<T: Decodable>(as: T.Type) -> T? {
        guard let data = try? JSONEncoder().encode(self) else { return nil }
        return try? JSONDecoder().decode(T.self, from: data)
    }
}
