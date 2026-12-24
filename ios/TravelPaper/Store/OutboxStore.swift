import CryptoKit
import Foundation

/// 一笔还没被服务端收下的账（网页 features/outbox/store.ts 的 QueuedExpense）。
struct QueuedExpense: Codable, Equatable, Sendable, Identifiable {
    /// `waiting`：要发；`failed`：服务端没收下（`error` 说为什么）；`check`：由人决定。一次发出可能在一天多以前到了服务端，
    /// 超过了服务端记得幂等键的时间，再发可能记两次；或者它记上过、后来在账本里被删掉了（`removed`）。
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
    /// 人把以前那一笔又记了一次（撤回之后重新记，或者在「请核对」里点了再发）：以前的键可能已经记过一笔，要跳过去。
    /// 打开面板那一刻明细里有哪些账；别的是 nil。见 `Outbox.create(plan:)`。
    var seen: [String]?
    /// 上面这种，现在用到第几个键，和这一次用它发过没有。
    var step: Int?
    var stepSent: Bool?
    /// 记上过，后来在账本里被删掉了（状态是 `check`）。
    var removed: Bool?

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
///
/// 「没有」和「读不出」是两回事：没有就是空的；读不出（开机后还没解锁、磁盘出错）时什么也不写、不清理，
/// 能读了再读（`reread`）。读得出但有几笔坏了：坏的原样另存到 `broken/`，好的照常用。
@MainActor
final class OutboxStore {
    /// 读写磁盘（单元测试换成会失败的）。
    struct Files: Sendable {
        var read: @Sendable (URL) throws -> Data = { try Data(contentsOf: $0) }
        var write: @Sendable (Data, URL) throws -> Void = {
            try $0.write(to: $1, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    /// 另存留底的一份坏记录。`owner`：还认得出是谁的。
    struct Broken: Equatable {
        let file: String
        let owner: String?
    }

    let root: URL
    private let disk: Files
    private(set) var items: [QueuedExpense] = []
    /// 现在读得出手机上存的。false：`items` 是空的，但那不等于没有。
    private(set) var readable = false
    /// 有改动没写进磁盘（空间不够）：内存里是新的，下次再写。
    private(set) var unsaved = false
    /// 另存的坏记录里，人还没说「知道了」的。
    private(set) var broken: [Broken] = []

    init(root: URL, disk: Files = Files()) {
        self.root = root
        self.disk = disk
        load()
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

    // MARK: - 写

    /// 存新的一笔。写到磁盘上才算数：没写成时什么也不留，返回 false。
    func insert(_ item: QueuedExpense) -> Bool {
        guard readable, self.item(item.key) == nil else { return false }
        items.append(item)
        if save() { return true }
        items.removeLast()
        return false
    }

    /// 改已经存着的一笔（已经被丢掉的不会因此回来）。返回写进磁盘了没有；没写成的留在内存里，下次再写。
    @discardableResult
    func update(_ item: QueuedExpense) -> Bool {
        guard readable, let i = items.firstIndex(where: { $0.key == item.key }) else { return false }
        items[i] = item
        return save()
    }

    func remove(_ key: String) {
        guard readable, let item = item(key) else { return }
        items.removeAll { $0.key == key }
        // 先写索引再删小票：中间被关掉，最多多留一个文件（下次打开时清掉），不会少一张还要传的。
        if save(), let r = item.receipt { try? FileManager.default.removeItem(at: receiptURL(r.file)) }
    }

    func clearAll() {
        items = []
        broken = []
        try? FileManager.default.removeItem(at: root)
        load()
    }

    /// 之前读不出的再读一次；没写成的再写一次。
    func reread() {
        if !readable {
            load()
        } else if unsaved, save() {
            sweepReceipts()
        }
    }

    // MARK: - 小票

    /// 把小票的字节存下，返回记在这一笔上的样子。存不下时为 nil（账照样存）。
    func keepReceipt(_ file: ReceiptFile, key: String) -> QueuedExpense.Receipt? {
        guard readable else { return nil }
        let name = Self.safeName(key)
        do {
            try disk.write(file.data, receiptURL(name))
            return QueuedExpense.Receipt(file: name, name: file.name, type: file.type, bytes: file.data.count)
        } catch {
            return nil
        }
    }

    /// 账没存成：它的小票也不留。
    func dropReceiptFile(_ r: QueuedExpense.Receipt) {
        try? FileManager.default.removeItem(at: receiptURL(r.file))
    }

    /// 小票的字节。nil：文件没有了；抛出：有，但现在读不出（以后再读）。
    func receiptData(_ r: QueuedExpense.Receipt) throws -> ReceiptFile? {
        do {
            return ReceiptFile(data: try disk.read(receiptURL(r.file)), name: r.name, type: r.type)
        } catch where Self.isMissing(error) {
            return nil
        }
    }

    // MARK: - 坏记录

    /// 人看到了「有几笔读不出来」：不再说，留底还在。
    func acknowledgeBroken(where match: (Broken) -> Bool) {
        let fm = FileManager.default
        for b in broken where match(b) {
            try? fm.moveItem(at: brokenDir.appending(path: b.file), to: brokenDir.appending(path: Self.seen + b.file))
        }
        broken = listBroken().filter { !$0.file.hasPrefix(Self.seen) }
    }

    /// 确认退出登录：这个人的留底也删掉。
    func removeBroken(owner: String) {
        for b in listBroken() where b.owner == owner {
            try? FileManager.default.removeItem(at: brokenDir.appending(path: b.file))
        }
        broken.removeAll { $0.owner == owner }
    }

    /// 原样另存一份。名字由内容定：同一份存几次都是一个文件。
    private func setAside(_ data: Data) -> Bool {
        let name = SHA256.hash(data: data).prefix(12).map { String(format: "%02x", $0) }.joined() + ".json"
        let fm = FileManager.default
        if fm.fileExists(atPath: brokenDir.appending(path: Self.seen + name).path) { return true }
        do {
            try fm.createDirectory(at: brokenDir, withIntermediateDirectories: true)
            try disk.write(data, brokenDir.appending(path: name))
            return true
        } catch {
            return false
        }
    }

    private func listBroken() -> [Broken] {
        let names = (try? FileManager.default.contentsOfDirectory(atPath: brokenDir.path)) ?? []
        return names.sorted().map { name in
            let data = try? disk.read(brokenDir.appending(path: name))
            let entry = data.flatMap { try? JSONSerialization.jsonObject(with: $0) } as? [String: Any]
            return Broken(file: name, owner: entry?["owner"] as? String)
        }
    }

    // MARK: - 磁盘

    private var indexURL: URL { root.appending(path: "index.json") }
    private var receiptsDir: URL { root.appending(path: "receipts") }
    private var brokenDir: URL { root.appending(path: "broken") }
    private static let seen = "seen-"
    private func receiptURL(_ name: String) -> URL { receiptsDir.appending(path: name) }

    private func load() {
        prepareFolders()
        readable = false
        unsaved = false
        items = []
        let data: Data
        do {
            data = try disk.read(indexURL)
        } catch {
            readable = Self.isMissing(error)
            broken = listBroken().filter { !$0.file.hasPrefix(Self.seen) }
            return
        }
        let (good, bad) = Self.entries(data)
        // 留底没存成就先当作读不出：这时写索引会把坏的那几笔盖掉。
        guard bad.allSatisfy({ setAside($0) }) else { return }
        items = good
        readable = true
        broken = listBroken().filter { !$0.file.hasPrefix(Self.seen) }
        if !bad.isEmpty { save() }
        sweepReceipts()
    }

    private func prepareFolders() {
        try? FileManager.default.createDirectory(at: receiptsDir, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var dir = root
        try? dir.setResourceValues(values)
    }

    /// 逐条解码：好的，和坏的原样的字节（整个读不懂时就是整份）。
    private static func entries(_ data: Data) -> (good: [QueuedExpense], bad: [Data]) {
        if let all = try? decoder.decode([QueuedExpense].self, from: data) { return (all, []) }
        guard let raw = try? JSONSerialization.jsonObject(with: data) as? [Any],
              let slots = try? decoder.decode([Slot].self, from: data), slots.count == raw.count else { return ([], [data]) }
        let bad = zip(raw, slots).filter { $1.item == nil }.compactMap {
            try? JSONSerialization.data(withJSONObject: $0.0, options: [.fragmentsAllowed, .sortedKeys])
        }
        return (slots.compactMap(\.item), bad)
    }

    private struct Slot: Decodable {
        let item: QueuedExpense?
        init(from decoder: Decoder) throws { item = try? QueuedExpense(from: decoder) }
    }

    private static func isMissing(_ error: any Error) -> Bool {
        let code = (error as? CocoaError)?.code
        return code == .fileReadNoSuchFile || code == .fileNoSuchFile
    }

    @discardableResult
    private func save() -> Bool {
        do {
            try disk.write(Self.encoder.encode(items), indexURL)
            unsaved = false
        } catch {
            // 一笔也没有了：删掉索引和写一份空的一样，磁盘满了也做得到。
            if items.isEmpty { try? FileManager.default.removeItem(at: indexURL) }
            unsaved = !items.isEmpty || FileManager.default.fileExists(atPath: indexURL.path)
        }
        return !unsaved
    }

    /// 没有哪一笔还要的小票（存小票和存账之间、写索引和删小票之间被关掉留下的）。有坏记录时不清：可能是它们的。
    private func sweepReceipts() {
        let fm = FileManager.default
        guard readable, !unsaved, listBroken().isEmpty,
              let names = try? fm.contentsOfDirectory(atPath: receiptsDir.path) else { return }
        let wanted = Set(items.compactMap { $0.receipt?.file })
        for name in names where !wanted.contains(name) { try? fm.removeItem(at: receiptURL(name)) }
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
