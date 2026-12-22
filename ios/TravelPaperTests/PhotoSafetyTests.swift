import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

enum PhotoSample {
    static func me(_ id: String = "me") -> String {
        #"{"id":"\#(id)","display_name":"阿树","avatar_url":null,"csrf_token":"tok"}"#
    }

    @MainActor
    static func env(_ t: FakeTransport, uploads: UploadStore? = nil, attachments: AttachmentStore? = nil,
                    transfer: FakeTransfer? = nil) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true), uploads: uploads, attachments: attachments,
                              transfer: transfer ?? FakeTransfer())
    }
}

/// 一台手机：磁盘上的附件队列留着，每次 `open` 像重开一次 App。
@MainActor
private struct Phone {
    let root = FileManager.default.temporaryDirectory.appending(path: "phone-\(UUID().uuidString)")
    var index: URL { root.appending(path: "index.json") }

    func open(_ t: FakeTransport, as person: String = "me") async -> AppEnvironment {
        let env = PhotoSample.env(t, attachments: AttachmentStore(root: root))
        // 自己再试的定时不走：测试不看真的钟。
        env.attachments.deps.later = { _, _ in {} }
        await login(env, t, as: person)
        return env
    }

    func login(_ env: AppEnvironment, _ t: FakeTransport, as person: String) async {
        t.reply("getMe", .init(status: 200, body: PhotoSample.me(person)))
        await env.session.refresh()
        env.wakeUploads()
    }

    /// 磁盘上记着的。
    var saved: [AttachmentItem] { AttachmentStore(root: root).load() ?? [] }
    /// 磁盘上的原件。
    var originals: Int {
        ((try? FileManager.default.contentsOfDirectory(atPath: root.appending(path: "files").path)) ?? []).count
    }
}

@Suite(.serialized) @MainActor struct AttachmentQueueTests {
    let png = LocalFile(data: EditBSample.png, name: "一.png")
    let jpeg = LocalFile(data: EditBSample.jpeg, name: "二.jpg")
    static let down = FakeTransport.Reply(status: 503, body: #"{"error":{"code":"unavailable","message":"x","details":{}}}"#)

    func posts(_ t: FakeTransport) -> [HTTPRequest] { t.requests.map(\.0).filter { $0.method == .post } }
    func key(_ r: HTTPRequest) -> String? { EditBSample.header(r, "Idempotency-Key") }
    func cs(_ r: HTTPRequest) -> String? { EditBSample.header(r, "X-Change-Set") }
    func ok(_ id: String = "a1", cs: String = "cs-1") -> FakeTransport.Reply {
        .init(status: 201, body: EditBSample.attachment(id), headers: ["X-Change-Set": cs])
    }

    /// 杀掉重开，回答丢失后重发：照片还在，同一个键再发一次，传好了才删原件。
    @Test func aKilledAppSendsThePhotoAgainWithTheSameKey() async throws {
        let phone = Phone(), before = FakeTransport()
        let env = await phone.open(before)
        before.failWith = URLError(.networkConnectionLost)
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([png])
        await eventually { uploads.entries.first?.status == .failed }
        #expect(uploads.entries.first?.note == "已存到手机，会自己接着传。")
        #expect(phone.saved.first?.firstSentAt != nil)

        let after = FakeTransport()
        after.reply("uploadAttachment", ok())
        let reopened = await phone.open(after)
        await eventually { reopened.attachments.items.isEmpty && reopened.toasts.current != nil }
        #expect(posts(after).count == 1)
        #expect(key(posts(after)[0]) == key(posts(before)[0]))
        #expect(after.requests.contains { $0.1?.contains("一.png") == true })
        #expect(reopened.toasts.current?.message == "放进待整理了")
        #expect(phone.saved.isEmpty)
        #expect(phone.originals == 0)
    }

    /// 一批里第二张的回答丢了，App 又被关掉：重开后带着原来的键和改动组再发。
    @Test func theChangeSetOfABatchSurvivesARelaunch() async throws {
        let phone = Phone(), before = FakeTransport()
        let env = await phone.open(before)
        before.reply("uploadAttachment", ok())
        before.reply("uploadAttachment", Self.down)
        AttachmentUploads(bookID: "b", target: nil, env: env).add([png, jpeg])
        await eventually { env.attachments.items.first?.state == .failed }
        let after = FakeTransport()
        after.reply("uploadAttachment", ok("a2"))
        let reopened = await phone.open(after)
        await eventually { reopened.attachments.items.isEmpty }
        #expect(posts(after).map(cs) == ["cs-1"])
        #expect(posts(after).map(key) == [key(posts(before)[1])])
    }

    /// 离开这本书：看它的那一页已经没有了，照样传完、出提示。
    @Test func leavingTheBookDoesNotStopIt() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        t.reply("uploadAttachment", ok())
        do {
            let uploads = AttachmentUploads(bookID: "b", target: .init(_type: .item, id: "i1"), env: env)
            uploads.add([png])
        }
        #expect(env.attachmentListeners.live.isEmpty)
        await eventually { env.toasts.current != nil }
        #expect(posts(t).count == 1)
        #expect(env.toasts.current?.message == "已加上")
        #expect(phone.originals == 0)
    }

    /// 登录过期、换了人、原来的人回来：别人在时不显示也不发，一份也不删；回来后用同一个键接着传。
    @Test func anExpiredLoginKeepsThePhotoForTheSamePerson() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        t.reply("uploadAttachment", .init(status: 401, body: #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#))
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([png])
        await eventually { env.session.state == .loggedOut }
        #expect(uploads.entries.isEmpty)
        #expect(phone.saved.count == 1 && phone.originals == 1)
        #expect(env.attachments.othersWaiting)

        await phone.login(env, t, as: "you")
        for _ in 0..<50 { await Task.yield() }
        #expect(posts(t).count == 1) // 不用别人的身份发
        #expect(uploads.entries.isEmpty)
        #expect(env.unsent(of: "you").isEmpty)
        #expect(phone.saved.count == 1 && phone.originals == 1)

        // 登录过期时正开着相机：拍下的记在打开相机的人名下。
        env.session.expired()
        uploads.add([jpeg])
        await eventually { phone.saved.count == 2 }
        #expect(phone.saved.allSatisfy { $0.owner == "me" })

        t.reply("uploadAttachment", ok())
        t.reply("uploadAttachment", ok("a2"))
        await phone.login(env, t, as: "me")
        await eventually { env.attachments.items.isEmpty }
        #expect(posts(t).count == 3)
        #expect(key(posts(t)[1]) == key(posts(t)[0]))
    }

    /// 磁盘满：不说「已存到手机」，字节留在内存里；腾出空间后重试就存下，再传。
    @Test func aFullDiskIsSaidPlainlyAndNothingIsDropped() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        env.network.setSystemOffline(true)
        let write = env.attachments.store.write
        env.attachments.store.write = { _, _ in throw CocoaError(.fileWriteOutOfSpace) }
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([png])
        await eventually { uploads.entries.first?.unsaved == true }
        let entry = try #require(uploads.entries.first)
        #expect(entry.note == "手机空间不够，没存下来。传好之前别关掉 App。")
        #expect(entry.canRetry)
        #expect(phone.saved.isEmpty && phone.originals == 0)

        env.attachments.store.write = write
        uploads.retry(entry.id)
        await eventually { uploads.entries.first?.unsaved == false && phone.saved.count == 1 }
        #expect(uploads.entries.first?.note == "已存到手机，待上传")
        #expect(phone.originals == 1)
        t.reply("uploadAttachment", ok())
        env.network.setSystemOffline(false)
        env.wakeUploads()
        await eventually { uploads.uploaded == ["a1"] }
        #expect(t.requests.contains { $0.1?.contains("一.png") == true })
    }

    /// 磁盘满但有网：从内存里直接传上去。
    @Test func aFullDiskWithANetworkStillUploads() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        env.attachments.store.write = { _, _ in throw CocoaError(.fileWriteOutOfSpace) }
        t.reply("uploadAttachment", ok())
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([png])
        await eventually { uploads.uploaded == ["a1"] }
        #expect(uploads.entries.isEmpty)
    }

    /// 一天多以前发出过、没等到回答：服务端可能不记得那个键了，不自己再发，由人决定。
    @Test func afterADayThePersonDecides() async throws {
        let phone = Phone(), before = FakeTransport()
        let env = await phone.open(before)
        before.reply("uploadAttachment", Self.down)
        AttachmentUploads(bookID: "b", target: nil, env: env).add([png])
        await eventually { env.attachments.items.first?.state == .failed }

        let after = FakeTransport()
        let reopened = PhotoSample.env(after, attachments: AttachmentStore(root: phone.root))
        reopened.attachments.deps.now = { Date().addingTimeInterval(24 * 3600) }
        await phone.login(reopened, after, as: "me")
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: reopened)
        await eventually { uploads.entries.first?.status == .check }
        #expect(posts(after).isEmpty)
        after.reply("uploadAttachment", ok())
        uploads.retry(try #require(uploads.entries.first?.id))
        await eventually { uploads.uploaded == ["a1"] }
        #expect(posts(after).count == 1)
    }

    /// 清单读不出来（重启后还没解锁、读盘出错）：不写、不清理；读得出来以后，两边的都在。
    @Test func anUnreadableIndexIsLeftAloneAndReadLater() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        env.network.setSystemOffline(true)
        AttachmentUploads(bookID: "b", target: nil, env: env).add([png])
        await eventually { phone.saved.count == 1 }
        let bytes = try Data(contentsOf: phone.index)
        // 原件放旧一点：清理要是跑了，会把它当成没人要的删掉。
        let folder = phone.root.appending(path: "files").appending(path: try #require(AttachmentStore.folder(phone.saved[0].file.path)))
        try FileManager.default.setAttributes([.modificationDate: Date().addingTimeInterval(-7200)], ofItemAtPath: folder.path)
        try FileManager.default.setAttributes([.posixPermissions: 0], ofItemAtPath: phone.index.path)

        let reopened = PhotoSample.env(t, attachments: AttachmentStore(root: phone.root))
        reopened.network.setSystemOffline(true)
        await phone.login(reopened, t, as: "me")
        #expect(reopened.attachments.store.unreadable)
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: reopened)
        uploads.add([jpeg])
        await eventually { uploads.entries.first?.unsaved == true }
        #expect(uploads.entries.first?.note == "没能存到手机。传好之前别关掉 App。")
        #expect(FileManager.default.fileExists(atPath: folder.path))

        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: phone.index.path)
        #expect(try Data(contentsOf: phone.index) == bytes)
        reopened.wakeUploads()
        await eventually { phone.saved.count == 2 }
        #expect(uploads.entries.map(\.file.name) == ["一.png", "二.jpg"])
        #expect(uploads.entries.allSatisfy { $0.note == "已存到手机，待上传" })
    }

    /// 这一批的改动组被撤回了（422 change_set_not_appendable）：后面的自己另开一组，换一个新的键。
    @Test func aRevertedChangeSetDoesNotBlockTheRest() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        t.reply("uploadAttachment", ok())
        t.reply("uploadAttachment", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"change_set_not_appendable"}}}"#))
        t.reply("uploadAttachment", ok("a2", cs: "cs-2"))
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add([png, jpeg])
        await eventually { uploads.uploaded.count == 2 }
        #expect(posts(t).map(cs) == [nil, "cs-1", nil])
        #expect(Set(posts(t).map(key)).count == 3)
    }

    /// 要放的那一项没有了（404）：待整理页也列出来，可以改放进待整理。
    @Test func aGoneTargetCanGoToTheInboxInstead() async throws {
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        t.reply("uploadAttachment", .init(status: 404, body: #"{"error":{"code":"not_found","message":"x","details":{}}}"#))
        AttachmentUploads(bookID: "b", target: .init(_type: .item, id: "gone"), env: env).add([png])
        let inbox = AttachmentUploads(bookID: "b", target: nil, env: env)
        await eventually { inbox.elsewhere.first?.canMoveToInbox == true }
        #expect(inbox.entries.isEmpty)
        t.reply("uploadAttachment", ok())
        inbox.moveToInbox(try #require(inbox.elsewhere.first?.id))
        await eventually { inbox.uploaded == ["a1"] }
        #expect(key(posts(t)[1]) != key(posts(t)[0]))
        #expect(t.requests.last { $0.0.method == .post }?.1?.contains("gone") == false)
    }

    /// 取不出来的报张数，取得出来的照常加进来。
    @Test func photosThatCouldNotBeTakenOutAreCounted() async throws {
        let good = NSItemProvider(item: EditBSample.jpeg as NSData, typeIdentifier: "public.jpeg")
        let bad = NSItemProvider(object: "不是图" as NSString)
        let picked = await AttachmentPhotoPicker.load([good, bad, bad])
        #expect(picked.files.count == 1)
        #expect(picked.failed == 2)
        let phone = Phone(), t = FakeTransport()
        let env = await phone.open(t)
        let uploads = AttachmentUploads(bookID: "b", target: nil, env: env)
        uploads.add(PickedFiles(failed: 2))
        #expect(uploads.pickFailed == 2 && !uploads.isEmpty)
        #expect(Copy.ios.uploads.pickFailed(2) == "有 2 张没取出来，没加进来。请再选一次。")
        let album = AlbumStore(bookID: "b", env: env, summary: ItineraryStore(bookID: "b", env: env).album, writer: FakePhotoLibrary())
        await album.addPicked([bad, bad], to: .day("2026-12-11"))
        #expect(album.pickFailed == 2 && album.uploads.isEmpty)
    }
}

@Suite(.serialized) @MainActor struct SignOutTests {
    /// 退出登录：照片和账一句话一起说；确认后删的就是说到的，别人的留着。
    @Test func oneWarningNamesBothAndDeletesExactlyThat() async throws {
        #expect(Unsent(photos: 0, expenses: 0).isEmpty)
        #expect(Unsent(photos: 0, expenses: 2).warning == "还有 2 笔账没同步，退出后会丢失。")
        #expect(Unsent(photos: 3, expenses: 0).warning == "还有 3 份照片或文件没传完，退出后会从这台手机上删掉。")
        #expect(Unsent(photos: 3, expenses: 2).warning == "还有 3 份照片或文件没传完、2 笔账没同步，退出后会从这台手机上删掉。")

        let t = FakeTransport()
        let album = UploadStore.make(inMemory: true), files = AttachmentStore.make(inMemory: true)
        let env = PhotoSample.env(t, uploads: album, attachments: files)
        env.network.setSystemOffline(true)
        t.reply("getMe", .init(status: 200, body: PhotoSample.me()))
        await env.session.refresh()
        let mine = try UploadSample.picked(album), theirs = try UploadSample.picked(album)
        env.uploads.add([mine], UploadSample.opts())
        env.uploads.add([theirs], UploadSample.opts(owner: "you"))
        let file = LocalFile(data: EditBSample.png, name: "一.png")
        env.attachments.add([file], bookID: "b", target: nil, owner: "me")
        env.attachments.add([file], bookID: "b", target: nil, owner: "you")
        await eventually { files.load()?.count == 2 }
        #expect(env.unsent(of: "me") == Unsent(photos: 2, expenses: 0))

        t.reply("logout", .init(status: 204, body: nil))
        await env.signOut("me")
        #expect(env.session.state == .loggedOut)
        #expect(env.unsent(of: "me").isEmpty)
        #expect(!album.exists(mine.file))
        #expect(album.exists(theirs.file))
        #expect(album.load()?.map(\.owner) == ["you"])
        #expect(files.load()?.map(\.owner) == ["you"])
    }
}

/// 图册的清单读不出来、有坏的条目（iOS 03 第 3 条的 `UploadStore` 一半）。
@Suite(.serialized) @MainActor struct UploadStoreSafetyTests {
    func saved(_ store: UploadStore, name: String = "IMG_0001.JPG") throws -> UploadItem {
        let file = try UploadSample.picked(store, name: name)
        return UploadItem(key: UploadQueue.newKey(), bookID: "b", owner: "me", file: file.file, name: file.name,
                          size: file.size, destination: UploadDestination())
    }

    func age(_ store: UploadStore, _ item: UploadItem) throws {
        let folder = store.url(try #require(item.file.flatMap(UploadStore.folder)))
        try FileManager.default.setAttributes([.modificationDate: Date().addingTimeInterval(-7200)], ofItemAtPath: folder.path)
    }

    @Test func anIndexThatCannotBeReadIsLeftAloneAndReadLater() async throws {
        let store = UploadStore.make(inMemory: true)
        let item = try saved(store)
        store.save([item])
        try age(store, item)
        let index = store.root.appending(path: "index.json")
        let bytes = try Data(contentsOf: index)
        try FileManager.default.setAttributes([.posixPermissions: 0], ofItemAtPath: index.path)
        let transfer = FakeTransfer(), t = FakeTransport()
        let q = UploadSample.queue(t, transfer, store: store)
        q.owner = { nil }
        q.add([try UploadSample.picked(store, name: "IMG_0002.JPG")], UploadSample.opts())
        // 系统说还在跑的那一个：还不知道是不是队列里的，不停它。
        q.start(running: [UploadQueue.tag(item.key, "content"), "gone.content"], stop: { transfer.cancel($0) })
        q.discardOwner("someone")
        #expect(transfer.cancelled.isEmpty)
        #expect(store.unreadable)
        #expect(store.exists(try #require(item.file)))
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: index.path)
        #expect(try Data(contentsOf: index) == bytes)
        q.wake()
        #expect(q.items.map(\.name) == ["IMG_0001.JPG", "IMG_0002.JPG"])
        #expect(store.load()?.count == 2)
        #expect(transfer.cancelled == ["gone.content"])
    }

    /// 一条坏的不带走别的：原样另存留底，它可能的原件也不清理；再开一次不会多存一份。
    @Test func aBrokenEntryIsSetAsideAndTheOthersStay() throws {
        let store = UploadStore.make(inMemory: true)
        let good = try saved(store), lost = try saved(store, name: "IMG_0009.JPG")
        store.save([good])
        try age(store, lost)
        let index = store.root.appending(path: "index.json")
        var list = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: index)) as? [Any])
        list.insert(["key": "坏的", "file": try #require(lost.file)], at: 0)
        try JSONSerialization.data(withJSONObject: list).write(to: index)
        for _ in 0..<2 {
            let q = UploadSample.queue(FakeTransport(), FakeTransfer(), store: store)
            #expect(q.items.map(\.key) == [good.key])
        }
        #expect(store.broken.count == 1)
        let kept = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: store.broken[0])) as? [[String: Any]])
        #expect(kept.map { $0["key"] as? String } == ["坏的"])
        #expect(store.load()?.map(\.key) == [good.key])
        #expect(store.exists(try #require(lost.file)))
    }

    /// 整个不是一份清单：另存留底，从空的开始，原件不清理。另存不成（空间不够）就当作读不出来，原样不动。
    @Test func aCorruptIndexIsSetAsideOrLeftAlone() throws {
        let store = UploadStore.make(inMemory: true)
        let item = try saved(store)
        try age(store, item)
        let index = store.root.appending(path: "index.json")
        let garbage = Data(#"[{"key":"#.utf8)
        try garbage.write(to: index)
        let write = store.write
        store.write = { _, _ in throw CocoaError(.fileWriteOutOfSpace) }
        #expect(store.load() == nil)
        #expect(!store.save([item]))
        #expect(try Data(contentsOf: index) == garbage)
        store.write = write
        #expect(UploadSample.queue(FakeTransport(), FakeTransfer(), store: store).items.isEmpty)
        #expect(!store.unreadable)
        #expect(try Data(contentsOf: try #require(store.broken.first)) == garbage)
        #expect(store.exists(try #require(item.file)))
    }

    @Test func aMissingIndexIsEmpty() {
        let store = UploadStore.make(inMemory: true)
        #expect(store.load() == [])
        #expect(!store.unreadable)
    }
}
