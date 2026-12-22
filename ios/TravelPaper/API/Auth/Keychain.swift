import Foundation
import Security

/// 登录凭据只放钥匙串（AGENTS.md、设计文档 §2）。不进 UserDefaults、文件和日志。
struct Keychain: Sendable {
    let service: String
    /// 系统的读取。单元测试换成假的，做出「重启后还没解锁过」。
    var copy: @Sendable (CFDictionary) -> (OSStatus, Data?) = { query in
        var out: AnyObject?
        let status = SecItemCopyMatching(query, &out)
        return (status, out as? Data)
    }

    init(service: String = "org.travelpaper.session") {
        self.service = service
    }

    private func base(_ account: String) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: account]
    }

    @discardableResult
    func set(_ value: String, for account: String) -> Bool {
        SecItemDelete(base(account) as CFDictionary)
        var add = base(account)
        add[kSecValueData as String] = Data(value.utf8)
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        return SecItemAdd(add as CFDictionary, nil) == errSecSuccess
    }

    func get(_ account: String) -> String? {
        let (status, data) = read(account)
        guard status == errSecSuccess, let data else { return nil }
        return String(decoding: data, as: UTF8.self)
    }

    /// 重启后第一次解锁之前：东西可能在，只是现在读不到。
    func isLocked(_ account: String) -> Bool { read(account).0 == errSecInteractionNotAllowed }

    private func read(_ account: String) -> (OSStatus, Data?) {
        var query = base(account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        return copy(query as CFDictionary)
    }

    func remove(_ account: String) {
        SecItemDelete(base(account) as CFDictionary)
    }
}
