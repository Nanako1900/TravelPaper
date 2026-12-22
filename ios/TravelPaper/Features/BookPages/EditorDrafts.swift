import Foundation
import Observation

/// 页面和手记里没保存的字，按人、按书留在内存里（`AppEnvironment.drafts`，整个 App 一个）。
/// 放在书的外面：回到我的旅书、打开别的书、登录过期再登录回来，字还在。只有写它的人看得到（键里有他的标识）；
/// 自己退出登录、换了人登录就全部丢掉。不写到手机上，关掉 App 就没有了。
@MainActor
@Observable
final class EditorDrafts {
    /// 改一页（或者加一页）改到一半的样子，和开始改时看到的那一页（版本是它的）。
    struct PageDraft: Equatable {
        let page: Page?
        var values: PageForm.Values
    }

    struct Book: Hashable {
        let owner: String
        let id: String
    }

    var journals: [Book: [String: JournalStore.Draft]] = [:]
    /// 里面的键是页面的标识，新的一页是空的。
    var pages: [Book: [String: PageDraft]] = [:]

    /// 登录的是这个人：别人的丢掉。
    func keepOnly(owner: String) {
        journals = journals.filter { $0.key.owner == owner }
        pages = pages.filter { $0.key.owner == owner }
    }

    func clear() {
        journals = [:]
        pages = [:]
    }
}
