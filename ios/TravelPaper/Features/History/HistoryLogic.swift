import Foundation

typealias Snapshot = Components.Schemas.Snapshot
typealias SnapshotList = Components.Schemas.SnapshotList
typealias CompareResult = Components.Schemas.Compare
typealias CompareEntry = Components.Schemas.CompareEntry
typealias CompareSection = Components.Schemas.CompareSection

extension CompareSection {
    /// 列表里的标识（网页 CompareSections 的 `s.key`）。
    var listID: String { HistoryLogic.sectionKey(self) }
}

extension CompareEntry {
    /// 列表里的标识（网页 `entryKey`）。
    var listID: String { HistoryLogic.entryKey(self) }
}
typealias CompareChangeSet = Components.Schemas.CompareChangeSet
typealias RestoreSkipped = Components.Schemas.RestoreSkipped
typealias RestoreScope = Components.Schemas.RestoreSnapshotInput.ScopesPayloadPayload

/// 正在看的对比（网页 useCompareParams：地址里的 `?from=&to=&ai=1&day=`）。App 没有地址，放在历史页自己的状态里；
/// 从动态、今天、行程点进来时带着它。
struct CompareParams: Hashable, Sendable {
    /// 一版的标识；nil 是定稿（没有定稿时最早的一版）。
    var from: String?
    /// 一版的标识或 `now`。
    var to = "now"
    var ai = false
    /// 只看一天（行程上「和定稿比」的那一行点进来）。
    var day: String?

    /// 缓存键里的一段（网页 keys.compare 的 params）。
    func keyPart(from resolved: String) -> String { "from=\(resolved)&to=\(to)\(ai ? "&ai=1" : "")" }
}

/// 给版本起名字用的：谁是谁、书在哪个时区（网页 features/history/snapshotName.ts 的 NameContext）。
struct NameContext: Sendable, Equatable {
    let me: String
    let names: [String: String]
    let timeZone: String
}

/// 历史页的纯函数（网页 features/history/snapshotName.ts、pages/history/compareView.ts，逐条对照它们的测试）。
enum HistoryLogic {
    static func personName(_ id: String?, _ ctx: NameContext) -> String {
        guard let id else { return Copy.history.name.someone }
        if id == ctx.me { return Copy.history.name.you }
        return ctx.names[id] ?? Copy.history.name.someone
    }

    /// 一版叫什么：手动存的和有名字的定稿用人起的名字；自动的没有名字，按原因和时刻起名（产品设计 §10.2）。
    static func snapshotName(_ s: Snapshot, _ ctx: NameContext) -> String {
        if let name = s.name, !name.isEmpty { return name }
        let when = DateText.timestamp(s.createdAt, timeZone: ctx.timeZone)
        let date = DateText.monthDay(DateText.date(of: s.createdAt, timeZone: ctx.timeZone))
        switch s.kind {
        case .autoAi: return Copy.history.name.auto_ai(personName(s.createdByMemberId, ctx), when)
        case .autoDaily: return Copy.history.name.auto_daily(date)
        case .autoRestore: return Copy.history.name.auto_restore(when)
        case .autoImport: return Copy.history.name.auto_import(when)
        case .final, .manual: return Copy.history.name.final(date)
        case .unknownValue: return when
        }
    }

    /// 选择框里：定稿沿用它来源那一版的名字，标出哪个是定稿。
    static func pickerLabel(_ s: Snapshot, _ ctx: NameContext) -> String {
        if s.kind == .final, let name = s.name, !name.isEmpty { return Copy.history.name.finalCopy(name) }
        return snapshotName(s, ctx)
    }

    /// 曾是定稿：一份不再是当前定稿的定稿。
    static func pastFinal(_ s: Snapshot) -> Bool { s.kind == .final && !s.isCurrentFinal }

    static func isAuto(_ s: Snapshot) -> Bool { s.kind.rawValue.hasPrefix("auto_") }

    /// 默认的「从这一版」：定稿，没有就是最早的一版（各版新的在前）。
    static func defaultFrom(_ snapshots: [Snapshot]) -> Snapshot? {
        snapshots.first { $0.isCurrentFinal } ?? snapshots.last
    }

    /// 整版恢复之前存的那一版：和恢复的改动组连着的 `auto_restore`。
    static func preRestoreSnapshot(_ snapshots: [Snapshot], changeSet: String?) -> Snapshot? {
        guard let changeSet else { return nil }
        return snapshots.first { $0.kind == .autoRestore && $0.changeSetId == changeSet }
    }

    // MARK: - 对比的条目

    static func entity(_ e: Components.Schemas.HistoryEntity) -> String {
        switch e {
        case .HistoryEntityByID(let v): v.rawValue
        case .case2: "day"
        case .case3(let other): other
        }
    }

    /// 这一版不认识的种类或改法（契约以后新增的）：看得到，不给「恢复」，服务端要的东西发不对。
    static func restorable(_ e: CompareEntry) -> Bool {
        if case .case3 = e.entity { return false }
        return e.kind.isKnown
    }

    /// 同一样东西在任何对比里都一样：`<entity>:<entity_id>`，一天是 `day:<date>`。
    static func entryKey(entity: String, entityID: String?, date: String?) -> String {
        entity == "day" ? "day:\(date ?? "")" : "\(entity):\(entityID ?? "")"
    }

    static func entryKey(_ e: CompareEntry) -> String { entryKey(entity: entity(e.entity), entityID: e.entityId, date: e.date) }
    static func entryKey(_ s: RestoreSkipped) -> String { entryKey(entity: entity(s.entity), entityID: s.entityId, date: s.date) }

    static func opLike(_ e: CompareEntry) -> OpLike { OpLike(entity: entity(e.entity), title: e.title, date: e.date) }

    /// 一处差异叫什么：标题、那一天，或者「一条日程」。
    static func entryTitle(_ e: CompareEntry) -> String { ChangeDescribe.opTitle(opLike(e)) }

    static let moveFields: Set<String> = ["date", "sort"]

    /// 只改了日期或次序的修改显示成「移动」。
    static func displayKind(_ e: CompareEntry) -> DiffKind {
        switch e.kind {
        case .add: return .add
        case .remove: return .remove
        case .modify, .unknownValue:
            guard !e.fields.isEmpty else { return .modify }
            return e.fields.allSatisfy { moveFields.contains($0.name) } ? .move : .modify
        }
    }

    /// 改了的字段，旧 → 新（排序键不算）。
    static func entryFields(_ e: CompareEntry) -> [ChangedField] {
        ChangeDescribe.visibleFields(e.fields.map(ChangedField.init))
    }

    /// 一天里的次序变了（修改）：没有可写的字段，这一行说「换了顺序」。新增和删除列出每个字段，排序键也在里面。
    static func reordered(_ e: CompareEntry) -> Bool {
        e.kind == .modify && e.fields.contains { $0.name == "sort" }
    }

    static let itinerary: Set<String> = ["item", "leg", "day"]
    static let ledger: Set<String> = ["expense", "transfer", "rate"]
    static let pages: Set<String> = ["page", "journal"]

    /// 「行程 新增 2 · 修改 4 · 预订 1 处 · 账本 1 处」：按屏幕上的差异算（跟着「只看 AI 改的」和只看一天）。
    static func breakdown(_ entries: [CompareEntry]) -> String {
        let b = Copy.history.compare.breakdown.self
        let trip = entries.filter { itinerary.contains(entity($0.entity)) }
        let words: [(DiffKind, String)] = [(.add, b.kinds.add), (.remove, b.kinds.remove), (.modify, b.kinds.modify),
                                           (.move, b.kinds.move)]
        let kinds = words.compactMap { kind, word -> String? in
            let n = trip.filter { displayKind($0) == kind }.count
            return n > 0 ? b.count(word, n) : nil
        }
        var parts: [String] = []
        if !kinds.isEmpty { parts.append("\(b.itinerary) \(kinds.joined(separator: b.separator))") }
        let count = { (set: Set<String>) in entries.filter { set.contains(entity($0.entity)) }.count }
        if count(["booking"]) > 0 { parts.append(b.bookings(count(["booking"]))) }
        if count(ledger) > 0 { parts.append(b.ledger(count(ledger))) }
        if count(pages) > 0 { parts.append(b.pages(count(pages))) }
        if count(["attachment"]) > 0 { parts.append(b.attachments(count(["attachment"]))) }
        return parts.joined(separator: b.separator)
    }

    /// 一组改动在屏幕上的那几处差异，带着谁、什么时候、说明（「恢复这一组改动」）。
    struct EntryGroup: Equatable {
        let changeSetID: String
        let by: ChangeBy
        let createdAt: Date
        let summary: String?
        let entries: [CompareEntry]
    }

    /// 屏幕上的差异背后的改动组，照服务端的次序（先被引用的在前）。屏幕上一处都没有的组（只看另一天）不列；
    /// 说不清是哪一组的差异（`change_set_id` 为 null）不属于任何一组。
    static func groupBySet(_ sets: [CompareChangeSet], _ entries: [CompareEntry]) -> [EntryGroup] {
        sets.map { cs in
            EntryGroup(changeSetID: cs.id, by: ChangeBy(cs.actor), createdAt: cs.createdAt, summary: cs.summary,
                       entries: entries.filter { $0.changeSetId == cs.id })
        }
        .filter { !$0.entries.isEmpty }
    }

    /// 「「竹林步道」之后又被改过；「河畔旅舍 2 晚」账已经结清」
    static func skippedLine(_ skipped: [RestoreSkipped], titleOf: (RestoreSkipped) -> String) -> String {
        skipped.map { Copy.history.outcome.item(titleOf($0), LIfPresent("history.outcome.reason.\($0.reason.rawValue)") ?? "") }
            .joined(separator: Copy.history.outcome.separator)
    }

    // MARK: - 页面上的话

    /// 小节的标题：一天的日期和标题，或者预订 / 账本 / 页面。服务端的 `label` 不显示。
    static func sectionTitle(_ s: CompareSection, days: [DaySummary]) -> String {
        switch s.key {
        case .case2(let named):
            switch named {
            case .bookings: return Copy.history.compare.sections.bookings
            case .ledger: return Copy.history.compare.sections.ledger
            case .pages: return Copy.history.compare.sections.pages
            }
        case .DateString(let date):
            let label = DateText.dayLabel(date)
            if let title = days.first(where: { $0.date == date })?.title, !title.isEmpty {
                return Copy.history.compare.sections.day(label, title)
            }
            return label
        }
    }

    static func sectionKey(_ s: CompareSection) -> String {
        switch s.key {
        case .case2(let named): named.rawValue
        case .DateString(let date): date
        }
    }

    /// 每个人在账本的差异上的净变化（每一处的 `balance_effects` 加起来），为 0 的不列。
    static func balanceEffects(_ entries: [CompareEntry]) -> [(memberID: String, delta: MoneyValue)] {
        var order: [String] = []
        var sums: [String: MoneyValue] = [:]
        for e in entries {
            for b in e.balanceEffects ?? [] {
                if sums[b.memberId] == nil { order.append(b.memberId) }
                let cur = sums[b.memberId]?.amount ?? 0
                sums[b.memberId] = MoneyValue(amount: cur + b.delta.amount, currency: b.delta.currency)
            }
        }
        return order.compactMap { id in sums[id].flatMap { $0.amount == 0 ? nil : (id, $0) } }
    }

    /// 「小禾的 AI · 12/29 11:40」：从这一处的改动组来；组没列出时只说是谁；都不知道时说不清。
    static func byLine(_ e: CompareEntry, sets: [String: CompareChangeSet], people: People, timeZone: String) -> String {
        let cs = e.changeSetId.flatMap { sets[$0] }
        guard let actor = cs?.actor ?? e.actor else { return Copy.history.compare.unattributed }
        let who = ChangeDescribe.actorLabel(ChangeBy(actor), people)
        let line = cs.map { Copy.history.compare.byAt(who, DateText.timestamp($0.createdAt, timeZone: timeZone)) } ?? who
        return e.actor?.via == .mcp ? Copy.ios.ui.diffByAi(line) : line
    }

    /// 「小禾定稿于 11/29」
    static func finalOn(_ baseline: Components.Schemas.Baseline, _ ctx: NameContext) -> String {
        let date = DateText.monthDay(DateText.date(of: baseline.setAt, timeZone: ctx.timeZone))
        guard let by = baseline.setByMemberId else { return Copy.ios.history.finalOnPlain(date) }
        return Copy.history.baseline.finalOn(date, personName(by, ctx))
    }

    /// 「之后改了 6 处，其中 5 处经 AI」
    static func changedSince(total: Int, ai: Int) -> String {
        ai > 0 ? Copy.ios.history.changedAi(total, ai) : Copy.ios.history.changedManual(total)
    }

    /// 「一共 7 处，其中 6 处经 AI」
    static func summary(total: Int, ai: Int) -> String {
        ai > 0 ? Copy.ios.history.summaryAi(total, ai) : Copy.ios.history.summary(total)
    }

    /// 「和现在差 6 处」「和现在一样」
    static func diffToNow(_ n: Int) -> String { n == 0 ? Copy.ios.history.diffSame : Copy.history.versions.diff(n) }

    /// 「恢复了 2 处。」「一处都没有恢复。」
    static func restored(_ n: Int) -> String {
        n > 0 ? Copy.ios.history.restoredSome(n) : Copy.ios.history.restoredNone
    }
}
