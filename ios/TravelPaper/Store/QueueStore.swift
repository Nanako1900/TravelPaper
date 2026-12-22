import CryptoKit
import Foundation

/// 「还没传完的」存在手机上的那一份（图册 `UploadStore` 和附件 `AttachmentStore` 共用）：一个文件夹里 `index.json` 记着
/// 队列里的每一条，`files/` 下每个原件一个文件夹。不进 iCloud 备份，文件保护到第一次解锁（之后锁着屏也读得到）。
///
/// 读不出来不等于空（iOS 03 第 3 条）：
/// - 没有 `index.json`：空的。
/// - 有，但读不出来（手机重启后还没解锁、读盘出错）：`unreadable`。这时不写、不清理、不删，`load()` 可以再叫。
/// - 读得出来，但有的条目认不得（或者整个不是一份清单）：认得的照用，认不得的原样另存成 `broken-*.json` 再从清单里拿掉；
///   另存不成就当作读不出来。它们的原件不清理（见 `sweep`）。
@MainActor
class QueueStore<Entry: Codable> {
    let root: URL
    /// 清单在，但这会儿读不出来。
    private(set) var unreadable = false
    /// 上一次没写成的原因。
    private(set) var writeError: (any Error)?
    /// 写一个文件（测试换成「满了」）。
    var write: @Sendable (Data, URL) throws -> Void = { data, url in
        try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    init(root: URL) {
        self.root = root
        try? FileManager.default.createDirectory(at: files, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var dir = root
        try? dir.setResourceValues(values)
    }

    /// App 自己的 Application Support/<name>。界面测试用内存缓存时放到临时目录，每次启动都是空的；单元测试同样。
    static func directory(_ name: String, inMemory: Bool) -> URL {
        let fm = FileManager.default
        if inMemory { return fm.temporaryDirectory.appending(path: "\(name.lowercased())-\(UUID().uuidString)") }
        let base = (try? fm.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true))
            ?? fm.temporaryDirectory
        return base.appending(path: name)
    }

    var files: URL { root.appending(path: "files", directoryHint: .isDirectory) }
    private var indexURL: URL { root.appending(path: "index.json") }

    // MARK: - 清单

    /// 读清单；nil：在，但读不出来（`unreadable`），过一会儿再叫。
    func load() -> [Entry]? {
        unreadable = false
        let data: Data
        do {
            data = try Data(contentsOf: indexURL)
        } catch CocoaError.fileReadNoSuchFile, CocoaError.fileNoSuchFile {
            return []
        } catch {
            unreadable = true
            return nil
        }
        guard let list = try? Self.decoder.decode([Lossy].self, from: data) else {
            // 整个不是一份清单。
            guard setAside(data) else { return nil }
            try? FileManager.default.removeItem(at: indexURL)
            return []
        }
        let good = list.compactMap(\.entry)
        if good.count < list.count {
            let raw = (try? JSONSerialization.jsonObject(with: data)) as? [Any] ?? []
            let bad = zip(list, raw).filter { $0.0.entry == nil }.map(\.1)
            guard let kept = try? JSONSerialization.data(withJSONObject: bad, options: [.sortedKeys]), setAside(kept) else {
                unreadable = true
                return nil
            }
            save(good)
        }
        return good
    }

    /// 写清单，写到磁盘上才是 true。读不出来的时候不写（会盖掉还在里面的）。
    @discardableResult
    func save(_ items: [Entry]) -> Bool {
        guard !unreadable else {
            writeError = nil
            return false
        }
        do {
            if items.isEmpty {
                if FileManager.default.fileExists(atPath: indexURL.path) { try FileManager.default.removeItem(at: indexURL) }
            } else {
                try write(try Self.encoder.encode(items), indexURL)
            }
            writeError = nil
            return true
        } catch {
            writeError = error
            return false
        }
    }

    /// 认不得的另存留底。名字用内容的摘要：同一份再存一次还是同一个文件。
    private func setAside(_ data: Data) -> Bool {
        let digest = SHA256.hash(data: data).prefix(8).map { String(format: "%02x", $0) }.joined()
        do {
            try write(data, root.appending(path: "broken-\(digest).json"))
            return true
        } catch {
            unreadable = true
            return false
        }
    }

    /// 另存留底的文件。
    var broken: [URL] {
        ((try? FileManager.default.contentsOfDirectory(at: root, includingPropertiesForKeys: [.contentModificationDateKey])) ?? [])
            .filter { $0.lastPathComponent.hasPrefix("broken-") }
    }

    /// 清单里的一条，认不得时是 nil（不让一条坏的带走全部）。
    private struct Lossy: Decodable {
        let entry: Entry?
        init(from decoder: any Decoder) throws { entry = try? Entry(from: decoder) }
    }

    // MARK: - 原件

    func url(_ path: String) -> URL { files.appending(path: path) }
    func exists(_ path: String) -> Bool { FileManager.default.fileExists(atPath: url(path).path) }

    /// 一个新的空文件夹放选好的一张原件，返回它的相对路径（`<文件夹>/<名字>`）。
    func newFilePath(name: String) -> String { "\(newFolder())/\(name)" }

    /// 一个新的空文件夹（相对 `files`）。
    func newFolder() -> String {
        let folder = "f" + UUID().uuidString.lowercased().replacingOccurrences(of: "-", with: "")
        try? FileManager.default.createDirectory(at: files.appending(path: folder), withIntermediateDirectories: true)
        return folder
    }

    func removeFile(_ path: String) {
        guard let folder = Self.folder(path), !folder.isEmpty else { return }
        try? FileManager.default.removeItem(at: files.appending(path: folder))
    }

    /// 一个相对路径的第一层文件夹（`<文件夹>/<名字>` 的 `<文件夹>`）。
    nonisolated static func folder(_ path: String) -> String? {
        path.split(separator: "/").first.map(String.init)
    }

    /// 删掉 `files/` 下不在 `keeping` 里、`before` 之前就没再动过的文件夹（选好、复制进来，还没加进队列 App 就被收回了的
    /// 副本）。新的不删：可能正在复制、马上就要加进队列。清单读不出来时什么也不删；有另存留底的条目时，
    /// 那之前的也不删（可能是它们的原件）。
    func sweep(keeping: Set<String>, before: Date) {
        guard !unreadable else { return }
        let fm = FileManager.default
        let lastBroken = broken.map { Self.modified($0) ?? .distantFuture }.max()
        guard let names = try? fm.contentsOfDirectory(atPath: files.path) else { return }
        for name in names where !keeping.contains(name) {
            let url = files.appending(path: name)
            guard let changed = Self.modified(url), changed < before else { continue }
            if let lastBroken, changed <= lastBroken { continue }
            try? fm.removeItem(at: url)
        }
    }

    private static func modified(_ url: URL) -> Date? {
        (try? url.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate
    }

    /// 全部清空（界面测试 `TP_RESET=1`）。
    func clearAll() {
        let fm = FileManager.default
        for url in [files, indexURL] + broken { try? fm.removeItem(at: url) }
        try? fm.createDirectory(at: files, withIntermediateDirectories: true)
        unreadable = false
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

enum DiskSpace {
    /// 是不是手机空间不够。
    static func isFull(_ error: (any Error)?) -> Bool {
        guard let error else { return false }
        let e = error as NSError
        if e.domain == NSCocoaErrorDomain, e.code == CocoaError.fileWriteOutOfSpace.rawValue { return true }
        if e.domain == NSPOSIXErrorDomain, e.code == Int(ENOSPC) || e.code == Int(EDQUOT) { return true }
        return isFull(e.userInfo[NSUnderlyingErrorKey] as? any Error)
    }
}
