import SwiftUI
import UIKit

/// 导出 CSV（网页 ExportCsvLink，产品设计 §6.7）：从服务端取 `GET /expenses.csv`（共同账和我自己的个人花费），
/// 用书名做文件名，交给系统的分享面板（存到「文件」、发给别人）。文件只放在临时目录里，分享面板收起就删掉。
struct ExportCSVButton: View {
    let book: Book
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var busy = false
    @State private var file: CSVFile?
    /// 写出去的那个文件。和 `file` 分开记：面板收起时系统先把 `file` 清成 nil，再调 `onDismiss`。
    @State private var written: URL?

    struct CSVFile: Identifiable {
        let url: URL
        var id: URL { url }
    }

    var body: some View {
        let t = Copy.ledger.list.self
        Button(busy ? t.csvBusy : t.csv) { Task { await export() } }
            .tpFont(.secondary, .semibold)
            .foregroundStyle(.tp(.accent))
            .frame(minHeight: TPSpace.target)
            .disabled(busy)
            .accessibilityIdentifier("ledger.csv")
            .sheet(item: $file, onDismiss: cleanUp) { file in
                ShareSheet(items: [file.url]) { completed in
                    if completed { env.toasts.show(t.csvDone) }
                }
                .ignoresSafeArea()
            }
    }

    private func export() async {
        guard !busy else { return }
        busy = true
        defer { busy = false }
        do {
            let data = try await bookStore.ledger.exportCSV()
            let dir = FileManager.default.temporaryDirectory.appending(path: "csv-\(UUID().uuidString)")
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let url = dir.appending(path: Self.fileName(book.title))
            try data.write(to: url, options: [.atomic, .completeFileProtection])
            cleanUp()
            written = url
            file = CSVFile(url: url)
        } catch let error as APIError {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        } catch {
            env.toasts.show(ErrorText.text(for: error))
        }
    }

    private func cleanUp() {
        Self.remove(written)
        written = nil
    }

    /// 删掉导出时建的那个临时文件夹（账里有个人花费，不留在手机上）。
    nonisolated static func remove(_ url: URL?) {
        guard let url else { return }
        try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
    }

    /// 文件名里去掉文件系统不认的字符（网页 ExportCsvLink 的 fileName）。
    nonisolated static func fileName(_ title: String) -> String {
        let bad = CharacterSet(charactersIn: "\\/:*?\"<>|")
        let cleaned = title.unicodeScalars.split { bad.contains($0) }.map { String(String.UnicodeScalarView($0)) }
            .joined(separator: " ").trimmingCharacters(in: .whitespaces)
        return Copy.ledger.list.csvFile(cleaned.isEmpty ? Copy.nav.book : cleaned)
    }
}

/// 系统的分享面板。
struct ShareSheet: UIViewControllerRepresentable {
    let items: [Any]
    var completion: ((Bool) -> Void)?

    func makeUIViewController(context: Context) -> UIActivityViewController {
        let controller = UIActivityViewController(activityItems: items, applicationActivities: nil)
        controller.completionWithItemsHandler = { _, completed, _, _ in completion?(completed) }
        return controller
    }

    func updateUIViewController(_ controller: UIActivityViewController, context: Context) {}
}
