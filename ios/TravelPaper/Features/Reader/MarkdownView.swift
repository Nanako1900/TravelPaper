import SwiftUI

/// 画一页的正文或一段手记（网页 features/book/Markdown.tsx）。用户写的每一个字都只当文字画，只有 http(s) 的链接能点
/// （`Markdown` 解析时已经去掉别的）。阅读页、页面的预览、手记都用它。
struct MarkdownView: View {
    let source: String
    /// 这一页的名字：正文第一行只是重复它时不再写一遍。
    var title: String?
    var style: TPReaderStyle = .page
    /// 放在什么底上：表格钉住的第一列和右边的渐隐要用同一个底色。
    var ground: TPColor = .ground

    var body: some View {
        let blocks = Markdown.parse(title.map { Markdown.stripLeadingTitle(source, title: $0) } ?? source)
        VStack(alignment: .leading, spacing: 12) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in
                MarkdownBlockView(block: block, style: style, ground: ground)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .textSelection(.enabled)
    }
}

struct MarkdownBlockView: View {
    let block: MarkdownBlock
    let style: TPReaderStyle
    var ground: TPColor = .ground

    var body: some View {
        switch block {
        case .heading(let level, let content):
            ReaderText(content, style: [.heading1, .heading2, .heading3][min(max(level, 1), 3) - 1])
                .padding(.top, 8)
                .accessibilityAddTraits(.isHeader)
        case .paragraph(let content):
            ReaderText(content, style: style)
        case .quote(let content):
            ReaderText(content, style: style, color: .ink2)
                .padding(.leading, 14)
                .overlay(alignment: .leading) { Rectangle().fill(Color.tp(.lineStrong)).frame(width: 2) }
        case .list(let ordered, let start, let items):
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(items.enumerated()), id: \.offset) { i, item in
                    MarkdownListItem(number: ordered ? start + i : nil, content: item, style: style)
                }
            }
        case .table(let head, let rows):
            MarkdownTable(head: head, rows: rows, ground: ground)
        }
    }
}

/// 列表的一条：圆点或者「1.」在左边 24 点里。
struct MarkdownListItem: View {
    let number: Int?
    let content: [MarkdownInline]
    let style: TPReaderStyle

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 0) {
            Group {
                if let number {
                    Text(verbatim: "\(number).").padding(.trailing, 5).frame(minWidth: 24, alignment: .trailing)
                } else {
                    Text(verbatim: "•").padding(.leading, 6).frame(minWidth: 24, alignment: .leading)
                        .accessibilityHidden(true)
                }
            }
            .readerFont(style)
            .foregroundStyle(.tp(.ink))
            .fixedSize()
            ReaderText(content, style: style)
        }
        .accessibilityElement(children: .combine)
    }
}

/// 一段带加粗和链接的字。
struct ReaderText: View {
    let content: [MarkdownInline]
    let style: TPReaderStyle
    var weight: Font.Weight?
    var color: TPColor = .ink
    @Environment(\.dynamicTypeSize) private var type
    @Environment(\.readerPrint) private var print

    init(_ content: [MarkdownInline], style: TPReaderStyle, weight: Font.Weight? = nil, color: TPColor = .ink) {
        self.content = content
        self.style = style
        self.weight = weight
        self.color = color
    }

    var body: some View {
        let strong = style.font(type, weight: (weight ?? style.weight) == .bold ? .bold : .semibold)
        Text(Self.attributed(content, strong: strong, printing: print != nil))
            .readerFont(style, weight)
            .foregroundStyle(.tp(color))
            .fixedSize(horizontal: false, vertical: true)
            // 没有链接的一段点了没有反应，只能长按选中（见 `selectableText`）。
            .accessibilityIdentifier(content.contains(where: Self.hasLink) ? "" : "selectable")
    }

    private static func hasLink(_ piece: MarkdownInline) -> Bool {
        switch piece {
        case .text, .lineBreak: false
        case .link: true
        case .strong(let children): children.contains(where: hasLink)
        }
    }

    /// 链接是蓝字；印在纸上的是下划线（网页 print.css）。
    static func attributed(_ content: [MarkdownInline], strong: Font, printing: Bool = false) -> AttributedString {
        content.reduce(into: AttributedString()) { out, piece in
            switch piece {
            case .text(let s): out += AttributedString(s)
            case .lineBreak: out += AttributedString("\n")
            case .strong(let children):
                var part = attributed(children, strong: strong, printing: printing)
                part.font = strong
                out += part
            case .link(let url, let children):
                var part = attributed(children, strong: strong, printing: printing)
                if printing {
                    part.underlineStyle = .single
                } else {
                    part.link = url
                    part.foregroundColor = .tp(.accent)
                }
                out += part
            }
        }
    }
}

/// 正文里指向自己站点的链接在 App 里打开（和通用链接同一个入口），只读分享页和别的地址交给系统浏览器。
private struct BookLinksModifier: ViewModifier {
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router

    func body(content: Content) -> some View {
        content.environment(\.openURL, OpenURLAction { url in
            guard let link = DeepLink.parse(url, hosts: env.config.linkHosts) else { return .systemAction }
            if case .share = link { return .systemAction }
            router.handle(link, loggedIn: true)
            return .handled
        })
    }
}

extension View {
    /// 阅读页、手记里用户写的链接怎么打开。
    func opensBookLinks() -> some View { modifier(BookLinksModifier()) }
}
