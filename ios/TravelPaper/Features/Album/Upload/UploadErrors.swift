import Foundation

/// 上传的一步出错之后怎么办（网页 features/album/uploadErrors.ts，api.md「图册错误码补充」）。
enum UploadErrors {
    /// 没回答、服务器出错时自己再试几次。
    static let maxAutoTries = 5
    /// 2 秒、5 秒、15 秒、30 秒、60 秒。
    static let backoff: [TimeInterval] = [2, 5, 15, 30, 60]
    /// 服务器忙又没说 Retry-After 时 5 秒后再问；最多等 2 分钟。
    static let busyDefault = 5
    static let busyMax = 120

    enum Step: Sendable { case register, content, preview, complete }

    enum Outcome: Equatable, Sendable {
        /// 过 `seconds` 自己再试（nil：等网络回来、等有空位）。
        case wait(UploadWaitReason, seconds: TimeInterval?, countsAsTry: Bool)
        /// 登记没了（24 小时后清掉的）：马上重新登记。
        case reregister
        /// 服务端缺（一部分）原件：再传一次。
        case resend
        case fail(UploadFailure, retryable: Bool, cancelRegistration: Bool = false)
        case aborted
    }

    static func backoffSeconds(_ tries: Int) -> TimeInterval {
        backoff[min(max(tries - 1, 0), backoff.count - 1)]
    }

    /// `tries`：这张已经自己试过几次；`online`：系统觉得有没有网络。
    static func classify(_ error: any Error, step: Step, tries: Int, online: Bool) -> Outcome {
        if error is CancellationError { return .aborted }
        guard let err = (error as? APIError) ?? ((error is URLError) ? APIError.network : nil) else {
            return .fail(UploadFailure(.unknown), retryable: true)
        }
        let transient: () -> Outcome = {
            tries >= maxAutoTries
                ? .fail(UploadFailure(err.code), retryable: true)
                : .wait(.network, seconds: backoffSeconds(tries + 1), countsAsTry: true)
        }
        switch err.code {
        case .network:
            return online ? transient() : .wait(.offline, seconds: nil, countsAsTry: false)
        case .internal, .unavailable, .unknown, .unauthenticated:
            // 登录过期：会话回到登录页，队列跟着停下（`UploadQueue.pause`），同一个人再登录就接着传，不算停下的失败。
            return transient()
        case .rateLimited, .albumBusy, .uploadInProgress:
            let s = min(err.retryAfter.flatMap { $0 > 0 ? $0 : nil } ?? busyDefault, busyMax)
            return .wait(.busy, seconds: TimeInterval(s), countsAsTry: false)
        case .uploadReservationLimit:
            return .wait(.reservation, seconds: nil, countsAsTry: false)
        case .checksumMismatch:
            return tries >= 2 ? .fail(UploadFailure(err.code), retryable: true) : .resend
        case .notFound:
            // 登记被清掉了（24 小时）或者在别处放弃了：同样的字节从头来。
            return step == .register ? .fail(UploadFailure(err.code), retryable: true) : .reregister
        case .albumFull:
            return .fail(UploadFailure(err.code, used: err.detailInt("used_bytes"), limit: err.detailInt("limit_bytes")),
                         retryable: true)
        case .payloadTooLarge:
            return .fail(UploadFailure(err.code, limit: err.detailInt("limit_bytes"), size: err.detailInt("size")),
                         retryable: false)
        case .unsupportedAlbumFile, .videoNotSupported:
            // 原件被拒之后登记还在：放弃它，不占着空间。
            return .fail(UploadFailure(err.code), retryable: false, cancelRegistration: step != .register)
        case .invalidRequest, .bookArchived, .forbidden:
            // 网页这里不能重试；不能重试的会删掉手机上的原件，而在 App 里拍的只有这一份。书取消归档、日期改回来后还能再传。
            return .fail(UploadFailure(err.code), retryable: true)
        default:
            return .fail(UploadFailure(err.code, rule: err.rule), retryable: true)
        }
    }
}
