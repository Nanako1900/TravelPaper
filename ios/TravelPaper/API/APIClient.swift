import Foundation
import HTTPTypes
import OpenAPIRuntime
import OpenAPIURLSession

/// 生成的接口客户端外面的一层。统一处理：鉴权（`AuthProvider`）、错误结构（非 2xx 一律变成 `APIError`）、
/// 网络状态、`If-Match` 与幂等键的写法。页面和功能的仓库对象只通过它调接口。
final class APIClient: Sendable {
    let client: Client
    let auth: any AuthProvider
    let serverURL: URL
    let network: NetworkState
    let session: URLSession
    /// 任何一个请求收到 401 时通知会话（`SessionStore` 接上），界面回到登录页。
    let events = AuthEvents()

    init(serverURL: URL, auth: any AuthProvider, session: URLSession, network: NetworkState,
         transport: (any ClientTransport)? = nil) {
        self.serverURL = serverURL
        self.auth = auth
        self.network = network
        self.session = session
        let transport = transport ?? URLSessionTransport(configuration: .init(session: session))
        client = Client(
            serverURL: serverURL,
            configuration: .init(dateTranscoder: FlexibleISO8601()),
            transport: transport,
            middlewares: [MergePatchBodyMiddleware(), RawJSONBodyMiddleware(), MultipartLikeBrowserMiddleware(),
                          HeaderValueMiddleware(), AuthMiddleware(auth: auth), ErrorMiddleware(network: network)]
        )
    }

    /// 不经过系统 cookie 存储和缓存的会话：凭据只在钥匙串里，响应只进我们自己的离线缓存。
    static func makeSession() -> URLSession {
        let config = URLSessionConfiguration.default
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        config.httpCookieStorage = nil
        config.urlCache = nil
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        config.timeoutIntervalForRequest = 30
        config.waitsForConnectivity = false
        return URLSession(configuration: config)
    }

    /// 调一个接口。抛出的一律是 `APIError`。`stillMe`：只能用点它的那个人的身份发时传（见 `SendAs`）；
    /// 不传时外面定好的照样有效。
    func call<T: Sendable>(stillMe: (@Sendable () async -> Bool)? = nil,
                           _ operation: @Sendable (Client) async throws -> T) async throws(APIError) -> T {
        do {
            return try await SendAs.$stillMe.withValue(stillMe ?? SendAs.stillMe) { try await operation(client) }
        } catch {
            let e = Self.unwrap(error)
            // 运行时会把中间件抛出的错误包一层，所以 401 在这里统一处理：清掉凭据，界面回到登录。
            if e.code == .unauthenticated {
                await auth.invalidate()
                await events.expired()
            }
            throw e
        }
    }

    /// 不经过生成的客户端的请求（下载、上传）收到 401：带的是现在的凭据才退出登录。
    func rejected(_ request: URLRequest) async {
        var sent = HTTPFields()
        sent[.authorization] = request.value(forHTTPHeaderField: "Authorization")
        sent[.cookie] = request.value(forHTTPHeaderField: "Cookie")
        guard await auth.isCurrent(sent) else { return }
        await auth.invalidate()
        await events.expired()
    }

    static func unwrap(_ error: any Error) -> APIError {
        if let e = error as? APIError { return e }
        if let e = error as? ClientError { return unwrap(e.underlyingError) }
        if error is URLError { return .network }
        if error is CancellationError { return APIError(status: 0, code: .network, message: "cancelled") }
        return APIError(status: 0, code: .unknown, message: "unexpected response")
    }

    /// 只认网页会话的接口在契约里把 `X-TP-CSRF` 写成必填参数。调用时传这个占位值，
    /// 真正的值由鉴权层（`AuthProvider.authorize`）填进去；取不到时去掉这个头。
    static let csrfFromSession = "session"

    /// `If-Match` 的值：`"3"`（带引号，api.md「并发」）。
    static func ifMatch(_ version: Int) -> String { "\"\(version)\"" }

    /// 每次写入一个新的幂等键。重试同一次写入时复用同一个键。
    static func idempotencyKey() -> String { UUID().uuidString.lowercased() }
}

/// 生成的代码按 URI 的规矩给请求头的值做百分号编码：`If-Match: "3"` 会发成 `%223%22`。
/// 契约里这几个头的值本来就是原样的文字（api.md「并发」），在这里还原。
struct HeaderValueMiddleware: ClientMiddleware {
    static let names: [HTTPField.Name] = ["If-Match", "X-TP-CSRF", "Idempotency-Key", "X-Change-Set"]
        .compactMap { HTTPField.Name($0) }

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        var request = request
        for name in Self.names {
            if let value = request.headerFields[name], let plain = value.removingPercentEncoding, plain != value {
                request.headerFields[name] = plain
            }
        }
        return try await next(request, body, baseURL)
    }
}

/// 合并补丁（PATCH，RFC 7396）要能写 `null` 清掉一个字段，而生成的请求体类型里没有的值不会写出来。
/// 要发这种补丁时把拼好的 JSON 放进 `MergePatchBodyMiddleware.$body`，这一层把请求体换成它（只换 PATCH）。
/// 例子：`LedgerStore.editExpense`。
struct MergePatchBodyMiddleware: ClientMiddleware {
    @TaskLocal static var body: Data?

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        guard let raw = Self.body, request.method == .patch else { return try await next(request, body, baseURL) }
        var request = request
        request.headerFields[.contentType] = "application/json; charset=utf-8"
        request.headerFields[.contentLength] = String(raw.count)
        try TolerantValue.assertSendable(raw)
        return try await next(request, HTTPBody(raw), baseURL)
    }
}

/// 生成的请求体类型同样写不出 `null` 的 POST：图册改归属到「未归类」要发 `"destination":{"date":null,"item_id":null}`。
/// 把拼好的 JSON 和操作名放进 `RawJSONBodyMiddleware.$override`，这一层只换那一个操作的请求体（例子：`AlbumStore.move`）。
struct RawJSONBodyMiddleware: ClientMiddleware {
    struct Override: Sendable {
        let operationID: String
        let data: Data
    }

    @TaskLocal static var override: Override?

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        guard let o = Self.override, o.operationID == operationID else { return try await next(request, body, baseURL) }
        var request = request
        request.headerFields[.contentType] = "application/json; charset=utf-8"
        request.headerFields[.contentLength] = String(o.data.count)
        try TolerantValue.assertSendable(o.data)
        return try await next(request, HTTPBody(o.data), baseURL)
    }
}

/// multipart 每一部分的头写成浏览器 `FormData` 的样子（网页就是这样发的）：
/// - `Content-Disposition` 里 `name` 在 `filename` 前面。生成的代码按字母排（`filename` 在前），规范（RFC 7578）不管次序，
///   但有的服务端只认 `name` 在前（例如 Node 的 FormData 解析，网页的假后端就是它）。
/// - JSON 的部分（`target`、`photo`）带 `filename="blob"`：浏览器把 `Blob` 部分都这样写，Node 的解析没有文件名时
///   把它当成普通文字、丢掉类型。Go 的服务端两种都收（backend/internal/web/multipart_test.go）。
/// 只改每一部分开头的那几行头，文件内容原样不动；整个请求体本来就在内存里（附件最大 20 MiB）。
struct MultipartLikeBrowserMiddleware: ClientMiddleware {
    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        guard let body, let type = request.headerFields[.contentType], type.hasPrefix("multipart/form-data"),
              let boundary = Self.boundary(type) else { return try await next(request, body, baseURL) }
        let data = Data(try await Data(collecting: body, upTo: 64 << 20))
        let fixed = Self.reorder(data, boundary: boundary)
        var request = request
        request.headerFields[.contentLength] = String(fixed.count)
        return try await next(request, HTTPBody(fixed), baseURL)
    }

    static func boundary(_ contentType: String) -> String? {
        guard let range = contentType.range(of: "boundary=") else { return nil }
        let value = contentType[range.upperBound...].split(separator: ";").first.map(String.init) ?? ""
        let trimmed = value.trimmingCharacters(in: CharacterSet(charactersIn: "\" "))
        return trimmed.isEmpty ? nil : trimmed
    }

    /// 每个 `--boundary\r\n` 后面到空行之间是这一部分的头：只在那里换 `Content-Disposition` 的次序。
    static func reorder(_ data: Data, boundary: String) -> Data {
        let marker = Data("--\(boundary)\r\n".utf8)
        let end = Data("\r\n\r\n".utf8)
        var out = Data()
        var cursor = data.startIndex
        while let start = data.range(of: marker, in: cursor..<data.endIndex) {
            let headStart = start.upperBound
            guard let headEnd = data.range(of: end, in: headStart..<data.endIndex) else { break }
            out.append(data[cursor..<headStart])
            let head = String(decoding: data[headStart..<headEnd.lowerBound], as: UTF8.self)
            out.append(Data(partHead(head.components(separatedBy: "\r\n")).joined(separator: "\r\n").utf8))
            cursor = headEnd.lowerBound
        }
        out.append(data[cursor..<data.endIndex])
        return out
    }

    /// 一部分的头：`name` 挪到前面；JSON 的部分没有文件名就加 `filename="blob"`。
    static func partHead(_ lines: [String]) -> [String] {
        let json = lines.contains {
            let l = $0.lowercased()
            return l.hasPrefix("content-type:") && l.contains("application/json")
        }
        return lines.map { line in
            let fixed = nameFirst(line)
            guard json, fixed.lowercased().hasPrefix("content-disposition:"), !fixed.contains("filename") else { return fixed }
            return fixed + #"; filename="blob""#
        }
    }

    /// `content-disposition: form-data; filename="a.png"; name="file"` → `…; name="file"; filename="a.png"`。
    static func nameFirst(_ line: String) -> String {
        guard line.lowercased().hasPrefix("content-disposition:"),
              let name = line.range(of: #"; name="(?:[^"\\]|\\.)*""#, options: .regularExpression),
              let disposition = line.range(of: "form-data") else { return line }
        let param = String(line[name])
        var rest = line
        rest.removeSubrange(name)
        let insertAt = rest.range(of: "form-data")?.upperBound ?? disposition.upperBound
        rest.insert(contentsOf: param, at: insertAt)
        return rest
    }
}

/// 只能用点它的那个人的身份发的写入（转账、手动编辑、设置）：`stillMe` 说现在登录的还是不是那个人。
enum SendAs {
    @TaskLocal static var stillMe: (@Sendable () async -> Bool)?

    /// 在 `me` 里面用：现在登录的还是不是开始时的那个人。
    static func isStillMe() async -> Bool { await stillMe?() ?? true }

    /// 用现在登录的这个人的身份做一件事，返回结果和做完时还是不是这个人。路上换了人的：没发的不会用新的人的身份发，
    /// 发了的答案也不该给新的人看。
    @MainActor
    static func me<T>(_ outbox: Outbox, _ work: @MainActor () async -> T) async -> (result: T, stillMe: Bool) {
        // 套着用时（分两步的写入），外面那一层开始时的人也要还在：第二步不会重新认一个人。
        let owner = outbox.owner(), outer = stillMe
        let still: @Sendable () async -> Bool = { @MainActor in
            guard outbox.owner() == owner else { return false }
            return await outer?() ?? true
        }
        let result = await $stillMe.withValue(still) { await work() }
        return (result, await still())
    }
}

/// 给请求加凭据，并把响应交给鉴权层看（开发登录从这里拿到会话 cookie）。
/// 401 时清凭据在 `APIClient.call` 里做。
struct AuthMiddleware: ClientMiddleware {
    let auth: any AuthProvider

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        guard await !auth.isLocked() else { throw APIError.network }
        var request = request
        await auth.authorize(&request)
        // 先拿凭据再问：拿的时候已经换了人的，这里一定问得出来；问过以后才换的，带的还是原来那个人的凭据。
        if let still = SendAs.stillMe, await !still() { throw APIError.network }
        let response: HTTPResponse
        let responseBody: HTTPBody?
        do {
            (response, responseBody) = try await next(request, body, baseURL)
        } catch where APIClient.unwrap(error).code == .unauthenticated {
            // 换了令牌之后才回来的旧请求：不是现在的登录过期了，不当成 401。
            guard await auth.isCurrent(request.headerFields) else { throw APIError.network }
            throw error
        }
        // 换了人之后才回来的、上一个人的答案：丢掉，不会显示给、也不会存成新的人的。
        let used = request.headerFields[.authorization] ?? request.headerFields[.cookie]
        if used != nil, await !auth.isCurrent(request.headerFields) {
            throw APIError.network
        }
        await auth.observe(response, for: request)
        return (response, responseBody)
    }
}

/// 非 2xx 的响应在这里变成 `APIError`，生成的代码只看见成功的响应。
/// 顺带记下网络是否通：没收到回答是离线，收到任何回答是在线。
struct ErrorMiddleware: ClientMiddleware {
    let network: NetworkState
    static let maxErrorBody = 1 << 20

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        let response: HTTPResponse
        let responseBody: HTTPBody?
        do {
            (response, responseBody) = try await next(request, body, baseURL)
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as URLError where error.code == .cancelled {
            throw error
        } catch {
            // 传输层没给出任何回答（运行时会把 URLError 包一层）：当作连不上。
            await network.noteReachable(false)
            throw APIError.network
        }
        await network.noteReachable(true)
        guard response.status.kind != .successful else { return (response, responseBody) }
        var data: Data?
        if let responseBody {
            data = try? await Data(collecting: responseBody, upTo: Self.maxErrorBody)
        }
        let retryAfter = response.headerFields[.retryAfter].flatMap(Int.init)
        let requestID = response.headerFields[HTTPField.Name("X-Request-ID")!]
        throw APIError.parse(status: response.status.code, body: data, retryAfter: retryAfter, requestID: requestID)
    }
}

/// 鉴权相关的事件，从接口层报给会话。
@MainActor
final class AuthEvents {
    var onExpired: (() -> Void)?
    /// 接口客户端在任意线程上创建它；之后只在主线程上读写。
    nonisolated init() {}
    func expired() { onExpired?() }
}
