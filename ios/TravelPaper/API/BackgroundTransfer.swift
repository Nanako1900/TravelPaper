import Foundation
import UIKit

/// 一次上传传完的结果。
enum TransferResult: Equatable, Sendable {
    /// 服务端回答了（任何状态码）：响应体最多 1 MB，和 `Retry-After`、`X-Request-ID`。
    case response(status: Int, body: Data, retryAfter: Int?, requestID: String?)
    /// 没有回答（没网、连不上、超时）。
    case failed
    /// 停下了（放弃这一张、退出登录）。
    case cancelled
}

/// 从文件传字节（图册的原件和预览）。真的是 `BackgroundTransfer`（后台 URLSession）；测试换成假的。
@MainActor
protocol FileTransfer: AnyObject, Sendable {
    /// 传 `file`。同名的传输还在跑（App 被系统重开之前开始的）就等它，不再开一个；它已经传完而结果还没人取，就直接拿结果。
    func put(_ request: URLRequest, file: URL, tag: String, progress: @escaping @MainActor (Int) -> Void) async
        -> TransferResult
    /// 停下这一个（没有就什么也不做）。
    func cancel(_ tag: String)
    /// 正在跑的传输的名字（App 启动时问系统）。
    func runningTags() async -> [String]
    /// 一个传输结束了、而没有 `put` 在等它（App 被系统重开后、队列还没走到这一张时）：先交给这里（上传队列马上记下
    /// 「已经传好」，App 再被收回也不会再传一次）；返回 true 是接下了，不再留给以后的 `put`。
    var onUnclaimed: (@MainActor (_ tag: String, _ result: TransferResult) -> Bool)? { get set }
}

/// 系统交给 App 的「后台传输的事件处理完了告诉我」（`UIApplicationDelegate` 的
/// `application(_:handleEventsForBackgroundURLSession:completionHandler:)`）。App 委托存进来，会话处理完事件时调用。
@MainActor
final class BackgroundSessionEvents {
    static let shared = BackgroundSessionEvents()
    private var handlers: [String: () -> Void] = [:]
    /// 会话先说了「处理完了」、系统的回调还没到（App 在启动时就建好了会话，事件可能比这个回调先送到）：回调一到就调用。
    private var finishedEarly: Set<String> = []

    func store(_ identifier: String, _ handler: @escaping () -> Void) {
        if finishedEarly.remove(identifier) != nil {
            handler()
        } else {
            handlers[identifier] = handler
        }
    }

    func finish(_ identifier: String) {
        if let handler = handlers.removeValue(forKey: identifier) {
            handler()
        } else {
            finishedEarly.insert(identifier)
        }
    }
}

/// 后台 URLSession（设计文档 §7「后台上传」）：上传任务从文件读（`uploadTask(with:fromFile:)`），切到后台、锁屏时由系统
/// 接着传；App 被系统收回后，传完的事件在系统重开 App、再建同名的会话时送到。
///
/// - 每个任务的 `taskDescription` 是它的名字（`<队列的键>.content` / `.preview`），系统和任务一起存着；重开后
///   `runningTags()` 按名字接上，队列的 `put` 同名时等那一个，不重开一个。
/// - 代理的回调在主线程的队列上（`delegateQueue: .main`），所以在回调里用 `MainActor.assumeIsolated` 进到主线程的状态。
/// - 凭据只在请求头里（Authorization，开发登录是 Cookie 和 X-TP-CSRF，由接口层的鉴权填），不进地址；会话不存 cookie、不用缓存。
/// - 在后台时开始的传输，系统一律当作「不急」的（discretionary，不管 `isDiscretionary` 设的什么），什么时候发由它定，
///   回到前台也不改。所以回到前台、过 `grace` 秒还一个字节没发的，停掉重新开始（这时开始的马上发）；已经在发的不动。
@MainActor
final class BackgroundTransfer: NSObject, FileTransfer, URLSessionDataDelegate {
    let identifier: String
    private var session: URLSession!
    private var waiters: [String: CheckedContinuation<TransferResult, Never>] = [:]
    /// 传完了、还没人来取的结果（App 重开后队列还没走到这一张时）。
    private var unclaimed: [String: TransferResult] = [:]
    private var progress: [String: @MainActor (Int) -> Void] = [:]
    private var bodies: [Int: Data] = [:]
    /// 停下的任务（它的「完成」事件不算数）。
    private var stopped: Set<Int> = []
    private var known: Task<Set<String>, Never>?
    /// 有 `put` 在等的传输，重新开始时要用的。`held`：在后台开始的，或者上一次启动留下的，系统可能一直压着。
    private struct Sending {
        let request: URLRequest
        let file: URL
        var held: Bool
    }
    private var sending: [String: Sending] = [:]
    private var check: Task<Void, Never>?
    private let grace: Duration
    private let inBackground: @MainActor () -> Bool
    /// 单元测试：任务开始之前改它（用 `earliestBeginDate` 做出被系统压着的任务）。
    var willStart: (@MainActor (URLSessionTask) -> Void)?
    var onUnclaimed: (@MainActor (_ tag: String, _ result: TransferResult) -> Bool)?

    init(identifier: String, grace: Duration = .seconds(3),
         inBackground: @escaping @MainActor () -> Bool = { UIApplication.shared.applicationState == .background }) {
        self.identifier = identifier
        self.grace = grace
        self.inBackground = inBackground
        super.init()
        let config = URLSessionConfiguration.background(withIdentifier: identifier)
        config.sessionSendsLaunchEvents = true
        config.isDiscretionary = false
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        config.httpCookieStorage = nil
        config.urlCache = nil
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        session = URLSession(configuration: config, delegate: self, delegateQueue: .main)
        let session = session!
        known = Task { Set(await session.allTasks.compactMap(\.taskDescription)) }
        NotificationCenter.default.addObserver(self, selector: #selector(becameActive),
                                               name: UIApplication.didBecomeActiveNotification, object: nil)
    }

    func runningTags() async -> [String] {
        let tasks = await session.allTasks
        return tasks.filter { $0.state == .running || $0.state == .suspended }.compactMap(\.taskDescription)
    }

    func put(_ request: URLRequest, file: URL, tag: String, progress report: @escaping @MainActor (Int) -> Void) async
        -> TransferResult {
        let running = await known?.value ?? []
        if let done = unclaimed.removeValue(forKey: tag) { return done }
        progress[tag] = report
        let live = running.contains(tag) ? await task(named: tag) : nil
        if let done = unclaimed.removeValue(forKey: tag) { return done }
        return await withTaskCancellationHandler {
            await withCheckedContinuation { (continuation: CheckedContinuation<TransferResult, Never>) in
                waiters[tag]?.resume(returning: .cancelled)
                waiters[tag] = continuation
                let background = inBackground()
                sending[tag] = Sending(request: request, file: file, held: live != nil || background)
                if live == nil {
                    start(request, file: file, tag: tag)
                } else if !background {
                    checkHeld()
                }
            }
        } onCancel: {
            Task { @MainActor in self.cancel(tag) }
        }
    }

    private func start(_ request: URLRequest, file: URL, tag: String) {
        let task = session.uploadTask(with: request, fromFile: file)
        task.taskDescription = tag
        willStart?(task)
        task.resume()
    }

    /// 回到前台：有可能被系统压着的，过一会儿看一眼（先让在后台传完的、正在传的消息送到）。
    @objc func becameActive() { checkHeld() }

    private func checkHeld() {
        guard sending.values.contains(where: \.held) else { return }
        check?.cancel()
        check = Task { [weak self, grace] in
            guard (try? await Task.sleep(for: grace)) != nil else { return }
            await self?.restartHeld()
        }
    }

    /// 可能被压着、一个字节都没发的，停掉重新开始。同样的字节、同一个登记，服务端收两次也只有一份。
    private func restartHeld() async {
        let tasks = await session.allTasks
        guard !inBackground() else { return }
        for task in tasks where task.state == .running && task.countOfBytesSent == 0 {
            guard let tag = task.taskDescription, waiters[tag] != nil, let one = sending[tag], one.held,
                  !stopped.contains(task.taskIdentifier) else { continue }
            stopped.insert(task.taskIdentifier)
            task.cancel()
            sending[tag]?.held = false
            start(one.request, file: one.file, tag: tag)
        }
    }

    func cancel(_ tag: String) {
        unclaimed[tag] = nil
        progress[tag] = nil
        sending[tag] = nil
        waiters.removeValue(forKey: tag)?.resume(returning: .cancelled)
        let session = session!
        Task {
            for task in await session.allTasks where task.taskDescription == tag {
                stopped.insert(task.taskIdentifier)
                task.cancel()
            }
        }
    }

    /// 停下会话（单元测试用完时）。
    func invalidate() { session.invalidateAndCancel() }

    private func task(named tag: String) async -> URLSessionTask? {
        await session.allTasks.first { $0.taskDescription == tag && $0.state != .completed }
    }

    /// 一个传输结束了：交给等它的 `put`；没人等就先问 `onUnclaimed`，它不接再留着给以后同名的 `put`。
    func finish(_ tag: String, _ result: TransferResult) {
        progress[tag] = nil
        sending[tag] = nil
        if let waiter = waiters.removeValue(forKey: tag) {
            waiter.resume(returning: result)
        } else if onUnclaimed?(tag, result) != true {
            unclaimed[tag] = result
        }
    }

    // MARK: - URLSessionDataDelegate（在主线程上调用）

    nonisolated func urlSession(_ session: URLSession, task: URLSessionTask, didSendBodyData bytesSent: Int64,
                                totalBytesSent: Int64, totalBytesExpectedToSend: Int64) {
        let tag = task.taskDescription
        MainActor.assumeIsolated {
            guard let tag else { return }
            self.progress[tag]?(Int(totalBytesSent))
        }
    }

    nonisolated func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        let id = dataTask.taskIdentifier
        MainActor.assumeIsolated {
            var body = self.bodies[id] ?? Data()
            if body.count < ErrorMiddleware.maxErrorBody { body.append(data.prefix(ErrorMiddleware.maxErrorBody - body.count)) }
            self.bodies[id] = body
        }
    }

    nonisolated func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
        let id = task.taskIdentifier
        let tag = task.taskDescription
        let http = task.response as? HTTPURLResponse
        let status = http?.statusCode
        let retryAfter = http?.value(forHTTPHeaderField: "Retry-After").flatMap(Int.init)
        let requestID = http?.value(forHTTPHeaderField: "X-Request-ID")
        let cancelled = (error as? URLError)?.code == .cancelled
        let failed = error != nil
        MainActor.assumeIsolated {
            let body = self.bodies.removeValue(forKey: id) ?? Data()
            guard self.stopped.remove(id) == nil, let tag else { return }
            if cancelled {
                self.finish(tag, .cancelled)
            } else if failed || status == nil {
                self.finish(tag, .failed)
            } else if let status {
                self.finish(tag, .response(status: status, body: body, retryAfter: retryAfter, requestID: requestID))
            }
        }
    }

    nonisolated func urlSessionDidFinishEvents(forBackgroundURLSession session: URLSession) {
        let identifier = session.configuration.identifier
        MainActor.assumeIsolated {
            if let identifier { BackgroundSessionEvents.shared.finish(identifier) }
        }
    }
}

/// 前台的传输（普通的 URLSession）：单元测试、没有后台会话的环境用。App 不在前台时会停。
@MainActor
final class ForegroundTransfer: FileTransfer {
    private let session: URLSession
    private var tasks: [String: Task<TransferResult, Never>] = [:]

    /// 前台的传输都有人等着，没有没人取的结果。
    var onUnclaimed: (@MainActor (_ tag: String, _ result: TransferResult) -> Bool)?

    init(session: URLSession) { self.session = session }

    func put(_ request: URLRequest, file: URL, tag: String, progress: @escaping @MainActor (Int) -> Void) async
        -> TransferResult {
        let session = session
        let task = Task { () -> TransferResult in
            do {
                let (data, response) = try await session.upload(for: request, fromFile: file)
                guard let http = response as? HTTPURLResponse else { return .failed }
                return .response(status: http.statusCode, body: data,
                                 retryAfter: http.value(forHTTPHeaderField: "Retry-After").flatMap(Int.init),
                                 requestID: http.value(forHTTPHeaderField: "X-Request-ID"))
            } catch {
                return (error as? URLError)?.code == .cancelled || error is CancellationError ? .cancelled : .failed
            }
        }
        tasks[tag] = task
        let result = await withTaskCancellationHandler { await task.value } onCancel: { task.cancel() }
        if tasks[tag] == task { tasks[tag] = nil }
        return result
    }

    func cancel(_ tag: String) { tasks.removeValue(forKey: tag)?.cancel() }

    func runningTags() async -> [String] { [] }
}
