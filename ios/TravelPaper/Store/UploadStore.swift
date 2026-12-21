import Foundation

/// 上传队列存在哪（照发件箱 `OutboxStore` 的做法）：App 自己的 Application Support/Uploads，不进 iCloud 备份，
/// 文件保护到第一次解锁（锁屏时系统的后台传输还要读原件）。`index.json` 记着队列里的每一张（谁选的、哪本书、
/// 走到哪一步、登记），`files/` 下每张一个文件夹放原件的副本和我们做的预览。
///
/// 网页只记名字和大小（原件留在浏览器外），App 把原件复制一份：相册给的文件是临时的，重开 App 后要接着传。
/// 传好、跳过、不能重试的失败马上删副本；退出登录、登录过期、换了人整个删掉（`UploadQueue.clearAll` / `keepOnly`）。
@MainActor
final class UploadStore {
    let root: URL

    init(root: URL) {
        self.root = root
        let fm = FileManager.default
        try? fm.createDirectory(at: files, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var dir = root
        try? dir.setResourceValues(values)
    }

    /// App 自己的 Application Support/Uploads。界面测试用内存缓存时放到临时目录，每次启动都是空的；单元测试同样。
    static func make(inMemory: Bool) -> UploadStore {
        let fm = FileManager.default
        if inMemory { return UploadStore(root: fm.temporaryDirectory.appending(path: "uploads-\(UUID().uuidString)")) }
        let base = (try? fm.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true))
            ?? fm.temporaryDirectory
        return UploadStore(root: base.appending(path: "Uploads"))
    }

    var files: URL { root.appending(path: "files", directoryHint: .isDirectory) }
    private var indexURL: URL { root.appending(path: "index.json") }

    func load() -> [UploadItem] {
        guard let data = try? Data(contentsOf: indexURL) else { return [] }
        return (try? Self.decoder.decode([UploadItem].self, from: data)) ?? []
    }

    func save(_ items: [UploadItem]) {
        if items.isEmpty {
            try? FileManager.default.removeItem(at: indexURL)
            return
        }
        guard let data = try? Self.encoder.encode(items) else { return }
        try? data.write(to: indexURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    func url(_ path: String) -> URL { files.appending(path: path) }
    func exists(_ path: String) -> Bool { FileManager.default.fileExists(atPath: url(path).path) }

    /// 这张的预览放在哪（相对 `files`）。
    nonisolated static func previewPath(_ key: String) -> String { "\(key)/preview.jpg" }

    /// 一个新的空文件夹放选好的一张原件，返回它的相对路径（`<文件夹>/<名字>`）。
    func newFilePath(name: String) -> String { "\(newFolder())/\(name)" }

    /// 一个新的空文件夹（相对 `files`）。
    func newFolder() -> String {
        let folder = "f" + UUID().uuidString.lowercased().replacingOccurrences(of: "-", with: "")
        try? FileManager.default.createDirectory(at: files.appending(path: folder), withIntermediateDirectories: true)
        return folder
    }

    func removeFile(_ path: String) {
        guard let folder = path.split(separator: "/").first, !folder.isEmpty else { return }
        try? FileManager.default.removeItem(at: files.appending(path: String(folder)))
    }

    /// 一张的原件副本和预览。
    func removeFiles(of item: UploadItem) {
        if let file = item.file { removeFile(file) }
        try? FileManager.default.removeItem(at: files.appending(path: item.key))
    }

    func clearAll() {
        try? FileManager.default.removeItem(at: files)
        try? FileManager.default.removeItem(at: indexURL)
        try? FileManager.default.createDirectory(at: files, withIntermediateDirectories: true)
    }

    private static var encoder: JSONEncoder {
        let e = JSONEncoder()
        e.dateEncodingStrategy = .millisecondsSince1970
        return e
    }

    private static var decoder: JSONDecoder {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .millisecondsSince1970
        return d
    }
}
