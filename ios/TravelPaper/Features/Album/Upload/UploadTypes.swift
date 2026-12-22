import Foundation

/// 上传队列里一张照片走到哪一步（网页 features/album/uploadTypes.ts 的 UploadStatus）。
/// 步骤照 api.md：登记 → 传原件 → 传我们做的 JPEG 预览（解得开就传）→ complete。
enum UploadStatus: String, Codable, Sendable {
    /// 等空位（一次最多传两张）。
    case queued
    /// 读文件：算 SHA-256，解得开时做一张 JPEG 预览。
    case preparing
    case registering
    /// 传原件：`loaded` / `size` 字节。
    case uploading
    /// 传预览、complete。
    case finishing
    /// 过一会儿自己再试：见 `wait`。
    case waiting
    case done
    /// 图册里已经有这张（我传过同样的字节），或者我删过它：什么也没传。
    case skipped
    /// 停下了；`error` 说为什么，`retryable` 说「重试」有没有用。
    case failed
    /// 记得这一张，但手机上的文件没有了：重新选这张就接着传。
    case needsFile
}

enum UploadWaitReason: String, Codable, Sendable {
    case offline, network, busy, reservation
}

/// 为什么停下（服务端的错误码，`album_full` / `payload_too_large` 带上字节数）。
struct UploadFailure: Codable, Equatable, Sendable {
    var code: String
    var used: Int?
    var limit: Int?
    var size: Int?
    /// `rule_violation` 的规则名（例如存储空间不够）。
    var rule: String?

    init(_ code: APIErrorCode, used: Int? = nil, limit: Int? = nil, size: Int? = nil, rule: String? = nil) {
        self.code = code.rawValue
        self.rule = rule
        self.used = used
        self.limit = limit
        self.size = size
    }

    var apiCode: APIErrorCode { APIErrorCode(rawValue: code) ?? .unknown }
}

struct UploadWait: Codable, Equatable, Sendable {
    var reason: UploadWaitReason
    /// 到这一刻再试；nil：等网络回来、等有空位。
    var until: Date?
}

/// 传到哪（契约 AlbumDestination 去掉 null）：景点决定它的那一天，只有日期就归到那一天，都没有就按拍摄时间。
struct UploadDestination: Codable, Equatable, Sendable {
    var date: String?
    var itemID: String?

    init(date: String? = nil, itemID: String? = nil) {
        self.date = date
        self.itemID = itemID
    }

    init(_ place: AlbumPlace) {
        switch place {
        case .item(let date, let itemID): self.init(date: date, itemID: itemID)
        case .day(let date): self.init(date: date)
        case .auto, .unsorted: self.init()
        }
    }
}

/// 我们从原件做的 JPEG 预览（存在这张照片自己的文件夹里），和原件摆正后的尺寸（登记时的占位）。
struct PreparedPreview: Codable, Equatable, Sendable {
    /// 相对 `UploadStore.files` 的路径（队列填）。
    var file: String?
    var width: Int
    var height: Int

    init(file: String? = nil, width: Int, height: Int) {
        self.file = file
        self.width = width
        self.height = height
    }
}

/// 读原件读出来的：预览（解不开是 nil）和拍摄时刻（EXIF 里有带时区的时刻才有）。
struct PhotoFacts: Equatable, Sendable {
    var preview: PreparedPreview?
    var takenAt: Date?

    init(preview: PreparedPreview? = nil, takenAt: Date? = nil) {
        self.preview = preview
        self.takenAt = takenAt
    }
}

/// 队列里的一张（网页 UploadItem）。整个存在手机上（`UploadStore`），原件的字节另存成文件。
struct UploadItem: Codable, Equatable, Sendable, Identifiable {
    let key: String
    let bookID: String
    /// 选这张的人（登录的账号）：别人在这台手机上看不到、也不会替他传。
    let owner: String
    /// 原件在手机上的副本（相对 `UploadStore.files`）。nil：文件没有了。
    var file: String?
    let name: String
    let size: Int
    let destination: UploadDestination
    /// 相册给的类型（`declared_mime`）。
    var mime: String?
    var status: UploadStatus
    var loaded: Int
    var sha256: String?
    var takenAt: Date?
    /// 读过原件了（预览可能是 nil：解不开）。
    var prepared = false
    var preview: PreparedPreview?
    var previewSent = false
    /// 登记（每次重试都用它）。
    var photo: AlbumPhoto?
    var contentSent = false
    var wait: UploadWait?
    var error: UploadFailure?
    var retryable: Bool?
    /// 跳过是因为我删过同一张（可以恢复）。
    var wasDeleted = false
    /// 是实况照片：只传了静态的那一张（视频部分后端不收，设计文档 §7）。
    var livePhoto = false
    var attempts = 0

    var id: String { key }

    init(key: String, bookID: String, owner: String, file: String?, name: String, size: Int,
         destination: UploadDestination, mime: String? = nil, status: UploadStatus = .queued) {
        self.key = key
        self.bookID = bookID
        self.owner = owner
        self.file = file
        self.name = name
        self.size = size
        self.destination = destination
        self.mime = mime
        self.status = status
        loaded = 0
    }

    static let activeStatuses: Set<UploadStatus> = [.preparing, .registering, .uploading, .finishing]

    var isActive: Bool { Self.activeStatuses.contains(status) }
    var isFinished: Bool { status == .done || status == .skipped }
    /// 还要传（或者在等）：面板里说「切走也会接着传」。
    var isWorking: Bool { isActive || status == .queued || status == .waiting }
}

/// 选好的一个文件，已经复制进队列自己的文件夹（相册给的临时文件马上就会被删掉）。
struct PickedFile: Equatable, Sendable {
    /// 相对 `UploadStore.files` 的路径。
    let file: String
    let name: String
    let size: Int
    let mime: String?
    /// 相册里是实况照片（这里只有静态的那一张）。
    var livePhoto = false
}

/// 加进队列时的设置（网页 AddOptions）。
struct UploadAddOptions: Sendable {
    let bookID: String
    let owner: String
    let destination: UploadDestination
    /// 图册的单张上限（`summary.max_file_bytes`）：更大的马上拒掉。
    let maxFileBytes: Int?
}
