import QuickLook
import SwiftUI

/// 一项的凭证。只有一张时就是那一张；有几张时上面一行「上一张 · 1 / 2 · 下一张」，不用退回去再点。
struct VouchersPage: View {
    let ids: [String]
    @State private var index = 0

    var body: some View {
        VStack(spacing: 0) {
            if ids.count > 1 {
                HStack {
                    Button(Copy.album.viewer.prev) { index -= 1 }
                        .buttonStyle(.tp(.link)).disabled(index == 0)
                    Spacer()
                    Text(Copy.album.viewer.position(index + 1, ids.count))
                        .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                        .accessibilityIdentifier("voucher.position")
                    Spacer()
                    Button(Copy.album.viewer.next) { index += 1 }
                        .buttonStyle(.tp(.link)).disabled(index == ids.count - 1)
                }
                .padding(.horizontal, TPSpace.page)
            }
            if ids.indices.contains(index) { VoucherPage(id: ids[index]).id(ids[index]) }
        }
        .background(Color.tp(.ground))
    }
}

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

    private func open() async { await Self.open(id, env: env, bookStore: bookStore) { state = $0 } }

    /// 先开手机上存着的；没有就下载，下载到的（不超过 8 MB）存起来；太大的只放在临时目录里看这一次。
    /// `show`：每变一次说一次。
    static func open(_ id: String, env: AppEnvironment, bookStore: BookStore, show: (Opened) -> Void) async {
        show(.loading)
        let vouchers = env.vouchers
        let owner = env.cache.owner
        let resource = bookStore.itinerary.attachment(id)
        // 存着的马上打开，不等网络：柜台前信号差的时候，一次请求要等很久才说连不上。
        if let file = vouchers.file(owner: owner, id: id, kind: .content), let meta = vouchers.meta(owner: owner, id: id) {
            show(.ready(file: file, attachment: meta.value, saved: meta.savedAt))
            await resource.load()
            // 问到了：已经删掉，或者我看不到了。
            if resource.value == nil { show(.failed) }
            return
        }
        await resource.load()
        guard let attachment = resource.value, let data = await env.images.data(attachment.urls.content) else {
            show(.failed)
            return
        }
        let bookID = bookStore.bookID
        if let owner, let file = await vouchers.keepContent(data, of: attachment, bookID: bookID, owner: owner) {
            // 方块的预览也补上（离线时方块不是空的）。
            let images = env.images
            await vouchers.keepOne(attachment, bookID: bookID, owner: owner) { await images.data($0) }
            show(.ready(file: file, attachment: attachment, saved: vouchers.meta(owner: owner, id: id)?.savedAt))
        } else if let file = await vouchers.viewOnce(data, of: attachment) {
            show(.ready(file: file, attachment: attachment, saved: nil))
        } else {
            show(.failed)
        }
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
