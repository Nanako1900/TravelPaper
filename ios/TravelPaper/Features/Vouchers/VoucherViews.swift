import SwiftUI

/// 一组凭证的方块（网页 DetailVouchers 的列表部分和 AttachmentTile）：在读时一块骨架，读不出来时出错和重试，
/// 读到的排成三列；存在手机上的写「已存到手机」。读到之后顺手把它们存到手机上（离线能打开）。
/// 不能加凭证时（归档的书）没有凭证就什么也不画，由调用方判断。
struct VoucherGrid: View {
    let ids: [String]
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.voucherOpened) private var opened

    var body: some View {
        let entries = ids.map { bookStore.itinerary.attachment($0) }
        let loaded = entries.compactMap(\.value)
        let pending = entries.contains { $0.value == nil && $0.error == nil }
        let failed = entries.first { $0.value == nil && $0.error != nil && $0.error?.code != .notFound }
        let saved = env.vouchers.saved(owner: env.cache.owner)
        VStack(alignment: .leading, spacing: 8) {
            if pending && loaded.isEmpty {
                SkeletonBlock(width: 96, height: 96, radius: TPRadius.control)
            }
            if let failed, let error = failed.error {
                ErrorState(error: error, offline: !env.network.isOnline) {
                    Task { for r in entries where r.error != nil { await r.load() } }
                }
            }
            if !loaded.isEmpty {
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 3), spacing: 8) {
                    ForEach(loaded, id: \.id) { a in
                        Button { opened?(); router.follow(.voucher(a.id)) } label: {
                            VoucherTile(attachment: a, saved: saved.contains(a.id))
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(a.mime == .applicationPdf ? Copy.attachments.openPdf(a.filename)
                                            : Copy.attachments.open(a.filename))
                        .accessibilityValue(saved.contains(a.id) ? Copy.offlineMore.voucher.saved : "")
                        .accessibilityIdentifier("voucher.tile.\(a.filename)")
                    }
                }
            }
        }
        .task(id: ids) {
            await ItineraryStore.loadAll(entries)
            await keep(entries.filter { $0.value != nil && !$0.showsStale }.compactMap(\.value))
        }
    }

    /// 看到的凭证存到手机上（已经存好的不再下载）。只在拿到新的描述时（在线）做。
    private func keep(_ attachments: [Attachment]) async {
        guard let owner = env.cache.owner else { return }
        let images = env.images, bookID = bookStore.bookID
        for a in attachments where a.role == .voucher {
            guard await env.vouchers.keepOne(a, bookID: bookID, owner: owner, fetch: { await images.data($0) }) else { return }
        }
    }

    /// 已经读到的凭证（「看凭证」只算读到的）。
    static func loaded(_ ids: [String], in store: ItineraryStore) -> [String] {
        ids.filter { store.attachment($0).value != nil }
    }
}

/// 一张凭证的方块（网页 AttachmentTile）：图片是缩略图，PDF 是「PDF」和文件名；存在手机上的底下写「已存到手机」。
struct VoucherTile: View {
    let attachment: Attachment
    var saved = false

    var body: some View {
        Color.clear
            .aspectRatio(1, contentMode: .fit)
            .overlay {
                if attachment.mime == .applicationPdf {
                    VStack(spacing: 4) {
                        StatusTag(text: Copy.attachments.pdf, tone: .removed)
                        Text(attachment.filename).tpFont(.label).foregroundStyle(.tp(.ink2))
                            .lineLimit(2).multilineTextAlignment(.center)
                    }
                    .padding(8)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color.tp(.surface))
                } else {
                    RemoteImage(path: attachment.urls.thumb)
                }
            }
            .overlay(alignment: .bottom) {
                if saved {
                    Text(Copy.offlineMore.voucher.saved)
                        .tpFont(.nav, .medium)
                        .foregroundStyle(.tp(.done))
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .padding(.horizontal, 4)
                        .padding(.vertical, 2)
                        .frame(maxWidth: .infinity)
                        .background(Color.tp(.surface).opacity(0.9),
                                    in: RoundedRectangle(cornerRadius: TPRadius.tag, style: .continuous))
                        .padding(4)
                        .accessibilityHidden(true)
                }
            }
            .background(Color.tp(.muted))
            .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                    .strokeBorder(Color.tp(.line), lineWidth: 1)
            }
    }
}

/// 预订清单上「传凭证」「凭证 · N」（网页 VoucherSheet）：这一项预订的凭证，点开看；加凭证是第 5 段的上传。
struct BookingVoucherSheet: View {
    let booking: Booking
    let archived: Bool
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let ids = booking.attachmentIds ?? []
        SheetContainer(title: Copy.bookings.voucher.title(booking.title)) {
            if ids.isEmpty {
                Text(Copy.attachments.none).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            } else {
                VoucherGrid(ids: ids)
            }
            if !archived {
                Text(Copy.attachments.sharedHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                HStack(spacing: 8) {
                    Button(Copy.attachments.takePhoto) { add() }
                    Button(Copy.attachments.chooseFile) { add() }
                }
                .buttonStyle(.tp(.secondary))
            }
        }
        // 点开一张凭证时先收起面板，再推入查看页（`BookLink.voucher`）。
        .environment(\.voucherOpened, { dismiss() })
    }

    private func add() {
        dismiss()
        router.follow(.addBookingVoucher(booking.id))
    }
}

private struct VoucherOpenedKey: EnvironmentKey {
    static let defaultValue: (@MainActor () -> Void)? = nil
}

extension EnvironmentValues {
    /// 面板里点开凭证之前要做的事（收起面板）。
    var voucherOpened: (@MainActor () -> Void)? {
        get { self[VoucherOpenedKey.self] }
        set { self[VoucherOpenedKey.self] = newValue }
    }
}
