import Foundation
import Observation

/// 存在手机上的凭证（设计文档 §6「凭证存到手机」，对照网页 features/vouchers）：在柜台前没有信号也能打开。
///
/// - 只存凭证（`role: voucher`），不存待整理、小票、配图；
/// - 预览图都存；文件本身（整张图或 PDF）不超过 `maxFileBytes`、并且全部加起来不超过 `maxTotalBytes` 时才存，
///   放不下时最久没打开的书先让位，正在看的这本不让；
/// - 属于存它的那个人：换了人（或者退出、登录过期）整个清掉，书打不开了清掉那本书的；
/// - 一张凭证不在这本书的任何预订或日程项上了，就删掉。
///
/// 文件放在 App 自己的 Application Support/Vouchers 里，不进 iCloud 备份；旁边一份索引（谁的、哪本书、多大、
/// 什么时候存的、服务端怎么描述它），离线时凭证的方块和查看都靠它。凭据不进地址也不进日志：文件按附件的
/// 标识存，下载时凭据在请求头里（`ImageLoader`）。
@MainActor
@Observable
final class Vouchers {
    static let maxFileBytes = 8 * 1024 * 1024
    static let maxTotalBytes = 60 * 1024 * 1024

    enum Kind: String, Codable, Sendable { case thumb, content }

    struct Entry: Codable, Equatable, Sendable {
        let id: String
        let bookID: String
        /// 服务端最后一次给的描述，离线时方块和查看器靠它。
        var meta: Attachment
        var files: [Kind]
        /// 这一张存下的字节（两个文件加起来）。
        var bytes: Int
        var savedAt: Date
    }

    struct Index: Codable, Equatable, Sendable {
        /// 这些文件是给谁存的。别人登录时先全部删掉。
        var owner: String?
        var entries: [String: Entry] = [:]
        /// 每本书的凭证最后一次更新是什么时候（放不下时旧的先让位）。
        var books: [String: Date] = [:]
    }

    private(set) var index = Index()
    let root: URL
    private let now: @MainActor () -> Date
    /// 索引在，但这会儿读不出来（重启后还没解锁）：不等于没有，不能当成别人的删掉。
    @ObservationIgnored private var unreadable = false

    init(root: URL, now: @escaping @MainActor () -> Date = { Date() }) {
        self.root = root
        self.now = now
        try? FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var dir = root
        try? dir.setResourceValues(values)
        load()
    }

    private func load() {
        unreadable = false
        do {
            let data = try Data(contentsOf: indexURL)
            if let saved = try? CacheCoding.decoder.decode(Index.self, from: data) { index = saved }
        } catch CocoaError.fileReadNoSuchFile, CocoaError.fileNoSuchFile {
            return
        } catch {
            unreadable = true
        }
    }

    /// 之前读不出来的再读一次。
    func reread() {
        if unreadable { load() }
    }

    /// App 自己的 Application Support/Vouchers。界面测试用内存缓存时放到临时目录，每次启动都是空的。
    static func make(inMemory: Bool) -> Vouchers {
        let fm = FileManager.default
        if inMemory {
            return Vouchers(root: fm.temporaryDirectory.appending(path: "vouchers-\(UUID().uuidString)"))
        }
        let base = (try? fm.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true))
            ?? fm.temporaryDirectory
        return Vouchers(root: base.appending(path: "Vouchers"))
    }

    // MARK: - 读

    /// 整个文件能离线打开的凭证（「已存到手机」），只对存它的那个人。
    func saved(owner: String?) -> Set<String> {
        guard let owner, index.owner == owner else { return [] }
        return Set(index.entries.values.filter { $0.files.contains(.content) }.map(\.id))
    }

    /// 存下的一个文件，只给存它的那个人。
    func file(owner: String?, id: String, kind: Kind) -> URL? {
        guard let owner, index.owner == owner, let entry = index.entries[id], entry.files.contains(kind) else { return nil }
        let url = fileURL(entry, kind)
        return FileManager.default.fileExists(atPath: url.path) ? url : nil
    }

    /// 存下的描述（离线时凭证的方块），带存下的那一刻。
    func meta(owner: String?, id: String) -> Cached<Attachment>? {
        guard let owner, index.owner == owner, let entry = index.entries[id] else { return nil }
        return Cached(value: entry.meta, savedAt: entry.savedAt)
    }

    /// 图片地址（附件的 `/thumb`、`/content`）对应的存下的文件。
    func file(owner: String?, path: String) -> URL? {
        guard let parsed = Self.parseFileURL(path) else { return nil }
        return file(owner: owner, id: parsed.id, kind: parsed.kind)
    }

    /// `/api/v1/books/b/attachments/{id}/thumb` → `(id, .thumb)`（网页 parseFileUrl）。
    nonisolated static func parseFileURL(_ url: String) -> (id: String, kind: Kind)? {
        guard let range = url.range(of: "/attachments/") else { return nil }
        let rest = url[range.upperBound...].prefix { $0 != "?" && $0 != "#" }
        let parts = rest.split(separator: "/", omittingEmptySubsequences: false)
        guard parts.count == 2, let kind = Kind(rawValue: String(parts[1])), !parts[0].isEmpty,
              let id = String(parts[0]).removingPercentEncoding else { return nil }
        return (id, kind)
    }

    // MARK: - 存

    /// 拿到属于 `owner` 的索引：别人的（或者谁也不是的）先全部删掉（网页 indexFor）。
    @discardableResult
    func indexFor(owner: String?) -> Index {
        reread()
        if let owner, index.owner == owner { return index }
        wipe()
        index = Index(owner: owner)
        if owner != nil { saveIndex() }
        return index
    }

    /// 让一本书存下的凭证跟上它的预订和日程项（网页 keepVouchers）：不在了的删掉，没存全的补上。
    /// 已经存下的文件不再下载（附件的字节不会变）。下载失败就停下，下次接着来。
    func keep(bookID: String, owner: String, wanted: [String],
              meta: (String) async -> Attachment?, fetch: (String) async -> Data?) async {
        indexFor(owner: owner)
        let want = Set(wanted)
        for entry in index.entries.values where entry.bookID == bookID && !want.contains(entry.id) {
            drop(entry.id)
        }
        index.books[bookID] = now()
        defer { saveIndex() }
        var seen = Set<String>()
        for id in wanted where seen.insert(id).inserted {
            if let have = index.entries[id], have.files.contains(.content) || have.meta.size > Self.maxFileBytes { continue }
            let attachment = await meta(id)
            // 等描述的时候退出了（或者换了人）：不再替上一个人存任何东西。
            guard index.owner == owner else { return }
            guard let attachment else { continue }
            guard await keepOne(attachment, bookID: bookID, owner: owner, fetch: fetch) else { return }
        }
    }

    /// 存一张凭证的预览和文件（打开它的时候，或者整本书一起存的时候）。不是凭证的什么也不做。
    /// 只替索引现在的主人存（登录时 `SessionStore` 用 `indexFor` 认定主人）：已经退出或换了人时什么也不存，
    /// 不会因为一次还在路上的下载把上一个人的凭证又写回手机。
    /// 返回 false：下载失败（多半是没网），或者主人已经不是 `owner`。
    @discardableResult
    func keepOne(_ attachment: Attachment, bookID: String, owner: String, fetch: (String) async -> Data?) async -> Bool {
        guard attachment.role == .voucher else { return true }
        guard index.owner == owner else { return false }
        let id = attachment.id
        var entry = index.entries[id] ?? Entry(id: id, bookID: bookID, meta: attachment, files: [], bytes: 0, savedAt: now())
        entry.meta = attachment
        entry.savedAt = now()
        index.entries[id] = entry
        index.books[bookID] = index.books[bookID] ?? now()
        defer { saveIndex() }
        // PDF 没有图片预览：方块照文件名画。
        if attachment.mime != .applicationPdf, !(index.entries[id]?.files.contains(.thumb) ?? false) {
            guard await keepFile(id: id, kind: .thumb, path: attachment.urls.thumb, bookID: bookID, fetch: fetch) else {
                return false
            }
        }
        if attachment.size <= Self.maxFileBytes, !(index.entries[id]?.files.contains(.content) ?? false) {
            return await keepFile(id: id, kind: .content, path: attachment.urls.content, bookID: bookID, fetch: fetch)
        }
        return true
    }

    /// 存下已经下载好的文件本身（打开凭证时下载的）。放不下就不存。
    func keepContent(_ data: Data, of attachment: Attachment, bookID: String, owner: String) async -> URL? {
        guard attachment.role == .voucher, data.count <= Self.maxFileBytes, index.owner == owner else { return nil }
        if index.entries[attachment.id] == nil {
            index.entries[attachment.id] = Entry(id: attachment.id, bookID: bookID, meta: attachment, files: [], bytes: 0,
                                                 savedAt: now())
            index.books[bookID] = index.books[bookID] ?? now()
        }
        defer { saveIndex() }
        guard await store(data, id: attachment.id, kind: .content, bookID: bookID) else { return nil }
        return file(owner: owner, id: attachment.id, kind: .content)
    }

    /// 书打不开了（被移出、删掉）：这本书的凭证都删掉。
    func removeBook(_ bookID: String) {
        for entry in index.entries.values where entry.bookID == bookID { drop(entry.id) }
        index.books[bookID] = nil
        saveIndex()
    }

    /// 退出、登录过期、换了人：全部删掉，连同只看一次的临时文件。
    func clearAll() {
        wipe()
        unreadable = false
        index = Index()
    }

    // MARK: - 只看这一次的

    /// 不存的凭证（太大、不是凭证）打开时放在这里给查看器读；退出时和存下的一起删掉。
    var viewOnceRoot: URL {
        FileManager.default.temporaryDirectory
            .appending(path: "voucher-view-\(root.lastPathComponent)", directoryHint: .isDirectory)
    }

    /// 写一份只看这一次的文件（不进索引，不进备份）。
    func viewOnce(_ data: Data, of attachment: Attachment) async -> URL? {
        let dir = viewOnceRoot
        let url = dir.appending(path: (attachment.id.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "file")
            + "." + Self.fileExtension(attachment.mime))
        return await Task.detached(priority: .userInitiated) { () -> URL? in
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            var values = URLResourceValues()
            values.isExcludedFromBackup = true
            var folder = dir
            try? folder.setResourceValues(values)
            do {
                try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                return url
            } catch {
                return nil
            }
        }.value
    }

    // MARK: - 文件

    private func keepFile(id: String, kind: Kind, path: String, bookID: String, fetch: (String) async -> Data?) async -> Bool {
        guard let data = await fetch(path) else { return false }
        _ = await store(data, id: id, kind: kind, bookID: bookID)
        return true
    }

    /// 写一个文件并记进索引。放不下（超过总量，旧书让位后还是不够）就不写，返回 false。
    private func store(_ data: Data, id: String, kind: Kind, bookID: String) async -> Bool {
        guard var entry = index.entries[id] else { return false }
        if entry.files.contains(kind) { return true }
        guard makeRoom(for: data.count, keeping: bookID) else { return false }
        let url = fileURL(entry, kind)
        let written = await Task.detached(priority: .utility) { () -> Bool in
            do {
                try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
                try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                return true
            } catch {
                return false
            }
        }.value
        // 写的时候别人（退出、换人）可能已经清掉了索引：刚写下的文件也不能留下。
        guard written, let current = index.entries[id] else {
            if written { try? FileManager.default.removeItem(at: folder(id)) }
            return false
        }
        entry = current
        if !entry.files.contains(kind) {
            entry.files.append(kind)
            entry.bytes += data.count
        }
        index.entries[id] = entry
        return true
    }

    /// 给 `bytes` 腾地方：最久没更新的书先让位，`keeping` 这本不让（网页 makeRoom）。
    private func makeRoom(for bytes: Int, keeping bookID: String) -> Bool {
        let older = index.books.filter { $0.key != bookID }.sorted { $0.value < $1.value }
        for (book, _) in older {
            if total + bytes <= Self.maxTotalBytes { break }
            for entry in index.entries.values where entry.bookID == book { drop(entry.id) }
            index.books[book] = nil
        }
        return total + bytes <= Self.maxTotalBytes
    }

    private var total: Int { index.entries.values.reduce(0) { $0 + $1.bytes } }

    private func drop(_ id: String) {
        try? FileManager.default.removeItem(at: folder(id))
        index.entries[id] = nil
    }

    private func wipe() {
        let fm = FileManager.default
        for url in (try? fm.contentsOfDirectory(at: root, includingPropertiesForKeys: nil)) ?? [] {
            try? fm.removeItem(at: url)
        }
        try? fm.removeItem(at: viewOnceRoot)
    }

    private var indexURL: URL { root.appending(path: "index.json") }

    private func saveIndex() {
        guard index.owner != nil, let data = try? CacheCoding.encoder.encode(index) else { return }
        try? data.write(to: indexURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    /// 每张凭证一个文件夹，名字只用字母和数字（标识来自服务端，也当作数据看）。
    private func folder(_ id: String) -> URL {
        root.appending(path: id.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "_")
    }

    /// 文件带扩展名，系统的查看器（PDF、图片）认得出来。
    func fileURL(_ entry: Entry, _ kind: Kind) -> URL {
        folder(entry.id).appending(path: kind == .thumb ? "thumb" : "content.\(Self.fileExtension(entry.meta.mime))")
    }

    nonisolated static func fileExtension(_ mime: Attachment.MimePayload) -> String {
        switch mime {
        case .applicationPdf: "pdf"
        case .imagePng: "png"
        case .imageJpeg: "jpg"
        // 不认识的格式：照样存着、能分享出去，查看器自己会说打不开。
        case .unknownValue: "bin"
        }
    }
}
