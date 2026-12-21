import Foundation
import Observation

/// 一处的上传（网页 features/attachments/useUploads.ts）：一次一份，按选的次序；查过类型和大小、传不了的不离开手机；
/// 失败的留着原因，可以重试或不传了。一批是同一组改动（第一份的 X-Change-Set 带给后面的），一个「撤回」全部拿回来。
/// 没有目标是我的待整理。传字节用内存里的原样字节（附件最大 20 MB），没有进度数字（见 PROGRESS 的假设）。
@MainActor
@Observable
final class AttachmentUploads {
    enum Status: Equatable, Sendable { case waiting, uploading, failed, rejected }

    struct Entry: Identifiable, Equatable {
        let id: Int
        let file: LocalFile
        var status: Status
        /// 传不了、没传上的原因（中文）。
        var error: String?
        /// 第一次发出时用的幂等键和改动组：重试时原样再用（api.md「幂等」：服务端其实收到了、只是回答没回来时，
        /// 同一个键取回第一次的结果，不会多出一份；键一样而改动组不一样会被拒绝，所以改动组也照旧）。
        var sent: (key: String, changeSet: String?)?

        static func == (a: Entry, b: Entry) -> Bool {
            a.id == b.id && a.file == b.file && a.status == b.status && a.error == b.error
                && a.sent?.key == b.sent?.key && a.sent?.changeSet == b.sent?.changeSet
        }
    }

    let bookID: String
    let target: AttachmentTarget?
    private(set) var entries: [Entry] = []
    /// 这里传好的（实体还没重新读时也先显示它们，网页 useAttachmentList 的 add）。
    private(set) var uploaded: [String] = []

    /// 传好一份之后（在页面上马上显示它，网页 onUploaded）。
    @ObservationIgnored var onUploaded: ((Attachment) -> Void)?
    /// 传好一份、撤回之后重新读受影响的东西（网页 refreshAttachments）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private let env: AppEnvironment
    @ObservationIgnored private var running = false
    @ObservationIgnored private var batch: (changeSet: String?, count: Int) = (nil, 0)
    @ObservationIgnored private var nextID = 0

    init(bookID: String, target: AttachmentTarget?, env: AppEnvironment) {
        self.bookID = bookID
        self.target = target
        self.env = env
    }

    var busy: Bool { entries.contains { $0.status == .uploading } }

    /// 查过再排进去（拍的、选的）。
    func add(_ files: [LocalFile]) {
        guard !files.isEmpty else { return }
        for file in files {
            nextID += 1
            let problem = FileChecks.check(file)
            entries.append(Entry(id: nextID, file: file, status: problem == nil ? .waiting : .rejected, error: problem))
        }
        Task { await pump() }
    }

    func retry(_ id: Int) {
        update(id) {
            $0.status = .waiting
            $0.error = nil
        }
        Task { await pump() }
    }

    /// 不传了（失败的、传不了的）。
    func dismiss(_ id: Int) { entries.removeAll { $0.id == id } }

    private func update(_ id: Int, _ change: (inout Entry) -> Void) {
        guard let i = entries.firstIndex(where: { $0.id == id }) else { return }
        change(&entries[i])
    }

    private func pump() async {
        guard !running else { return }
        running = true
        while let next = entries.first(where: { $0.status == .waiting }) { await upload(next) }
        running = false
        batch = (nil, 0)
    }

    private func upload(_ entry: Entry) async {
        let sent = entry.sent ?? (APIClient.idempotencyKey(), batch.changeSet)
        update(entry.id) {
            $0.status = .uploading
            $0.sent = sent
        }
        guard let api = env.api else {
            update(entry.id) {
                $0.status = .failed
                $0.error = ErrorText.text(for: APIError.network, offline: true)
            }
            return
        }
        do {
            let (attachment, cs) = try await AttachmentAPI.upload(api: api, bookID: bookID, file: entry.file, target: target,
                                                                  changeSet: sent.changeSet, key: sent.key)
            entries.removeAll { $0.id == entry.id }
            if !uploaded.contains(attachment.id) { uploaded.append(attachment.id) }
            batch = (batch.changeSet ?? cs, batch.count + 1)
            Haptics.success()
            let t = Copy.attachments.toast.self
            let message = target != nil ? t.uploaded
                : batch.count > 1 ? Copy.ios.attachments.uploadedInboxMany(batch.count) : Copy.ios.attachments.uploadedInboxOne
            let refresh = refresh
            env.toasts.show(message, undo: ChangeSets.undoAction(batch.changeSet, bookID: bookID, env: env) {
                await refresh?()
            })
            onUploaded?(attachment)
            await refresh?()
        } catch {
            update(entry.id) {
                $0.status = .failed
                $0.error = AttachmentAPI.failureText(error, offline: !env.network.isOnline)
            }
        }
    }
}

/// 删一个附件或一张配图（网页 useRemoveAttachment）：带看到的版本，进回收站，提示里能撤回。版本冲突时留着对方的版本
/// （`conflict`），由人选「用对方的」或者「还是删掉」；其他错误一句中文。
@MainActor
@Observable
final class AttachmentRemoval {
    let bookID: String
    private(set) var conflict: Attachment?
    private(set) var error: String?
    private(set) var busy = false

    /// 换上对方的版本（版本冲突时）：放进附件的缓存，之后显示、再删都用它。
    @ObservationIgnored var putTheirs: ((Attachment) -> Void)?
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
    }

    @discardableResult
    func remove(_ attachment: Attachment, message: String = Copy.attachments.toast.removed) async -> Bool {
        guard !busy else { return false }
        guard let api = env.api else {
            error = ErrorText.text(for: APIError.network, offline: true)
            return false
        }
        reset()
        busy = true
        defer { busy = false }
        do {
            let cs = try await AttachmentAPI.delete(api: api, bookID: bookID, attachment: attachment)
            Haptics.success()
            let refresh = refresh
            env.toasts.show(message, undo: ChangeSets.undoAction(cs, bookID: bookID, env: env) { await refresh?() })
            await refresh?()
            return true
        } catch {
            if error.isConflict, let theirs = error.current(as: Attachment.self) {
                putTheirs?(theirs)
                conflict = theirs
            } else {
                self.error = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
            return false
        }
    }

    func reset() {
        conflict = nil
        error = nil
    }
}
