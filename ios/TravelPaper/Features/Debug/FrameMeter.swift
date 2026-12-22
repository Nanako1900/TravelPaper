#if DEBUG
import SwiftUI
import UIKit

/// 量滑动用的（只在调试版，带 `TP_FRAME_LOG` 启动才有）：主线程每一帧记一次间隔，读屏的名字里写结果，点一下从零记起。
/// XCTest 的卡顿指标在模拟器上没有数，所以自己记。用在 TravelPaperPerformance（README「量性能」）。
struct FrameMeter: UIViewRepresentable {
    func makeUIView(context: Context) -> FrameMeterView { FrameMeterView() }
    func updateUIView(_ view: FrameMeterView, context: Context) {}
}

/// 从进程开始到页面有内容用了多久（App 自己记：界面测试看一眼界面要等一两秒，从外面量不准）。
@MainActor
enum LaunchClock {
    private(set) static var contentSeconds: Double?

    /// 第一次有内容的那一刻调一次，之后的不算。没带 `TP_FRAME_LOG` 时什么也不做。
    static func contentAppeared() {
        guard contentSeconds == nil, ProcessInfo.processInfo.environment["TP_FRAME_LOG"] != nil,
              let start = processStart() else { return }
        // 等这一帧交出去。
        DispatchQueue.main.async { contentSeconds = Date().timeIntervalSince(start) }
    }

    private static func processStart() -> Date? {
        var info = kinfo_proc()
        var size = MemoryLayout<kinfo_proc>.stride
        var query: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, getpid()]
        guard sysctl(&query, UInt32(query.count), &info, &size, nil, 0) == 0 else { return nil }
        let t = info.kp_proc.p_starttime
        return Date(timeIntervalSince1970: Double(t.tv_sec) + Double(t.tv_usec) / 1_000_000)
    }
}

/// 一段时间里的帧。
private struct FrameTally {
    /// 一帧该有多长（60 帧）。
    static let frame = 1.0 / 60
    var frames = 0
    var late = 0
    var lateTime: CFTimeInterval = 0
    var total: CFTimeInterval = 0
    var worst: CFTimeInterval = 0

    mutating func add(_ gap: CFTimeInterval) {
        frames += 1
        total += gap
        worst = max(worst, gap)
        if gap > Self.frame * 1.5 {
            late += 1
            lateTime += gap - Self.frame
        }
    }

    var text: String {
        String(format: "frames=%d late=%d late_ms=%.0f total_s=%.1f hitch_ms_per_s=%.1f worst_ms=%.0f",
               frames, late, lateTime * 1000, total, total > 0 ? lateTime * 1000 / total : 0, worst * 1000)
    }
}

/// 两份数：全部的帧，和页面在动的帧（`moving`：这一帧里有滚动视图的位置变了）。两次滑动之间 XCUITest 在主线程上读一遍界面，
/// 一读几十到上千毫秒，那时画面停着，没有掉帧可看；只有第二份说的是滑动。滑动中间被它卡住的仍算在第二份里。
final class FrameMeterView: UIView {
    private var last: CFTimeInterval?
    private var all = FrameTally()
    private var moving = FrameTally()
    private var scrolls: [UIScrollView] = []
    private var offsets: [CGPoint] = []
    private var link: CADisplayLink?

    override init(frame: CGRect) {
        super.init(frame: frame)
        isAccessibilityElement = true
        accessibilityIdentifier = "perf.frames"
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(clear)))
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { nil }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        link?.invalidate()
        link = nil
        guard window != nil else { return }
        let link = CADisplayLink(target: self, selector: #selector(tick))
        link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 60, preferred: 60)
        link.add(to: .main, forMode: .common)
        self.link = link
    }

    override var accessibilityLabel: String? {
        get {
            "moving: \(moving.text) | all: \(all.text) content_s=\(String(format: "%.2f", LaunchClock.contentSeconds ?? -1))"
        }
        set {}
    }

    @objc private func clear() {
        (all, moving, last) = (FrameTally(), FrameTally(), nil)
        scrolls = window.map(Self.scrollViews) ?? []
        offsets = scrolls.map(\.contentOffset)
    }

    private static func scrollViews(in view: UIView) -> [UIScrollView] {
        ((view as? UIScrollView).map { [$0] } ?? []) + view.subviews.flatMap(scrollViews)
    }

    @objc private func tick(_ link: CADisplayLink) {
        let now = scrolls.map(\.contentOffset)
        defer { (last, offsets) = (link.timestamp, now) }
        guard let last else { return }
        let gap = link.timestamp - last
        all.add(gap)
        if now != offsets { moving.add(gap) }
    }
}
#endif
