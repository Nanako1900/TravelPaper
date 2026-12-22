import Foundation
import OpenAPIRuntime

typealias ChangeOp = Components.Schemas.ChangeOp
typealias ChangeSetEntry = Components.Schemas.ChangeSetListEntry
typealias ChangeSetDetail = Components.Schemas.ChangeSet
typealias ChangeSetList = Components.Schemas.ChangeSetList
typealias TrashEntry = Components.Schemas.TrashEntry
typealias TrashList = Components.Schemas.TrashList
typealias ChangeActor = Components.Schemas.Actor

/// 字段改动前后的值（契约 ChangeValue：任何 JSON）。生成的类型是 `OpenAPIValueContainer`，这里换成能比较、能测试的样子。
indirect enum ChangeJSON: Equatable, Sendable {
    case null
    case bool(Bool)
    case int(Int)
    case double(Double)
    case string(String)
    case array([ChangeJSON])
    case object([String: ChangeJSON])

    init(_ container: OpenAPIValueContainer) { self.init(any: container.value) }

    init(any value: (any Sendable)?) {
        switch value {
        case nil: self = .null
        case let b as Bool: self = .bool(b)
        case let i as Int: self = .int(i)
        case let d as Double: self = .double(d)
        case let s as String: self = .string(s)
        case let a as [(any Sendable)?]: self = .array(a.map { ChangeJSON(any: $0) })
        case let o as [String: (any Sendable)?]: self = .object(o.mapValues { ChangeJSON(any: $0) })
        default: self = .null
        }
    }

    subscript(_ key: String) -> ChangeJSON? {
        if case .object(let o) = self { return o[key] }
        return nil
    }

    var string: String? {
        if case .string(let s) = self { return s }
        return nil
    }

    var int: Int? {
        if case .int(let i) = self { return i }
        return nil
    }
}

/// 谁是谁，还有这本书的两种货币：把一处改动说成话要用到的（网页 features/changes/describe.ts 的 People）。
struct People: Sendable, Equatable {
    let me: String
    /// 同行人的名字（包括已经离开的）。
    let names: [String: String]
    let book: MoneyBook

    init(me: String, names: [String: String], book: MoneyBook) {
        self.me = me
        self.names = names
        self.book = book
    }

    init(me: String, members: [Member], book: MoneyBook) {
        self.init(me: me, names: Dictionary(members.map { ($0.id, $0.name) }) { first, _ in first }, book: book)
    }

    /// 「你」、同行人的名字；不认识的是 nil。
    func name(_ id: String?) -> String? {
        guard let id, !id.isEmpty else { return nil }
        if id == me { return Copy.activity.who.you }
        return names[id]
    }
}

/// 谁做的改动：哪个人，经不经 AI，AI 是哪个客户端。
struct ChangeBy: Sendable, Equatable {
    let memberID: String?
    let viaAI: Bool
    let client: String?

    init(memberID: String?, viaAI: Bool = false, client: String? = nil) {
        self.memberID = memberID
        self.viaAI = viaAI
        self.client = client
    }

    init(_ actor: ChangeActor) {
        self.init(memberID: actor.memberId, viaAI: actor.via == .mcp, client: actor.clientName)
    }
}

/// 一处改动的样子，动态的操作（ChangeOp）和对比的条目（CompareEntry）都能变成它。
struct OpLike: Sendable, Equatable {
    let entity: String
    let title: String?
    var date: String?

    init(entity: String, title: String?, date: String? = nil) {
        self.entity = entity
        self.title = title
        self.date = date
    }

    init(_ op: ChangeOp) { self.init(entity: op.entity.rawValue, title: op.title, date: op.date) }
}

/// 一个改了的字段：名字，旧值，新值。
struct ChangedField: Sendable, Equatable {
    let name: String
    let before: ChangeJSON
    let after: ChangeJSON

    init(name: String, before: ChangeJSON = .null, after: ChangeJSON = .null) {
        self.name = name
        self.before = before
        self.after = after
    }

    init(_ f: Components.Schemas.FieldChange) {
        self.init(name: f.name, before: ChangeJSON(f.before), after: ChangeJSON(f.after))
    }
}

/// 把改动说成话（网页 features/changes/describe.ts，逐条对照 describe.test.ts）。从不显示原始 JSON，
/// 也不显示服务端写的句子：只有 AI 自己写的说明（describe_change）照原样显示。
enum ChangeDescribe {
    /// 「你」「小禾」「小禾的 AI（Claude）」「你的 AI」：AI 从来不是一个新的同行人（产品设计 §9.4）。
    static func actorLabel(_ by: ChangeBy, _ people: People) -> String {
        let name = people.name(by.memberID) ?? Copy.activity.who.unknown
        guard by.viaAI else { return name }
        let mine = by.memberID == people.me
        if let client = by.client, !client.isEmpty {
            return mine ? Copy.activity.who.yourAiNamed(client) : Copy.activity.who.aiNamed(name, client)
        }
        return mine ? Copy.activity.who.yourAi : Copy.activity.who.ai(name)
    }

    /// 改动组背后那个人的名字，用在「等小禾本人确认」。
    static func ownerName(_ memberID: String?, _ people: People) -> String {
        people.name(memberID) ?? Copy.activity.who.unknown
    }

    static func entityWord(_ entity: String) -> String {
        LIfPresent("activity.entity.\(entity)") ?? Copy.activity.entity.other
    }

    private static func dayDate(_ op: OpLike) -> String? {
        guard op.entity == "day", let date = op.date, !date.isEmpty else { return nil }
        return DateText.monthDay(date)
    }

    /// 手记也没有标题，用它那一天。
    private static func journalDate(_ op: OpLike) -> String? {
        guard op.entity == "journal", let date = op.date, !date.isEmpty else { return nil }
        return DateText.monthDay(date)
    }

    /// 一处改动叫什么：这一项的标题；一天用日期（「12/29 这一天」），手记用「12/29 的手记」；没有标题的是「一条路段」。
    static func opTitle(_ op: OpLike) -> String {
        if let date = dayDate(op) { return Copy.activity.dayTitle(date) }
        if let date = journalDate(op) { return Copy.activity.journalTitle(date) }
        if let title = op.title, !title.isEmpty { return title }
        return Copy.activity.untitled(entityWord(op.entity))
    }

    /// 只有 AI 自己写的那句照原样显示；网页保存时服务端写的句子不显示。
    static func aiSummary(viaAI: Bool, summary: String?) -> String? {
        guard viaAI, let summary, !summary.isEmpty else { return nil }
        return summary
    }

    static let maxFields = 3

    private static func verb(_ action: String) -> String {
        LIfPresent("activity.phrase.verb.\(action)") ?? Copy.activity.phrase.verb.update
    }

    /// 「改了日程「竹林步道」的时间」「加了一条路段」「删了预订「办电话卡」」「改了 12/29 的城市」。
    static func phraseOp(_ op: OpLike, action: String, fields: [String]) -> String {
        let verb = verb(action)
        var labels: [String] = []
        for name in fields where name != "sort" {
            let label = fieldLabel(name)
            if !labels.contains(label) { labels.append(label) }
        }
        let list = action == "update" && !labels.isEmpty
            ? labels.prefix(maxFields).joined(separator: Copy.activity.phrase.fieldSeparator) : nil
        if let date = dayDate(op) {
            if let list { return Copy.activity.phrase.day(verb, date, list) }
            return Copy.ios.activity.phraseDayPlain(verb, date)
        }
        let entity = entityWord(op.entity)
        if let date = journalDate(op) { return Copy.activity.phrase.journal(verb, date) }
        let head: String
        if let title = op.title, !title.isEmpty {
            head = Copy.activity.phrase.named(verb, entity, title)
        } else {
            head = Copy.activity.phrase.unnamed(verb, entity)
        }
        return list.map { head + Copy.activity.phrase.fields($0) } ?? head
    }

    static func phraseOp(_ op: ChangeOp) -> String {
        phraseOp(OpLike(op), action: op.action.rawValue, fields: op.fields.map(\.name))
    }

    /// 没有 AI 说明的一组，按操作说：一处就说那一处，多处说「改了 3 处：「a」、「b」等」。
    /// `total` 是组的 `op_count`（列表里每组最多只带前 20 条）。
    static func phraseOps(_ ops: [ChangeOp], total: Int? = nil) -> String {
        let total = total ?? ops.count
        if total == 1, let first = ops.first { return phraseOp(first) }
        var titled: [String] = []
        for op in ops {
            let like = OpLike(op)
            let title = dayDate(like) != nil || journalDate(like) != nil ? opTitle(like) : op.title
            if let title, !title.isEmpty, !titled.contains(title) { titled.append(title) }
        }
        let list = titled.prefix(2).map { Copy.activity.phrase.quoted($0) }
            .joined(separator: Copy.activity.phrase.listSeparator)
        if list.isEmpty { return Copy.ios.activity.phraseCount(total) }
        return total > min(titled.count, 2)
            ? Copy.ios.activity.phraseListMore(total, list) : Copy.ios.activity.phraseList(total, list)
    }

    static func fieldLabel(_ name: String) -> String {
        LIfPresent("activity.fields.\(name)") ?? Copy.activity.otherField
    }

    static let memberFields: Set<String> = ["assignee_member_id", "member_id", "from_member_id", "to_member_id"]

    /// 「字段：旧 → 新」的一边，说成话。
    static func formatValue(_ field: String, _ value: ChangeJSON, _ people: People) -> String {
        switch value {
        case .null: return Copy.activity.value.empty
        case .string(let s) where s.isEmpty: return Copy.activity.value.empty
        case .string(let s) where memberFields.contains(field):
            return people.name(s) ?? Copy.activity.who.unknown
        case .string(let s) where field == "status":
            return LIfPresent("activity.value.bookingStatus.\(s)") ?? s
        case .int(let n) where field == "minutes": return Copy.activity.value.minutes(n)
        case .bool(let b): return b ? Copy.activity.value.yes : Copy.activity.value.no
        case .string(let s): return isDate(s) ? DateText.monthDay(s) : s
        case .int(let n): return String(n)
        case .double(let d):
            return d == d.rounded() && abs(d) < 1e15 ? String(Int(d)) : String(d)
        case .array(let a): return Copy.activity.value.items(a.count)
        case .object(let o): return formatObject(o, people.book)
        }
    }

    private static func isDate(_ s: String) -> Bool {
        s.wholeMatch(of: /\d{4}-\d{2}-\d{2}/) != nil
    }

    private static func formatObject(_ o: [String: ChangeJSON], _ book: MoneyBook) -> String {
        if let amount = o["amount"], let currency = o["currency"]?.string {
            if let n = amount.int { return MoneyFormat.format(MoneyValue(amount: n, currency: currency), book: book) }
        }
        if let kind = o["kind"] { return formatTime(kind.string ?? "", o) }
        if let name = o["name"]?.string { return name }
        return Copy.activity.value.changed
    }

    /// 时间的四种写法（网页 formatItemTime）：不定时、9:00、9:00–10:30、上午。
    private static func formatTime(_ kind: String, _ o: [String: ChangeJSON]) -> String {
        let clock = { (key: String) in o[key]?.string.map(DateText.clockText) ?? "" }
        switch kind {
        case "none": return Copy.activity.value.noTime
        case "exact": return clock("start")
        case "range": return Copy.activity.value.range(clock("start"), clock("end"))
        case "period": return o["label"]?.string ?? ""
        default: return Copy.activity.value.changed
        }
    }

    /// 改了排序键不单独成一行。
    static func visibleFields(_ fields: [ChangedField]) -> [ChangedField] { fields.filter { $0.name != "sort" } }

    /// 「时间：8:30 → 9:00」
    static func fieldLine(_ f: ChangedField, _ people: People) -> String {
        "\(fieldLabel(f.name))\(Copy.ui.diff.colon)\(formatValue(f.name, f.before, people)) \(Copy.ui.diff.arrow) "
            + formatValue(f.name, f.after, people)
    }

    static func canUndo(_ status: Components.Schemas.ChangeSetStatus) -> Bool {
        status == .applied || status == .partiallyReverted
    }
}

extension DiffKind {
    init(action: ChangeOp.ActionPayload) {
        switch action {
        case .create: self = .add
        case .update, .unknownValue: self = .modify
        case .delete: self = .remove
        case .move: self = .move
        }
    }
}
