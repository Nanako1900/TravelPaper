import Foundation

/// 还没传上去的一份附件（拍一张、选文件：待整理、日程项、预订、一笔账上的）。整条存在手机上（`AttachmentStore`）。
struct AttachmentItem: Codable, Equatable, Sendable, Identifiable {
    /// `waiting`：要发；`failed`：没传上（`error` 说为什么）；`check`：一天多以前发出过一次、没等到回答，
    /// 超过了服务端记得幂等键的时间，由人决定，免得多出一份。
    enum State: String, Codable, Sendable { case waiting, failed, check }

    struct File: Codable, Equatable, Sendable {
        /// 相对 `AttachmentStore.files` 的路径。空的：还没存到手机上。
        var path: String
        let name: String
        let mime: String?
        let size: Int
    }

    struct Target: Codable, Equatable, Sendable {
        let type: String
        let id: String
    }

    struct Failure: Codable, Equatable, Sendable {
        var status: Int
        var code: String
        var rule: String?
        var fields: [String] = []
    }

    let id: String
    /// 每一次发出的 `Idempotency-Key`。请求变了（改动组不能用了、改放进待整理）才换新的。
    var key: String
    /// 拍的、选的人：只在这个人登录着时显示和发出。
    let owner: String
    let bookID: String
    /// 放到哪；nil 是我的待整理。
    var target: Target?
    var file: File
    /// 一起选的是一批：第一份的改动组给后面的，一次撤回全部拿回来。
    let batch: String
    /// 发出时带的 `X-Change-Set`：和键一起记着，重发时一样（不一样服务端会拒绝）。
    var changeSet: String?
    let createdAt: Date
    var state: State = .waiting
    /// 第一次发出、还不知道结果的时刻。nil：没发出过，或者服务端明白地拒绝了。
    var firstSentAt: Date?
    var tries = 0
    /// 自己再试的时刻。
    var nextTryAt: Date?
    var error: Failure?
}

/// 附件的待传队列存在哪：Application Support/Attachments（规则见 `QueueStore`）。
/// 原件什么时候删：传好了、人点了「不传了」、确认了退出登录。登录过期、换了人都不删，也没有期限
/// （拍的照片只有这一份，过几天悄悄删掉就是丢了）：等原来的人登录后接着传，或者随 App 一起删掉。
final class AttachmentStore: QueueStore<AttachmentItem> {
    static func make(inMemory: Bool) -> AttachmentStore { AttachmentStore(root: directory("Attachments", inMemory: inMemory)) }

    /// 一份原件存在哪。不用原来的名字：可能太长，存不下。
    static func newPath(mime: String?) -> String {
        let ext = switch mime {
        case "image/png": "png"
        case "image/webp": "webp"
        case "image/gif": "gif"
        case "application/pdf": "pdf"
        default: "jpg"
        }
        return "f\(UUID().uuidString.lowercased().replacingOccurrences(of: "-", with: ""))/original.\(ext)"
    }
}
