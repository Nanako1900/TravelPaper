import Foundation
import SwiftData

/// 读过的答案存在手机上，下次打开先显示，同时重新取（设计文档 §6，对照网页 app/localCache）。
///
/// - 只存白名单里的（`CachePolicy`）。附件、待整理、图片字节、邀请和分享链接、AI 连接、回收站、对比都只在内存里。
/// - 存之前去掉秘密字段（`csrf_token`）。
/// - 归属于某个人：换了人（或退出）时整个清掉。
/// - 七天前存的丢掉；App 的格式版本变了也丢掉。
@MainActor
final class LocalCache {
    static let maxAge: TimeInterval = 7 * 24 * 60 * 60
    /// 存的是接口类型的 JSON。接口类型改了（重新生成）就换这个数，旧的整体丢掉。
    static let format = "3"

    private var container: ModelContainer
    /// 磁盘上的那一份这次没打开（重启后还没解锁）时，再打开它；打开了、或者本来就只在内存里是 nil。
    private var openDisk: (() throws -> ModelContainer)?
    #if DEBUG
    var containerForTests: ModelContainer { container }
    #endif
    private var context: ModelContext { container.mainContext }
    private let now: @MainActor () -> Date
    private(set) var owner: String?

    init(container: ModelContainer, now: @escaping @MainActor () -> Date = { Date() }) {
        self.container = container
        self.now = now
        adopt()
    }

    /// 认出里面是谁的，丢掉过期的。
    private func adopt() {
        owner = (try? context.fetch(FetchDescriptor<CachedAnswer>(predicate: #Predicate { $0.key == "me" })))?
            .first?.owner
        dropStale()
    }

    /// 存在自己的文件夹 Application Support/LocalCache 里，整个文件夹不进 iCloud 备份：数据库旁边的 -wal、-shm
    /// 会被 SQLite 删掉再建，一个一个标记会漏，标在文件夹上以后新建的也算。
    static func make(inMemory: Bool, base: URL = .applicationSupportDirectory) -> LocalCache {
        let config = inMemory ? ModelConfiguration("LocalCache", isStoredInMemoryOnly: true)
            : ModelConfiguration("LocalCache", url: storeURL(in: base))
        do {
            return LocalCache(container: try ModelContainer(for: CachedAnswer.self, configurations: config))
        } catch {
            // 存不下也照常能用，只是没有离线副本（网页版同样处理）。
            let memory = ModelConfiguration("LocalCache", isStoredInMemoryOnly: true)
            // swiftlint:disable:next force_try
            let cache = LocalCache(container: try! ModelContainer(for: CachedAnswer.self, configurations: memory))
            if !inMemory {
                cache.openDisk = {
                    try ModelContainer(for: CachedAnswer.self,
                                       configurations: ModelConfiguration("LocalCache", url: storeURL(in: base)))
                }
            }
            return cache
        }
    }

    /// 备好文件夹，把以前的版本直接放在 Application Support 下的数据库挪进来（升级后离线照样看得到读过的）。
    static func storeURL(in base: URL) -> URL {
        let fm = FileManager.default
        var folder = base.appending(path: "LocalCache", directoryHint: .isDirectory)
        try? fm.createDirectory(at: folder, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? folder.setResourceValues(values)
        let name = "LocalCache.store", store = folder.appending(path: name)
        // 主文件最后挪：中途被结束掉，下次还看得到旧的主文件，接着挪完。
        if fm.fileExists(atPath: base.appending(path: name).path), !fm.fileExists(atPath: store.path) {
            for suffix in ["-wal", "-shm", ""] {
                try? fm.moveItem(at: base.appending(path: name + suffix), to: folder.appending(path: name + suffix))
            }
        }
        return store
    }

    /// 存一个答案。不在白名单里的什么也不做。
    func put<T: Encodable>(_ value: T, for key: CacheKey) {
        guard CachePolicy.shouldPersist(key) else { return }
        guard let data = try? CacheCoding.encode(value) else { return }
        let id = key.id
        if key == .me, let person = CacheCoding.personID(in: data), person != owner {
            clearAll()
            owner = person
        }
        guard owner != nil else { return }
        let descriptor = FetchDescriptor<CachedAnswer>(predicate: #Predicate { $0.key == id })
        if let existing = try? context.fetch(descriptor).first {
            existing.data = data
            existing.savedAt = now()
            existing.owner = owner ?? ""
            existing.format = Self.format
        } else {
            context.insert(CachedAnswer(key: id, owner: owner ?? "", data: data, savedAt: now(), format: Self.format))
        }
        try? context.save()
    }

    func get<T: Decodable>(_ key: CacheKey) -> Cached<T>? {
        let id = key.id
        let descriptor = FetchDescriptor<CachedAnswer>(predicate: #Predicate { $0.key == id })
        guard let row = try? context.fetch(descriptor).first else { return nil }
        guard row.format == Self.format, row.owner == (owner ?? ""), now().timeIntervalSince(row.savedAt) < Self.maxAge,
              let value = try? CacheCoding.decoder.decode(T.self, from: row.data)
        else {
            context.delete(row)
            try? context.save()
            return nil
        }
        return Cached(value: value, savedAt: row.savedAt)
    }

    /// 某个键下面的全部答案（例如这本书看过的每一天：`["book", id, "day"]`）。读不出来的跳过。
    func values<T: Decodable>(under prefix: CacheKey) -> [T] {
        let start = prefix.id + "\u{1F}"
        let mine = owner ?? ""
        let format = Self.format
        let descriptor = FetchDescriptor<CachedAnswer>(predicate: #Predicate {
            $0.key.starts(with: start) && $0.owner == mine && $0.format == format
        })
        let rows = (try? context.fetch(descriptor)) ?? []
        return rows.compactMap { row in
            guard now().timeIntervalSince(row.savedAt) < Self.maxAge else { return nil }
            return try? CacheCoding.decoder.decode(T.self, from: row.data)
        }
    }

    func remove(_ key: CacheKey) {
        let id = key.id
        try? context.delete(model: CachedAnswer.self, where: #Predicate { $0.key == id })
        try? context.save()
    }

    /// 一个键和它下面的全部答案（例如退出的那本书：`["book", id]`）。
    func removeAll(under prefix: CacheKey) {
        let id = prefix.id
        let start = id + "\u{1F}"
        try? context.delete(model: CachedAnswer.self, where: #Predicate { $0.key == id || $0.key.starts(with: start) })
        try? context.save()
    }

    /// 重启后还没解锁时打不开磁盘上的那一份，先用内存里的；解锁后换回磁盘上的，这段时间存下的带过去。
    /// 不换的话，这次打开 App 期间没网就什么也看不到；而且退出登录只清得掉内存里的，下次打开又是上一个人。
    func reopen() {
        guard let open = openDisk, let disk = try? open() else { return }
        openDisk = nil
        let rows = ((try? context.fetch(FetchDescriptor<CachedAnswer>())) ?? [])
            .map { (key: $0.key, owner: $0.owner, data: $0.data, savedAt: $0.savedAt, format: $0.format) }
        let person = owner
        container = disk
        adopt()
        guard let person else { return }
        if owner != person { clearAll() }
        owner = person
        for row in rows {
            remove(CacheKey(row.key.components(separatedBy: "\u{1F}")))
            context.insert(CachedAnswer(key: row.key, owner: row.owner, data: row.data, savedAt: row.savedAt,
                                        format: row.format))
        }
        try? context.save()
    }

    func clearAll() {
        reopen()
        try? context.delete(model: CachedAnswer.self)
        try? context.save()
        owner = nil
    }

    private func dropStale() {
        let cutoff = now().addingTimeInterval(-Self.maxAge)
        let format = Self.format
        try? context.delete(model: CachedAnswer.self, where: #Predicate { $0.savedAt < cutoff || $0.format != format })
        try? context.save()
    }
}

/// 读出来的缓存：值和它是哪一刻存下的（界面写「显示的是 5 分钟前的内容」）。
struct Cached<T> {
    let value: T
    let savedAt: Date
}

@Model
final class CachedAnswer {
    @Attribute(.unique) var key: String
    var owner: String
    var data: Data
    var savedAt: Date
    var format: String

    init(key: String, owner: String, data: Data, savedAt: Date, format: String) {
        self.key = key
        self.owner = owner
        self.data = data
        self.savedAt = savedAt
        self.format = format
    }
}

enum CacheCoding {
    static let secretFields: Set<String> = ["csrf_token"]

    static var encoder: JSONEncoder {
        let e = JSONEncoder()
        e.dateEncodingStrategy = .iso8601
        e.outputFormatting = .sortedKeys
        e.userInfo[.keepsUnknownValues] = true
        return e
    }

    static var decoder: JSONDecoder {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .iso8601
        return d
    }

    /// 编码并去掉秘密字段（只看最外层，和网页 policy.ts 的 withoutSecrets 一样）。
    static func encode<T: Encodable>(_ value: T) throws -> Data {
        let data = try encoder.encode(value)
        guard var object = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              !secretFields.isDisjoint(with: object.keys) else { return data }
        for field in secretFields { object.removeValue(forKey: field) }
        return try JSONSerialization.data(withJSONObject: object, options: [.sortedKeys])
    }

    static func personID(in data: Data) -> String? {
        (try? JSONSerialization.jsonObject(with: data) as? [String: Any])?["id"] as? String
    }
}
