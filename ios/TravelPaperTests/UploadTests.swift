import CryptoKit
import Foundation
import HTTPTypes
import ImageIO
import Network
import Testing
import UniformTypeIdentifiers
@testable import TravelPaper

/// 假的后台会话：记下每一次开始的传输（和那一刻文件里的字节），按名字接上「系统说还在跑」的那几个。
@MainActor
final class FakeTransfer: FileTransfer {
    struct Started {
        let tag: String
        let request: URLRequest
        let bytes: Data
    }

    /// 系统说还在跑的（App 重开前开始的）：`put` 同名时不再开一个，直接等它的结果。
    var running: [String: TransferResult] = [:]
    var started: [Started] = []
    var cancelled: [String] = []
    /// 留着不回答的（像一个还在路上的上传）。
    var hold: Set<String> = []
    private var held: [String: CheckedContinuation<TransferResult, Never>] = [:]
    var reply: (String) -> TransferResult = { _ in .response(status: 204, body: Data(), retryAfter: nil, requestID: nil) }

    func put(_ request: URLRequest, file: URL, tag: String, progress: @escaping @MainActor (Int) -> Void) async
        -> TransferResult {
        if let result = running.removeValue(forKey: tag) { return result }
        let bytes = (try? Data(contentsOf: file)) ?? Data()
        started.append(Started(tag: tag, request: request, bytes: bytes))
        progress(bytes.count / 2)
        if hold.contains(where: { tag.hasSuffix($0) }) {
            return await withCheckedContinuation { held[tag] = $0 }
        }
        return reply(tag)
    }

    func cancel(_ tag: String) {
        cancelled.append(tag)
        held.removeValue(forKey: tag)?.resume(returning: .cancelled)
    }

    func runningTags() async -> [String] { Array(running.keys) }

    var onUnclaimed: (@MainActor (_ tag: String, _ result: TransferResult) -> Bool)?

    /// 系统在后台送来一个传完的结果，而没有 `put` 在等它（像 `BackgroundTransfer` 那样先交给队列，它不接就留着）。
    @discardableResult
    func finishUnwatched(_ tag: String, _ result: TransferResult) -> Bool {
        if onUnclaimed?(tag, result) == true { return true }
        running[tag] = result
        return false
    }

    func resumeHeld(_ tag: String, _ result: TransferResult) { held.removeValue(forKey: tag)?.resume(returning: result) }

    func content(_ i: Int = 0) -> Started? { started.filter { $0.tag.hasSuffix(".content") }.dropFirst(i).first }
    func preview() -> Started? { started.first { $0.tag.hasSuffix(".preview") } }
}

/// 等到条件成立（真的读文件、算摘要在别的线程上），最多 5 秒。
@MainActor
func eventually(_ condition: () -> Bool) async {
    for _ in 0..<500 where !condition() { try? await Task.sleep(for: .milliseconds(10)) }
}

/// App 在不在后台，和真的开始了几个传输。
@MainActor
private final class Phase {
    var background = true
    var started = 0
}

/// 本机的一个小服务器：收下一个带 Content-Length 的请求，回答 204。给真的后台会话用。
@MainActor
final class PutServer {
    private let listener: NWListener
    private(set) var requests = 0
    /// 最近一个请求的请求行和头。
    private(set) var lastHead = ""
    var url: URL { URL(string: "http://127.0.0.1:\(listener.port?.rawValue ?? 0)/content")! }

    init() async throws {
        let parameters = NWParameters.tcp
        parameters.requiredInterfaceType = .loopback
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { [weak self] connection in
            connection.start(queue: .main)
            MainActor.assumeIsolated { self?.read(connection, Data()) }
        }
        listener.start(queue: .main)
        await eventually { (listener.port?.rawValue ?? 0) != 0 && listener.state == .ready }
    }

    func stop() { listener.cancel() }

    private func read(_ connection: NWConnection, _ before: Data) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65536) { [weak self] data, _, done, error in
            MainActor.assumeIsolated {
                guard let self else { return }
                let all = before + (data ?? Data())
                if Self.complete(all) {
                    self.requests += 1
                    self.lastHead = String(decoding: all, as: UTF8.self).components(separatedBy: "\r\n\r\n")[0]
                    let reply = Data("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n".utf8)
                    connection.send(content: reply, completion: .contentProcessed { _ in connection.cancel() })
                } else if done || error != nil {
                    connection.cancel()
                } else {
                    self.read(connection, all)
                }
            }
        }
    }

    private static func complete(_ data: Data) -> Bool {
        guard let end = data.range(of: Data("\r\n\r\n".utf8)) else { return false }
        let head = String(decoding: data[..<end.lowerBound], as: UTF8.self).lowercased()
        let length = head.components(separatedBy: "\r\n").first { $0.hasPrefix("content-length:") }
            .flatMap { Int($0.dropFirst(15).trimmingCharacters(in: .whitespaces)) } ?? 0
        return data.distance(from: end.upperBound, to: data.endIndex) >= length
    }
}

enum UploadSample {
    static let sha = String(repeating: "a", count: 64)

    static func register(_ t: FakeTransport, id: String = "p1", state: String = "uploading", status: Int = 201) {
        t.reply("registerAlbumPhoto", .init(status: status, body: AlbumSample.photo(id, date: nil, preview: "pending",
                                                                                 mime: "application/octet-stream", state: state)))
    }

    static func complete(_ t: FakeTransport, id: String = "p1") {
        t.reply("completeAlbumPhoto", .init(status: 200, body: AlbumSample.photo(id, date: nil, preview: "pending")))
    }

    /// 一个真的接口客户端（假的传输层）和假的后台会话组成的队列，登录的是 `me`。
    @MainActor
    static func queue(_ t: FakeTransport, _ transfer: FakeTransfer, store: UploadStore = .make(inMemory: true),
                      owner: String = "me") -> UploadQueue {
        let q = UploadQueue(store: store, deps: .live(api: makeAPI(t), transfer: transfer,
                                                      network: NetworkState(startMonitoring: false)))
        q.owner = { owner }
        q.adopt(transfer)
        return q
    }

    /// 画一张图写到 `store` 里（像相册选好、复制进来的那样）。
    @MainActor
    static func picked(_ store: UploadStore, name: String = "IMG_0001.JPG", type: UTType = .jpeg) throws -> PickedFile {
        let data = try #require(SamplePhotos.make(width: 640, height: 480, rgb: (120, 170, 210), type: type, landscape: true,
                                                  taken: "2026:12:11 10:00:00+09:00"))
        let path = store.newFilePath(name: name)
        try data.write(to: store.url(path))
        return PickedFile(file: path, name: name, size: data.count, mime: type.preferredMIMEType)
    }

    static func opts(book: String = "b", owner: String = "me") -> UploadAddOptions {
        UploadAddOptions(bookID: book, owner: owner, destination: UploadDestination(), maxFileBytes: nil)
    }

    static func hex(_ data: Data) -> String { SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined() }

    static func json(_ text: String?) -> [String: Any] {
        (try? JSONSerialization.jsonObject(with: Data((text ?? "").utf8))) as? [String: Any] ?? [:]
    }
}

// MARK: - 原件逐字节不变、预览

@Suite(.serialized) @MainActor struct UploadBytesTests {
    /// 相册给的文件 → 复制进队列 → 后台会话传出去的字节，和原文件逐字节相同（SHA-256），也和登记时报的摘要相同。
    @Test func theUploadedBytesAreTheOriginalByteForByte() async throws {
        // 一张 HEIC（模拟器编不了 HEIC 时用 JPEG），带 EXIF 的拍摄时刻；放在一个临时文件里，像相册给的那样。
        let heic = SamplePhotos.make(width: 640, height: 480, rgb: (90, 140, 200), type: .heic, landscape: true,
                                     taken: "2026:12:11 10:00:00+09:00")
        let type: UTType = heic == nil ? .jpeg : .heic
        let data = try #require(heic ?? SamplePhotos.make(width: 640, height: 480, rgb: (90, 140, 200), type: .jpeg,
                                                          landscape: true, taken: "2026:12:11 10:00:00+09:00"))
        let dir = FileManager.default.temporaryDirectory.appending(path: "picker-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let original = dir.appending(path: "IMG_0042.\(type.preferredFilenameExtension!)")
        try data.write(to: original)

        // 走 PHPicker 之后的那一段：NSItemProvider 的文件表示 → 复制进队列的文件夹。
        let store = UploadStore.make(inMemory: true)
        let provider = try #require(NSItemProvider(contentsOf: original))
        let files = await PickedImport.load([provider], store: store)
        let file = try #require(files.first)
        #expect(file.name.hasSuffix(type.preferredFilenameExtension!))
        #expect(file.mime == type.preferredMIMEType)
        #expect(try Data(contentsOf: store.url(file.file)) == data)

        let t = FakeTransport()
        UploadSample.register(t)
        UploadSample.complete(t)
        let transfer = FakeTransfer()
        let q = UploadSample.queue(t, transfer, store: store)
        q.add([file], UploadSample.opts())
        await eventually { q.items.first?.status == .done }
        #expect(q.items.first?.status == .done)

        let sent = try #require(transfer.content())
        #expect(UploadSample.hex(sent.bytes) == UploadSample.hex(data))
        #expect(sent.bytes == data)
        let (_, body) = try #require(t.requests.first { $0.0.path?.hasSuffix("/album/photos") == true })
        let registered = UploadSample.json(body)
        #expect(registered["sha256"] as? String == UploadSample.hex(data))
        #expect(registered["size"] as? Int == data.count)
        #expect(registered["declared_mime"] as? String == type.preferredMIMEType)
        #expect(registered["taken_at"] as? String == "2026-12-11T01:00:00.000Z")
        #expect(registered["width"] as? Int == 640 && registered["height"] as? Int == 480)
        #expect(sent.request.httpMethod == "PUT")
        #expect(sent.request.url?.path() == "/api/v1/books/b/album/photos/p1/content")
        #expect(sent.request.value(forHTTPHeaderField: "Content-Type") == "application/octet-stream")
        #expect(sent.request.url?.query() == nil) // 凭据不进地址

        // 预览：在 complete 之前，JPEG。
        let preview = try #require(transfer.preview())
        #expect(preview.request.value(forHTTPHeaderField: "Content-Type") == "image/jpeg")
        #expect(preview.request.url?.path() == "/api/v1/books/b/album/photos/p1/preview")
        let source = try #require(CGImageSourceCreateWithData(preview.bytes as CFData, nil))
        #expect(CGImageSourceGetType(source) as String? == UTType.jpeg.identifier)
        let order = t.requests.compactMap { $0.0.path }
        #expect(order.last?.hasSuffix("/complete") == true)
        // 传好之后副本删掉。
        #expect(!FileManager.default.fileExists(atPath: store.url(file.file).path))
    }

    @Test func previewIsAJPEGWithinTheContractsLimits() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "preview-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let big = dir.appending(path: "big.jpg")
        try #require(SamplePhotos.make(width: 4000, height: 3000, rgb: (200, 120, 80), type: .jpeg, landscape: true))
            .write(to: big)
        let out = dir.appending(path: "k/preview.jpg")
        let facts = await UploadFiles.facts(of: big, previewTo: out)
        let preview = try #require(facts.preview)
        // 占位用原件摆正后的尺寸；预览本身长边 2048。
        #expect(preview.width == 4000 && preview.height == 3000)
        let bytes = try Data(contentsOf: out)
        #expect(bytes.count <= UploadFiles.previewMaxBytes)
        let source = try #require(CGImageSourceCreateWithData(bytes as CFData, nil))
        #expect(CGImageSourceGetType(source) as String? == UTType.jpeg.identifier)
        let props = try #require(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
        #expect(props[kCGImagePropertyPixelWidth] as? Int == 2048)
        #expect(props[kCGImagePropertyPixelHeight] as? Int == 1536)
        #expect(props[kCGImagePropertyExifDictionary] == nil || (props[kCGImagePropertyExifDictionary] as? [CFString: Any])?[kCGImagePropertyExifDateTimeOriginal] == nil)
    }

    @Test func previewIsUprightAndSmallPhotosAreNotUpscaled() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "preview-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let rotated = dir.appending(path: "r.jpg")
        // 存的是 400×300，EXIF 说要转 90 度（方向 6）。
        try #require(SamplePhotos.make(width: 400, height: 300, rgb: (10, 20, 30), type: .jpeg, orientation: 6))
            .write(to: rotated)
        let out = dir.appending(path: "k/preview.jpg")
        let facts = await UploadFiles.facts(of: rotated, previewTo: out)
        #expect(facts.preview == PreparedPreview(width: 300, height: 400))
        let source = try #require(CGImageSourceCreateWithURL(out as CFURL, nil))
        let props = try #require(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
        #expect(props[kCGImagePropertyPixelWidth] as? Int == 300)
        #expect(props[kCGImagePropertyPixelHeight] as? Int == 400)
    }

    @Test func noPreviewForWhatCannotBeDecodedOrIsTooLong() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "preview-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let raw = dir.appending(path: "DSC_0001.DNG")
        try Data("not really a raw file".utf8).write(to: raw)
        let none = await UploadFiles.facts(of: raw, previewTo: dir.appending(path: "a/preview.jpg"))
        #expect(none == PhotoFacts())
        let long = dir.appending(path: "long.png")
        try #require(SamplePhotos.make(width: 2100, height: 100, rgb: (1, 2, 3))).write(to: long)
        let tooLong = await UploadFiles.facts(of: long, previewTo: dir.appending(path: "b/preview.jpg"))
        #expect(tooLong.preview == nil)
        #expect(UploadFiles.previewSize(width: 100, height: 50) == (100, 50))
        #expect(UploadFiles.previewSize(width: 8000, height: 2000) == (2048, 512))
    }

    @Test func sha256IsStreamedOverTheWholeFile() async throws {
        let url = FileManager.default.temporaryDirectory.appending(path: "sha-\(UUID().uuidString)")
        let data = Data((0..<(3 << 20)).map { UInt8($0 % 251) }) // 3 MB：分好几块读
        try data.write(to: url)
        #expect(try await UploadFiles.sha256(of: url) == UploadSample.hex(data))
    }

    @Test func fileNamesKeepTheOriginalAndDropWhatTheContractRefuses() {
        #expect(PickedImport.fileName(suggested: "IMG_0001", fileURL: URL(fileURLWithPath: "/t/IMG_0001.HEIC"), type: .heic)
            == "IMG_0001.HEIC")
        #expect(PickedImport.fileName(suggested: "IMG_0002", fileURL: nil, type: .jpeg) == "IMG_0002.jpeg")
        #expect(PickedImport.fileName(suggested: nil, fileURL: URL(fileURLWithPath: "/t/x.png"), type: .png) == "x.png")
        #expect(PickedImport.safeName("a/b\u{202E}c\u{7}.jpg", ext: "jpg") == "abc.jpg")
        #expect(PickedImport.safeName("..", ext: "jpg") == "photo.jpg")
    }
}

// MARK: - 后台会话：重开 App、错误

@Suite(.serialized) @MainActor struct UploadRelaunchTests {
    /// 传原件传到一半 App 被系统收回：重开后队列从手机上读回来，按名字接上系统还在传的那一个，不再登记、不再传一次，
    /// 只 complete 一次。
    @Test func relaunchMidUploadSendsNothingTwice() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        UploadSample.register(t)
        let first = FakeTransfer()
        first.hold = [".content"]
        let q1 = UploadSample.queue(t, first, store: store)
        q1.add([try UploadSample.picked(store)], UploadSample.opts())
        await eventually { first.content() != nil }
        let key = try #require(q1.items.first?.key)
        #expect(q1.items.first?.status == .uploading)
        #expect(store.load()?.first?.photo?.id == "p1") // 登记已经存在手机上

        // 「重开」：新的队列读同一个文件夹；系统说这个传输还在，而且已经传完了（204）。
        let second = FakeTransfer()
        second.running[UploadQueue.tag(key, "content")] = .response(status: 204, body: Data(), retryAfter: nil, requestID: nil)
        let q2 = UploadSample.queue(t, second, store: store)
        #expect(q2.items.map(\.status) == [.queued])
        UploadSample.complete(t)
        var stopped: [String] = []
        q2.start(running: await second.runningTags()) { stopped.append($0) }
        await eventually { q2.items.first?.status == .done }
        #expect(q2.items.first?.status == .done)
        #expect(stopped.isEmpty)
        #expect(second.content() == nil) // 没有再传一次原件
        #expect(second.preview() != nil)
        let paths = t.requests.compactMap { $0.0.path }
        #expect(paths.filter { $0.hasSuffix("/album/photos") }.count == 1)
        #expect(paths.filter { $0.hasSuffix("/complete") }.count == 1)
        #expect(store.load() == [])
    }

    /// 没有在跑的传输（上次还没开始、或者系统没留下）：重开后用同一个登记再传一次原件（服务端收齐了会回 204，不会多一条）。
    @Test func relaunchWithoutARunningTransferResendsWithTheSameRegistration() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        UploadSample.register(t)
        let first = FakeTransfer()
        first.hold = [".content"]
        let q1 = UploadSample.queue(t, first, store: store)
        q1.add([try UploadSample.picked(store)], UploadSample.opts())
        await eventually { first.content() != nil }

        let second = FakeTransfer()
        let q2 = UploadSample.queue(t, second, store: store)
        UploadSample.complete(t)
        var stopped: [String] = []
        // 一个不认识的传输（已经放弃的那一张留下的）停掉。
        q2.start(running: ["uold.content"]) { stopped.append($0) }
        await eventually { q2.items.first?.status == .done }
        #expect(stopped == ["uold.content"])
        #expect(second.content()?.bytes == first.content()?.bytes)
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/album/photos") == true }.count == 1)
    }

    /// 原件在后台传完了，系统在后台重开 App（还不知道谁登录，队列不动）送来结果：马上记在手机上。App 之后又被收回，
    /// 再打开时不再传一次原件，只传预览、complete。队列正在走这一张时，结果留给它自己的那一次 `put`。
    @Test func aTransferFinishedWhileNobodyWaitsIsRememberedAcrossAnotherRelaunch() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        UploadSample.register(t)
        let first = FakeTransfer()
        first.hold = [".content"]
        let q1 = UploadSample.queue(t, first, store: store)
        q1.add([try UploadSample.picked(store)], UploadSample.opts())
        await eventually { first.content() != nil }
        let key = try #require(q1.items.first?.key)
        let tag = UploadQueue.tag(key, "content")
        let ok = TransferResult.response(status: 204, body: Data(), retryAfter: nil, requestID: nil)
        #expect(q1.transferFinished(tag: tag, result: ok) == false) // 正在走这一张：留给它的 put

        // 系统在后台重开 App：还不知道是谁登录。
        let second = FakeTransfer()
        let q2 = UploadSample.queue(t, second, store: store)
        q2.owner = { nil }
        q2.start(running: []) { _ in }
        let busy = TransferResult.response(status: 429, body: Data(), retryAfter: 5, requestID: nil)
        #expect(second.finishUnwatched(tag, busy) == false) // 没传好的不接
        #expect(second.finishUnwatched(tag, ok))
        #expect(store.load()?.first?.contentSent == true)
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/album/photos") == true }.count == 1)

        // 又被收回；人打开 App。
        let third = FakeTransfer()
        UploadSample.complete(t)
        let q3 = UploadSample.queue(t, third, store: store)
        q3.start(running: await third.runningTags()) { _ in }
        await eventually { q3.items.first?.status == .done }
        #expect(q3.items.first?.status == .done)
        #expect(third.content() == nil) // 原件没有再传一次
        #expect(third.preview() != nil)
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/album/photos") == true }.count == 1)
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/complete") == true }.count == 1)
    }

    /// 系统的「后台事件处理完了」回调只调一次：会话先说完、回调后到也一样。
    @Test func theSystemsBackgroundCompletionHandlerIsCalledOnceWhicheverArrivesFirst() {
        let events = BackgroundSessionEvents()
        var calls: [String] = []
        events.store("a") { calls.append("a") }
        events.finish("a")
        #expect(calls == ["a"])
        events.finish("a2") // 事件先处理完了
        #expect(calls == ["a"])
        events.store("a2") { calls.append("a2") }
        #expect(calls == ["a", "a2"])
        events.finish("a2")
        events.finish("a")
        #expect(calls == ["a", "a2"])
    }

    /// 真的后台会话：没人等的结果先交给队列；队列不接的留着，下一个同名的 `put` 直接拿到，不再开一个传输。
    @Test func theBackgroundSessionHandsResultsNobodyWaitsForToTheQueueFirst() async throws {
        let transfer = BackgroundTransfer(identifier: "tests.\(UUID().uuidString)")
        defer { transfer.invalidate() }
        var offered: [String] = []
        transfer.onUnclaimed = { tag, _ in
            offered.append(tag)
            return tag.hasSuffix(".content")
        }
        let failed = TransferResult.response(status: 500, body: Data(), retryAfter: nil, requestID: nil)
        transfer.finish("k.preview", failed)
        transfer.finish("k.content", .response(status: 204, body: Data(), retryAfter: nil, requestID: nil))
        #expect(offered == ["k.preview", "k.content"])
        let request = URLRequest(url: try #require(URL(string: "http://127.0.0.1:9/x")))
        let result = await transfer.put(request, file: URL(fileURLWithPath: "/nonexistent"), tag: "k.preview") { _ in }
        #expect(result == failed)
        #expect(await transfer.runningTags().isEmpty)
    }

    /// 在后台开始的传输被系统压着不发：回到前台后重新开始，马上传完，只到服务器一次；前台开始的不动。
    @Test func aTransferTheSystemHoldsIsRestartedInTheForeground() async throws {
        let server = try await PutServer()
        defer { server.stop() }
        let app = Phase()
        let transfer = BackgroundTransfer(identifier: "tests.\(UUID().uuidString)", grace: .milliseconds(200),
                                          inBackground: { app.background })
        defer { transfer.invalidate() }
        transfer.willStart = { task in
            app.started += 1
            // 系统压着的：一小时以后才开始。
            if app.background { task.earliestBeginDate = Date().addingTimeInterval(3600) }
        }
        let file = FileManager.default.temporaryDirectory.appending(path: "held-\(UUID().uuidString)")
        try Data(repeating: 7, count: 4096).write(to: file)
        defer { try? FileManager.default.removeItem(at: file) }
        var request = URLRequest(url: server.url)
        request.httpMethod = "PUT"
        let sent = request
        let result = Task { await transfer.put(sent, file: file, tag: "k.content") { _ in } }
        await eventually { app.started == 1 }
        // 还在后台：什么也不做。
        transfer.becameActive()
        try await Task.sleep(for: .milliseconds(600))
        #expect(app.started == 1)
        #expect(server.requests == 0)

        app.background = false
        transfer.becameActive()
        #expect(await result.value == .response(status: 204, body: Data(), retryAfter: nil, requestID: nil))
        #expect(app.started == 2)
        #expect(server.requests == 1)
        #expect(await transfer.runningTags().isEmpty)

        // 前台开始的不重新开始。
        let direct = await transfer.put(sent, file: file, tag: "k.preview") { _ in }
        #expect(direct == .response(status: 204, body: Data(), retryAfter: nil, requestID: nil))
        #expect(app.started == 3)
        #expect(server.requests == 2)
    }

    @Test func aBusyServerAnsweringTheBackgroundPutWaitsRetryAfter() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        UploadSample.register(t)
        let transfer = FakeTransfer()
        transfer.reply = { _ in
            .response(status: 429, body: Data(#"{"error":{"code":"album_busy","message":"busy","details":{}}}"#.utf8),
                      retryAfter: 7, requestID: nil)
        }
        let q = UploadSample.queue(t, transfer, store: store)
        q.add([try UploadSample.picked(store)], UploadSample.opts())
        await eventually { q.items.first?.status == .waiting }
        #expect(q.items.first?.wait?.reason == .busy)
        let until = try #require(q.items.first?.wait?.until)
        #expect(abs(until.timeIntervalSinceNow - 7) < 2)
        #expect(q.items.first?.attempts == 0)
    }

    @Test func aBackgroundPutAnswering401EndsTheSession() async throws {
        let t = FakeTransport()
        let auth = NoAuth()
        let api = APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: auth, session: .shared,
                            network: NetworkState(startMonitoring: false), transport: t)
        var expired = false
        api.events.onExpired = { expired = true }
        let transfer = FakeTransfer()
        transfer.reply = { _ in
            .response(status: 401, body: Data(#"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#.utf8),
                      retryAfter: nil, requestID: nil)
        }
        let file = FileManager.default.temporaryDirectory.appending(path: "x-\(UUID().uuidString)")
        try Data("x".utf8).write(to: file)
        await #expect(throws: APIError.self) {
            try await api.putFile("/api/v1/books/b/album/photos/p/content", file: file,
                                  contentType: "application/octet-stream", tag: "k.content", transfer: transfer)
        }
        #expect(expired)
        #expect(await auth.invalidated == 1)
    }
}

// MARK: - 按人、清掉

@Suite(.serialized) @MainActor struct UploadOwnerTests {
    func saved(_ store: UploadStore, owner: String, book: String = "b") throws -> UploadItem {
        let file = try UploadSample.picked(store)
        return UploadItem(key: UploadQueue.newKey(), bookID: book, owner: owner, file: file.file, name: file.name,
                          size: file.size, destination: UploadDestination())
    }

    /// 换了人登录：不显示、不发，但留着；原来的人再登录就接着传（iOS 03 第 2 条，原来是删掉）。
    @Test func anotherPersonsPhotosAreNeverSentNorShownButStay() async throws {
        let store = UploadStore.make(inMemory: true)
        let mine = try saved(store, owner: "a")
        store.save([mine])
        let t = FakeTransport()
        let transfer = FakeTransfer()
        let q = UploadSample.queue(t, transfer, store: store, owner: "b")
        q.pause(except: "b")
        q.wake()
        for _ in 0..<50 { await Task.yield() }
        #expect(t.requests.isEmpty) // 不用 b 的身份替 a 传
        #expect(q.mine(book: "b", owner: "b").isEmpty)
        #expect(q.mine(book: "b", owner: nil).isEmpty)
        #expect(q.unsent(owner: "b").isEmpty)
        #expect(q.othersWaiting)
        #expect(transfer.cancelled.contains(UploadQueue.tag(mine.key, "content"))) // 还在路上的也停下
        #expect(store.load()?.map(\.key) == [mine.key])
        #expect(store.exists(try #require(mine.file)))
        UploadSample.register(t)
        UploadSample.complete(t)
        q.owner = { "a" }
        q.wake()
        await eventually { q.items.first?.status == .done }
        #expect(transfer.content() != nil)
    }

    /// 传到一半登录过期：停下，原件和登记留着；同一个人再登录，从停下的那一步接着传，不重新登记。
    @Test func anExpiredLoginStopsAndTheSamePersonGoesOn() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: PhotoSample.me()))
        let transfer = FakeTransfer()
        transfer.hold = [".content"]
        let env = PhotoSample.env(t, uploads: store, transfer: transfer)
        await env.session.refresh()
        UploadSample.register(t)
        let picked = try UploadSample.picked(store)
        env.uploads.add([picked], UploadSample.opts())
        await eventually { transfer.content() != nil }
        env.session.expired()
        #expect(env.uploads.items.map(\.status) == [.queued])
        #expect(store.exists(picked.file))
        #expect(store.load()?.first?.photo?.id == "p1")
        transfer.hold = []
        UploadSample.complete(t)
        t.reply("getMe", .init(status: 200, body: PhotoSample.me()))
        await env.session.refresh()
        env.wakeUploads()
        await eventually { env.uploads.items.first?.status == .done }
        #expect(t.requests.filter { $0.0.method == .post && $0.0.path?.hasSuffix("/album/photos") == true }.count == 1)
        #expect(!store.exists(picked.file))
    }

    /// 后台传的时候服务端说登录过期（401）：不是「没传上」，还在队列里等同一个人登录。
    @Test func aPutAnswering401LeavesThePhotoWaiting() async throws {
        let store = UploadStore.make(inMemory: true)
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: PhotoSample.me()))
        let transfer = FakeTransfer()
        transfer.reply = { _ in
            .response(status: 401, body: Data(#"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#.utf8),
                      retryAfter: nil, requestID: nil)
        }
        let env = PhotoSample.env(t, uploads: store, transfer: transfer)
        await env.session.refresh()
        UploadSample.register(t)
        env.uploads.add([try UploadSample.picked(store)], UploadSample.opts())
        await eventually { env.session.state == .loggedOut }
        #expect(env.uploads.items.map(\.status) == [.queued])
        #expect(store.load()?.count == 1)
    }

    /// 上一版写下的清单（字段和日期的样子不变）照样读得出来。
    @Test func readsTheIndexWrittenByTheVersionBefore() throws {
        let store = UploadStore.make(inMemory: true)
        let old = """
        [{"attempts":0,"bookID":"b","contentSent":false,"destination":{"date":"2026-12-11"},"file":"f1/IMG_0001.JPG",
        "key":"u1","livePhoto":false,"loaded":0,"mime":"image/jpeg","name":"IMG_0001.JPG","owner":"me","prepared":true,
        "previewSent":false,"sha256":"aa","size":10,"status":"waiting","takenAt":1796950800000,"wasDeleted":false,
        "wait":{"reason":"network","until":1796950800000}}]
        """
        try Data(old.utf8).write(to: store.root.appending(path: "index.json"))
        let item = try #require(store.load()?.first)
        #expect(item.key == "u1" && item.status == .waiting)
        #expect(item.takenAt == Date(timeIntervalSince1970: 1_796_950_800))
        #expect(store.broken.isEmpty)
    }

    /// 选好、复制进来，还没加进队列 App 就被收回了的副本：下次启动时删掉；队列里的原件和预览留着。
    @Test func copiesThatNeverMadeItIntoTheQueueAreRemovedAtLaunch() throws {
        let store = UploadStore.make(inMemory: true)
        let kept = try saved(store, owner: "me")
        let preview = store.url(UploadStore.previewPath(kept.key))
        try FileManager.default.createDirectory(at: preview.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data("jpeg".utf8).write(to: preview)
        store.save([kept])
        let orphan = try UploadSample.picked(store, name: "IMG_0002.JPG")
        let old = store.url(try #require(UploadStore.folder(orphan.file)))
        let keptFolder = store.url(try #require(kept.file.flatMap(UploadStore.folder)))
        for folder in [old, keptFolder, preview.deletingLastPathComponent()] {
            try FileManager.default.setAttributes([.modificationDate: Date().addingTimeInterval(-7200)], ofItemAtPath: folder.path)
        }
        let fresh = try UploadSample.picked(store, name: "IMG_0003.JPG") // 正在复制的：不动
        _ = UploadSample.queue(FakeTransport(), FakeTransfer(), store: store, owner: "someone-else")
        #expect(FileManager.default.fileExists(atPath: store.url(try #require(kept.file)).path))
        #expect(FileManager.default.fileExists(atPath: preview.path))
        #expect(!FileManager.default.fileExists(atPath: store.url(orphan.file).path))
        #expect(!FileManager.default.fileExists(atPath: old.path))
        #expect(FileManager.default.fileExists(atPath: store.url(fresh.file).path))
    }

    @Test func aRestartedQueueKeepsFailedRetryableOnesAndForgetsMissingFiles() throws {
        let store = UploadStore.make(inMemory: true)
        var failed = try saved(store, owner: "me")
        failed.status = .failed
        failed.retryable = true
        failed.error = UploadFailure(.albumFull)
        var gone = try saved(store, owner: "me")
        store.removeFiles(of: gone)
        gone.status = .uploading
        let q = UploadSample.queue(FakeTransport(), FakeTransfer(), store: store)
        store.save([failed, gone])
        let reopened = UploadQueue(store: store, deps: q.deps)
        #expect(reopened.items.map(\.status) == [.failed, .needsFile])
        #expect(reopened.items[1].file == nil)
    }
}

// MARK: - 图册页看到的

@Suite(.serialized) @MainActor struct AlbumUploadStoreTests {
    @Test func leftOverHidesWhatIsQueuedAndTheAlbumReloadsAfterEachPhoto() async throws {
        let t = FakeTransport()
        t.reply("getMe", .init(status: 200, body: #"{"id":"me","display_name":"阿树","avatar_url":null,"csrf_token":"tok"}"#))
        let transfer = FakeTransfer()
        transfer.hold = [".content"]
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                                 cache: LocalCache.make(inMemory: true), transfer: transfer)
        await env.session.refresh()
        let album = AlbumStore(bookID: "b", env: env, summary: ItineraryStore(bookID: "b", env: env).album,
                               writer: FakePhotoLibrary())
        UploadSample.register(t)
        album.add([try UploadSample.picked(env.uploads.store)], to: .day("2026-12-11"))
        await eventually { transfer.content() != nil }
        #expect(album.uploads.count == 1)
        let (_, body) = try #require(t.requests.first { $0.0.path?.hasSuffix("/album/photos") == true })
        #expect(UploadSample.json(body)["date"] as? String == "2026-12-11")

        t.reply("listAlbumPhotos", .init(status: 200, body: AlbumSample.list([
            AlbumSample.photo("p1", state: "uploading"), AlbumSample.photo("p2", state: "uploading"),
        ])))
        await album.pending.load()
        #expect(album.leftOver.map(\.id) == ["p2"])

        // 传完：图册重新读（网页 setAlbumChangedHandler）。
        let before = t.requests.count
        UploadSample.complete(t)
        let key = try #require(album.uploads.first?.key)
        transfer.hold = []
        // 放开那个还在路上的原件。
        transfer.finishHeld(UploadQueue.tag(key, "content"))
        await eventually { album.uploads.first?.status == .done }
        await eventually { t.requests.dropFirst(before).contains { $0.0.path?.hasSuffix("/album") == true } }
        #expect(t.requests.dropFirst(before).contains { $0.0.path?.hasSuffix("/album") == true })
    }
}

extension FakeTransfer {
    /// 让一个留着的传输以 204 结束。
    func finishHeld(_ tag: String) {
        resumeHeld(tag, .response(status: 204, body: Data(), retryAfter: nil, requestID: nil))
    }
}
