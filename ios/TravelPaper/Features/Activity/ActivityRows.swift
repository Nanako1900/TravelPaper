import SwiftUI

/// 动态里的一组（网页 ChangeGroup）：手动的一次保存是一行，AI 的或多处的是一张可展开的卡片。等确认的另有 `HeldGroupRow`。
struct ChangeGroupRow: View {
    let cs: ChangeSetEntry
    let context: ActivityContext

    var body: some View {
        if cs.actor.via != .mcp, cs.opCount <= 1 {
            PlainChangeRow(cs: cs, context: context)
        } else {
            GroupCardRow(cs: cs, context: context)
        }
    }
}

/// 一组怎么说：AI 自己的那句，没有就按它带的操作说。
enum ActivityText {
    static func what(_ cs: ChangeSetEntry) -> String {
        ChangeDescribe.aiSummary(viaAI: cs.actor.via == .mcp, summary: cs.summary)
            ?? ChangeDescribe.phraseOps(cs.ops, total: cs.opCount)
    }

    /// 「你的 AI（Claude） · 12/1 09:30」
    static func byWhen(_ cs: ChangeSetEntry, _ context: ActivityContext) -> String {
        ChangeDescribe.actorLabel(ChangeBy(cs.actor), context.people) + Copy.ui.diff.contextSeparator
            + DateText.timestamp(cs.createdAt, timeZone: context.timeZone)
    }

    /// 「经 AI · 2 处」「3 处」
    static func count(_ cs: ChangeSetEntry) -> String {
        cs.actor.via == .mcp ? Copy.activity.viaAi(cs.opCount) : Copy.activity.count(cs.opCount)
    }

    /// 已撤回、撤回了一部分、已丢弃；生效了的不标。
    static func status(_ cs: ChangeSetEntry) -> StatusTag? {
        switch cs.status {
        case .applied: nil
        case .held: StatusTag(text: Copy.activity.status.held, tone: .attention)
        case .reverted: StatusTag(text: Copy.activity.status.reverted)
        case .partiallyReverted: StatusTag(text: Copy.activity.status.partially_reverted)
        case .discarded: StatusTag(text: Copy.activity.status.discarded)
        case .unknownValue: StatusTag(text: Copy.ios.unknown.value)
        }
    }
}

/// 手动保存的一次：一行字（谁 · 什么时候 · 改了什么），右边「撤回」。
private struct PlainChangeRow: View {
    let cs: ChangeSetEntry
    let context: ActivityContext
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let store = bookStore.activity
        let line = ActivityText.byWhen(cs, context) + Copy.ui.diff.contextSeparator + ActivityText.what(cs)
        AdaptiveStack(spacing: 12) {
            Text(line).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                .frame(maxWidth: .infinity, alignment: .leading)
            ActivityText.status(cs)
            if !context.readOnly, ChangeDescribe.canUndo(cs.status) {
                Button(Copy.activity.undoOne) { Task { await store.revert(cs.id) } }
                    .buttonStyle(.tp(.link))
                    .padding(.horizontal, 8)
                    .disabled(store.busy.contains(cs.id))
                    .accessibilityIdentifier("activity.undo.\(cs.id)")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("activity.group.\(cs.id)")
    }
}

/// AI 的或多处的一组：谁、「经 AI · N 处」、说明，可以展开看每一处，整组撤回或勾选几处撤回。
private struct GroupCardRow: View {
    let cs: ChangeSetEntry
    let context: ActivityContext
    @Environment(BookStore.self) private var bookStore
    @State private var expanded = false
    @State private var selected: Set<String> = []

    var body: some View {
        let store = bookStore.activity
        let outcome = store.outcomes[cs.id]
        let skipped = Set(outcome?.skippedIDs ?? [])
        let complete = cs.ops.count >= cs.opCount
        let ops = complete ? cs.ops : store.details[cs.id]?.ops
        let undoable = !context.readOnly && ChangeDescribe.canUndo(cs.status)
        let busy = store.busy.contains(cs.id)
        VStack(alignment: .leading, spacing: 8) {
            GroupHeader(cs: cs, context: context)
            Text(ActivityText.what(cs)).tpFont(.body).foregroundStyle(.tp(.ink))
            if let outcome { RevertOutcomeNote(outcome: outcome, ops: ops ?? cs.ops) }
            if expanded {
                if let ops {
                    OpRows(ops: ops, people: context.people, selectable: undoable, selected: selected,
                           skipped: skipped) { toggle($0) }
                } else if let error = store.detailErrors[cs.id] {
                    ErrorState(title: Copy.activity.opsLoadFailed, error: error) {
                        Task { await store.loadDetail(cs.id) }
                    }
                } else {
                    SkeletonBlock(height: 64)
                }
            }
            FlowRow(spacing: 8, centered: true) {
                Button(expanded ? Copy.activity.collapse : Copy.activity.expand) { setExpanded(!expanded) }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityIdentifier("activity.expand.\(cs.id)")
                if undoable, !selected.isEmpty {
                    Button(Copy.activity.undoSelected(selected.count)) { revert(Array(selected)) }
                        .buttonStyle(.tp(.secondary)).disabled(busy)
                        .accessibilityIdentifier("activity.undoSelected.\(cs.id)")
                } else if undoable {
                    Button(Copy.activity.undoGroup) { revert(nil) }
                        .buttonStyle(.tp(.secondary)).disabled(busy)
                        .accessibilityIdentifier("activity.undoGroup.\(cs.id)")
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("activity.group.\(cs.id)")
    }

    private func setExpanded(_ value: Bool) {
        expanded = value
        if value, cs.ops.count < cs.opCount, bookStore.activity.details[cs.id] == nil {
            Task { await bookStore.activity.loadDetail(cs.id) }
        }
    }

    private func toggle(_ id: String) {
        if selected.contains(id) { selected.remove(id) } else { selected.insert(id) }
    }

    /// 撤回之后清掉勾选；有跳过的就展开，好看到是哪几处。
    private func revert(_ ids: [String]?) {
        Task {
            guard let result = await bookStore.activity.revert(cs.id, opIDs: ids) else { return }
            selected = []
            if !result.skippedIDs.isEmpty { setExpanded(true) }
        }
    }
}

/// 一组的第一行：谁 · 什么时候，「经 AI · N 处」，状态（换行时排到下一行）。
private struct GroupHeader: View {
    let cs: ChangeSetEntry
    let context: ActivityContext

    var body: some View {
        FlowRow(spacing: 8, lineSpacing: 6, centered: true) {
            Text(ActivityText.byWhen(cs, context)).tpFont(.label, .semibold, digits: true).foregroundStyle(.tp(.ink2))
            StatusTag(text: ActivityText.count(cs))
            ActivityText.status(cs)
        }
        .accessibilityElement(children: .combine)
    }
}

/// 一组里的每一处（网页 OpRows）：改了什么、每个字段旧 → 新；还能撤回的前面有勾选框。
struct OpRows: View {
    let ops: [ChangeOp]
    let people: People
    var selectable = false
    var selected: Set<String> = []
    var skipped: Set<String> = []
    var toggle: (String) -> Void = { _ in }

    var body: some View {
        if ops.isEmpty {
            Text(Copy.activity.noOps).tpFont(.secondary).foregroundStyle(.tp(.ink3))
        } else {
            VStack(alignment: .leading, spacing: 0) {
                ForEach(ops, id: \.id) { op in
                    let like = OpLike(op)
                    let title = ChangeDescribe.opTitle(like)
                    let fields = ChangeDescribe.visibleFields(op.fields.map(ChangedField.init))
                    DiffRow(kind: DiffKind(action: op.action), title: title,
                            context: (op.title?.isEmpty == false || op.entity == .day)
                                ? ChangeDescribe.entityWord(op.entity.rawValue) : nil,
                            fields: fields.map { ChangeDescribe.fieldLine($0, people) },
                            tags: op.reverted ? [Copy.activity.opReverted] : [],
                            note: skipped.contains(op.id) ? Copy.activity.skippedOp : nil,
                            select: selectable && !op.reverted
                                ? .init(checked: selected.contains(op.id), label: Copy.activity.selectOp(title)) {
                                    toggle(op.id)
                                } : nil)
                }
            }
        }
    }
}

/// 撤回之后：撤回了几处，跳过了哪几处（网页 Outcome）。
private struct RevertOutcomeNote: View {
    let outcome: ChangeSets.Reverted
    let ops: [ChangeOp]

    var body: some View {
        let done = outcome.revertedCount
        let skipped = outcome.skippedIDs
        let titles = skipped.compactMap { id in ops.first { $0.id == id } }.map { ChangeDescribe.opTitle(OpLike($0)) }
        let text = (done > 0 ? Copy.activity.outcome.done(done) : "")
            + (skipped.isEmpty ? "" : Copy.activity.outcome.skipped(skipped.count)
                + titles.joined(separator: Copy.activity.outcome.separator))
        AttentionNote(lines: [text])
    }
}

/// 琥珀色的说明块（rounded-control bg-attention-faint）。第一行可以加粗。
struct AttentionNote: View {
    let lines: [String]
    var boldFirst = false

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(Array(lines.enumerated()), id: \.offset) { i, line in
                Text(line).tpFont(.secondary, boldFirst && i == 0 ? .semibold : .regular)
                    .foregroundStyle(.tp(.attention))
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .accessibilityElement(children: .combine)
        .onAppear { UIAccessibility.post(notification: .announcement, argument: lines.joined(separator: "\n")) }
    }
}

/// 生效之后，跳过了几处时：生效了几处，跳过的是哪几处、为什么（网页 ConfirmOutcome）。
struct ConfirmOutcomeNote: View {
    let done: ActivityStore.Confirmed

    var body: some View {
        let titles = done.skipped.compactMap { s -> String? in
            guard let op = done.ops.first(where: { $0.id == s.opId }) else { return nil }
            let title = ChangeDescribe.opTitle(OpLike(op))
            return s.reason == .settled ? Copy.activity.held.outcome.settled(title) : title
        }
        let line = (done.applied > 0 ? Copy.activity.held.outcome.applied(done.applied) : "")
            + (done.skipped.isEmpty ? "" : done.applied > 0
                ? Copy.activity.held.outcome.skipped(done.skipped.count) : Copy.activity.held.outcome.none)
            + titles.joined(separator: Copy.activity.outcome.separator)
        AttentionNote(lines: [done.text, line], boldFirst: true)
    }
}

/// 等确认的一组（网页 HeldGroup）：本人看得到每一处旧 → 新，全部读到之后才能生效；别人只看得到在等谁。
struct HeldGroupRow: View {
    let cs: ChangeSetEntry
    let context: ActivityContext
    @Environment(BookStore.self) private var bookStore
    @State private var expanded: Bool?

    var body: some View {
        let store = bookStore.activity
        let mine = cs.actor.memberId == context.people.me
        let owner = ChangeDescribe.ownerName(cs.actor.memberId, context.people)
        let isExpanded = expanded ?? mine
        let complete = cs.ops.count >= cs.opCount
        let ops = complete ? cs.ops : (store.details[cs.id]?.ops ?? cs.ops)
        let allLoaded = ops.count >= cs.opCount
        let forbidden = store.forbidden.contains(cs.id)
        let canDecide = mine && !context.readOnly && !forbidden
        let busy = store.busy.contains(cs.id)
        let text = ActivityText.what(cs)
        VStack(alignment: .leading, spacing: 8) {
            GroupHeader(cs: cs, context: context)
            Text(text).tpFont(.body).foregroundStyle(.tp(.ink))
            if isExpanded { OpRows(ops: ops, people: context.people) }
            if !allLoaded, isExpanded || canDecide {
                VStack(alignment: .leading, spacing: 8) {
                    if let error = store.detailErrors[cs.id] {
                        ErrorState(title: Copy.activity.opsLoadFailed, error: error) {
                            Task { await store.loadDetail(cs.id) }
                        }
                    } else if store.loadingDetails.contains(cs.id) {
                        SkeletonBlock(height: 64)
                    } else {
                        Button(Copy.activity.held.loadAll(cs.opCount)) {
                            expanded = true
                            Task { await store.loadDetail(cs.id) }
                        }
                        .buttonStyle(.tp(.secondary))
                    }
                    if canDecide {
                        Text(Copy.activity.held.notAllLoaded(ops.count, cs.opCount))
                            .tpFont(.secondary).foregroundStyle(.tp(.attention))
                    }
                }
            }
            if forbidden {
                Text(Copy.activity.held.forbidden(owner)).tpFont(.secondary).foregroundStyle(.tp(.attention))
                    .onAppear {
                        UIAccessibility.post(notification: .announcement, argument: Copy.activity.held.forbidden(owner))
                    }
            }
            FlowRow(spacing: 8, centered: true) {
                Button(isExpanded ? Copy.activity.collapse : Copy.activity.expand) { expanded = !isExpanded }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityIdentifier("activity.expand.\(cs.id)")
                if canDecide {
                    Button(Copy.activity.held.confirm) { Task { await store.confirm(cs, text: text, ops: ops) } }
                        .buttonStyle(.tp(.accentOutline))
                        .disabled(busy || !allLoaded)
                        .accessibilityIdentifier("activity.confirm.\(cs.id)")
                    Button(Copy.activity.held.discard) { Task { await store.discard(cs) } }
                        .buttonStyle(.tp(.secondary))
                        .disabled(busy)
                        .accessibilityIdentifier("activity.discard.\(cs.id)")
                }
                if !mine {
                    Text(Copy.activity.held.waitingFor(owner)).tpFont(.secondary).foregroundStyle(.tp(.attention))
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("activity.held.\(cs.id)")
    }
}
