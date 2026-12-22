import CryptoKit
import Foundation

/// PKCE（RFC 7636，只用 S256）的一对值，和 `state` 用的随机数。每次登录新的一对，只在内存里。
struct PKCE: Sendable {
    let verifier: String
    var challenge: String { Self.base64URL(Data(SHA256.hash(data: Data(verifier.utf8)))) }

    init() { verifier = Self.random() }
    init(verifier: String) { self.verifier = verifier }

    /// 32 个随机字节，base64url（43 个字符，RFC 7636 §4.1 的做法）。`SymmetricKey` 用系统的安全随机数，不会失败。
    static func random() -> String {
        SymmetricKey(size: .bits256).withUnsafeBytes { base64URL(Data($0)) }
    }

    static func base64URL(_ data: Data) -> String {
        data.base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }
}
