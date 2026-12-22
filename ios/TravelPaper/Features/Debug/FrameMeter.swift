#if DEBUG
import SwiftUI
import UIKit

/// 量滑动用的（只在调试版，带 `TP_FRAME_LOG` 启动才有）：主线程每一帧记一次间隔，读屏的名字里写结果，点一下从零记起。
/// XCTest 的卡顿指标在模拟器上没有数，所以自己记。用在 TravelPaperPerformance（README「量性能」）。
struct FrameMeter: UIViewRepresentable {
    func makeUIView(context: Context) -> FrameMeterView { FrameMeterView() }
    func updateUIView(_ view: FrameMeterView, context: Context) {}
}

final class FrameMeterView: UIView {
    /// 一帧该有多长（60 帧）。
    private static let frame = 1.0 / 60
    private var last: CFTimeInterval?
    private var frames = 0
    private var late = 0
    private var lateTime: CFTimeInterval = 0
    private var total: CFTimeInterval = 0
    private var worst: CFTimeInterval = 0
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
            String(format: "frames=%d late=%d late_ms=%.0f total_s=%.1f hitch_ms_per_s=%.1f worst_ms=%.0f",
                   frames, late, lateTime * 1000, total, total > 0 ? lateTime * 1000 / total : 0, worst * 1000)
        }
        set {}
    }

    @objc private func clear() {
        (frames, late, lateTime, total, worst, last) = (0, 0, 0, 0, 0, nil)
    }

    @objc private func tick(_ link: CADisplayLink) {
        defer { last = link.timestamp }
        guard let last else { return }
        let gap = link.timestamp - last
        frames += 1
        total += gap
        worst = max(worst, gap)
        if gap > Self.frame * 1.5 {
            late += 1
            lateTime += gap - Self.frame
        }
    }
}
#endif
