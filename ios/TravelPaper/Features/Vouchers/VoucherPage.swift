import QuickLook
import SwiftUI

/// 看一张凭证（网页 useOpenAttachment：图片全屏、PDF 新开一页）：图片和 PDF 都交给系统的 QuickLook，
/// 可以缩放、翻页、分享。打开时存到手机上（不超过 8 MB 的），以后没有网络也能打开；
/// 显示的是存在手机上的那一份时，上面写「已存到手机」，离线时再写是哪一刻存的。
struct VoucherPage: View {
    let id: String
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var state: Opened = .loading

    enum Opened: Equatable {
        case loading
        case ready(file: URL, attachment: Attachment, saved: Date?)
        case failed
    }

    var body: some View {
        VStack(spacing: 0) {
            switch state {
            case .loading:
                SkeletonPage {
                    SkeletonBlock(height: 420, radius: TPRadius.control).padding(TPSpace.page)
                }
                .frame(maxHeight: .infinity, alignment: .top)
            case .failed:
                VStack(alignment: .leading, spacing: 0) {
                    Card {
                        Text(Copy.attachments.viewer.openFailed).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                        if !env.network.isOnline {
                            Text(Copy.offlineMore.voucher.notSaved).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                                .padding(.top, 12)
                        }
                        Button(Copy.common.retry) { Task { await open() } }
                            .buttonStyle(.tp(.secondary))
                            .padding(.top, 12)
                    }
                    .accessibilityElement(children: .contain)
                    .accessibilityIdentifier("voucher.failed")
                }
                .padding(TPSpace.page)
                .frame(maxHeight: .infinity, alignment: .top)
            case .ready(let file, let attachment, let saved):
                header(attachment, saved: saved)
                QuickLookView(file: file, title: attachment.filename)
                    .accessibilityIdentifier("voucher.viewer")
            }
        }
        .background(Color.tp(.ground))
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .task(id: id) { await open() }
    }

    private var title: String {
        if case .ready(_, let attachment, _) = state { return attachment.filename }
        return Copy.itemDetail.vouchers.heading
    }

    /// 「已存到手机」；离线时再写「没连上网络 · 显示的是 … 的内容」。
    @ViewBuilder private func header(_ attachment: Attachment, saved: Date?) -> some View {
        if let saved {
            VStack(alignment: .leading, spacing: 4) {
                StatusTag(text: Copy.offlineMore.voucher.saved, tone: .done)
                    .accessibilityIdentifier("voucher.saved")
                if !env.network.isOnline {
                    FreshnessNote(savedAt: saved, refreshing: false, now: env.clock.now())
                }
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    /// 先找手机上存着的；没有就下载，下载到的（不超过 8 MB）存起来；太大的只放在临时目录里看这一次。
    private func open() async {
        state = .loading
        let vouchers = env.vouchers
        let owner = env.cache.owner
        let resource = bookStore.itinerary.attachment(id)
        await resource.load()
        guard let attachment = resource.value else { state = .failed; return }
        if let file = vouchers.file(owner: owner, id: id, kind: .content) {
            state = .ready(file: file, attachment: attachment, saved: vouchers.meta(owner: owner, id: id)?.savedAt)
            return
        }
        guard let data = await env.images.data(attachment.urls.content) else { state = .failed; return }
        let bookID = bookStore.bookID
        if let owner, let file = await vouchers.keepContent(data, of: attachment, bookID: bookID, owner: owner) {
            // 方块的预览也补上（离线时方块不是空的）。
            let images = env.images
            await vouchers.keepOne(attachment, bookID: bookID, owner: owner) { await images.data($0) }
            state = .ready(file: file, attachment: attachment, saved: vouchers.meta(owner: owner, id: id)?.savedAt)
        } else if let file = await Self.temporary(data, attachment: attachment) {
            state = .ready(file: file, attachment: attachment, saved: nil)
        } else {
            state = .failed
        }
    }

    /// 不存的（太大、不是凭证）放进临时目录给查看器读，系统会清掉。
    private static func temporary(_ data: Data, attachment: Attachment) async -> URL? {
        let dir = FileManager.default.temporaryDirectory.appending(path: "voucher-view", directoryHint: .isDirectory)
        let name = (attachment.id.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "file")
            + "." + Vouchers.fileExtension(attachment.mime)
        let url = dir.appending(path: name)
        return await Task.detached(priority: .userInitiated) { () -> URL? in
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            return (try? data.write(to: url, options: .atomic)) == nil ? nil : url
        }.value
    }
}

/// 系统的 QuickLook 查看器（图片缩放、PDF 翻页和分享），放在页面里。
private struct QuickLookView: UIViewControllerRepresentable {
    let file: URL
    let title: String

    func makeCoordinator() -> Source { Source(item: Item(url: file, title: title)) }

    func makeUIViewController(context: Context) -> QLPreviewController {
        let controller = QLPreviewController()
        controller.dataSource = context.coordinator
        return controller
    }

    func updateUIViewController(_ controller: QLPreviewController, context: Context) {
        guard context.coordinator.item.previewItemURL != file else { return }
        context.coordinator.item = Item(url: file, title: title)
        controller.reloadData()
    }

    final class Item: NSObject, QLPreviewItem {
        let previewItemURL: URL?
        let previewItemTitle: String?

        init(url: URL, title: String) {
            previewItemURL = url
            previewItemTitle = title
        }
    }

    final class Source: NSObject, QLPreviewControllerDataSource {
        var item: Item

        init(item: Item) { self.item = item }

        func numberOfPreviewItems(in controller: QLPreviewController) -> Int { 1 }

        func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> any QLPreviewItem { item }
    }
}
