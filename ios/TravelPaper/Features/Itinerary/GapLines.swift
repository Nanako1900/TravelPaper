import Foundation

/// 这一天还缺的一处（契约 CompletenessIssue），摊平成一个结构，方便照网页 gapLines.ts 处理。
struct GapIssue: Equatable, Sendable {
    var code: String
    var itemID: String?
    var candidateID: String?
    var fromItemID: String?
    var toItemID: String?
    var previousItemID: String?
    var decideBy: String?

    init(code: String, itemID: String? = nil, candidateID: String? = nil, fromItemID: String? = nil,
         toItemID: String? = nil, previousItemID: String? = nil, decideBy: String? = nil) {
        self.code = code
        self.itemID = itemID
        self.candidateID = candidateID
        self.fromItemID = fromItemID
        self.toItemID = toItemID
        self.previousItemID = previousItemID
        self.decideBy = decideBy
    }

    init(_ issue: CompletenessIssue) {
        switch issue {
        case .case1(let p): self.init(code: p.code.rawValue)
        case .case2(let p): self.init(code: p.code.rawValue, itemID: p.itemId)
        case .case3(let p): self.init(code: p.code.rawValue, itemID: p.itemId, decideBy: p.decideBy)
        case .case4(let p): self.init(code: p.code.rawValue, itemID: p.itemId, candidateID: p.candidateId)
        case .case5(let p): self.init(code: p.code.rawValue, fromItemID: p.fromItemId, toItemID: p.toItemId)
        case .case6(let p): self.init(code: p.code.rawValue, itemID: p.itemId, previousItemID: p.previousItemId)
        case .UnknownVariant(let v):
            self.init(code: v.text("code") ?? "", itemID: v.text("item_id"), candidateID: v.text("candidate_id"))
        }
    }
}

/// 点一行去哪：某一项的详情、这一天（已经在这一天上）、这一天怎么走、改这一天、这一天的配图、加一项。
enum GapTarget: Equatable, Sendable {
    case item(String)
    case day
    case route
    case editDay
    case dayPhoto
    case addItem
}

struct GapLine: Equatable, Identifiable, Sendable {
    let id: String
    let text: String
    let target: GapTarget
}

/// 网页 pages/itinerary/gapLines.ts：服务端查出来的缺口说成话，每一条带去补它的地方。
/// 这一版还不认识的代码说「还有一处要补」，去它提到的那一项（或这一天）。
enum GapLines {
    private static let dayCodes: Set<String> = ["missing_day_city", "missing_day_title", "missing_day_photo", "empty_day"]

    static func lines(_ issues: [GapIssue], items: [Item]) -> [GapLine] {
        let t = Copy.completeness.self
        let byID = Dictionary(items.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        /// nil 是那晚的住处（路段的起点或终点）。
        func title(_ id: String?) -> String {
            guard let id else { return t.stay }
            return byID[id].map { t.quote($0.title) } ?? t.someItem
        }
        func toItem(_ id: String?) -> GapTarget {
            guard let id, byID[id] != nil else { return .day }
            return .item(id)
        }

        return issues.enumerated().map { n, issue in
            let key = "\(issue.code)-\(n)"
            if dayCodes.contains(issue.code) {
                let target: GapTarget = issue.code == "missing_day_photo" ? .dayPhoto
                    : issue.code == "empty_day" ? .addItem : .editDay
                return GapLine(id: key, text: dayText(issue.code), target: target)
            }
            switch issue.code {
            case "missing_leg":
                return GapLine(id: key, text: t.missingLeg(title(issue.fromItemID), title(issue.toItemID)), target: .route)
            case "time_order_conflict":
                return GapLine(id: key, text: t.codes.time_order_conflict(title(issue.itemID), title(issue.previousItemID)),
                               target: toItem(issue.itemID))
            case "undecided_item":
                return GapLine(id: key, text: ItineraryCopy.undecided(title(issue.itemID),
                                                                      date: issue.decideBy.map(DateText.monthDay)),
                               target: toItem(issue.itemID))
            default:
                break
            }
            let item = issue.itemID.flatMap { byID[$0] }
            let option = issue.candidateID.flatMap { id in item?.candidates?.first { $0.id == id } }
            let what = if let option, let item { t.candidateOf(t.quote(item.title), option.name) } else { title(issue.itemID) }
            return GapLine(id: key, text: itemText(issue.code, what) ?? t.unknown, target: toItem(issue.itemID))
        }
    }

    private static func dayText(_ code: String) -> String {
        let c = Copy.completeness.codes.self
        switch code {
        case "missing_day_city": return c.missing_day_city
        case "missing_day_title": return c.missing_day_title
        case "missing_day_photo": return c.missing_day_photo
        default: return c.empty_day
        }
    }

    /// 关于某一项（或它的一个备选）的缺口；这一版不认识的代码为 nil。
    private static func itemText(_ code: String, _ what: String) -> String? {
        let c = Copy.completeness.codes.self
        switch code {
        case "missing_time": return c.missing_time(what)
        case "missing_address": return c.missing_address(what)
        case "missing_item_photo": return c.missing_item_photo(what)
        case "missing_booking": return c.missing_booking(what)
        case "title_has_city": return c.title_has_city(what)
        case "title_has_status": return c.title_has_status(what)
        case "too_few_candidates": return c.too_few_candidates(what)
        case "missing_candidate_estimate": return c.missing_candidate_estimate(what)
        case "missing_candidate_link": return c.missing_candidate_link(what)
        case "missing_candidate_address": return c.missing_candidate_address(what)
        case "missing_candidate_photo": return c.missing_candidate_photo(what)
        default: return nil
        }
    }
}
