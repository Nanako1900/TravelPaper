import SwiftUI
import UIKit

/// 下载回来、要交给「文件」的一个文件（原图、压缩包）。面板收起后整个临时文件夹删掉。
struct ExportFile: Identifiable {
    let id = UUID()
    let url: URL

    func discard() { try? FileManager.default.removeItem(at: url.deletingLastPathComponent()) }
}

/// 系统的「存储到文件」（`UIDocumentPickerViewController(forExporting:asCopy: false)`）：人选一个文件夹，文件挪进去。
/// 设计文档 §7「批量下载：交给系统的『文件』」；网页是浏览器自己的下载。
struct FileExporter: UIViewControllerRepresentable {
    let file: ExportFile
    /// 存好了（true）还是取消了（false）。
    let done: (Bool) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    func makeUIViewController(context: Context) -> UIDocumentPickerViewController {
        // 挪过去，不复制：整本的压缩包可能有好几 GB，不在手机上占两份。
        let picker = UIDocumentPickerViewController(forExporting: [file.url], asCopy: false)
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ controller: UIDocumentPickerViewController, context: Context) {}

    final class Coordinator: NSObject, UIDocumentPickerDelegate {
        let done: (Bool) -> Void
        init(done: @escaping (Bool) -> Void) { self.done = done }

        func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) { done(true) }
        func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) { done(false) }
    }
}

extension View {
    /// 有文件要交给「文件」时打开系统的面板；收起后删掉临时文件，存好了说一句。
    func exportsFile(_ file: Binding<ExportFile?>, toasts: ToastCenter) -> some View {
        sheet(item: file) { f in
            FileExporter(file: f) { saved in
                f.discard()
                if saved { toasts.show(Copy.ios.album.exported) }
                file.wrappedValue = nil
            }
            .ignoresSafeArea()
            // 往下拖收起时系统不一定回调：面板消失时也删一次。
            .onDisappear { f.discard() }
        }
    }
}
