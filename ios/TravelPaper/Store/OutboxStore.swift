import Foundation

/// 一笔还没被服务端收下的账（网页 features/outbox/store.ts 的 QueuedExpense）。
struct QueuedExpense: Codable, Equatable, Sendable, Identifiable {
    /// `waiting`：要发；`failed`：服务端没收下（`error` 说为什么）；`check`：一次发出可能在一天多以前到了服务端，
    /// 超过了服务端记得幂等键的时间，由人决定，免得记两次。
    enum State: String, Codable, Sendable { case waiting, failed, check }

    struct Failure: Codable, Equatable, Sendable {
        var status: Int
        var code: String
        var rule: String?
    }

    /// 和这笔一起拍的小票：账记上之后再传。字节另存成一个文件（`file` 是文件名）。
    struct Receipt: Codable, Equatable, Sendable {
        var file: String
        var name: String
        var type: String
        var bytes: Int
    }

    /// 账已经记上了，只剩小票。
    struct Created: Codable, Equatable, Sendable {
        var expenseID: String
        var changeSetID: String?
    }

    /// 也是每一次发出的 `Idempotency-Key`：建好之后不再变。
    let key: String
    /// 记这笔的人：只在他登录着时发出去，也只给他看。
    let owner: String
    let bookID: String
    /// 每一次发出的都是它，一字不差（服务端拿它和幂等键比对）。
    let body: ExpenseFields
    let createdAt: Date
    var state: State
    /// 第一次发出却没等到回答的时刻（可能已经到了）。nil：从没发出过。
    var firstSentAt: Date?
    var tries: Int
    var nextTryAt: Date
    var error: Failure?
    var receipt: Receipt?
    var created: Created?

    var id: String { key }
}

/// 一张小票的字节和它的名字、类型（还在面板里、或者从队列里读出来要传的）。
struct ReceiptFile: Equatable, Sendable {
    let data: Data
    let name: String
    let type: String
}

/// 发件箱存在哪（网页 features/outbox/store.ts 的 IndexedDB）：App 自己的 Application Support/Outbox，不进 iCloud 备份，
/// 文件保护到第一次解锁。一份 `index.json` 记着全部待发的账（每一笔记着是谁的、哪本书），小票的字节一张一个文件。
/// 只有发出去被收下、或者人自己丢掉才删掉；换了人、登录过期、App 升级都不删（别人的不发、不显示）。
/// 退出登录时由人确认后删掉他自己的（`Outbox.discardOwner`）。界面测试 `TP_RESET=1` 全部清空。
@MainActor
final class OutboxStore {
    let root: URL
    private(set) var items: [QueuedExpense] = []

    init(root: URL) {
        self.root = root
        let fm = FileManager.default
        try? fm.createDirectory(at: receiptsDir, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var dir = root
        try? dir.setResourceValues(values)
        if let data = try? Data(contentsOf: indexURL),
           let saved = try? Self.decoder.decode([QueuedExpense].self, from: data) {
            items = saved
        }
    }

    /// App 自己的 Application Support/Outbox。界面测试用内存缓存时放到临时目录，每次启动都是空的；单元测试同样。
    static func make(inMemory: Bool) -> OutboxStore {
        let fm = FileManager.default
        if inMemory { return OutboxStore(root: fm.temporaryDirectory.appending(path: "outbox-\(UUID().uuidString)")) }
        let base = (try? fm.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true))
            ?? fm.temporaryDirectory
        return OutboxStore(root: base.appending(path: "Outbox"))
    }

    func item(_ key: String) -> QueuedExpense? { items.first { $0.key == key } }

    /// 存一笔（新的或者改了状态的）。写到磁盘上才算数。
    func put(_ item: QueuedExpense) {
        if let i = items.firstIndex(where: { $0.key == item.key }) { items[i] = item } else { items.append(item) }
        save()
    }

    func remove(_ key: String) {
        guard let item = item(key) else { return }
        if let r = item.receipt { try? FileManager.default.removeItem(at: receiptsDir.appending(path: r.file)) }
        items.removeAll { $0.key == key }
        save()
    }

    func clearAll() {
        items = []
        try? FileManager.default.removeItem(at: receiptsDir)
        try? FileManager.default.createDirectory(at: receiptsDir, withIntermediateDirectories: true)
        save()
    }

    /// 把小票的字节存下，返回记在这一笔上的样子。存不下时为 nil（账照样存）。
    func keepReceipt(_ file: ReceiptFile, key: String) -> QueuedExpense.Receipt? {
        let name = Self.safeName(key)
        do {
            try file.data.write(to: receiptsDir.appending(path: name),
                                options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            return QueuedExpense.Receipt(file: name, name: file.name, type: file.type, bytes: file.data.count)
        } catch {
            return nil
        }
    }

    func receiptData(_ r: QueuedExpense.Receipt) -> ReceiptFile? {
        guard let data = try? Data(contentsOf: receiptsDir.appending(path: r.file)) else { return nil }
        return ReceiptFile(data: data, name: r.name, type: r.type)
    }

    private var indexURL: URL { root.appending(path: "index.json") }
    private var receiptsDir: URL { root.appending(path: "receipts") }

    private func save() {
        guard let data = try? Self.encoder.encode(items) else { return }
        try? data.write(to: indexURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    /// 时刻存到毫秒（同一秒里记的几笔也分得出先后）。先后以数组的次序为准：新的一笔总加在最后。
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

    /// 文件名只用键里的字母、数字和「-」。
    private static func safeName(_ key: String) -> String {
        String(key.unicodeScalars.filter { CharacterSet.alphanumerics.contains($0) || $0 == "-" }.map(Character.init))
    }
}
