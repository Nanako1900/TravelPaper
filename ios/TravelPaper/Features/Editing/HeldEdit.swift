import Foundation

/// 页面上直接改的一格（书名、只读链接到哪天）：选了、写了还没存的时候，页面可能重读过（回到前台、下拉刷新），
/// 服务端的这一格已经被别人改了。没动过就换上新的；动过的留着，并且记得人是看着哪一版改的（`base`），
/// 保存时带那一版，服务端会说冲突，不会没看见就盖掉别人的。
struct HeldEdit<Source> {
    /// 服务端现在的字。
    private var shown: String?
    /// 开始改时看到的那一版，和它的字。
    private var base: (text: String, source: Source)?

    /// 服务端的字变了（或者第一次出现）：返回格子里该显示的。
    mutating func sync(_ text: String, server: String, source: Source) -> String {
        defer { shown = server }
        guard shown == nil || text == shown || text == server else { return text }
        base = (server, source)
        return server
    }

    /// 保存时写在哪一版上。
    /// 这一格还是开始改时的样子（别处变了没关系）：写在现在的上面，不无故冲突。
    func target(server: String, source: Source) -> Source {
        guard let base, base.text != server else { return source }
        return base.source
    }
}
