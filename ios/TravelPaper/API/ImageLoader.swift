import Foundation
import ImageIO
import UIKit

/// 读带鉴权的图片（附件的 /content、/thumb，图册的预览）。内存里缓存解好的图，按地址去重。
/// 图片字节不进离线缓存（网页 policy.ts：附件和图片字节只在内存里）；存在手机上的凭证（`Vouchers`）
/// 先从手机上读，没网也能显示（网页 setLocalAttachments）。
actor ImageLoader {
    private let api: APIClient?
    /// 这个地址在手机上存着的文件（凭证），没有为 nil。
    private let local: @Sendable (String) async -> URL?
    private let cache = NSCache<NSString, UIImage>()
    /// 键：地址，缩略图是「地址#像素」。
    private var inFlight: [String: Task<UIImage?, Never>] = [:]
    /// 每次清空加一；清空之前发出、之后才回来的图不再放进内存。
    private var generation = 0

    init(api: APIClient?, local: @escaping @Sendable (String) async -> URL? = { _ in nil }) {
        self.api = api
        self.local = local
        cache.countLimit = 300
        // 解好的图按像素计：照片墙滚得再远，内存里的图也不超过约 150 MB。
        cache.totalCostLimit = 150 * 1024 * 1024
    }

    /// `path` 是站内路径（例如 `/api/v1/books/…/attachments/…/thumb`）或完整的 https 地址。
    func image(_ path: String) async -> UIImage? {
        await cached(path) { await self.fetch(path) }
    }

    /// 缩到长边不超过 `maxPixel` 像素的图（ImageIO 直接从字节解出缩小的版本，不先解出整张大图）：
    /// 照片墙的格子、大图。内存里按「地址 + 大小」缓存，按解出来的像素数计成本。
    func thumbnail(_ path: String, maxPixel: Int) async -> UIImage? {
        await cached("\(path)#\(maxPixel)") {
            guard let data = await self.bytes(path) else { return nil }
            return await Task.detached(priority: .userInitiated) { Self.downsample(data, maxPixel: maxPixel) }.value
        }
    }

    /// 同一个键只取一次；清空之前发出、之后才回来的不放进内存。
    private func cached(_ key: String, _ make: @escaping @Sendable () async -> UIImage?) async -> UIImage? {
        if let hit = cache.object(forKey: key as NSString) { return hit }
        if let running = inFlight[key] { return await running.value }
        let started = generation
        let task = Task { await make() }
        inFlight[key] = task
        let image = await task.value
        guard started == generation else { return nil }
        inFlight[key] = nil
        if let image { cache.setObject(image, forKey: key as NSString, cost: Self.cost(image)) }
        return image
    }

    private static func cost(_ image: UIImage) -> Int {
        Int(image.size.width * image.scale * image.size.height * image.scale * 4)
    }

    /// ImageIO 的缩略图：按 EXIF 方向摆正，解码在这里一次做完（滚动时不在主线程上解）。
    nonisolated static func downsample(_ data: Data, maxPixel: Int) -> UIImage? {
        let source = CGImageSourceCreateWithData(data as CFData, [kCGImageSourceShouldCache: false] as CFDictionary)
        guard let source else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceShouldCacheImmediately: true,
            kCGImageSourceThumbnailMaxPixelSize: max(1, maxPixel),
        ]
        guard let cg = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
        return UIImage(cgImage: cg)
    }

    /// 退出、登录过期、换人时：内存里解码过的图一并丢掉。
    func clear() {
        generation += 1
        inFlight.values.forEach { $0.cancel() }
        inFlight = [:]
        cache.removeAllObjects()
    }

    /// 取原始字节（凭证），不解码。只从网络取。
    func data(_ path: String) async -> Data? {
        guard let request = await api?.urlRequest(for: path) else { return nil }
        guard let (data, response) = try? await api?.session.data(for: request),
              (response as? HTTPURLResponse)?.statusCode == 200 else { return nil }
        return data
    }

    /// 图片的字节：手机上存着的（凭证）先用，没有再从网络取。
    private func bytes(_ path: String) async -> Data? {
        if let url = await local(path), let data = try? Data(contentsOf: url) { return data }
        return await data(path)
    }

    private func fetch(_ path: String) async -> UIImage? {
        guard let data = await bytes(path) else { return nil }
        return UIImage(data: data)
    }
}
