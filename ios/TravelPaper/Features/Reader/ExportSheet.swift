import Foundation
import Observation
import SwiftUI

/// 一次导出（网页 api/share.ts 的 useExport）：下载到临时目录里它自己的文件夹，交给系统的分享面板，用完整个删掉。
@MainActor
@Observable
final class BookExporter {
    typealias Format = Operations.ExportBook.Input.Query.FormatPayload

    /// 正在导出哪一种。
    private(set) var running: Format?
    private(set) var error: APIError?
    /// 下载好、等着交给分享面板的文件。
    var file: ExportFile?
    /// 写出去的那个文件。和 `file` 分开记：面板收起时系统先把 `file` 清成 nil，再调 `onDismiss`。
    @ObservationIgnored private var written: ExportFile?
    @ObservationIgnored private var task: Task<Void, Never>?

    let bookID: String
    private let api: APIClient?

    init(bookID: String, api: APIClient?) {
        self.bookID = bookID
        self.api = api
    }

    func start(_ format: Format) {
        guard running == nil else { return }
        task = Task { await run(format) }
    }

    func run(_ format: Format) async {
        guard running == nil else { return }
        running = format
        error = nil
        defer { running = nil }
        do throws(APIError) {
            guard let api else { throw APIError.network }
            let url = try await api.download(
                "/api/v1/books/\(Maps.encode(bookID))/export", query: [URLQueryItem(name: "format", value: format.rawValue)],
                fallbackName: format == .markdown ? "travelpaper.md" : "travelpaper.zip")
            let export = ExportFile(url: url)
            // 面板已经关了：没有人要它了。
            guard !Task.isCancelled else { return export.discard() }
            cleanUp()
            // 里面有账和手记：手机锁着时读不到。
            try? FileManager.default.setAttributes([.protectionKey: FileProtectionType.complete], ofItemAtPath: url.path)
            written = export
            file = export
        } catch {
            if !Task.isCancelled { self.error = error }
        }
    }

    /// 分享面板收起：删掉临时文件。
    func cleanUp() {
        written?.discard()
        written = nil
    }

    /// 导出面板关了：还在下载的停下。
    func cancel() {
        task?.cancel()
        cleanUp()
    }
}

/// 导出（网页 pages/book/ExportSheet，产品设计 §7.6）：给人读的 Markdown，或者整本书的数据加附件。
/// 网页交给浏览器下载；App 交给系统的分享面板（存到「文件」、发给别人），分享面板收起就删掉临时文件。
struct ExportSheet: View {
    let bookID: String
    @Environment(AppEnvironment.self) private var env
    @Environment(\.dismiss) private var dismiss
    @State private var exporter: BookExporter?
    @State private var finished = false

    var body: some View {
        let t = Copy.book.export.self
        SheetContainer(title: t.title) {
            Text(t.intro).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            option(.markdown, t.markdown, t.markdownHint)
            option(.archive, t.archive, t.archiveHint)
            if let error = exporter?.error {
                Text(ErrorText.text(for: error, offline: !env.network.isOnline))
                    .tpFont(.secondary).foregroundStyle(.tp(.attention))
                    .accessibilityIdentifier("export.error")
                    .onAppear {
                        UIAccessibility.post(notification: .announcement,
                                             argument: ErrorText.text(for: error, offline: !env.network.isOnline))
                    }
            }
        }
        .presentationDetents([.height(300), .large])
        .onAppear { if exporter == nil { exporter = BookExporter(bookID: bookID, api: env.api) } }
        .onDisappear { exporter?.cancel() }
        .sheet(item: Binding(get: { exporter?.file }, set: { exporter?.file = $0 }), onDismiss: shared) { file in
            ShareSheet(items: [file.url]) { completed in
                guard completed else { return }
                finished = true
                env.toasts.show(t.done(file.url.lastPathComponent))
            }
            .ignoresSafeArea()
        }
    }

    private func option(_ format: BookExporter.Format, _ label: String, _ hint: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Button(exporter?.running == format ? Copy.book.export.working : label) { exporter?.start(format) }
                .buttonStyle(.tp(.secondary, fullWidth: true))
                .disabled(exporter?.running != nil)
                .accessibilityIdentifier("export.\(format.rawValue)")
            Text(hint).tpFont(.label).foregroundStyle(.tp(.ink3))
        }
    }

    private func shared() {
        exporter?.cleanUp()
        if finished { dismiss() }
    }
}
