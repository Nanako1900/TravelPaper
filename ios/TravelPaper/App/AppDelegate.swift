import UIKit

/// 只为后台传输接一个系统回调：照片在后台传完（或者 App 被系统收回后传完）时，系统在后台重开或唤醒 App，
/// 把「事件处理完了告诉我」交过来。存起来，`BackgroundTransfer` 处理完事件时调用（设计文档 §7「后台上传」）。
final class AppDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication, handleEventsForBackgroundURLSession identifier: String,
                     completionHandler: @escaping () -> Void) {
        BackgroundSessionEvents.shared.store(identifier, completionHandler)
    }
}
