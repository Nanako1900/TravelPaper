import Foundation

/// 图册的上传队列存在哪：Application Support/Uploads（规则见 `QueueStore`）。`index.json` 记着队列里的每一张（谁选的、
/// 哪本书、走到哪一步、登记），`files/` 下每张一个文件夹放原件的副本和我们做的预览。锁屏时系统的后台传输还要读原件。
///
/// 网页只记名字和大小（原件留在浏览器外），App 把原件复制一份：相册给的文件是临时的，重开 App 后要接着传。
/// 副本什么时候删：传好、跳过、不能重试的失败、人自己放弃、确认了退出登录（`UploadQueue.discardOwner`）。
/// 登录过期、换了人都不删，也没有期限：留着，不显示也不传，等原来的人登录。
final class UploadStore: QueueStore<UploadItem> {
    static func make(inMemory: Bool) -> UploadStore { UploadStore(root: directory("Uploads", inMemory: inMemory)) }

    /// 这张的预览放在哪（相对 `files`）。
    nonisolated static func previewPath(_ key: String) -> String { "\(key)/preview.jpg" }

    /// 一张的原件副本和预览。
    func removeFiles(of item: UploadItem) {
        if let file = item.file { removeFile(file) }
        removeFile(item.key)
    }
}
