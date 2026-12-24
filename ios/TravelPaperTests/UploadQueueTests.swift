import Foundation
import Testing
@testable import TravelPaper

/// 一个用假步骤的队列（网页 uploadQueue.test.ts 的 setup）：`log` 按次序记下每一步，时钟和定时器是假的。
@MainActor
final class QueueHarness {
    static let book = "b1"
    static let me = "m1"

    var log: [String] = []
    var clock = Date(timeIntervalSince1970: 1)
    var timers: [(at: Date, fn: @MainActor () -> Void, id: Int)] = []
    var online = true
    var n = 0
    var stopped: [String] = []
    let store: UploadStore
    var deps: UploadDeps!
    var queue: UploadQueue!

    init(saved: [UploadItem] = [], store: UploadStore = .make(inMemory: true),
         _ over: (QueueHarness, inout UploadDeps) -> Void = { _, _ in }) {
        self.store = store
        var deps = UploadDeps(
            hash: { url in "\(url.lastPathComponent)-sha" },
            facts: { _, _ in PhotoFacts(preview: PreparedPreview(width: 400, height: 300)) },
            register: { [self] _, body throws(APIError) in
                log.append("register \(body.filename)")
                n += 1
                return (try QueueHarness.photo("p\(n)", name: body.filename), false)
            },
            putContent: { [self] _, id, _, _, progress throws(APIError) in
                log.append("content \(id)")
                progress(5)
            },
            putPreview: { [self] _, id, _, _ throws(APIError) in log.append("preview \(id)") },
            complete: { [self] _, id throws(APIError) in
                log.append("complete \(id)")
                return try QueueHarness.photo(id, state: "ready")
            },
            cancel: { [self] _, p throws(APIError) in log.append("cancel \(p.id)") },
            stopTransfer: { [self] tag in stopped.append(tag) },
            online: { [self] in online },
            now: { [self] in clock },
            later: { [self] seconds, fn in
                let id = timers.count + Int.random(in: 0..<1_000_000)
                timers.append((clock.addingTimeInterval(seconds), fn, id))
                return { [weak self] in self?.timers.removeAll { $0.id == id } }
            },
            changed: { [self] _ in log.append("changed") })
        over(self, &deps)
        self.deps = deps
        store.save(saved)
        queue = UploadQueue(store: store, deps: deps)
        queue.owner = { Self.me }
    }

    static func photo(_ id: String, name: String? = nil, state: String = "uploading") throws(APIError) -> AlbumPhoto {
        do {
            return try decodeSchema(AlbumSample.photo(id, by: me, date: nil, filename: name ?? "\(id).jpg",
                                                      preview: "pending", mime: "application/octet-stream",
                                                      sha: String(repeating: "a", count: 64), size: 10, state: state))
        } catch {
            throw APIError(status: 0, code: .unknown, message: "bad sample")
        }
    }

    static func file(_ name: String, size: Int = 10, mime: String? = "image/jpeg") -> PickedFile {
        PickedFile(file: "f-\(name)/\(name)", name: name, size: size, mime: mime)
    }

    func add(_ files: PickedFile...) {
        queue.add(files, UploadAddOptions(bookID: Self.book, owner: Self.me, destination: UploadDestination(date: "2099-01-02"),
                                          maxFileBytes: 1000))
    }

    /// 让排着的任务都走一遍（假的步骤都不真的等）。
    func flush() async {
        for _ in 0..<60 { await Task.yield() }
    }

    func tick(_ seconds: TimeInterval) async {
        clock = clock.addingTimeInterval(seconds)
        let due = timers.filter { $0.at <= clock }
        timers.removeAll { $0.at <= clock }
        for t in due { t.fn() }
        await flush()
    }

    var status: [UploadStatus] { queue.items.map(\.status) }
    var registers: Int { log.filter { $0.hasPrefix("register") }.count }
}

/// 照着网页 uploadQueue.test.ts 一条一条来。
@Suite @MainActor struct UploadQueueTests {
    typealias H = QueueHarness

    @Test func registersSendsTheOriginalThenOurPreviewThenCompletes() async {
        let t = H()
        t.add(H.file("a.heic"))
        await t.flush()
        #expect(t.log == ["register a.heic", "content p1", "preview p1", "complete p1", "changed"])
        #expect(t.status == [.done])
    }

    @Test func sendsNoPreviewWhenThePhoneCannotDecodeTheFileAndStillCompletes() async {
        let t = H { _, d in d.facts = { _, _ in PhotoFacts() } }
        t.add(H.file("a.dng", mime: nil))
        await t.flush()
        #expect(t.log == ["register a.dng", "content p1", "complete p1", "changed"])
    }

    @Test func registersOnlyAsManyPhotosAsItUploadsAtOnceThenTheNextOnes() async {
        var releases: [CheckedContinuation<Void, Never>] = []
        let t = H { h, d in
            d.putContent = { _, id, _, _, _ throws(APIError) in
                h.log.append("content \(id)")
                await withCheckedContinuation { releases.append($0) }
            }
        }
        t.add(H.file("1.jpg"), H.file("2.jpg"), H.file("3.jpg"), H.file("4.jpg"), H.file("5.jpg"))
        await t.flush()
        #expect(t.registers == UploadQueue.maxParallel)
        #expect(t.status == [.uploading, .uploading, .queued, .queued, .queued])
        releases.removeFirst().resume()
        await t.flush()
        #expect(t.registers == UploadQueue.maxParallel + 1)
        for r in releases { r.resume() }
        releases = []
        await t.flush()
        for r in releases { r.resume() }
        releases = []
        await t.flush()
        for r in releases { r.resume() }
        await t.flush()
    }

    @Test func skipsAPhotoAlreadyInTheAlbumAndSaysWhenIHadDeletedIt() async {
        let t = H { _, d in
            d.register = { _, body throws(APIError) in
                (try H.photo("old", state: body.filename == "gone.jpg" ? "deleted" : "ready"), true)
            }
        }
        t.add(H.file("dup.jpg"), H.file("gone.jpg"))
        await t.flush()
        #expect(t.status == [.skipped, .skipped])
        #expect(t.queue.items.map(\.wasDeleted) == [false, true])
        #expect(!t.log.contains { $0.hasPrefix("content") })
    }

    @Test func goesOnWithMyUnfinishedRegistrationWhenTheSameBytesAreRegisteredAgain() async {
        let t = H { _, d in d.register = { _, _ throws(APIError) in (try H.photo("kept"), true) } }
        t.add(H.file("a.jpg"))
        await t.flush()
        #expect(t.log == ["content kept", "preview kept", "complete kept", "changed"])
    }

    @Test func waitsRetryAfterWhenTheServerIsBusyWithoutCountingATry() async {
        var busy = true
        let t = H { _, d in
            d.putContent = { _, _, _, _, _ throws(APIError) in
                if busy {
                    busy = false
                    throw APIError(status: 429, code: .albumBusy, message: "album busy", retryAfter: 7)
                }
            }
        }
        t.add(H.file("a.jpg"))
        await t.flush()
        let item = t.queue.items[0]
        #expect(item.status == .waiting)
        #expect(item.wait == UploadWait(reason: .busy, until: t.clock.addingTimeInterval(7)))
        #expect(item.attempts == 0)
        await t.tick(6)
        #expect(t.status == [.waiting])
        await t.tick(1)
        #expect(t.status == [.done])
    }

    @Test func triesAgainByItselfAfterNoAnswerSlowerEachTimeThenStopsWithRetry() async {
        let t = H { _, d in d.putContent = { _, _, _, _, _ throws(APIError) in throw APIError.network } }
        t.add(H.file("a.jpg"))
        await t.flush()
        for s in [2.0, 5, 15, 30, 60] {
            #expect(t.status == [.waiting])
            await t.tick(s)
        }
        let item = t.queue.items[0]
        #expect(item.status == .failed)
        #expect(item.retryable == true)
        #expect(t.registers == 1) // 登记一直用同一个
    }

    @Test func retriesAFailedPhotoWithTheSameRegistration() async {
        var fail = true
        let t = H { h, d in
            d.complete = { _, id throws(APIError) in
                if fail { throw APIError(status: 500, code: .internal, message: "internal") }
                h.log.append("complete \(id)")
                return try H.photo(id, state: "ready")
            }
        }
        t.add(H.file("a.jpg"))
        await t.flush()
        for s in [2.0, 5, 15, 30, 60] { await t.tick(s) }
        #expect(t.status == [.failed])
        fail = false
        t.queue.retry(t.queue.items[0].key)
        await t.flush()
        #expect(t.status == [.done])
        #expect(t.registers == 1)
    }

    @Test func waitsForTheNetworkWhenOfflineKeepsTheQueueAndGoesOnWhenItIsBack() async {
        let t = H { _, d in d.register = { _, _ throws(APIError) in throw APIError.network } }
        t.online = false
        t.add(H.file("a.jpg"), H.file("b.jpg"))
        await t.flush()
        #expect(t.queue.items.map(\.wait?.reason) == [.offline, .offline])
        #expect(t.store.load()?.map(\.name) == ["a.jpg", "b.jpg"])
        // 网络回来：接着传（网页 wake）。
        t.deps.register = { _, body throws(APIError) in (try H.photo("p-\(body.filename)", name: body.filename), false) }
        t.queue.deps = t.deps
        t.online = true
        t.queue.wake()
        await t.flush()
        #expect(t.status == [.done, .done])
        #expect(t.store.load() == [])
    }

    @Test func stopsOnAFullAlbumAndARefusedFileWithWhatTheServerSaid() async {
        let t = H { _, d in
            d.register = { _, body throws(APIError) in
                if body.filename == "full.jpg" {
                    throw APIError(status: 409, code: .albumFull, message: "album full",
                                   details: Data(#"{"used_bytes":90,"limit_bytes":100}"#.utf8))
                }
                return (try H.photo("p"), false)
            }
            d.putContent = { _, _, _, _, _ throws(APIError) in
                throw APIError(status: 422, code: .unsupportedAlbumFile, message: "unsupported album file")
            }
        }
        t.add(H.file("full.jpg"), H.file("odd.xyz"))
        await t.flush()
        let full = t.queue.items[0], odd = t.queue.items[1]
        #expect(full.error == UploadFailure(.albumFull, used: 90, limit: 100))
        #expect(full.retryable == true)
        #expect(odd.error == UploadFailure(.unsupportedAlbumFile))
        #expect(odd.retryable == false)
        #expect(t.log.contains("cancel p")) // 被拒的登记不占着空间
    }

    @Test func refusesVideosAndFilesOverTheLimitBeforeReadingThem() async {
        let t = H()
        t.add(H.file("clip.mov", mime: "video/quicktime"), H.file("huge.jpg", size: 2000))
        await t.flush()
        #expect(t.queue.items.map(\.error?.apiCode) == [.videoNotSupported, .payloadTooLarge])
        #expect(t.queue.items[1].error == UploadFailure(.payloadTooLarge, limit: 1000, size: 2000))
        #expect(t.log.isEmpty)
    }

    @Test func waitsForARegistrationSlotOnReservationLimitWhileOthersUpload() async {
        var releases: [CheckedContinuation<Void, Never>] = []
        var refuse = true
        let t = H { h, d in
            d.register = { _, body throws(APIError) in
                if body.filename == "2.jpg" && refuse {
                    refuse = false
                    throw APIError(status: 409, code: .uploadReservationLimit, message: "upload reservation limit")
                }
                return (try H.photo(body.filename), false)
            }
            d.putContent = { _, id, _, _, _ throws(APIError) in
                await withCheckedContinuation { releases.append($0) }
                h.log.append(id)
            }
        }
        t.add(H.file("1.jpg"), H.file("2.jpg"))
        await t.flush()
        #expect(t.queue.items[1].wait?.reason == .reservation)
        releases.removeFirst().resume()
        await t.flush()
        #expect(t.queue.items[1].status == .uploading)
        for r in releases { r.resume() }
        await t.flush()
    }

    @Test func saysSoWhenTheRegistrationLimitIsReachedAndNothingElseIsUploading() async {
        let t = H { _, d in
            d.register = { _, _ throws(APIError) in
                throw APIError(status: 409, code: .uploadReservationLimit, message: "upload reservation limit")
            }
        }
        t.add(H.file("1.jpg"))
        await t.flush()
        #expect(t.queue.items[0].error?.apiCode == .uploadReservationLimit)
    }

    @Test func registersAgainWhenTheRegistrationWasCleanedUpAndResendsAfterChecksumMismatch() async {
        var completes = 0
        let t = H { _, d in
            d.complete = { _, id throws(APIError) in
                completes += 1
                if completes == 1 { throw APIError(status: 404, code: .notFound, message: "not found") }
                if completes == 2 { throw APIError(status: 422, code: .checksumMismatch, message: "checksum mismatch") }
                return try H.photo(id, state: "ready")
            }
        }
        t.add(H.file("a.jpg"))
        await t.flush()
        #expect(t.status == [.done])
        #expect(t.registers == 2)
        #expect(t.log.filter { $0.hasPrefix("content") }.count == 3)
    }

    @Test func remembersWhatIsLeftAcrossARelaunchAndGoesOnWhenTheSameFileIsPickedAgain() async throws {
        // 上次的这一张：副本没有了（手机清掉了），服务端的登记还在。
        var saved = UploadItem(key: "k", bookID: H.book, owner: H.me, file: "gone/a.jpg", name: "a.jpg", size: 10,
                               destination: UploadDestination(date: "2099-01-02", itemID: "i1"), status: .uploading)
        saved.photo = try H.photo("p9")
        saved.sha256 = "a.jpg-sha"
        let t = H(saved: [saved])
        #expect(t.status == [.needsFile])
        #expect(t.queue.items[0].photo?.id == "p9")
        t.add(H.file("a.jpg"))
        await t.flush()
        #expect(t.status == [.done])
        #expect(t.queue.items.count == 1)
        #expect(t.log.first == "content p9") // 接着用那个登记，没有再登记
    }

    /// 传到一半换了人，就算没有先 `pause`：后面的几步不用新的人的身份走；原来的人回来后接着，不重新登记、不重传原件。
    @Test func neverGoesOnUnderAnotherAccountMidway() async {
        var me: String? = H.me
        let t = H { t, d in
            d.putContent = { _, id, _, _, _ throws(APIError) in
                t.log.append("content \(id)")
                me = "someone-else"
            }
        }
        t.queue.owner = { me }
        t.add(H.file("a.jpg"))
        await t.flush()
        #expect(t.log == ["register a.jpg", "content p1"])
        #expect(t.status == [.queued])
        me = H.me
        t.queue.wake()
        await t.flush()
        #expect(t.log == ["register a.jpg", "content p1", "preview p1", "complete p1", "changed"])
        #expect(t.status == [.done])
    }

    @Test func cancelsTheRegistrationWhenAPhotoIsRemovedFromTheQueue() async {
        let t = H { _, d in
            d.putContent = { _, _, _, _, _ throws(APIError) in
                try? await Task.sleep(for: .seconds(3600))
            }
        }
        t.add(H.file("a.jpg"))
        await t.flush()
        let key = t.queue.items[0].key
        await t.queue.remove(key)
        #expect(t.queue.items.isEmpty)
        #expect(t.log.contains("cancel p1"))
        #expect(t.stopped.contains(UploadQueue.tag(key, "content"))) // 后台的传输也停下
    }
}

/// 网页 uploadQueue.test.ts 的 registerBody。
@Suite @MainActor struct RegisterBodyTests {
    func item(_ destination: UploadDestination) -> UploadItem {
        var i = UploadItem(key: "k", bookID: "b1", owner: "m1", file: "f/a.heic", name: "a.heic", size: 10,
                           destination: destination, mime: "image/heic")
        i.takenAt = Date(timeIntervalSince1970: 4_070_919_600) // 2099-01-02T03:00:00Z
        return i
    }

    @Test func sendsTheItemAloneTheSizeForThePlaceholderAndTheDeclaredType() throws {
        let body = UploadQueue.registerBody(item(UploadDestination(date: "2099-01-02", itemID: "i1")),
                                            sha256: String(repeating: "f", count: 64),
                                            preview: PreparedPreview(width: 300, height: 400))
        #expect(body.filename == "a.heic")
        #expect(body.size == 10)
        #expect(body.sha256 == String(repeating: "f", count: 64))
        #expect(body.takenAt == Date(timeIntervalSince1970: 4_070_919_600))
        #expect(body.itemId == "i1")
        #expect(body.date == nil)
        #expect(body.declaredMime == "image/heic")
        #expect(body.width == 300 && body.height == 400)
        let json = String(decoding: try JSONEncoder().encode(body), as: UTF8.self)
        #expect(!json.contains("\"date\""))
    }

    @Test func leavesOutASizeTheContractWouldRefuse() {
        let body = UploadQueue.registerBody(item(UploadDestination()), sha256: String(repeating: "f", count: 64),
                                            preview: PreparedPreview(width: 2100, height: 100))
        #expect(body.width == nil)
        #expect(body.date == nil)
    }

    @Test func dayOnlyAndADeclaredTypeTheContractWouldRefuse() {
        var i = item(UploadDestination(date: "2099-01-03"))
        i.mime = "image/heic; x"
        let body = UploadQueue.registerBody(i, sha256: "x", preview: nil)
        #expect(body.date == "2099-01-03")
        #expect(body.itemId == nil)
        #expect(body.declaredMime == nil)
        #expect(body.width == nil)
    }
}

/// 网页 uploadErrors.ts 的判断和 uploadText.ts 的话。
@Suite struct UploadErrorTests {
    @Test func classifiesLikeTheWeb() {
        let c = { (e: APIError, step: UploadErrors.Step, tries: Int) in
            UploadErrors.classify(e, step: step, tries: tries, online: true)
        }
        #expect(c(APIError.network, .content, 0) == .wait(.network, seconds: 2, countsAsTry: true))
        #expect(UploadErrors.classify(APIError.network, step: .content, tries: 0, online: false)
            == .wait(.offline, seconds: nil, countsAsTry: false))
        #expect(c(APIError.network, .content, 5) == .fail(UploadFailure(.network), retryable: true))
        #expect(c(APIError(status: 429, code: .rateLimited, message: "", retryAfter: 900), .register, 0)
            == .wait(.busy, seconds: 120, countsAsTry: false))
        #expect(c(APIError(status: 429, code: .uploadInProgress, message: ""), .content, 0)
            == .wait(.busy, seconds: 5, countsAsTry: false))
        #expect(c(APIError(status: 404, code: .notFound, message: ""), .register, 0)
            == .fail(UploadFailure(.notFound), retryable: true))
        #expect(c(APIError(status: 422, code: .checksumMismatch, message: ""), .content, 2)
            == .fail(UploadFailure(.checksumMismatch), retryable: true))
        #expect(c(APIError(status: 422, code: .videoNotSupported, message: ""), .register, 0)
            == .fail(UploadFailure(.videoNotSupported), retryable: false, cancelRegistration: false))
        #expect(c(APIError(status: 409, code: .bookArchived, message: ""), .complete, 0)
            == .fail(UploadFailure(.bookArchived), retryable: true), "和网页不同：不能重试的会删掉原件")
        let full = APIError(status: 422, code: .ruleViolation, message: "", details: Data(#"{"rule":"storage_quota_exceeded"}"#.utf8))
        #expect(c(full, .register, 0) == .fail(UploadFailure(.ruleViolation, rule: "storage_quota_exceeded"), retryable: true))
        #expect(UploadText.error(UploadFailure(.ruleViolation, rule: "storage_quota_exceeded"))
            == Copy.ruleMessages.storage_quota_exceeded)
        #expect(UploadErrors.classify(CancellationError(), step: .content, tries: 0, online: true) == .aborted)
        #expect(UploadErrors.classify(CocoaError(.fileReadNoSuchFile), step: .register, tries: 0, online: true)
            == .fail(UploadFailure(.unknown), retryable: true))
    }

    @Test func saysWhyAPhotoStoppedInChinese() {
        #expect(UploadText.error(UploadFailure(.albumFull, used: 90_000_000, limit: 100_000_000))
            == "图册满了（已用 90 MB，上限 100 MB），删掉一些再传。")
        #expect(UploadText.error(UploadFailure(.albumFull)) == "图册满了，删掉一些再传。")
        #expect(UploadText.error(UploadFailure(.payloadTooLarge)) == "这张太大了，超过了单张的上限。")
        #expect(UploadText.error(UploadFailure(.uploadReservationLimit)).hasPrefix("没传完的照片太多了"))
        var item = UploadItem(key: "k", bookID: "b", owner: "m", file: nil, name: "a.jpg", size: 200, destination: .init())
        item.status = .uploading
        item.loaded = 100
        #expect(UploadText.status(item, now: Date()) == "正在上传 50%")
        item.status = .waiting
        let now = Date(timeIntervalSince1970: 100)
        item.wait = UploadWait(reason: .busy, until: now.addingTimeInterval(6.2))
        #expect(UploadText.status(item, now: now) == "服务器忙，7 秒后再试")
        item.wait = UploadWait(reason: .offline, until: nil)
        #expect(UploadText.status(item, now: now) == "没有网络，连上后自动接着传")
        item.status = .skipped
        item.wasDeleted = true
        #expect(UploadText.status(item, now: now).hasPrefix("这张你删过"))
    }
}
