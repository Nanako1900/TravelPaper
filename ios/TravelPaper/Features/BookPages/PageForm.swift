import Foundation

/// 加一页、改这一页的表单（网页 pages/book/pageForm.ts）：标题、Markdown 正文、挂到哪一天。纯函数，测试在 BookPagesTests。
enum PageForm {
    static let titleMax = 80
    /// 正文和手记的上限（网页 MARKDOWN_MAX，openapi maxLength 65536）。
    static let markdownMax = 65536

    struct Values: Equatable {
        var title = ""
        var body = ""
        /// 空的：不挂到某一天。
        var pinnedDate = ""

        init(title: String = "", body: String = "", pinnedDate: String = "") {
            self.title = title
            self.body = body
            self.pinnedDate = pinnedDate
        }

        init(_ page: Page?) {
            self.init(title: page?.title ?? "", body: page?.bodyMd ?? "", pinnedDate: page?.pinnedDate ?? "")
        }
    }

    enum Field: Hashable { case title, body }

    /// 一次说出全部问题。字数按 Unicode 码点数，和网页、服务端一样。
    static func validate(_ v: Values) -> [Field: String] {
        let t = Copy.book.pages.editor.self
        var errors: [Field: String] = [:]
        let title = trimmed(v.title)
        if title.isEmpty {
            errors[.title] = t.titleRequired
        } else if title.unicodeScalars.count > titleMax {
            errors[.title] = t.titleTooLong
        }
        if body(v).unicodeScalars.count > markdownMax { errors[.body] = t.bodyTooLong }
        return errors
    }

    /// 新的一页的请求体（不挂日期时写 null）。
    static func newBody(_ v: Values) -> [String: JSONValue] {
        ["title": .string(trimmed(v.title)), "body_md": .string(body(v)),
         "pinned_date": v.pinnedDate.isEmpty ? .null : .string(v.pinnedDate)]
    }

    /// 只发改了的字段（JSON 合并补丁）：冲突之后「还是用我的」不会盖掉对方改的别的字段。
    static func patch(_ page: Page, _ v: Values) -> [String: JSONValue] {
        var patch: [String: JSONValue] = [:]
        if trimmed(v.title) != page.title { patch["title"] = .string(trimmed(v.title)) }
        // 没动过正文就不发：不顺手改一页里早就有的字。
        if v.body != page.bodyMd, body(v) != page.bodyMd { patch["body_md"] = .string(body(v)) }
        if v.pinnedDate != page.pinnedDate ?? "" {
            patch["pinned_date"] = v.pinnedDate.isEmpty ? .null : .string(v.pinnedDate)
        }
        return patch
    }

    /// 存下来的正文：表格的分隔行换回连字符。
    private static func body(_ v: Values) -> String { Markdown.repairTableRules(v.body) }

    enum Direction { case up, down }

    /// 挪一格之后排在哪一页后面（`after` 为 nil：排到最前）。
    struct MoveTarget: Equatable { let after: String? }

    /// 挪不动（已经在最前、最后，或者不在列表里）时为 nil。
    static func moveTarget(_ pages: [Page], id: String, _ direction: Direction) -> MoveTarget? {
        guard let i = pages.firstIndex(where: { $0.id == id }) else { return nil }
        switch direction {
        case .up: return i == 0 ? nil : MoveTarget(after: i >= 2 ? pages[i - 2].id : nil)
        case .down: return i + 1 < pages.count ? MoveTarget(after: pages[i + 1].id) : nil
        }
    }

    /// 列表里标题下面的两行摘要：去掉标记，开头只是重复标题的那一行不算。
    static func excerpt(_ page: Page) -> String {
        // 摘要只要 80 个字，长的正文不用全部读：先截断，再找重复标题的那一行。
        let start = String(page.bodyMd.prefix(4000))
        return String(Markdown.plainText(Markdown.stripLeadingTitle(start, title: page.title)).prefix(80))
    }

    private static func trimmed(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }
}
