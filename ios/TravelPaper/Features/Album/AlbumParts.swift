import SwiftUI

/// 筛选胶囊的一个（网页 FilterChips 的 Chip）。
struct AlbumChip: Identifiable {
    let id: String
    let label: String
    let current: Bool
    let scope: AlbumScope?
}

/// 全部 · 第1天 … · 未归类（选了景点时还有那个景点），一排可以横滑（网页 FilterChips）。
struct AlbumFilterChips: View {
    let chips: [AlbumChip]
    let pick: (AlbumScope) -> Void

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(chips) { chip in
                    FilterPill(title: chip.label, selected: chip.current) {
                        if let scope = chip.scope { pick(scope) }
                    }
                    .accessibilityIdentifier("album.chip.\(chip.id)")
                }
            }
            .padding(.horizontal, TPSpace.page)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.album.filter.label)
    }
}

/// 选择时在上面（滚动时停在顶上）：选了几张，下载、改归属、删除（网页 SelectionBar）。
struct AlbumSelectionBar: View {
    let count: Int
    let total: Int
    let canDelete: Bool
    let readOnly: Bool
    let zipping: Bool
    let onAll: () -> Void
    let onDownload: () -> Void
    let onMove: () -> Void
    let onDelete: () -> Void
    let onDone: () -> Void

    var body: some View {
        let s = Copy.album.select.self
        let none = count == 0
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(AlbumCopy.selected(count)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    .accessibilityIdentifier("album.selectedCount")
                Spacer(minLength: 8)
                Button(count == total && total > 0 ? s.none : s.all, action: onAll).buttonStyle(.tp(.link))
                    .padding(.trailing, 4)
                Button(s.done, action: onDone).buttonStyle(.tp(.link))
            }
            FlowRow(spacing: 8) {
                Button(zipping ? Copy.ios.album.zipping : s.download, action: onDownload).buttonStyle(.tp(.secondary))
                    .disabled(none || zipping)
                if !readOnly {
                    Button(s.move, action: onMove).buttonStyle(.tp(.secondary)).disabled(none)
                    Button(s.delete, action: onDelete).buttonStyle(.tp(.secondaryRemoved)).disabled(none || !canDelete)
                        .accessibilityIdentifier("album.select.delete")
                }
            }
            if !none && !canDelete && !readOnly {
                Text(s.notMine).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
        }
        .padding(.horizontal, TPSpace.page)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface))
        .overlay(alignment: .bottom) { Rectangle().fill(Color.tp(.line)).frame(height: 1) }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("album.selectionBar")
    }
}

/// 下载原图：这一天 / 这个景点 / 未归类打成一个压缩包，或者整本（网页 DownloadBlock）。
struct AlbumDownloadBlock: View {
    let scope: AlbumScope
    let zipping: String?
    let zip: (_ tag: String, _ filter: AlbumFilter) -> Void

    var body: some View {
        let d = Copy.album.download.self
        let here: (label: String, filter: AlbumFilter)? = if let itemID = scope.itemID {
            (d.place, AlbumFilter(itemID: itemID))
        } else if let date = scope.date {
            (d.day, AlbumFilter(date: date))
        } else if scope.unsorted {
            (d.unsorted, AlbumFilter(unsorted: true))
        } else {
            nil
        }
        Card {
            VStack(alignment: .leading, spacing: 8) {
                Text(d.heading).tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(d.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3)).fixedSize(horizontal: false, vertical: true)
                FlowRow(spacing: 8) {
                    if let here {
                        Button(zipping == "here" ? Copy.ios.album.zipping : here.label) { zip("here", here.filter) }
                            .buttonStyle(.tp(.secondary))
                            .disabled(zipping != nil)
                    }
                    Button(zipping == "all" ? Copy.ios.album.zipping : d.all) { zip("all", AlbumFilter()) }
                        .buttonStyle(.tp(.secondary))
                        .disabled(zipping != nil)
                        .accessibilityIdentifier("album.download.all")
                }
            }
        }
    }
}

/// 我删掉的：30 天内的，每张「恢复」（网页 DeletedSection，一个可以展开的块）。
struct AlbumDeletedSection: View {
    let photos: [AlbumPhoto]
    let restoring: String?
    let restore: (AlbumPhoto) -> Void
    @State private var open = false

    var body: some View {
        if !photos.isEmpty {
            Card {
                Button {
                    open.toggle()
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: open ? "arrowtriangle.down.fill" : "arrowtriangle.right.fill")
                            .font(.system(size: 10)).foregroundStyle(.tp(.ink))
                        Text("\(Copy.album.deleted.heading) · \(Copy.album.count(photos.count))")
                            .tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        Spacer(minLength: 0)
                    }
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(open ? .isSelected : [])
                .accessibilityIdentifier("album.deleted")
                if open {
                    Text(Copy.album.deleted.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3)).padding(.bottom, 4)
                    ForEach(photos) { p in
                        VStack(spacing: 0) {
                            TPDivider()
                            AdaptiveStack(spacing: 8) {
                                Text(p.filename).tpFont(.body).foregroundStyle(.tp(.ink)).lineLimit(1)
                                Spacer(minLength: 0)
                                Button(Copy.album.deleted.restore) { restore(p) }.buttonStyle(.tp(.link))
                                    .disabled(restoring != nil)
                            }
                            .padding(.vertical, 4)
                        }
                    }
                }
            }
        }
    }
}

/// 传照片（网页 UploadPanel）：传到哪（「换个地方」）、从相册选、拍照、只传原图的说明、上传队列，和「上次没传完」。
struct AlbumUploadPanel: View {
    let destination: String
    let uploads: [UploadItem]
    let pickFailed: Int
    let onPickFailedSeen: () -> Void
    let pending: [AlbumPhoto]
    let givingUp: String?
    let pendingError: APIError?
    let offline: Bool
    let highlight: Bool
    let onChange: () -> Void
    let onPick: (AlbumPickerRequest.Source) -> Void
    let onGiveUp: (AlbumPhoto) -> Void
    let onRetry: (UploadItem) -> Void
    let onRemove: (UploadItem) -> Void
    let onClearDone: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            AdaptiveStack(spacing: 12) {
                (Text(Copy.album.upload.to + " ").foregroundStyle(.tp(.ink3))
                    + Text(destination).fontWeight(.semibold).foregroundStyle(.tp(.ink)))
                    .tpFont(.body)
                    .accessibilityIdentifier("album.upload.destination")
                Spacer(minLength: 0)
                Button(Copy.album.upload.change, action: onChange).buttonStyle(.tp(.link))
            }
            HStack(spacing: 8) {
                Button(Copy.album.upload.fromLibrary) { onPick(.library) }.buttonStyle(.tp(.primary))
                    .accessibilityIdentifier("album.upload.library")
                Button(Copy.album.upload.camera) { onPick(.camera) }.buttonStyle(.tp(.secondary))
            }
            Text(Copy.album.upload.original).tpFont(.label).foregroundStyle(.tp(.ink3))
            if pickFailed > 0 { PickFailedNote(count: pickFailed, dismiss: onPickFailedSeen) }
            UploadQueueList(items: uploads, onRetry: onRetry, onRemove: onRemove, onClearDone: onClearDone)
            if !pending.isEmpty { pendingList }
        }
        .padding(TPSpace.card)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                .strokeBorder(Color.tp(highlight ? .accent : .line), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.album.upload.heading)
    }

    /// 我的登记还在服务端、这台手机的队列里已经没有了：「放弃」把空间还回来（网页 PendingList）。
    private var pendingList: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(Copy.album.pending.heading).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
            Text(Copy.album.pending.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                .fixedSize(horizontal: false, vertical: true)
            ForEach(Array(pending.enumerated()), id: \.element.id) { i, p in
                VStack(spacing: 0) {
                    if i > 0 { TPDivider() }
                    AdaptiveStack(spacing: 8) {
                        VStack(alignment: .leading, spacing: 0) {
                            Text(p.filename).tpFont(.body).foregroundStyle(.tp(.ink)).lineLimit(1)
                            Text(Copy.album.pending.row(AlbumLogic.formatBytes(p.size)))
                                .tpFont(.label).foregroundStyle(.tp(.ink3))
                        }
                        Spacer(minLength: 0)
                        Button { onGiveUp(p) } label: {
                            Text(Copy.album.queue.giveUp).frame(minWidth: TPSpace.target, alignment: .trailing)
                        }
                        .buttonStyle(.tp(.link))
                            .disabled(givingUp != nil)
                            .accessibilityLabel("\(Copy.album.queue.giveUp) \(p.filename)")
                    }
                    .padding(.vertical, 4)
                }
            }
            if let pendingError {
                Text(ErrorText.text(for: pendingError, offline: offline)).tpFont(.secondary).foregroundStyle(.tp(.attention))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("album.pending")
    }
}

/// 「从相册选」「拍照」打开的系统界面：照片选择器，或者（有相机时的「拍照」）相机。选好、拍好、取消都收起。
struct AlbumPickerSheet: View {
    let request: AlbumPickerRequest
    let store: AlbumStore
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        Group {
            if request.source == .camera && AlbumCamera.available {
                AlbumCamera { image, metadata in
                    dismiss()
                    if let image { store.addCamera(image, metadata: metadata, to: request.place) }
                }
            } else {
                AlbumPhotoPicker { providers in
                    dismiss()
                    let place = request.place
                    Task { await store.addPicked(providers, to: place) }
                }
            }
        }
        .ignoresSafeArea()
        .accessibilityIdentifier("album.picker")
    }
}
