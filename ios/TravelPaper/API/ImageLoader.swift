import Foundation
import HTTPTypes
import UIKit

/// 读带鉴权的图片（附件的 /content、/thumb，图册的预览）。内存里缓存解好的图，按地址去重。
/// 图片字节不进离线缓存（网页 policy.ts：附件和图片字节只在内存里）；存在手机上的凭证（`Vouchers`）
/// 先从手机上读，没网也能显示（网页 setLocalAttachments）。
actor ImageLoader {
    private let api: APIClient?
    /// 这个地址在手机上存着的文件（凭证），没有为 nil。
    private let local: @Sendable (String) async -> URL?
    private let cache = NSCache<NSString, UIImage>()
    private var inFlight: [String: Task<UIImage?, Never>] = [:]
    /// 每次清空加一；清空之前发出、之后才回来的图不再放进内存。
    private var generation = 0

    init(api: APIClient?, local: @escaping @Sendable (String) async -> URL? = { _ in nil }) {
        self.api = api
        self.local = local
        cache.countLimit = 300
    }

    /// `path` 是站内路径（例如 `/api/v1/books/…/attachments/…/thumb`）或完整的 https 地址。
    func image(_ path: String) async -> UIImage? {
        if let hit = cache.object(forKey: path as NSString) { return hit }
        if let running = inFlight[path] { return await running.value }
        let started = generation
        let task = Task { await self.fetch(path) }
        inFlight[path] = task
        let image = await task.value
        guard started == generation else { return nil }
        inFlight[path] = nil
        if let image { cache.setObject(image, forKey: path as NSString) }
        return image
    }

    /// 退出、登录过期、换人时：内存里解码过的图一并丢掉。
    func clear() {
        generation += 1
        inFlight.values.forEach { $0.cancel() }
        inFlight = [:]
        cache.removeAllObjects()
    }


    /// 取原始字节（凭证、存回相册），不解码。只从网络取。
    func data(_ path: String) async -> Data? {
        guard let request = await request(for: path) else { return nil }
        guard let (data, response) = try? await api?.session.data(for: request),
              (response as? HTTPURLResponse)?.statusCode == 200 else { return nil }
        return data
    }

    private func fetch(_ path: String) async -> UIImage? {
        if let url = await local(path), let data = try? Data(contentsOf: url), let image = UIImage(data: data) {
            return image
        }
        guard let data = await data(path) else { return nil }
        return UIImage(data: data)
    }

    private func request(for path: String) async -> URLRequest? {
        guard let api else { return nil }
        let url: URL?
        if path.hasPrefix("https://") || path.hasPrefix("http://") {
            url = URL(string: path)
        } else {
            url = URL(string: path, relativeTo: api.serverURL)?.absoluteURL
        }
        guard let url else { return nil }
        var http = HTTPRequest(method: .get, url: url)
        // 只给自己的服务器带凭据；外部图片地址不带。
        if url.host() == api.serverURL.host(), url.port == api.serverURL.port {
            await api.auth.authorize(&http)
        }
        var request = URLRequest(url: url)
        for field in http.headerFields { request.setValue(field.value, forHTTPHeaderField: field.name.rawName) }
        return request
    }
}
