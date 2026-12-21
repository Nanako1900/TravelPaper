import Foundation
import Photos
import UniformTypeIdentifiers

/// 往系统相册里写一张照片。测试里换成假的（记下交给它的字节）。
protocol PhotoLibraryWriter: Sendable {
    /// 「仅添加」的权限（设计文档 §7：不申请整个相册的读权限）。用户拒绝过时返回 false。
    func requestAddOnly() async -> Bool
    /// 把这个文件原样作为一张照片的原始资源写进相册（不解码、不重新编码）。
    func addPhoto(fileURL: URL, filename: String, uniformType: String?) async throws
}

/// 真的相册：`PHAssetCreationRequest` 加一个 `.photo` 资源，文件就是下载回来的原图。
/// 契约里一张照片就是一个原始文件（实况照片的视频部分后端不收，设计文档 §7），所以没有配对的视频资源。
struct SystemPhotoLibrary: PhotoLibraryWriter {
    func requestAddOnly() async -> Bool {
        let status = await PHPhotoLibrary.requestAuthorization(for: .addOnly)
        return status == .authorized || status == .limited
    }

    func addPhoto(fileURL: URL, filename: String, uniformType: String?) async throws {
        try await PHPhotoLibrary.shared().performChanges {
            let request = PHAssetCreationRequest.forAsset()
            let options = PHAssetResourceCreationOptions()
            options.originalFilename = filename
            options.uniformTypeIdentifier = uniformType
            // 复制文件，不挪走：写完由我们自己删临时文件夹。
            options.shouldMoveFile = false
            request.addResource(with: .photo, fileURL: fileURL, options: options)
        }
    }
}

/// 存到手机（设计文档 §7「存回相册」，网页 useSaveToPhone）：先要「仅添加」权限，再把原图下载到临时目录，
/// 原样交给相册，最后删掉临时文件。网页要点两次（取原图、再分享），App 点一次。
struct AlbumSaver: Sendable {
    enum Outcome: Equatable, Sendable {
        case saved
        case denied
        /// 相册不收（格式它不认，或者写入失败）。
        case refused
        case failed(APIError)
    }

    let writer: any PhotoLibraryWriter
    /// 把原图下载到一个临时文件（报 0…1 的进度）。
    let download: @Sendable (_ progress: @escaping @Sendable (Double) -> Void) async throws(APIError) -> URL

    func save(_ photo: AlbumPhoto, progress: @escaping @Sendable (Double) -> Void) async -> Outcome {
        guard await writer.requestAddOnly() else { return .denied }
        let file: URL
        do {
            file = try await download(progress)
        } catch {
            return .failed(error)
        }
        defer { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
        do {
            try await writer.addPhoto(fileURL: file, filename: photo.filename, uniformType: Self.uniformType(photo))
            return .saved
        } catch {
            return .refused
        }
    }

    /// 告诉相册这是什么格式：照片的 `mime`，上传中的 `application/octet-stream` 就按文件名的扩展名。
    static func uniformType(_ photo: AlbumPhoto) -> String? {
        if photo.mime != .applicationOctetStream, let t = UTType(mimeType: photo.mime.rawValue) { return t.identifier }
        let ext = (photo.filename as NSString).pathExtension
        return ext.isEmpty ? nil : UTType(filenameExtension: ext)?.identifier
    }
}
