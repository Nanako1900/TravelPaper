import SwiftUI

/// 面板里要做什么：上传前选「传到哪里」，或者把几张照片改归属。
enum AlbumSheet: Identifiable {
    case destination(AlbumPlace)
    case move([AlbumPhoto])
    /// 把一张放进阅读页（在大图上面打开）。
    case reader(AlbumPhoto)

    var id: String {
        switch self {
        case .destination: "destination"
        case .move(let photos): "move|" + photos.map(\.id).joined(separator: ",")
        case .reader(let photo): "reader|\(photo.id)"
        }
    }
}

/// 传到哪里 / 把 N 张移到：先选一天，再（可以）选这一天的一个景点（网页 DestinationSheet）。
/// 单选的胶囊（左边一个圆点）；景点来自那一天的日程（`BookStore.itinerary.day`，存在手机上）。
struct DestinationSheet: View {
    enum Mode { case upload, move }

    let mode: Mode
    let title: String
    let names: AlbumNames
    let busy: Bool
    let pick: (AlbumPlace) -> Void
    @State private var value: AlbumPlace
    @Environment(BookStore.self) private var bookStore

    init(mode: Mode, title: String, initial: AlbumPlace, names: AlbumNames, busy: Bool,
         pick: @escaping (AlbumPlace) -> Void) {
        self.mode = mode
        self.title = title
        self.names = names
        self.busy = busy
        self.pick = pick
        _value = State(initialValue: initial)
    }

    var body: some View {
        SheetContainer(title: title) {
            group(Copy.album.dest.pickDay) {
                if mode == .upload {
                    chip(Copy.album.dest.auto, value == .auto) { value = .auto }
                } else {
                    chip(Copy.album.dest.unsorted, value == .unsorted) { value = .unsorted }
                }
                ForEach(names.dayChoices, id: \.date) { d in
                    chip(d.label, value.date == d.date) { value = .day(d.date) }
                }
            }
            if let date = value.date { places(date) }
        } footer: {
            VStack(spacing: 0) {
                TPDivider()
                Button(mode == .move ? Copy.album.dest.move : Copy.album.dest.confirm) {
                    pick(value)
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .padding(.horizontal, TPSpace.page)
                .padding(.vertical, 12)
                .accessibilityIdentifier("album.dest.submit")
            }
            .background(Color.tp(.surface))
        }
        .presentationDetents([.medium, .large])
    }

    @ViewBuilder private func places(_ date: String) -> some View {
        let day = bookStore.itinerary.day(date)
        group(Copy.album.dest.pickPlace) {
            chip(Copy.album.dest.dayOnly, value == .day(date)) { value = .day(date) }
            ForEach(day.value?.items ?? []) { item in
                chip(item.title, value == .item(date: date, itemID: item.id)) {
                    value = .item(date: date, itemID: item.id)
                }
            }
        }
        .task(id: date) { await day.load() }
        if day.value == nil && day.error == nil {
            Text(Copy.album.dest.loadingPlaces).tpFont(.secondary).foregroundStyle(.tp(.ink3))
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
