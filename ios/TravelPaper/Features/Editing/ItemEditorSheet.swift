import SwiftUI

/// 加一项、改这一条（网页 ItemEditor，产品设计 §5.8，reference/editing/item-editor--new、--stay）：系统的面板，
/// 字段从上往下，底部一直看得到「加上」或「保存 · 删掉这一条」。改的时候下面还有「位置」：上移、下移、挪到另一天。
/// 保存成功收起面板并出现「已保存 · 撤回」；别人刚改过就在最上面显示对方的版本；没写成（包括没网）写在按钮上面，
/// 填的东西都留着。
struct ItemEditorSheet: View {
    let date: String
    /// nil：在 `date` 这一天加一项。
    let itemID: String?
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    /// 打开时看到的这一项（版本也是它的）：保存时和它比、带它的版本，期间别人改了会是冲突，不会悄悄盖掉。
    @State private var base: Item?
    @State private var values = ItemFormValues()
    @State private var errors: [ItemField: String] = [:]
    @State private var submitted = false
    @State private var ready = false
    /// 加一项的幂等键：没加上、什么都没改再点「加上」时用同一个；改了什么就换一个新的。
    @State private var addKey = APIClient.idempotencyKey()

    var body: some View {
        let edits = bookStore.edits
        let creating = itemID == nil
        SheetContainer(title: creating ? Copy.itinerary.editor.newTitle : Copy.itinerary.editor.editTitle,
                       revealTop: edits.itemConflict != nil) {
            if ready {
                if let c = edits.itemConflict {
                    ConflictNotice(by: edits.name(c.theirs.updatedByMemberId), theirs: theirsText(c),
                                   keepMineTitle: c.mineTitle,
                                   useTheirs: useTheirs,
                                   keepMine: { Task { await keepMine() } })
                        .disabled(edits.busy != nil)
                        .accessibilityIdentifier("editor.conflict")
                }
                ItemFormFields(values: $values, errors: errors, members: activeMembers)
                if let base {
                    // 配图和附件（网页 ItemEditor 的 ItemPhoto、Attachments）：用这一天里最新的这一项画。
                    let current = bookStore.itinerary.day(base.date).value?.items.first { $0.id == base.id } ?? base
                    PhotoSlot(target: .init(_type: .item, id: current.id), photoIDs: current.photoIds,
                              primaryID: current.coverPhotoId, version: current.version,
                              alt: Copy.photos.itemAlt(current.title), isPlace: current._type == .stay || current._type == .sight, managing: true,
                              onWritten: rebase)
                        .accessibilityElement(children: .contain)
                        .accessibilityLabel(Copy.photos.heading)
                    AttachmentsSection(target: .init(_type: .item, id: current.id), ids: current.attachmentIds)
                    ItemMoveControls(item: base, dates: bookStore.overview.value?.days.map(\.date) ?? [],
                                     dayItems: bookStore.itinerary.day(base.date).value?.items ?? []) { target in
                        Task { await moved(edits.move(base, to: target, env: env)) }
                    } toDay: { day in
                        Task { await moved(edits.moveToDay(base, date: day, env: env)) }
                    }
                }
            }
        } footer: {
            footer(edits: edits, creating: creating)
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(edits.busy != nil)
        .onChange(of: values) {
            addKey = APIClient.idempotencyKey()
            if submitted { errors = ItemForm.validate(values) }
        }
        .onAppear(perform: start)
    }

    private var activeMembers: [Member] { bookStore.members.filter { $0.status == .active }.sorted { $0.order < $1.order } }
    private var activeIDs: [String] { activeMembers.map(\.id) }

    private func start() {
        guard !ready else { return }
        bookStore.edits.reset()
        if let itemID {
            base = bookStore.itinerary.day(date).value?.items.first { $0.id == itemID }
            if base == nil { close(); return }
        }
        values = ItemForm.values(base, activeIDs: activeIDs)
        ready = true
    }

    private func footer(edits: ItineraryEdits, creating: Bool) -> some View {
        let t = Copy.itinerary.editor.self
        return EditorFooter(error: edits.error) {
            AdaptiveStack(spacing: 8) {
                Button { Task { await submit() } } label: {
                    HStack(spacing: 6) {
                        if edits.busy == .saving { ProgressView().tint(.tp(.white)) }
                        Text(creating ? t.add : t.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(edits.busy != nil)
                .accessibilityIdentifier("editor.submit")
                if let base, !creating {
                    Button { Task { await finish(edits.remove(base, env: env)) } } label: {
                        HStack(spacing: 6) {
                            if edits.busy == .removing { ProgressView() }
                            Text(t.delete)
                        }
                    }
                    .buttonStyle(.tp(.secondaryRemoved))
                    .disabled(edits.busy != nil)
                    .accessibilityIdentifier("editor.delete")
                }
            }
        }
    }

    /// 校验（一次说出全部问题，第一处的说明读屏念出来），通过了就加上或保存。
    private func submit() async {
        submitted = true
        errors = ItemForm.validate(values)
        guard errors.isEmpty else {
            Haptics.warning()
            if let first = [ItemField.title, .start, .end, .label, .note, .placeName, .placeURL, .participants]
                .compactMap({ errors[$0] }).first {
                UIAccessibility.post(notification: .announcement, argument: first)
            }
            return
        }
        let edits = bookStore.edits
        let fields = ItemForm.fields(values, activeIDs: activeIDs)
        if let base {
            await finish(edits.save(base, fields: fields, env: env))
        } else if await edits.add(ItemForm.createBody(values, activeIDs: activeIDs, date: date), date: date, key: addKey,
                                  env: env) != nil {
            close()
        }
    }

    private func finish(_ outcome: ItineraryEdits.Outcome) {
        if outcome == .done { close() }
    }

    /// 上移、下移之后留在面板里，接着改的是挪过之后的这一项（版本变了）；挪到别的天就收起。
    private func moved(_ outcome: ItineraryEdits.Outcome) {
        guard outcome == .done, let base else { return }
        let days = bookStore.itinerary
        if let now = days.day(base.date).value?.items.first(where: { $0.id == base.id }) {
            self.base = now
        } else {
            close()
        }
    }

    /// 我在面板里换了主图、删了配图（这一项的版本跟着变了）：接着改的是最新的这一项，填的不动。
    /// 重新读到的这一项里面板管的字段要是和打开时不一样，是别人这期间也改过：不换，保存时成为冲突由人选
    /// （换了的话，表单里还是打开时的值，会被当成我的改动发出去，悄悄盖掉别人的）。
    private func rebase() {
        guard let base, let now = bookStore.itinerary.day(base.date).value?.items.first(where: { $0.id == base.id }),
              ItemForm.sameFormFields(base, now, activeIDs: activeIDs) else { return }
        self.base = now
    }

    /// 对方的版本：「17:30 老街和码头」，再列出和我的不同的每一栏。要删、要挪的，拿打开时看到的比。
    private func theirsText(_ conflict: ItineraryEdits.ItemConflict) -> String {
        let summary = ItemForm.theirs(conflict.theirs)
        guard let base, let book = bookStore.moneyBook else { return summary }
        var mine = ItemForm.values(base, activeIDs: activeIDs)
        if case .save = conflict { mine = values }
        return ConflictText.text(summary, ItemForm.differences(conflict.theirs, mine: mine, base: base,
                                                               members: activeMembers, book: book))
    }

    /// 还是用我的：冲突出现以后又在面板里改过的也算我的（只发改了的字段，对方改的别的字段留着）。
    private func keepMine() async {
        let edits = bookStore.edits
        if case .save(let theirs, _) = edits.itemConflict, let base {
            submitted = true
            errors = ItemForm.validate(values)
            guard errors.isEmpty else { return Haptics.warning() }
            let patch = ItemForm.diff(base, ItemForm.fields(values, activeIDs: activeIDs))
            // 我的又都改回去了：没有要写的，就是对方的。
            if patch.isEmpty { return useTheirs() }
            edits.itemConflict = .save(theirs: theirs, patch: patch)
        }
        await finish(edits.useMineItem(env: env))
    }

    private func useTheirs() {
        guard let theirs = bookStore.edits.useTheirsItem() else { return }
        base = theirs
        values = ItemForm.values(theirs, activeIDs: activeIDs)
        errors = submitted ? ItemForm.validate(values) : [:]
    }

    private func close() {
        router.edit = nil
    }
}

/// 位置（网页 ItemMoveControls）：上移、下移两个按钮，「挪到另一天」选一天再「挪过去」。不用拖也能挪，读屏和键盘都能用。
struct ItemMoveControls: View {
    let item: Item
    let dates: [String]
    let dayItems: [Item]
    let move: (MoveTarget) -> Void
    let toDay: (String) -> Void
    @Environment(BookStore.self) private var bookStore
    @State private var target = ""

    var body: some View {
        let t = Copy.itinerary.move.self
        let busy = bookStore.edits.busy != nil
        let others = dates.filter { $0 != item.date }
        let up = Moves.neighbour(item, in: dayItems, .up)
        let down = Moves.neighbour(item, in: dayItems, .down)
        VStack(alignment: .leading, spacing: 6) {
            Text(t.heading).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            HStack(spacing: 8) {
                Button(t.up) { up.map(move) }
                    .buttonStyle(.tp(.secondary)).disabled(busy || up == nil)
                    .accessibilityIdentifier("editor.up")
                Button(t.down) { down.map(move) }
                    .buttonStyle(.tp(.secondary)).disabled(busy || down == nil)
                    .accessibilityIdentifier("editor.down")
            }
            if !others.isEmpty {
                AdaptiveStack(alignment: .bottom, spacing: 8) {
                    TPSelect(label: t.toDay, options: others.map { ($0, DateText.dayLabel($0)) },
                             selection: Binding(get: { target.isEmpty ? others[0] : target }, set: { target = $0 }),
                             identifier: "editor.toDay")
                    Button { toDay(target.isEmpty ? others[0] : target) } label: {
                        HStack(spacing: 6) {
                            if bookStore.edits.busy == .moving { ProgressView() }
                            Text(t.go)
                        }
                    }
                    .buttonStyle(.tp(.secondary))
                    .disabled(busy)
                    .accessibilityIdentifier("editor.moveToDay")
                }
                .padding(.top, 6)
            }
        }
    }
}
