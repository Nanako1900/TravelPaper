import SwiftUI

/// 一笔账、一项预订、一项日程上的文件（网页 features/attachments/Attachments，产品设计 §8.4）：方块、加（拍一张、
/// 选文件）、点开看、删掉（可撤回）。没有列出附件的接口：按这一样东西的 `attachment_ids` 一个一个读，刚传好的马上显示，
/// 读到 404（删掉了、撤回了）的不显示。归档的书只能看。
struct AttachmentsSection: View {
    let target: AttachmentTarget
    /// 这一样东西的 `attachment_ids`（上次读到的）。
    let ids: [String]
    var readOnly = false
    /// 只算我自己的账：小票只有我能看到。
    var personal = false
    @Environment(\.dynamicTypeSize) private var typeSize
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var uploads: AttachmentUploads?
    @State private var removal: AttachmentRemoval?
    @State private var viewing: ViewedAttachment?

    var body: some View {
        let t = Copy.attachments.self
        let all = Self.unique(ids + (uploads?.uploaded ?? []))
        let entries = all.map { bookStore.itinerary.attachment($0) }
        let loaded = entries.compactMap(\.value)
        let pending = loaded.isEmpty && entries.contains { $0.value == nil && $0.error == nil }
        let failed = entries.first { $0.value == nil && $0.error != nil && $0.error?.code != .notFound }
        let locked = readOnly || bookStore.archived
        VStack(alignment: .leading, spacing: 8) {
            Text(target._type == .expense ? t.headingReceipt : t.heading)
                .tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                .accessibilityAddTraits(.isHeader)
            if pending { SkeletonBlock(width: 80, height: 80, radius: TPRadius.control) }
            if let failed, let error = failed.error {
                ErrorState(title: t.loadFailed, error: error, offline: !env.network.isOnline) {
                    Task { for r in entries where r.error != nil { await r.load() } }
                }
            }
            if !pending && failed == nil && loaded.isEmpty {
                Text(t.none).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
            if !loaded.isEmpty { grid(loaded, locked: locked) }
            if let removal, let theirs = removal.conflict {
                ConflictNotice(by: BookingsLogic.memberName(theirs.updatedByMemberId, me: bookStore.book?.me ?? "",
                                                            members: bookStore.members),
                               theirs: theirs.filename, keepMineTitle: t.remove,
                               useTheirs: { removal.reset() },
                               keepMine: { Task { await removal.remove(theirs) } })
                    .disabled(removal.busy)
            }
            if let error = removal?.error {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
            }
            if !locked, let uploads {
                FilePickers(identifier: "attachments") { uploads.add($0) }
                Text(personal ? t.privateHint : t.sharedHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                UploadList(uploads: uploads)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("attachments.\(target._type.rawValue)")
        .task(id: all) { await ItineraryStore.loadAll(entries) }
        .onAppear(perform: start)
        .sheet(item: $viewing) { v in
            AttachmentViewerSheet(id: v.id).environment(bookStore)
        }
    }

    private func grid(_ items: [Attachment], locked: Bool) -> some View {
        let t = Copy.attachments.self
        let saved = env.vouchers.saved(owner: env.cache.owner)
        return LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8, alignment: .top), count: VoucherTile.columns(typeSize)),
                         alignment: .leading, spacing: 8) {
            ForEach(items, id: \.id) { a in
                VStack(spacing: 4) {
                    Button { viewing = ViewedAttachment(id: a.id) } label: { VoucherTile(attachment: a, saved: saved.contains(a.id)) }
                        .buttonStyle(.plain)
                        .accessibilityLabel(a.mime == .applicationPdf ? t.openPdf(a.filename) : t.open(a.filename))
                        .accessibilityValue(saved.contains(a.id) ? Copy.offlineMore.voucher.saved : "")
                        .accessibilityIdentifier("voucher.tile.\(a.filename)")
                    if !locked {
                        Button(t.remove) { Task { await removal?.remove(a) } }
                            .buttonStyle(.tp(.removedLink))
                            .frame(maxWidth: .infinity)
                            .disabled(removal?.busy == true)
                            .accessibilityLabel(t.removeNamed(a.filename))
                    }
                }
            }
        }
    }

    static func unique(_ ids: [String]) -> [String] {
        var seen = Set<String>()
        return ids.filter { seen.insert($0).inserted }
    }

    private func start() {
        guard uploads == nil else { return }
        let book = bookStore, ids = ids
        let u = AttachmentUploads(bookID: book.bookID, target: target, env: env)
        // 写完：书里跟着变的重新读，这里列着的每一个也重新读（删掉的读到 404 就不显示，撤回的又回来）。
        let reloadMine: @MainActor () async -> Void = { [weak u] in
            await book.refreshAfterAttachments()
            await ItineraryStore.loadAll(Self.unique(ids + (u?.uploaded ?? [])).map { book.itinerary.attachment($0) })
        }
        u.onUploaded = { book.itinerary.attachment($0.id).set($0) }
        u.refresh = reloadMine
        uploads = u
        let r = AttachmentRemoval(bookID: book.bookID, env: env)
        r.putTheirs = { book.itinerary.attachment($0.id).set($0) }
        r.refresh = reloadMine
        removal = r
    }
}

struct ViewedAttachment: Identifiable, Hashable {
    let id: String
}

/// 从面板里点开一个附件：系统的 QuickLook（图片缩放、PDF 翻页），在一个新的面板里，看完回到原来的面板
/// （网页的 AttachmentViewer 叠在面板上面）。
struct AttachmentViewerSheet: View {
    let id: String
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            VoucherPage(id: id)
                .toolbar {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button { dismiss() } label: {
                            Image(systemName: "xmark").font(.system(size: 15, weight: .semibold)).foregroundStyle(.tp(.ink2))
                                .frame(width: 44, height: 44).contentShape(Rectangle())
                        }
                        .accessibilityLabel(Copy.ui.sheetClose)
                    }
                }
        }
    }
}

/// 在路上的文件（网页 UploadList）：有几张没取出来，和每一份的名字、存没存到手机上、正在传、没传上的原因和「重试」「不传了」。
struct UploadList: View {
    let uploads: AttachmentUploads

    var body: some View {
        if !uploads.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                if uploads.pickFailed > 0 {
                    PickFailedNote(count: uploads.pickFailed) { uploads.clearPickFailed() }
                }
                UploadRows(uploads: uploads, entries: uploads.entries)
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Copy.attachments.upload.heading)
            .accessibilityIdentifier("uploads")
        }
    }
}

/// 选的里有几张没取出来：不能悄悄少几张。
struct PickFailedNote: View {
    let count: Int
    let dismiss: () -> Void

    var body: some View {
        AdaptiveStack(spacing: 8) {
            Text(Copy.ios.uploads.pickFailed(count)).tpFont(.secondary).foregroundStyle(.tp(.payable))
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
            Button(Copy.ios.uploads.seen, action: dismiss).buttonStyle(.tp(.link))
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("uploads.pickFailed")
    }
}

struct UploadRows: View {
    let uploads: AttachmentUploads
    let entries: [AttachmentUploads.Entry]

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(entries) { e in
                row(e)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                            .strokeBorder(Color.tp(.line), lineWidth: 1)
                    }
                    .accessibilityElement(children: .contain)
            }
        }
    }

    private func row(_ e: AttachmentUploads.Entry) -> some View {
        let t = Copy.attachments.upload.self
        return VStack(alignment: .leading, spacing: 6) {
            Text(e.file.name).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink))
                .lineLimit(1).truncationMode(.middle)
            if e.status == .uploading {
                ProgressView().progressViewStyle(.linear).tint(.tp(.accent)).accessibilityLabel(t.progress(e.file.name))
            }
            if let error = e.error {
                Text(e.status == .failed ? "\(t.failed) · \(error)" : error)
                    .tpFont(.secondary).foregroundStyle(.tp(.payable))
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let note = e.note {
                Text(note).tpFont(e.unsaved ? .secondary : .label).foregroundStyle(.tp(e.unsaved ? .payable : .ink3))
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("uploads.note")
            }
            if e.canDismiss {
                AdaptiveStack(spacing: 8) {
                    if e.canRetry {
                        Button(e.status == .check ? Copy.ios.uploads.sendAgain : t.retry) { uploads.retry(e.id) }
                            .buttonStyle(.tp(.secondary))
                    }
                    if e.canMoveToInbox {
                        Button(Copy.ios.uploads.toInbox) { uploads.moveToInbox(e.id) }.buttonStyle(.tp(.secondary))
                    }
                    Button(t.dismiss) { uploads.dismiss(e.id) }
                        .buttonStyle(.tp(.link))
                        .accessibilityLabel(t.dismissNamed(e.file.name))
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
