import SwiftUI

/// 「放进阅读页」：在大图上面打开。选哪一天、（可以）哪一项，默认是照片自己归到的那里；点「放进阅读页」先确认，
/// 写明谁拍的、外面的人看不看得到、会换下什么、删了原图会怎样（`ReaderPhoto.notes`），再放。
struct ReaderPhotoSheet: View {
    let names: AlbumNames
    let done: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var model: ReaderPhotoModel
    @State private var asking = false

    init(_ photo: AlbumPhoto, book: BookStore, names: AlbumNames, done: @escaping () -> Void) {
        self.names = names
        self.done = done
        _model = State(initialValue: ReaderPhotoModel(photo, book: book))
    }

    var body: some View {
        let t = Copy.ios.readerPhoto.self
        SheetContainer(title: t.action) {
            who
            group(Copy.album.dest.pickDay) {
                ForEach(names.dayChoices, id: \.date) { d in
                    chip(d.label, model.place?.date == d.date) { model.pick(.day(d.date)) }
                        .accessibilityIdentifier("readerPhoto.day.\(d.date)")
                }
            }
            if let day = model.day {
                places(day)
            } else {
                Text(t.pickFirst).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
        } footer: {
            EditorFooter(error: model.error ?? model.problem) {
                Button { asking = true } label: {
                    HStack(spacing: 6) {
                        if model.busy { ProgressView().tint(.tp(.white)) }
                        Text(t.action)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(!model.ready)
                .accessibilityIdentifier("readerPhoto.submit")
            }
        }
        .alert(t.confirmTitle(placeName), isPresented: $asking) {
            Button(t.confirm) { Task { if await model.confirm(env: env) { done() } } }
            Button(Copy.common.cancel, role: .cancel) {}
        } message: {
            Text(notes.joined(separator: "\n"))
        }
        // 一打开就看得到默认选中的是哪一项，不停在半屏。
        .presentationDetents([.large])
        .interactiveDismissDisabled(model.busy)
        .task(id: model.place?.date) { await model.load() }
        .onAppear { if let turn { model.isOpen = { turn.isOpen } } }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("readerPhoto.sheet")
    }

    private var name: String {
        let id = model.photo.uploadedByMemberId
        return id == bookStore.book?.me ? Copy.common.you : names.member(id)
    }

    /// 只写那一项或那一天的名字：字最大时标题长了，会把「外面的人看不看得到」挤到要滚才看得见的地方。
    private var placeName: String {
        switch model.place {
        case .item(_, let id): names.place(id) ?? ""
        case .day(let date): names.day(date)
        case .auto, .unsorted, nil: ""
        }
    }

    private var notes: [String] {
        guard let spot = model.spot else { return [] }
        return ReaderPhoto.notes(by: name, spot: spot, share: bookStore.share.settings.value, now: env.clock.now())
    }

    /// 是哪一张：小图、谁拍的、什么时候。
    private var who: some View {
        HStack(spacing: 12) {
            Color.clear.frame(width: 56, height: 56)
                .overlay { if model.photo.preview == .ready { RemoteImage(path: bookStore.album.path(model.photo, "thumb")) } }
                .background(Color.tp(.muted))
                .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(Copy.album.viewer.by(name)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                Text(names.taken(model.photo)).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("readerPhoto.who")
    }

    @ViewBuilder private func places(_ day: Resource<DayDetail>) -> some View {
        let t = Copy.ios.readerPhoto.self
        if let date = model.place?.date {
            if day.value != nil {
                group(t.pickPlace) {
                    chip(t.onTheDay, model.place == .day(date)) { model.pick(.day(date)) }
                        .accessibilityIdentifier("readerPhoto.onTheDay")
                    ForEach(model.items) { item in
                        let place = AlbumPlace.item(date: date, itemID: item.id)
                        chip(item.title, model.place == place) { model.pick(place) }
                            .accessibilityIdentifier("readerPhoto.item.\(item.title)")
                    }
                }
                ForEach(model.itemsWithOptions) { item in
                    Text(t.hasOptions(item.title)).tpFont(.label).foregroundStyle(.tp(.ink3))
                        .fixedSize(horizontal: false, vertical: true)
                }
            } else if let error = day.error {
                ErrorState(error: error, offline: !env.network.isOnline) { Task { await day.load() } }
            } else {
                Text(Copy.album.dest.loadingPlaces).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
        }
    }

    private func group<C: View>(_ legend: String, @ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(legend).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityAddTraits(.isHeader)
            FlowRow(spacing: 8) { content() }
        }
    }

    private func chip(_ title: String, _ selected: Bool, _ action: @escaping () -> Void) -> some View {
        ChoiceChip(title: title, selected: selected, weight: .regular, radio: true, action: action)
    }
}

extension View {
    /// 删图册里的照片之前问一句：能恢复多久；放进阅读页的那张是单独的一份，会留着（B-5）。
    /// 图册不记哪几张放进去过（契约里新的配图不带图册的引用），所以每次都说。
    func confirmsAlbumDeletion(_ photos: Binding<[AlbumPhoto]?>, delete: @escaping ([AlbumPhoto]) -> Void) -> some View {
        let t = Copy.ios.album.self, count = photos.wrappedValue?.count ?? 0
        return alert(count > 1 ? t.deleteTitleMany(count) : t.deleteTitle,
                     isPresented: Binding(get: { photos.wrappedValue != nil }, set: { if !$0 { photos.wrappedValue = nil } }),
                     presenting: photos.wrappedValue) { chosen in
            Button(Copy.album.viewer.delete, role: .destructive) { delete(chosen) }
            Button(Copy.common.cancel, role: .cancel) {}
        } message: { _ in
            Text(t.deleteBody)
        }
    }
}
