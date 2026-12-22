import CoreText
import Network
import Observation
import Synchronization
import UIKit

/// 系统宋体（宋体-简）：阅读页的标题用它（设计文档 §5、ui.md §4）。
///
/// `Font.system(design: .serif)` 只管西文，汉字照样是苹方；宋体不随 iOS 预装，是 Apple 提供的「按需下载」的系统字体，
/// 由 CoreText 从 Apple 那里取，装在系统里，不进 App 的包。手机上已经有时只是激活，不联网。
/// 没有时只在不按流量计费、没开低数据模式的网络上取；取不到就还是原来的字，别的都不受影响。
@MainActor
@Observable
final class TPSongti {
    static let shared = TPSongti()
    nonisolated static let regular = "STSongti-SC-Regular"
    nonisolated static let bold = "STSongti-SC-Bold"

    /// 能用了：阅读页的标题跟着换过去。
    private(set) var isReady = false
    @ObservationIgnored private var asking = false

    /// 阅读页出现时叫一次。没成的下次出现时再试。
    func prepare() async {
        guard !isReady, !asking else { return }
        asking = true
        defer { asking = false }
        if !Self.installed { await Self.match(mayDownload: await Self.networkIsFree()) }
        isReady = Self.installed
    }

    nonisolated static func name(_ heavy: Bool) -> String { heavy ? bold : regular }

    private static var installed: Bool {
        UIFont(name: regular, size: 12) != nil && UIFont(name: bold, size: 12) != nil
    }

    private nonisolated static func networkIsFree() async -> Bool {
        for await path in NWPathMonitor() {
            return path.status == .satisfied && !path.isExpensive && !path.isConstrained
        }
        return false
    }

    /// 激活（需要而且允许时先下载）。回调在系统自己的队列上，可能叫很多次；只在结束、出错或者不让下载时返回一次。
    private nonisolated static func match(mayDownload: Bool) async {
        await withCheckedContinuation { (continuation: CheckedContinuation<Void, Never>) in
            let waiting = Mutex<CheckedContinuation<Void, Never>?>(continuation)
            let finish: @Sendable () -> Void = {
                waiting.withLock { c in
                    c?.resume()
                    c = nil
                }
            }
            let wanted = [regular, bold].map {
                CTFontDescriptorCreateWithAttributes([kCTFontNameAttribute: $0] as CFDictionary)
            }
            let started = CTFontDescriptorMatchFontDescriptorsWithProgressHandler(wanted as CFArray, nil) { state, _ in
                switch state {
                case .willBeginDownloading, .downloading:
                    if mayDownload { return true }
                    finish()
                    return false
                case .didFinish, .didFailWithError:
                    finish()
                    return true
                default:
                    return true
                }
            }
            if !started { finish() }
        }
    }
}
