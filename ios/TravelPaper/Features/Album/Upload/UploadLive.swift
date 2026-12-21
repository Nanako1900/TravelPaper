import Foundation
import UIKit

extension APIClient {
    /// 从文件 PUT 字节（图册的原件、预览），经过 `transfer`（后台会话）。凭据只在请求头里；非 2xx 变成 `APIError`，
    /// 401 和接口调用一样让会话回到登录（网页 album.ts 的 putBytes）。
    func putFile(_ path: String, file: URL, contentType: String, tag: String, transfer: any FileTransfer,
                 progress: @escaping @MainActor (Int) -> Void = { _ in }) async throws(APIError) {
        guard var request = await urlRequest(for: path, method: .put) else { throw APIError.network }
        request.setValue(contentType, forHTTPHeaderField: "Content-Type")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if Task.isCancelled { throw APIError(status: 0, code: .network, message: "cancelled") }
        switch await transfer.put(request, file: file, tag: tag, progress: progress) {
        case .cancelled:
            throw APIError(status: 0, code: .network, message: "cancelled")
        case .failed:
            await network.noteReachable(false)
            throw APIError.network
        case .response(let status, let body, let retryAfter, let requestID):
            await network.noteReachable(true)
            guard !(200..<300).contains(status) else { return }
            let e = APIError.parse(status: status, body: body, retryAfter: retryAfter, requestID: requestID)
            if e.code == .unauthenticated || status == 401 {
                await auth.invalidate()
                await events.expired()
            }
            throw e
        }
    }
}

extension UploadDeps {
    /// 真的：接口客户端、后台会话、ImageIO。
    static func live(api: APIClient?, transfer: any FileTransfer, network: NetworkState) -> UploadDeps {
        let photos = { (book: String) in "/api/v1/books/\(pathPart(book))/album/photos" }
        return UploadDeps(
            hash: { url in try await UploadFiles.sha256(of: url) },
            facts: { original, preview in await UploadFiles.facts(of: original, previewTo: preview) },
            register: { book, body throws(APIError) in try await register(api, book: book, body: body) },
            putContent: { book, id, tag, file, progress throws(APIError) in
                guard let api else { throw APIError.network }
                try await api.putFile("\(photos(book))/\(pathPart(id))/content", file: file,
                                      contentType: "application/octet-stream", tag: tag, transfer: transfer,
                                      progress: progress)
            },
            putPreview: { book, id, tag, file throws(APIError) in
                guard let api else { throw APIError.network }
                try await api.putFile("\(photos(book))/\(pathPart(id))/preview", file: file, contentType: "image/jpeg",
                                      tag: tag, transfer: transfer)
            },
            complete: { book, id throws(APIError) in
                guard let api else { throw APIError.network }
                return try await api.call {
                    try await $0.completeAlbumPhoto(path: .init(bookId: book, id: id),
                                                    headers: .init(xTpCsrf: APIClient.csrfFromSession),
                                                    body: .json(.init())).ok.body.json
                }
            },
            cancel: { book, photo throws(APIError) in
                guard let api else { throw APIError.network }
                _ = try await api.call {
                    try await $0.deleteAlbumPhoto(path: .init(bookId: book, id: photo.id), headers: .init(
                        xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(photo.version)))
                }
            },
            stopTransfer: { tag in transfer.cancel(tag) },
            online: { !network.systemOffline },
            now: { Date() },
            later: { seconds, fn in
                let task = Task { @MainActor in
                    guard (try? await Task.sleep(for: .seconds(seconds))) != nil else { return }
                    fn()
                }
                return { task.cancel() }
            },
            changed: { _ in })
    }

    /// `POST …/album/photos`：201 是新的登记，200 是我登记过同样的字节（`existing`）。
    private static func register(_ api: APIClient?, book: String, body: AlbumRegisterBody)
        async throws(APIError) -> (photo: AlbumPhoto, existing: Bool) {
        guard let api else { throw APIError.network }
        return try await api.call {
            let out = try await $0.registerAlbumPhoto(path: .init(bookId: book),
                                                      headers: .init(xTpCsrf: APIClient.csrfFromSession),
                                                      body: .json(body))
            switch out {
            case .ok(let ok): return (try ok.body.json, true)
            case .created(let created): return (try created.body.json, false)
            default: throw APIError(status: 0, code: .unknown, message: "unexpected response")
            }
        }
    }

    private static func pathPart(_ s: String) -> String {
        s.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed.subtracting(["/"])) ?? s
    }
}

/// 有照片在传时向系统要一点后台时间（大约半分钟）：切走时正在做的登记、complete 能做完；原件本身由后台会话传，不靠它。
@MainActor
final class UploadBackgroundTime {
    private var id: UIBackgroundTaskIdentifier = .invalid

    func set(_ busy: Bool) {
        if busy, id == .invalid {
            id = UIApplication.shared.beginBackgroundTask(withName: "album-uploads") { [weak self] in
                MainActor.assumeIsolated { self?.end() }
            }
        } else if !busy {
            end()
        }
    }

    private func end() {
        guard id != .invalid else { return }
        UIApplication.shared.endBackgroundTask(id)
        id = .invalid
    }
}
