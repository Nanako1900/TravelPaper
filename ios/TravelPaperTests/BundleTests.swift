import Foundation
import Testing
@testable import TravelPaper

/// 打进 App 的东西：隐私清单、用途说明、只用浅色、图标。
@Suite struct BundleTests {
    @Test func privacyManifestSaysWhatTheCodeUses() throws {
        let url = try #require(Bundle.main.url(forResource: "PrivacyInfo", withExtension: "xcprivacy"))
        let plist = try #require(try PropertyListSerialization.propertyList(from: Data(contentsOf: url), format: nil)
            as? [String: Any])
        #expect(plist["NSPrivacyTracking"] as? Bool == false)
        #expect((plist["NSPrivacyTrackingDomains"] as? [String])?.isEmpty == true)
        let apis = try #require(plist["NSPrivacyAccessedAPITypes"] as? [[String: Any]])
        #expect(Set(apis.compactMap { $0["NSPrivacyAccessedAPIType"] as? String })
            == ["NSPrivacyAccessedAPICategoryUserDefaults", "NSPrivacyAccessedAPICategoryFileTimestamp"])
    }

    @Test func usageTextsAreChineseAndTheAppStaysLight() throws {
        let info = try #require(Bundle.main.infoDictionary)
        for key in ["NSCameraUsageDescription", "NSPhotoLibraryAddUsageDescription"] {
            let text = try #require(info[key] as? String)
            #expect(text.contains { $0 >= "\u{4E00}" && $0 <= "\u{9FFF}" }, "\(key)")
        }
        // 选照片走系统选择器，不读相册，所以不申请「读取」。
        #expect(info["NSPhotoLibraryUsageDescription"] == nil)
        #expect(info["UIUserInterfaceStyle"] as? String == "Light")
        let icons = info["CFBundleIcons"] as? [String: Any]
        #expect((icons?["CFBundlePrimaryIcon"] as? [String: Any])?["CFBundleIconName"] as? String == "AppIcon")
    }
}
