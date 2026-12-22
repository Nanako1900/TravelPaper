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
    @State private var model: ItemEditorModel?

    var body: some View {
        let edits = bookStore.edits
        let creating = itemID == nil
        SheetContainer(title: creating ? Copy.itinerary.editor.newTitle : Copy.itinerary.editor.editTitle,
                       revealTop: edits.itemConflict != nil) {
            if let model {
                if let c = edits.itemConflict {
                    ConflictNotice(by: edits.name(c.theirs.updatedByMemberId), theirs: model.theirsText(c, members: activeMembers),
                                   keepMineTitle: c.mineTitle,
                                   useTheirs: model.useTheirs,
                                   keepMine: { Task { await finish(model.keepMine(env: env)) } })
                        .disabled(edits.busy != nil)
                        .accessibilityIdentifier("editor.conflict")
                }
                if let book = bookStore.book {
                    ItemFormFields(values: Bindable(model).values, errors: model.errors, base: model.base, book: book,
                                   members: activeMembers)
                }
                if let base = model.base { attached(to: base, model) }
            }
        } footer: {
            if let model { footer(model, edits: edits, creating: creating) }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(edits.busy != nil)
        .onAppear(perform: start)
    }

    private var activeMembers: [Member] { bookStore.members.filter { $0.status == .active }.sorted { $0.order < $1.order } }

    private func start() {
        guard model == nil else { return }
        bookStore.edits.reset()
        let item = itemID.flatMap { id in bookStore.itinerary.day(date).value?.items.first { $0.id == id } }
        if itemID != nil, item == nil { return close() }
        model = ItemEditorModel(item: item, date: date, activeIDs: activeMembers.map(\.id), book: bookStore.book,
                                edits: bookStore.edits)
    }

    /// 配图和附件（网页 ItemEditor 的 ItemPhoto、Attachments），用这一天里最新的这一项画；下面是「位置」。
    @ViewBuilder private func attached(to base: Item, _ model: ItemEditorModel) -> some View {
        let edits = bookStore.edits, current = model.latest ?? base
        PhotoSlot(target: .init(_type: .item, id: current.id), photoIDs: current.photoIds,
                  primaryID: current.coverPhotoId, version: current.version,
                  alt: Copy.photos.itemAlt(current.title), isPlace: current._type == .stay || current._type == .sight, managing: true,
                  onWritten: model.rebase)
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Copy.photos.heading)
        AttachmentsSection(target: .init(_type: .item, id: current.id), ids: current.attachmentIds)
        ItemMoveControls(item: base, dates: bookStore.overview.value?.days.map(\.date) ?? [],
                         dayItems: bookStore.itinerary.day(base.date).value?.items ?? []) { target in
            Task { if await edits.move(base, to: target, env: env) == .done, !model.moved() { close() } }
        } toDay: { day in
            Task { if await edits.moveToDay(base, date: day, env: env) == .done, !model.moved() { close() } }
        }
    }

    private func footer(_ model: ItemEditorModel, edits: ItineraryEdits, creating: Bool) -> some View {
        let t = Copy.itinerary.editor.self
        return EditorFooter(error: edits.error) {
            AdaptiveStack(spacing: 8) {
                Button { Task { await submit(model) } } label: {
                    HStack(spacing: 6) {
                        if edits.busy == .saving { ProgressView().tint(.tp(.white)) }
                        Text(creating ? t.add : t.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(edits.busy != nil)
                .accessibilityIdentifier("editor.submit")
                if let base = model.base {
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

    /// 没填对的，第一处的说明读屏念出来。
    private func submit(_ model: ItemEditorModel) async {
        await finish(model.submit(env: env))
        guard let first = ItemField.order.compactMap({ model.errors[$0] }).first else { return }
        Haptics.warning()
        UIAccessibility.post(notification: .announcement, argument: first)
    }

    private func finish(_ outcome: ItineraryEdits.Outcome) {
        if outcome == .done { close() }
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
        let chosen = target.isEmpty ? others.first ?? item.date : target
        let outside = item.stay.map { leaving($0, on: chosen) > dates.last ?? chosen } ?? false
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
                             selection: Binding(get: { chosen }, set: { target = $0 }),
                             identifier: "editor.toDay")
                    Button { toDay(chosen) } label: {
                        HStack(spacing: 6) {
                            if bookStore.edits.busy == .moving { ProgressView() }
                            Text(t.go)
                        }
                    }
                    .buttonStyle(.tp(.secondary))
                    .disabled(busy || outside)
                    .accessibilityIdentifier("editor.moveToDay")
                }
                .padding(.top, 6)
                if let stay = item.stay {
                    Text(outside ? Copy.ios.editor.dayMoveOutside(DateText.dayLabel(leaving(stay, on: chosen)))
                        : Copy.ios.editor.dayMoveStay(DateText.dayLabel(chosen), DateText.dayLabel(leaving(stay, on: chosen))))
                        .tpFont(.secondary).foregroundStyle(.tp(outside ? .payable : .ink2))
                        .accessibilityIdentifier("editor.dayMoveNote")
                }
            }
        }
    }

    /// 住宿挪到 `date` 之后的退房日：住几晚不变。
    private func leaving(_ stay: Stay, on date: String) -> String {
        DateText.addDays(date, DateText.daysBetween(stay.checkInDate, stay.checkOutDate))
    }
}
