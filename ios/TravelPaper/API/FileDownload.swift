import Foundation
import HTTPTypes
import Synchronization

extension APIClient {
    /// 站内路径（或完整的 http(s) 地址）的请求，只给自己的服务器带凭据（外部图片地址不带）。凭据只在请求头里，不进地址。
    func urlRequest(for path: String, query: [URLQueryItem] = [], method: HTTPRequest.Method = .get) async -> URLRequest? {
        let base: URL?
        if path.hasPrefix("https://") || path.hasPrefix("http://") {
            base = URL(string: path)
        } else {
            base = URL(string: path, relativeTo: serverURL)?.absoluteURL
        }
        guard var url = base else { return nil }
        if !query.isEmpty { url.append(queryItems: query) }
        var http = HTTPRequest(method: method, url: url)
        // 协议也要一样：同一个主机的 http 地址不能把令牌明文带出去。
        if url.scheme?.lowercased() == serverURL.scheme?.lowercased(), url.host() == serverURL.host(), url.port == serverURL.port {
            guard await !auth.isLocked() else { return nil }
            await auth.authorize(&http)
        }
        var request = URLRequest(url: url)
        request.httpMethod = method.rawValue
        for field in http.headerFields { request.setValue(field.value, forHTTPHeaderField: field.name.rawName) }
        return request
    }

    /// 把一个文件（原图、图册的压缩包）下载到临时目录里它自己的文件夹，不经过内存。
    /// 文件名照响应的 `Content-Disposition`，没有就用 `fallbackName`。`progress` 报 0…1（不知道总大小时不报）。
    /// 非 2xx 一律变成 `APIError`（服务端的错误结构），401 和接口调用一样让会话回到登录。用完由调用方删掉文件夹。
    func download(_ path: String, query: [URLQueryItem] = [], fallbackName: String,
                  progress: (@Sendable (Double) -> Void)? = nil) async throws(APIError) -> URL {
        guard let request = await urlRequest(for: path, query: query) else { throw APIError.network }
        let result: DownloadResult
        do {
            result = try await DownloadTask.run(request, session: session, fallbackName: fallbackName, progress: progress)
        } catch let error as APIError {
            throw error
        } catch let error as URLError where error.code == .cancelled {
            throw APIError(status: 0, code: .network, message: "cancelled")
        } catch is CancellationError {
            throw APIError(status: 0, code: .network, message: "cancelled")
        } catch {
            await network.noteReachable(false)
            throw APIError.network
        }
        await network.noteReachable(true)
        guard (200..<300).contains(result.status) else {
            let body = try? Data(contentsOf: result.file, options: .mappedIfSafe).prefix(ErrorMiddleware.maxErrorBody)
            try? FileManager.default.removeItem(at: result.file.deletingLastPathComponent())
            let e = APIError.parse(status: result.status, body: body.map { Data($0) }, retryAfter: result.retryAfter,
                                   requestID: result.requestID)
            if e.code == .unauthenticated || result.status == 401 {
                await rejected(request)
            }
            throw e
        }
        return result.file
    }
}

struct DownloadResult: Sendable {
    let file: URL
    let status: Int
    let retryAfter: Int?
    let requestID: String?
}

/// 一次下载：系统的下载任务写到磁盘上（大的压缩包、原图都不进内存），取消时停下；进度按任务的 `progress` 每 0.2 秒报一次。
enum DownloadTask {
    /// 每次下载一个新的文件夹（`tmp/Downloads/<随机>/`），名字冲突不了，用完整个删掉。
    static var root: URL { FileManager.default.temporaryDirectory.appending(path: "Downloads", directoryHint: .isDirectory) }

    static func run(_ request: URLRequest, session: URLSession, fallbackName: String,
                    progress: (@Sendable (Double) -> Void)?) async throws -> DownloadResult {
        let holder = Mutex<URLSessionDownloadTask?>(nil)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<DownloadResult, any Error>) in
                let task = session.downloadTask(with: request) { temp, response, error in
                    if let error { return cont.resume(throwing: error) }
                    guard let temp, let http = response as? HTTPURLResponse else {
                        return cont.resume(throwing: URLError(.badServerResponse))
                    }
                    do {
                        // 系统的临时文件在这个回调返回后就删掉，所以在这里挪走。
                        let folder = root.appending(path: UUID().uuidString, directoryHint: .isDirectory)
                        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
                        let name = ContentDisposition.filename(http.value(forHTTPHeaderField: "Content-Disposition"),
                                                               fallback: fallbackName)
                        let file = folder.appending(path: name)
                        try FileManager.default.moveItem(at: temp, to: file)
                        cont.resume(returning: DownloadResult(
                            file: file, status: http.statusCode,
                            retryAfter: http.value(forHTTPHeaderField: "Retry-After").flatMap(Int.init),
                            requestID: http.value(forHTTPHeaderField: "X-Request-ID")))
                    } catch {
                        cont.resume(throwing: error)
                    }
                }
                holder.withLock { $0 = task }
                task.resume()
                if let progress { watch(task, progress) }
            }
        } onCancel: {
            holder.withLock { $0?.cancel() }
        }
    }

    private static func watch(_ task: URLSessionDownloadTask, _ report: @escaping @Sendable (Double) -> Void) {
        let progress = task.progress
        Task.detached {
            while !progress.isFinished && !progress.isCancelled && task.state == .running {
                if progress.totalUnitCount > 0 { report(progress.fractionCompleted) }
                try? await Task.sleep(for: .milliseconds(200))
            }
        }
    }
}
