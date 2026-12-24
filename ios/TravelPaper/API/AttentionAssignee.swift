import Foundation

/// 提醒的 `assignee_member_id` 有三种意思（契约 Attention）：没有这一栏，提醒本来就是给我的；`null`，没人认领，转给了全体；
/// 有编号，原来是给这个人的，他现在接不了，转给了全体。生成的类型把前两种都读成 nil，所以读的时候把 `null` 记成
/// 空字符串（编号不会是空的）。存进手机的副本里也是它，断网再读出来还分得开。
extension KeyedDecodingContainer where Key == Components.Schemas.Attention.CodingKeys {
    /// `Attention` 自动合成的解码读可空的字符串时用的是这一个（同一个模块里更具体的重载优先；`AttentionTests` 看着）。
    func decodeIfPresent(_ type: String.Type, forKey key: Key) throws -> String? {
        guard contains(key) else { return nil }
        if try decodeNil(forKey: key) { return key == .assigneeMemberId ? "" : nil }
        return try decode(type, forKey: key)
    }
}

extension Attention {
    enum MeantFor: Equatable {
        case nobody
        case member(String)
    }

    /// 转给了全体的提醒原来是给谁的；nil 是本来就给我的。
    var meantFor: MeantFor? { assigneeMemberId.map { $0.isEmpty ? .nobody : .member($0) } }
}
