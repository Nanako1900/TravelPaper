import Foundation
import Observation
import UIKit

/// 图册读的东西和上面的写入（网页 api/album.ts、useAlbumWrite、useZipDownload、useSaveToPhone）。
/// 一本书一个，挂在 `BookStore.album` 上：图册标签和从日程项推入的图册共用。
///
/// 选照片和上传：`presentPicker(_:to:)` 打开系统的照片选择器（`AlbumPage` 的面板），选好的复制进上传队列
/// （`env.uploads`，整个 App 一个；这里看这本书里我的那几张）。传好一张后 `photosChanged()`，图册各份重新读。
@MainActor
@Observable
final class AlbumStore {
    let bookID: String
    /// 图册的计数和容量（`GET /album`）。和 `BookStore.itinerary.album` 是同一个（行程上的「这一天的照片 6 张」）。
    let summary: Resource<AlbumSummary>
    /// 我没传完的登记（`state=uploading`，只有本人的）：上传面板里的「上次没传完」。不存在手机上。
    let pending: Resource<AlbumPhotoList>
    /// 我删掉的（`state=deleted`，30 天内可以恢复）。不存在手机上。
    let deleted: Resource<AlbumPhotoList>

    /// 第 4 段 B 的入口：要选照片了（从相册选、拍照），传到哪。面板在 `AlbumPage` 上打开。
    var pickerRequest: AlbumPickerRequest?

    /// 最近一次选的里有几张没取出来（iCloud 上的下载不下来、手机空间不够）。
    private(set) var pickFailed = 0
    func clearPickFailed() { pickFailed = 0 }

    /// 正在改归属、删除、恢复（一次只做一件）。
    private(set) var writing = false
    /// 正在取原图的照片 → 百分比和在做什么（下载原图、存到手机）。
    private(set) var fetching: [String: AlbumFileWork] = [:]
    /// 正在下载的压缩包（网页 useZipDownload 的 busy：`selection`、`here`、`all`）。
    private(set) var zipping: String?
    /// 「上次没传完」里正在放弃的一张，和放弃时的错误。
    private(set) var givingUp: String?
    private(set) var pendingError: APIError?
    /// 「我删掉的」里正在恢复的一张。
    private(set) var restoring: String?

    /// 放进阅读页没等到回答的那一次（`ReaderPhoto.swift`）。
    @ObservationIgnored var readerPhotoTry: ReaderPhotoTry?

    @ObservationIgnored private var pageSets: [AlbumFilter: AlbumPages] = [:]
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let cache: LocalCache
    @ObservationIgnored private let toasts: ToastCenter
    @ObservationIgnored private let network: NetworkState
    @ObservationIgnored let writer: any PhotoLibraryWriter
    @ObservationIgnored let queue: UploadQueue
    @ObservationIgnored private weak var session: SessionStore?
    @ObservationIgnored private let opener: String?

    init(bookID: String, env: AppEnvironment, summary: Resource<AlbumSummary>,
         writer: any PhotoLibraryWriter = SystemPhotoLibrary()) {
        self.bookID = bookID
        let api = env.api
        self.api = api
        cache = env.cache
        toasts = env.toasts
        network = env.network
        self.writer = writer
        self.summary = summary
        pending = Self.mine(bookID, "uploading", api: api, cache: env.cache)
        deleted = Self.mine(bookID, "deleted", api: api, cache: env.cache)
        queue = env.uploads
        session = env.session
        opener = env.session.account?.id
        queue.listen(book: bookID) { [weak self] in await self?.photosChanged() }
    }

    private static func mine(_ bookID: String, _ state: String, api: APIClient?, cache: LocalCache)
        -> Resource<AlbumPhotoList> {
        Resource(key: .albumMine(bookID, state), cache: cache) { () async throws(APIError) -> AlbumPhotoList in
            guard let api else { throw APIError.network }
            let items: [AlbumPhoto] = try await TodayStore.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listAlbumPhotos(path: .init(bookId: bookID), query: .init(
                        state: .init(rawValue: state), cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return AlbumPhotoList(items: items)
        }
    }

    /// 某个筛选的照片（一页 100 张，滚到底接着取）。同样的筛选只建一个。
    func pages(_ filter: AlbumFilter) -> AlbumPages {
        if let p = pageSets[filter] { return p }
        let p = AlbumPages(bookID: bookID, filter: filter, api: api, cache: cache)
        pageSets[filter] = p
        return p
    }

    /// 图册页要的全部（网页 AlbumPage 的几个查询）。归档的书没有上传面板，不读没传完的。
    func load(_ filter: AlbumFilter, archived: Bool, onReturn: Bool = false) async {
        async let a: Void = summary.load()
        async let b: Void = onReturn ? pages(filter).reloadOnReturn() : pages(filter).reload()
        async let c: Void = archived ? () : pending.load()
        async let d: Void = deleted.load()
        _ = await (a, b, c, d)
    }

    /// 写了之后：图册的每一份都重新读（网页 invalidate keys.album）。
    func reloadAll() async {
        async let a: Void = summary.load()
        async let c: Void = pending.load()
        async let d: Void = deleted.load()
        for p in pageSets.values { await p.reload() }
        _ = await (a, c, d)
    }

    // MARK: - 选照片、上传

    /// 选照片（「从相册选」「拍照」，行程上的「传照片」）：`AlbumPage` 看到 `pickerRequest` 打开系统的选择器。
    func presentPicker(_ source: AlbumPickerRequest.Source, to place: AlbumPlace) {
        #if DEBUG
        // 界面测试：不经过系统的选择器，直接把画出来的几张图交给同一个入口（见 SamplePhotos）。
        if let spec = ProcessInfo.processInfo.environment["TP_PICKER_SAMPLES"] {
            let files = SamplePhotos.files(spec: spec).compactMap { sample -> PickedFile? in
                let path = queue.store.newFilePath(name: sample.name)
                guard (try? sample.data.write(to: queue.store.url(path))) != nil else { return nil }
                return PickedFile(file: path, name: sample.name, size: sample.data.count,
                                  mime: sample.name.hasSuffix(".png") ? "image/png" : "image/jpeg")
            }
            add(files, to: place)
            return
        }
        #endif
        pickerRequest = AlbumPickerRequest(source: source, place: place)
    }

    /// 上传队列传好了一张（或者放弃了一个登记）：图册的每一份重新读（网页 setAlbumChangedHandler）。
    func photosChanged() async { await reloadAll() }

    /// 我在这本书里的上传（包括上次没传完的），按选的次序。
    var uploads: [UploadItem] { queue.mine(book: bookID, owner: session?.account?.id) }

    /// 「上次没传完」：服务端还留着的我的登记，去掉队列里已经有的（网页 leftOver）。
    var leftOver: [AlbumPhoto] {
        let queued = Set(uploads.compactMap { $0.photo?.id })
        return (pending.value?.items ?? []).filter { !queued.contains($0.id) }
    }

    /// 相册选好的：复制进队列自己的文件夹，再加进队列。
    func addPicked(_ providers: [NSItemProvider], to place: AlbumPlace) async {
        guard !providers.isEmpty else { return }
        let files = await PickedImport.load(providers, store: queue.store)
        pickFailed = providers.count - files.count
        add(files, to: place)
    }

    /// 相机拍下的一张。
    func addCamera(_ image: UIImage, metadata: [String: Any]?, to place: AlbumPlace) {
        guard let file = PickedImport.camera(image, metadata: metadata, store: queue.store, now: Date()) else {
            pickFailed = 1
            return
        }
        pickFailed = 0
        add([file], to: place)
    }

    func add(_ files: [PickedFile], to place: AlbumPlace) {
        // 正在选的时候登录过期了：记在打开图册的人名下，再登录后接着传。
        guard let owner = session?.account?.id ?? opener, !files.isEmpty else {
            for f in files { queue.store.removeFile(f.file) }
            return
        }
        queue.add(files, UploadAddOptions(bookID: bookID, owner: owner, destination: UploadDestination(place),
                                          maxFileBytes: summary.value?.maxFileBytes))
    }

    // MARK: - 写入

    var photoPath: String { "/api/v1/books/\(Self.encode(bookID))/album/photos" }
    func path(_ photo: AlbumPhoto, _ part: String) -> String { "\(photoPath)/\(Self.encode(photo.id))/\(part)" }

    private static func encode(_ s: String) -> String {
        s.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed.subtracting(["/"])) ?? s
    }

    /// 改归属、删除、恢复，每次最多 200 张、按次序发（网页 useAlbumWrite），返回服务端的新记录。
    /// 照片带各自的版本，不带 If-Match；只有 X-TP-CSRF（契约 moveAlbumPhotos、deleteAlbumPhotos、restoreAlbumPhotos）。
    func write(_ kind: AlbumWriteKind, _ photos: [AlbumPhoto]) async throws(APIError) -> [AlbumPhoto] {
        guard let api else { throw APIError.network }
        var out: [AlbumPhoto] = []
        let bookID = bookID
        for part in AlbumLogic.chunks(photos) {
            let refs = part.map { Components.Schemas.AlbumBatch.PhotosPayloadPayload(id: $0.id, version: $0.version) }
            let csrf = APIClient.csrfFromSession
            let result: Components.Schemas.AlbumMoved
            switch kind {
            case .move(let place):
                let raw = try Self.moveBody(part, place)
                let moves = part.map { Components.Schemas.AlbumMove.PhotosPayloadPayload(id: $0.id, version: $0.version) }
                do {
                    // 真正的请求体是上面的 `raw`（能写 null），这里只占个位置。
                    result = try await RawJSONBodyMiddleware.$override.withValue(.init(operationID: "moveAlbumPhotos", data: raw)) {
                        try await api.call {
                            try await $0.moveAlbumPhotos(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf),
                                                         body: .json(.init(photos: moves, destination: .init()))).ok.body.json
                        }
                    }
                } catch {
                    throw error.asAPIError
                }
            case .delete:
                result = try await api.call {
                    try await $0.deleteAlbumPhotos(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf),
                                                   body: .json(.init(photos: refs))).ok.body.json
                }
            case .restore:
                result = try await api.call {
                    try await $0.restoreAlbumPhotos(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf),
                                                    body: .json(.init(photos: refs))).ok.body.json
                }
            }
            out += result.items
        }
        return out
    }

    /// `{"destination":{…},"photos":[{"id":…,"version":…}]}`：未归类要写两个 null（生成的类型写不出来）。
    nonisolated static func moveBody(_ photos: [AlbumPhoto], _ place: AlbumPlace) throws(APIError) -> Data {
        let object: [String: Any] = [
            "photos": photos.map { ["id": $0.id, "version": $0.version] as [String: Any] },
            "destination": place.destinationJSON,
        ]
        guard let data = try? JSONSerialization.data(withJSONObject: object, options: [.sortedKeys]) else {
            throw APIError(status: 0, code: .invalidRequest, message: "bad body")
        }
        return data
    }

    /// 改归属（网页 runWrite('move')）：谁都可以。成功「已移动 N 张」，不能撤回（网页也没有）。
    @discardableResult
    func move(_ photos: [AlbumPhoto], to place: AlbumPlace) async -> Bool {
        await run { () throws(APIError) in
            let items = try await self.write(.move(place), photos)
            self.toasts.show(Copy.album.select.moved(items.count))
        }
    }

    /// 删除（只有传的人能删）：「已删除 N 张 · 撤回」，撤回就是恢复服务端返回的那几条（带删除后的版本）。
    @discardableResult
    func delete(_ photos: [AlbumPhoto]) async -> Bool {
        await run { () throws(APIError) in
            let items = try await self.write(.delete, photos)
            self.toasts.show(Copy.album.select.deleted(items.count)) { [weak self] in
                await self?.restoreAfterUndo(items)
            }
        }
    }

    private func restoreAfterUndo(_ items: [AlbumPhoto]) async {
        do {
            let restored = try await write(.restore, items)
            toasts.show(Copy.album.select.restored(restored.count))
        } catch {
            toasts.show(ErrorText.text(for: error, offline: !network.isOnline))
        }
        await reloadAll()
    }

    /// 「我删掉的」里的「恢复」。
    func restore(_ photo: AlbumPhoto) async {
        restoring = photo.id
        defer { restoring = nil }
        _ = await run { () throws(APIError) in
            _ = try await self.write(.restore, [photo])
            self.toasts.show(Copy.album.select.restored(1))
        }
    }

    /// 写一次，不管成败图册都重新读（网页 onSettled 的 invalidate）。出错一句中文；版本冲突也是
    /// （别人刚改过这张：重新读之后就是新的版本，再做一次就行，和网页一样）。
    private func run(_ body: () async throws(APIError) -> Void) async -> Bool {
        guard !writing else { return false }
        writing = true
        defer { writing = false }
        var ok = true
        do {
            try await body()
        } catch {
            ok = false
            toasts.show(ErrorText.text(for: error, offline: !network.isOnline))
        }
        await reloadAll()
        return ok
    }

    /// 「上次没传完」的「放弃」：取消这个登记，空间马上还回来（`DELETE …/photos/{id}`，If-Match 带版本，回 204）。
    func giveUp(_ photo: AlbumPhoto) async {
        guard let api else { return }
        givingUp = photo.id
        pendingError = nil
        defer { givingUp = nil }
        let bookID = bookID
        do {
            _ = try await api.call {
                try await $0.deleteAlbumPhoto(path: .init(bookId: bookID, id: photo.id), headers: .init(
                    xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(photo.version)))
            }
        } catch {
            pendingError = error
        }
        async let a: Void = pending.load()
        async let b: Void = summary.load()
        _ = await (a, b)
    }

    // MARK: - 下载、存到手机

    /// 下载原图到临时目录（交给「文件」，`FileExporter`）。失败一句中文，返回 nil。
    func original(_ photo: AlbumPhoto) async -> URL? {
        guard let api, fetching[photo.id] == nil else { return nil }
        fetching[photo.id] = AlbumFileWork(kind: .download, percent: 0)
        defer { fetching[photo.id] = nil }
        do {
            return try await api.download(path(photo, "original"), fallbackName: photo.filename,
                                          progress: progressReporter(photo.id))
        } catch {
            toasts.show(ErrorText.text(for: error, offline: !network.isOnline))
            return nil
        }
    }

    /// 存到手机：原图的字节原样进相册（`AlbumSaver`），只要「仅添加」的权限。
    func saveToPhotos(_ photo: AlbumPhoto) async -> AlbumSaver.Outcome? {
        guard fetching[photo.id] == nil else { return nil }
        fetching[photo.id] = AlbumFileWork(kind: .save, percent: 0)
        defer { fetching[photo.id] = nil }
        let outcome = await saver(photo).save(photo, progress: progressReporter(photo.id))
        switch outcome {
        case .saved: toasts.show(Copy.ios.album.saved)
        case .denied: toasts.show(Copy.ios.album.saveDenied)
        case .refused: toasts.show(Copy.ios.album.saveFailed)
        case .failed(let error): toasts.show(ErrorText.text(for: error, offline: !network.isOnline))
        }
        return outcome
    }

    func saver(_ photo: AlbumPhoto) -> AlbumSaver {
        let api = api, path = path(photo, "original"), name = photo.filename
        return AlbumSaver(writer: writer) { progress throws(APIError) in
            guard let api else { throw APIError.network }
            return try await api.download(path, fallbackName: name, progress: progress)
        }
    }

    private func progressReporter(_ id: String) -> @Sendable (Double) -> Void {
        { [weak self] fraction in
            Task { @MainActor in
                guard let self, var work = self.fetching[id] else { return }
                work.percent = min(99, Int(fraction * 100))
                self.fetching[id] = work
            }
        }
    }

    /// 下载原图打成的压缩包（网页 useZipDownload）：勾选的照片先领一张五分钟的下载凭据（`createAlbumDownload`），
    /// 一天、一个景点、未归类或整本按筛选下载。下好的文件交给「文件」；失败一句中文（已经有一个在下载、太频繁…）。
    func zip(_ what: AlbumZip, tag: String) async -> URL? {
        guard let api, zipping == nil else { return nil }
        if case .ids(let ids) = what, ids.count > AlbumLogic.maxSelection {
            toasts.show(Copy.album.select.tooMany)
            return nil
        }
        zipping = tag
        defer { zipping = nil }
        let bookID = bookID
        do {
            let query: [URLQueryItem]
            switch what {
            case .filter(let filter):
                query = filter.queryItems
            case .ids(let ids):
                let ticket = try await api.call {
                    try await $0.createAlbumDownload(path: .init(bookId: bookID),
                                                     headers: .init(xTpCsrf: APIClient.csrfFromSession),
                                                     body: .json(.init(ids: ids))).created.body.json
                }
                query = [URLQueryItem(name: "selection", value: ticket.selection)]
            }
            return try await api.download("/api/v1/books/\(Self.encode(bookID))/album/download", query: query,
                                          fallbackName: "album.zip")
        } catch {
            toasts.show(ErrorText.text(for: error, offline: !network.isOnline))
            return nil
        }
    }
}

/// 一页一页读的照片（网页 useInfiniteQuery）：第一页走 `Resource`（存在手机上，离线也能看），
/// 后面的在内存里，滚到底接着取。
@MainActor
@Observable
final class AlbumPages {
    static let pageSize = 100

    let first: Resource<AlbumPhotoList>
    private(set) var more: [AlbumPhoto] = []
    private var moreCursor: String?
    /// 收回第一页几次了：在那之前发出、之后才读到的后面几页不接上去（中间会少几条）。
    @ObservationIgnored private var resets = 0
    private(set) var loadingMore = false
    private(set) var moreError: APIError?

    @ObservationIgnored private let fetch: @MainActor (String?) async throws(APIError) -> AlbumPhotoList

    init(bookID: String, filter: AlbumFilter, api: APIClient?, cache: LocalCache) {
        let fetch: @MainActor (String?) async throws(APIError) -> AlbumPhotoList = { cursor throws(APIError) in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.listAlbumPhotos(path: .init(bookId: bookID), query: .init(
                    date: filter.date, itemId: filter.itemID, unsorted: filter.unsorted ? true : nil,
                    cursor: cursor, limit: Self.pageSize)).ok.body.json
            }
        }
        self.fetch = fetch
        first = Resource(key: .albumPhotos(bookID, filter.keyPart), cache: cache) { () async throws(APIError) in
            try await fetch(nil)
        }
    }

    var items: [AlbumPhoto] { (first.value?.items ?? []) + more }
    private var cursor: String? { more.isEmpty ? first.value?.nextCursor : moreCursor }
    var hasMore: Bool { cursor != nil }

    /// 回到前台：第一页和往后翻过的都重读，翻过的不收起来。没读到就都不动。
    func reloadOnReturn() async {
        guard !more.isEmpty, !loadingMore else { return await reload() }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        await first.load()
        guard first.error == nil else { return }
        let again = await PagedReload.more(count: more.count, from: first.value?.nextCursor) { c throws(APIError) in
            let page = try await fetch(c)
            return (page.items, page.nextCursor)
        }
        guard before == resets else { return }
        more = again?.items ?? []
        moreCursor = again?.cursor
        moreError = nil
    }

    /// 重新读：只留第一页，后面的等滚到再取。
    func reload() async {
        await first.load()
        resets += 1
        more = []
        moreCursor = nil
        moreError = nil
    }

    func loadMore() async {
        guard let cursor, !loadingMore else { return }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        do {
            let page = try await fetch(cursor)
            guard before == resets else { return }
            more += page.items
            moreCursor = page.nextCursor
            moreError = nil
        } catch {
            moreError = error
        }
    }
}

enum AlbumWriteKind: Sendable {
    case move(AlbumPlace)
    case delete
    case restore
}

/// 打包下载什么：勾选的几张（领凭据），或者一个筛选（空的筛选是整本）。
enum AlbumZip: Sendable, Equatable {
    case ids([String])
    case filter(AlbumFilter)
}

/// 正在取一张原图：为了什么、到了百分之几。
struct AlbumFileWork: Equatable, Sendable {
    enum Kind: Sendable { case download, save }
    let kind: Kind
    var percent: Int
}

/// 第 4 段 B 的入口：选照片（从相册、拍照），选好的传到哪。
struct AlbumPickerRequest: Identifiable, Sendable {
    enum Source: Sendable { case library, camera }
    let id = UUID()
    let source: Source
    let place: AlbumPlace
}
