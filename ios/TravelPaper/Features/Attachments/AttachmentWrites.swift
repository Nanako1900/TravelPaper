import Foundation
import Observation

/// 选好的文件，和有几个没取出来（iCloud 上的下载不下来、格式读不了）：要报给人，不能悄悄少几张。
struct PickedFiles {
    var files: [LocalFile] = []
    var failed = 0
}

/// 一处（待整理、一项日程、一项预订、一笔账）的上传，网页 features/attachments/useUploads.ts：查过类型和大小、传不了的
/// 不离开手机，原因留在这里；能传的交给整个 App 的待传队列（`AttachmentQueue`：先存到手机上再传，离开这里也接着传）。
/// 一批是同一组改动，一个「撤回」全部拿回来。没有目标是我的待整理。
@MainActor
@Observable
final class AttachmentUploads {
    enum Status: Equatable, Sendable { case waiting, uploading, failed, rejected, check }

    struct Entry: Identifiable, Equatable {
        let id: String
        let file: AttachmentItem.File
        let status: Status
        /// 传不了、没传上的原因（中文）。
        var error: String?
        /// 存没存到手机上。只有真的写进去了才说「已存到手机」。
        var note: String?
        /// 没存到手机上（空间不够）：要人知道，可以再存一次。
        var unsaved = false
        /// 要放的地方没有了：可以改放进待整理。
        var canMoveToInbox = false

        /// 有「重试」：没传上的、没存下的。
        var canRetry: Bool { status == .failed || status == .check || (unsaved && status == .waiting) }
        var canDismiss: Bool { canRetry || status == .rejected }
    }

    let bookID: String
    let target: AttachmentTarget?
    /// 这里传好的（实体还没重新读时也先显示它们，网页 useAttachmentList 的 add）。
    private(set) var uploaded: [String] = []
    /// 最近一次选的里有几张没取出来。
    private(set) var pickFailed = 0
    private var rejected: [Entry] = []

    /// 传好一份之后（在页面上马上显示它，网页 onUploaded）。
    @ObservationIgnored var onUploaded: ((Attachment) -> Void)?
    /// 传好一份、撤回之后重新读受影响的东西（网页 refreshAttachments）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private let env: AppEnvironment
    /// 打开这里的人：正在拍的时候登录过期了，拍下的也记在这个人名下，再登录后接着传。
    @ObservationIgnored private let opener: String?

    init(bookID: String, target: AttachmentTarget?, env: AppEnvironment) {
        self.bookID = bookID
        self.target = target
        self.env = env
        opener = env.session.account?.id
        env.attachmentListeners.append(self)
    }

    private var queue: AttachmentQueue { env.attachments }
    private var key: AttachmentItem.Target? { target.map(AttachmentItem.Target.init) }

    /// 这里在路上的、没传上的，和传不了的。
    var entries: [Entry] {
        queue.mine.filter { $0.bookID == bookID && $0.target == key }.map(entry) + rejected
    }

    /// 这本书里别处的、要人管的（放在一项日程、一笔账上没传上）。那一处可能已经打不开了，所以待整理页也列出来。
    var elsewhere: [Entry] {
        queue.mine.filter { $0.bookID == bookID && $0.target != key }.map(entry).filter(\.canRetry)
    }

    /// 没有要显示的。
    var isEmpty: Bool { entries.isEmpty && pickFailed == 0 }
    var busy: Bool { entries.contains { $0.status == .uploading } }

    private func entry(_ item: AttachmentItem) -> Entry {
        let t = Copy.ios.uploads.self
        let unsaved = queue.unsaved[item.id]
        let stuck = unsaved == .diskFull || unsaved == .failed
        let note: String? = switch unsaved {
        case .writing: t.saving
        case .diskFull: t.diskFull
        case .failed: t.notSaved
        case nil: item.state == .waiting ? t.saved : nil
        }
        var entry: Entry
        if queue.sending == item.id {
            entry = Entry(id: item.id, file: item.file, status: .uploading)
        } else {
            switch item.state {
            case .waiting: entry = Entry(id: item.id, file: item.file, status: .waiting)
            case .check: entry = Entry(id: item.id, file: item.file, status: .check, error: t.check)
            case .failed:
                entry = Entry(id: item.id, file: item.file, status: .failed, error: item.error.map(reason))
                entry.canMoveToInbox = item.target != nil && item.error?.code == APIErrorCode.notFound.rawValue
            }
        }
        entry.note = note ?? (entry.status == .failed && item.error.map(AttachmentQueue.passing) == true ? t.keepsTrying : nil)
        entry.unsaved = stuck
        return entry
    }

    private func reason(_ f: AttachmentItem.Failure) -> String {
        f.code == AttachmentQueue.fileMissing ? Copy.ios.uploads.fileMissing
            : AttachmentAPI.failureText(f.apiError, offline: !env.network.isOnline)
    }

    /// 查过再排进去（拍的、选的）。
    func add(_ picked: PickedFiles) {
        pickFailed = picked.failed
        add(picked.files)
    }

    func add(_ files: [LocalFile]) {
        var good: [LocalFile] = []
        let owner = env.session.account?.id ?? opener
        for file in files {
            let problem = FileChecks.check(file)
                ?? (owner == nil ? ErrorText.text(for: APIError(status: 401, code: .unauthenticated, message: "")) : nil)
            guard let problem else {
                good.append(file)
                continue
            }
            rejected.append(Entry(id: UUID().uuidString, file: .init(path: "", name: file.name, mime: file.mime, size: file.data.count),
                                  status: .rejected, error: problem))
        }
        if let owner, !good.isEmpty { queue.add(good, bookID: bookID, target: key, owner: owner) }
    }

    func retry(_ id: String) { queue.retry(id) }
    func moveToInbox(_ id: String) { queue.moveToInbox(id) }

    /// 不传了（失败的、传不了的）。
    func dismiss(_ id: String) {
        rejected.removeAll { $0.id == id }
        queue.dismiss(id)
    }

    func clearPickFailed() { pickFailed = 0 }

    fileprivate func matches(_ item: AttachmentItem) -> Bool { bookID == item.bookID && key == item.target }

    fileprivate func took(_ attachment: Attachment) {
        if !uploaded.contains(attachment.id) { uploaded.append(attachment.id) }
        onUploaded?(attachment)
    }
}

/// 弱引用的一串：页面收起后自己就没了。
@MainActor
final class AttachmentListeners {
    private struct Box { weak var value: AttachmentUploads? }
    private var boxes: [Box] = []

    func append(_ u: AttachmentUploads) { boxes = boxes.filter { $0.value != nil } + [Box(value: u)] }
    var live: [AttachmentUploads] { boxes.compactMap(\.value) }
}

extension AppEnvironment {
    /// 队列传好了一份：告诉那一处，出「放进待整理了 · 撤回」，再重新读。那一处已经收起时，这本书开着的别处（待整理）去读。
    func attachmentDone(_ done: AttachmentQueue.Done) async {
        let item = done.item
        for u in attachmentListeners.live where u.matches(item) { u.took(done.attachment) }
        Haptics.success()
        let message = item.target != nil ? Copy.attachments.toast.uploaded
            : done.count > 1 ? Copy.ios.attachments.uploadedInboxMany(done.count) : Copy.ios.attachments.uploadedInboxOne
        toasts.show(message, undo: ChangeSets.undoAction(done.changeSet, bookID: item.bookID, env: self) { [weak self] in
            await self?.refreshAttachments(item)
        })
        await refreshAttachments(item)
    }

    private func refreshAttachments(_ item: AttachmentItem) async {
        let here = attachmentListeners.live.filter { $0.bookID == item.bookID }
        let exact = here.filter { $0.matches(item) }
        for u in exact.isEmpty ? Array(here.prefix(1)) : exact { await u.refresh?() }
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
