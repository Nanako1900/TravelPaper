import CryptoKit
import Foundation
import ImageIO
import UniformTypeIdentifiers

/// 只读原件的几件事（都不改原件）：整份文件的 SHA-256、ImageIO 做的 JPEG 预览、EXIF 里的拍摄时刻。
/// 都在主线程之外做。
enum UploadFiles {
    /// 契约 uploadAlbumPreview：JPEG，长边 ≤ 2048，≤ 8 MiB，长短边之比 ≤ 20（网页 preview.ts）。
    static let previewMaxSide = 2048
    static let previewMaxBytes = 8 * 1024 * 1024

    /// 一块一块读（大的原件不进内存），返回小写十六进制。
    static func sha256(of url: URL) async throws -> String {
        try await Task.detached(priority: .utility) {
            let handle = try FileHandle(forReadingFrom: url)
            defer { try? handle.close() }
            var hasher = SHA256()
            while let chunk = try handle.read(upToCount: 1 << 20), !chunk.isEmpty {
                try Task.checkCancellation()
                hasher.update(data: chunk)
            }
            return hasher.finalize().map { String(format: "%02x", $0) }.joined()
        }.value
    }

    /// 读原件：预览写到 `previewTo`（解不开、比例超过 20:1 或者压不到 8 MiB 时没有预览），拍摄时刻（EXIF 带时区才算）。
    static func facts(of original: URL, previewTo: URL) async -> PhotoFacts {
        await Task.detached(priority: .utility) {
            guard let source = CGImageSourceCreateWithURL(original as CFURL, [kCGImageSourceShouldCache: false] as CFDictionary)
            else { return PhotoFacts() }
            let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any] ?? [:]
            let takenAt = takenAt(props)
            guard let jpeg = previewJPEG(source, props: props) else { return PhotoFacts(takenAt: takenAt) }
            do {
                try FileManager.default.createDirectory(at: previewTo.deletingLastPathComponent(),
                                                        withIntermediateDirectories: true)
                try jpeg.data.write(to: previewTo, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            } catch {
                return PhotoFacts(takenAt: takenAt)
            }
            return PhotoFacts(preview: PreparedPreview(width: jpeg.width, height: jpeg.height), takenAt: takenAt)
        }.value
    }

    /// 摆正后的尺寸（EXIF 方向 5–8 是转了 90 度的）。
    static func uprightSize(_ props: [CFString: Any]) -> (width: Int, height: Int)? {
        guard let w = props[kCGImagePropertyPixelWidth] as? Int, let h = props[kCGImagePropertyPixelHeight] as? Int,
              w > 0, h > 0 else { return nil }
        let orientation = props[kCGImagePropertyOrientation] as? Int ?? 1
        return (5...8).contains(orientation) ? (h, w) : (w, h)
    }

    /// 长边不超过 2048、不放大，保持比例（网页 previewSize）。
    static func previewSize(width: Int, height: Int) -> (width: Int, height: Int) {
        let scale = min(1, Double(previewMaxSide) / Double(max(width, height)))
        return (max(1, Int((Double(width) * scale).rounded())), max(1, Int((Double(height) * scale).rounded())))
    }

    /// 预览的 JPEG 和原件摆正后的尺寸（登记时的占位用原件的尺寸，网页 PreparedPreview）。
    static func previewJPEG(_ source: CGImageSource, props: [CFString: Any]) -> (data: Data, width: Int, height: Int)? {
        guard let size = uprightSize(props) else { return nil }
        let long = max(size.width, size.height), short = min(size.width, size.height)
        guard long <= short * 20 else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: min(previewMaxSide, long),
            kCGImageSourceShouldCacheImmediately: true,
        ]
        guard let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
        for quality in [0.85, 0.7, 0.5] {
            if let data = encodeJPEG(image, quality: quality), data.count <= previewMaxBytes {
                return (data, size.width, size.height)
            }
        }
        return nil
    }

    /// 不带任何拍摄信息的 JPEG。
    static func encodeJPEG(_ image: CGImage, quality: Double) -> Data? {
        let data = NSMutableData()
        guard let dest = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
        CGImageDestinationAddImage(dest, image, [kCGImageDestinationLossyCompressionQuality: quality] as CFDictionary)
        guard CGImageDestinationFinalize(dest) else { return nil }
        return data as Data
    }

    /// EXIF 的拍摄时刻：`DateTimeOriginal` 加 `OffsetTimeOriginal`（iPhone 都写）。没有时区就不猜，交给服务端按书的时区。
    static func takenAt(_ props: [CFString: Any]) -> Date? {
        guard let exif = props[kCGImagePropertyExifDictionary] as? [CFString: Any],
              let local = exif[kCGImagePropertyExifDateTimeOriginal] as? String,
              let offset = exif[kCGImagePropertyExifOffsetTimeOriginal] as? String else { return nil }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.calendar = Calendar(identifier: .gregorian)
        formatter.dateFormat = "yyyy:MM:dd HH:mm:ssxxx"
        return formatter.date(from: local + offset)
    }
}
