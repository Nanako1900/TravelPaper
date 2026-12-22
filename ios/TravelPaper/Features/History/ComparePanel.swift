import SwiftUI

/// 对比（网页 ComparePanel）：选两版（或一版和现在），只看 AI 改的，和现在比时能恢复一处或一组。
struct ComparePanel: View {
    static let anchor = "history.compare"
    let overview: BookOverview
    let people: People
    let names: NameContext
    let snapshots: [Snapshot]
    /// 「从这一版」：选了的，没选就是定稿（或最早的一版）。
    let from: String
    let compare: Resource<CompareResult>
    @Binding var params: CompareParams
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.history.compare.self
        let book = overview.book
        let store = bookStore.history
        let canRestore = params.to == "now" && !book.archived
        let sections = (compare.value?.sections ?? []).filter { params.day == nil || HistoryLogic.sectionKey($0) == params.day }
        let entries = sections.flatMap(\.entries)
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: t.heading)
            pickers
            TPSwitch(title: t.aiOnly, hint: t.aiOnlyHint, isOn: $params.ai)
                .accessibilityIdentifier("history.aiOnly")
            if let day = params.day {
                FlowRow(spacing: 8, centered: true) {
                    Text(t.oneDay(DateText.dayLabel(day))).tpFont(.secondary, .semibold).foregroundStyle(.tp(.ink))
                    Button(t.allDays) { params.day = nil }.buttonStyle(.tp(.link)).padding(.horizontal, 4)
                }
            }
            if let outcome = store.outcome {
                RestoreOutcomeNote(outcome: outcome, entries: entries, snapshots: snapshots, names: names)
            }
            if let data = compare.value {
                VStack(alignment: .leading, spacing: 2) {
                    Text(HistoryLogic.summary(total: data.summary.total, ai: data.summary.viaAi))
                        .tpFont(.emphasis, .semibold).foregroundStyle(.tp(.ink))
                        .accessibilityIdentifier("history.compare.summary")
                    if !entries.isEmpty {
                        Text(HistoryLogic.breakdown(entries)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                    }
                    if !canRestore, !book.archived {
                        Text(t.restoreOnlyNow).tpFont(.label).foregroundStyle(.tp(.ink3))
                    }
                }
                if entries.isEmpty {
                    EmptyState(message: params.day != nil ? t.dayEmpty : params.ai ? t.sameAi : t.same)
                }
                ChangeSetGroups(changeSets: data.changeSets, entries: entries, people: people,
                                timeZone: book.timezone, canRestore: canRestore)
                CompareSections(sections: sections, changeSets: data.changeSets, people: people,
                                timeZone: book.timezone, days: overview.days, from: from, canRestore: canRestore)
            } else if let error = compare.error {
                ErrorState(title: t.loadFailed, error: error, offline: !env.network.isOnline) {
                    Task { await compare.load() }
                }
            } else {
                SkeletonPage { SkeletonBlock(height: 220) }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.top, 24)
        .id(Self.anchor)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(Self.anchor)
    }

    /// 从这一版、到（现在或另一版）。一列（网页窄屏也是一列）。
    private var pickers: some View {
        let t = Copy.history.compare.self
        let options = snapshots.map { (value: $0.id, title: HistoryLogic.pickerLabel($0, names)) }
        return VStack(alignment: .leading, spacing: 12) {
            TPSelect(label: t.from, options: options,
                     selection: Binding(get: { from }, set: { params.from = $0 }), identifier: "history.from")
            TPSelect(label: t.to, options: [(value: "now", title: t.now)] + options, selection: $params.to,
                     identifier: "history.to")
        }
    }
}

/// 上一次恢复做了什么，跳过了什么、为什么（网页 RestoreOutcomeNote，产品设计 §10.5）。
private struct RestoreOutcomeNote: View {
    let outcome: HistoryStore.RestoreOutcome
    let entries: [CompareEntry]
    let snapshots: [Snapshot]
    let names: NameContext

    var body: some View {
        let o = Copy.history.outcome.self
        let onScreen = Dictionary(entries.map { (HistoryLogic.entryKey($0), HistoryLogic.entryTitle($0)) }) { a, _ in a }
        let titleOf = { (s: RestoreSkipped) -> String in
            let key = HistoryLogic.entryKey(s)
            return outcome.titles[key] ?? onScreen[key]
                ?? ChangeDescribe.opTitle(OpLike(entity: HistoryLogic.entity(s.entity), title: nil, date: s.date))
        }
        var first = HistoryLogic.restored(outcome.restored)
        if !outcome.skipped.isEmpty {
            first += o.skipped(outcome.skipped.count) + HistoryLogic.skippedLine(outcome.skipped, titleOf: titleOf)
        }
        // 只有整版恢复会先存一版：按恢复的改动组找到它。
        let pre = outcome.kind == .version
            ? HistoryLogic.preRestoreSnapshot(snapshots, changeSet: outcome.changeSet) : nil
        return AttentionNote(lines: [first] + (pre.map { [o.saved(HistoryLogic.snapshotName($0, names))] } ?? []))
            .accessibilityIdentifier("history.outcome")
    }
}

/// 屏幕上的差异是哪几组改动做的（网页 ChangeSetGroups）：谁、什么时候、AI 的说明、几处，「恢复这一组改动」。
private struct ChangeSetGroups: View {
    let changeSets: [CompareChangeSet]
    let entries: [CompareEntry]
    let people: People
    let timeZone: String
    let canRestore: Bool
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let t = Copy.history.compare.groups.self
        let groups = HistoryLogic.groupBySet(changeSets, entries)
        if !groups.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                Text(t.heading).tpFont(.body, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                Card.list {
                    ForEach(Array(groups.enumerated()), id: \.element.changeSetID) { i, g in
                        row(g)
                        if i < groups.count - 1 { TPDivider() }
                    }
                }
            }
        }
    }

    private func row(_ g: HistoryLogic.EntryGroup) -> some View {
        let t = Copy.history.compare.groups.self
        let who = ChangeDescribe.actorLabel(g.by, people)
        let when = DateText.timestamp(g.createdAt, timeZone: timeZone)
        return VStack(alignment: .leading, spacing: 6) {
            FlowRow(spacing: 8, centered: true) {
                Text(who).tpFont(.label, .semibold).foregroundStyle(.tp(.ink2))
                Text(when).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
                StatusTag(text: g.by.viaAI ? t.viaAi(g.entries.count) : t.count(g.entries.count))
            }
            .accessibilityElement(children: .combine)
            .accessibilityLabel(t.label(who, when))
            if let summary = g.summary, !summary.isEmpty {
                Text(t.summary(summary)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            if canRestore {
                Button(t.restore) { Task { await bookStore.history.restoreGroup(g.changeSetID, entries: g.entries) } }
                    .buttonStyle(.tp(.secondary))
                    .disabled(bookStore.history.busy)
                    .accessibilityIdentifier("history.restoreGroup.\(g.changeSetID)")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
    }
}

/// 差异，按天，然后预订、账本、页面（网页 CompareSections，产品设计 §10.4）。
private struct CompareSections: View {
    let sections: [CompareSection]
    let changeSets: [CompareChangeSet]
    let people: People
    let timeZone: String
    let days: [DaySummary]
    let from: String
    let canRestore: Bool
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let sets = Dictionary(changeSets.map { ($0.id, $0) }) { a, _ in a }
        VStack(alignment: .leading, spacing: 16) {
            // 用网页的键（CompareSections.tsx 的 s.key、entryKey）：不拿整个值做标识，一处的前后可能是很长的正文。
            ForEach(sections, id: \.listID) { s in
                let title = HistoryLogic.sectionTitle(s, days: days)
                VStack(alignment: .leading, spacing: 4) {
                    Text(title).tpFont(.body, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                    if HistoryLogic.sectionKey(s) == "ledger" { BalanceEffects(entries: s.entries, people: people) }
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(s.entries, id: \.listID) { e in entry(e, sets: sets) }
                    }
                }
                .accessibilityElement(children: .contain)
                .accessibilityLabel(title)
            }
        }
    }

    private func entry(_ e: CompareEntry, sets: [String: CompareChangeSet]) -> some View {
        let history = bookStore.history
        let title = HistoryLogic.entryTitle(e)
        return DiffRow(kind: HistoryLogic.displayKind(e), title: title,
                       context: e.title?.isEmpty == false ? ChangeDescribe.entityWord(HistoryLogic.entity(e.entity)) : nil,
                       fields: HistoryLogic.entryFields(e).map { ChangeDescribe.fieldLine($0, people) },
                       byline: HistoryLogic.byLine(e, sets: sets, people: people, timeZone: timeZone),
                       note: HistoryLogic.reordered(e) ? Copy.history.compare.reordered : nil,
                       noteStyle: .plain,
                       onRestore: canRestore && HistoryLogic.restorable(e) ? { Task { await history.restoreOne(from: from, entry: e) } } : nil,
                       restoreLabel: Copy.history.compare.restore,
                       restoreAccessibilityLabel: Copy.history.compare.restoreLabel(title),
                       restoreDisabled: history.busy)
            .accessibilityIdentifier("history.entry.\(HistoryLogic.entryKey(e))")
    }
}

/// 账本的差异对每个人余额的影响（每一处的 `balance_effects` 加起来）。
private struct BalanceEffects: View {
    let entries: [CompareEntry]
    let people: People

    var body: some View {
        let t = Copy.history.compare.balance.self
        let effects = HistoryLogic.balanceEffects(entries)
        if !effects.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(t.heading).tpFont(.label, .semibold).foregroundStyle(.tp(.ink2))
                ForEach(effects, id: \.memberID) { e in
                    let name = people.name(e.memberID) ?? Copy.activity.who.unknown
                    let amount = MoneyFormat.format(MoneyValue(amount: abs(e.delta.amount), currency: e.delta.currency),
                                                    book: people.book)
                    Text(e.delta.amount > 0 ? t.more(name, amount) : t.less(name, amount))
                        .tpFont(.secondary, digits: true)
                        .foregroundStyle(.tp(e.delta.amount > 0 ? .accent : .payable))
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .accessibilityElement(children: .combine)
        }
    }
}
