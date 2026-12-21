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
            middlewares: [MergePatchBodyMiddleware(), RawJSONBodyMiddleware(), HeaderValueMiddleware(), AuthMiddleware(auth: auth),
                          ErrorMiddleware(network: network)]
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

    /// 调一个接口。抛出的一律是 `APIError`。
    func call<T: Sendable>(_ operation: @Sendable (Client) async throws -> T) async throws(APIError) -> T {
        do {
            return try await operation(client)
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
        return try await next(request, HTTPBody(o.data), baseURL)
    }
}

/// 给请求加凭据，并把响应交给鉴权层看（开发登录从这里拿到会话 cookie）。
/// 401 时清凭据在 `APIClient.call` 里做。
struct AuthMiddleware: ClientMiddleware {
    let auth: any AuthProvider

    func intercept(_ request: HTTPRequest, body: HTTPBody?, baseURL: URL, operationID: String,
                   next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?))
        async throws -> (HTTPResponse, HTTPBody?) {
        var request = request
        await auth.authorize(&request)
        let (response, responseBody) = try await next(request, body, baseURL)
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
