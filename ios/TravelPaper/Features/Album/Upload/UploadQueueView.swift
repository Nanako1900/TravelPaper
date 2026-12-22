import SwiftUI

/// 上传队列里一行下面那句话（网页 pages/album/uploadText.ts）。
enum UploadText {
    /// 一张为什么停下：图册认得的错误码有自己的一句。
    static func error(_ e: UploadFailure) -> String {
        let q = Copy.album.queue.error.self
        let bytes = { (n: Int?) in n.map(AlbumLogic.formatBytes) }
        switch e.apiCode {
        case .albumFull:
            if let used = bytes(e.used), let limit = bytes(e.limit) { return q.album_full(used, limit) }
            return Copy.ios.album.queue.albumFull
        case .payloadTooLarge:
            if let size = bytes(e.size), let limit = bytes(e.limit) { return q.payload_too_large(size, limit) }
            return Copy.ios.album.queue.tooLarge
        case .videoNotSupported: return q.video_not_supported
        case .unsupportedAlbumFile: return q.unsupported_album_file
        case .checksumMismatch: return q.checksum_mismatch
        case .uploadReservationLimit: return q.upload_reservation_limit
        case .bookArchived: return q.book_archived
        default:
            let details = e.rule.flatMap { try? JSONEncoder().encode(["rule": $0]) }
            return ErrorText.text(for: APIError(status: 0, code: e.apiCode, message: e.code, details: details))
        }
    }

    /// 一张照片下面的那一行。`now` 用来算还要等几秒。
    static func status(_ item: UploadItem, now: Date) -> String {
        let s = Copy.album.queue.status.self
        switch item.status {
        case .uploading:
            return s.uploading(item.size > 0 ? min(99, item.loaded * 100 / item.size) : 0)
        case .skipped:
            return item.wasDeleted ? s.skippedDeleted : s.skipped
        case .failed:
            return item.error.map(error) ?? ErrorText.text(for: APIError(status: 0, code: .unknown, message: ""))
        case .waiting:
            guard let w = item.wait else { return s.queued }
            let secs = w.until.map { max(1, Int(ceil($0.timeIntervalSince(now)))) } ?? 0
            switch w.reason {
            case .offline: return Copy.album.queue.wait.offline
            case .reservation: return Copy.album.queue.wait.reservation
            case .busy: return Copy.album.queue.wait.busy(secs)
            case .network: return Copy.album.queue.wait.network(secs)
            }
        case .queued: return s.queued
        case .preparing: return s.preparing
        case .registering: return s.registering
        case .finishing: return s.finishing
        case .done: return s.done
        case .needsFile: return s.needsFile
        }
    }
}

/// 上传队列（网页 UploadQueueList）：已传几张、清掉已传完的，每一张的名字、大小、进度和那一步，重试、放弃。
struct UploadQueueList: View {
    let items: [UploadItem]
    let onRetry: (UploadItem) -> Void
    let onRemove: (UploadItem) -> Void
    let onClearDone: () -> Void

    var body: some View {
        if !items.isEmpty {
            let waiting = items.contains { $0.status == .waiting }
            TimelineView(.periodic(from: .now, by: waiting ? 1 : 3600)) { context in
                list(now: context.date)
            }
        }
    }

    private func list(now: Date) -> some View {
        let done = items.filter(\.isFinished).count
        let working = items.contains(where: \.isWorking)
        return VStack(alignment: .leading, spacing: 4) {
            AdaptiveStack(spacing: 12) {
                Text(Copy.album.queue.summary(done, items.count)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("album.queue.summary")
                Spacer(minLength: 0)
                if done > 0 {
                    Button(Copy.album.queue.clearDone, action: onClearDone).buttonStyle(.tp(.link))
                        .accessibilityIdentifier("album.queue.clearDone")
                }
            }
            if items.contains(where: \.livePhoto) {
                Text(Copy.ios.album.queue.livePhoto).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .fixedSize(horizontal: false, vertical: true)
            }
            if working {
                Text(Copy.ios.album.queue.keepsGoing).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .fixedSize(horizontal: false, vertical: true)
            }
            VStack(alignment: .leading, spacing: 0) {
                ForEach(Array(items.enumerated()), id: \.element.key) { i, item in
                    UploadQueueRow(item: item, first: i == 0, now: now, onRetry: { onRetry(item) },
                                   onRemove: { onRemove(item) })
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.album.queue.heading)
        .accessibilityIdentifier("album.queue")
    }
}

/// 队列里的一张（网页 QueueRow）。
struct UploadQueueRow: View {
    let item: UploadItem
    let first: Bool
    let now: Date
    let onRetry: () -> Void
    let onRemove: () -> Void

    var body: some View {
        let failed = item.status == .failed
        let q = Copy.album.queue.self
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(item.name).tpFont(.body).foregroundStyle(.tp(.ink)).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: 0)
                Text(AlbumLogic.formatBytes(item.size)).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
            if item.status == .uploading { progress }
            AdaptiveStack(spacing: 12) {
                Text((failed ? "! " : "") + UploadText.status(item, now: now)
                     + (item.status == .needsFile ? " · \(q.pickAgain)" : ""))
                    .tpFont(.secondary).foregroundStyle(.tp(failed ? .attention : .ink3))
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("album.queue.status")
                Spacer(minLength: 0)
                HStack(spacing: 12) {
                    if failed && item.retryable != false && item.file != nil {
                        Button(q.retry, action: onRetry).buttonStyle(.tp(.link))
                            .accessibilityLabel("\(q.retry) \(item.name)")
                    }
                    if !item.isFinished {
                        let label = item.photo != nil && !failed ? q.giveUp : q.remove
                        Button(label, action: onRemove).buttonStyle(.tp(.link))
                            .accessibilityLabel("\(label) \(item.name)")
                    }
                }
            }
        }
        .padding(.vertical, 8)
        .overlay(alignment: .top) { if !first { TPDivider() } }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("album.queue.row")
    }

    private var percent: Int { item.size > 0 ? min(100, item.loaded * 100 / item.size) : 0 }

    private var progress: some View {
        GeometryReader { geo in
            Capsule().fill(Color.tp(.muted))
                .overlay(alignment: .leading) {
                    Capsule().fill(Color.tp(.accent)).frame(width: geo.size.width * CGFloat(percent) / 100)
                }
        }
        .frame(height: 4)
        .accessibilityElement()
        .accessibilityLabel(item.name)
        .accessibilityValue("\(percent)%")
        .accessibilityAddTraits(.updatesFrequently)
    }
}
