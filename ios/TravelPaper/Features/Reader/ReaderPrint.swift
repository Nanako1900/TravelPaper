import SwiftUI
import UIKit

/// 打印 / 存成 PDF（网页 window.print() 加 features/book/print.css）：把整本书排成 A4 的 PDF，交给系统的打印面板
/// （在那里也能存成 PDF、分享）。字是矢量的字，不是截图；PDF 只在内存里，不写文件。
///
/// 照网页的打印样式：没有目录、按钮和「在地图上看」，每一天另起一页，表格用整张纸的宽度、不左右滑。
/// 一块一块地往下放（一项、一段、表格的一行），放不下就换页，不从中间切开；一块比一整页还长时才接着画到下一页。
@MainActor
enum ReaderPrinter {
    /// 纸和边距，单位是点（A4，上下 16 毫米、左右 14 毫米）。
    static let paper = CGSize(width: 595, height: 842)
    static let margin = CGSize(width: 40, height: 45)
    /// 网页的像素到纸上的点：96 像素 = 72 点。照屏幕的字号排，再整个缩小。
    static let scale: CGFloat = 0.75
    static var contentWidth: CGFloat { (paper.width - margin.width * 2) / scale }

    struct Block {
        let view: AnyView
        /// 和上一块之间空多少（换页后不空）。
        let gap: CGFloat
        var startsPage = false
        /// 这一块要画的图。
        let photo: String?

        init(gap: CGFloat = 16, startsPage: Bool = false, photo: ReaderBook.Photo? = nil,
             @ViewBuilder _ view: () -> some View) {
            self.view = AnyView(view())
            self.photo = photo?.path
            self.gap = gap
            self.startsPage = startsPage
        }
    }

    static func present(_ book: ReaderBook, images loader: ImageLoader) async {
        // 画到哪一块才读哪一张，画完就放开：一本 30 天的书有上百张图，都解开放着要几百 MB。
        let data = await pdf(book) { path in await jpeg(loader.thumbnail(path, maxPixel: 1400)) }
        let info = UIPrintInfo.printInfo()
        info.jobName = book.title
        info.outputType = .general
        let controller = UIPrintInteractionController.shared
        controller.printInfo = info
        controller.printingItem = data
        controller.present(animated: true)
    }

    // MARK: - 排版

    /// 压成 JPEG 再放进 PDF：不压的像素一张就是几 MB。
    nonisolated static func jpeg(_ image: UIImage?) async -> UIImage? {
        guard let image else { return nil }
        return image.jpegData(compressionQuality: 0.85).flatMap(UIImage.init(data:)) ?? image
    }

    static func pdf(_ book: ReaderBook, image: @MainActor (String) async -> UIImage?) async -> Data {
        let data = NSMutableData()
        var box = CGRect(origin: .zero, size: paper)
        guard let consumer = CGDataConsumer(data: data),
              let context = CGContext(consumer: consumer, mediaBox: &box, [kCGPDFContextTitle: book.title] as CFDictionary)
        else { return Data() }
        let room = paper.height - margin.height * 2
        var used: CGFloat = 0
        context.beginPDFPage(nil)
        func newPage() {
            context.endPDFPage()
            context.beginPDFPage(nil)
            used = 0
        }
        for block in blocks(book) {
            var images: [String: UIImage] = [:]
            if let path = block.photo { images[path] = await image(path) }
            let renderer = ImageRenderer(content: block.view
                .frame(width: contentWidth, alignment: .leading)
                .environment(\.readerPrint, ReaderPrintContext(images: images))
                .environment(\.dynamicTypeSize, .large)
                .environment(\.colorScheme, .light))
            renderer.render(rasterizationScale: 2) { size, draw in
                let height = size.height * scale
                guard height > 0 else { return }
                if used > 0 {
                    if block.startsPage || used + block.gap * scale + height > room { newPage() } else { used += block.gap * scale }
                }
                // 比一整页还长的一块：一页一页接着画。
                var drawn: CGFloat = 0
                while true {
                    context.saveGState()
                    context.clip(to: CGRect(x: 0, y: margin.height, width: paper.width, height: room))
                    context.translateBy(x: margin.width, y: paper.height - margin.height - used - height + drawn)
                    context.scaleBy(x: scale, y: scale)
                    draw(context)
                    context.restoreGState()
                    if used + height - drawn <= room + 0.5 {
                        used += height - drawn
                        break
                    }
                    drawn += room - used
                    newPage()
                }
            }
            await Task.yield()
        }
        context.endPDFPage()
        context.closePDF()
        return data as Data
    }

    // MARK: - 一块一块

    static func blocks(_ book: ReaderBook) -> [Block] {
        let split = ReaderLogic.splitPages(book.pages, dates: book.days.map(\.date))
        var out: [Block] = [
            Block(photo: book.coverPhoto) { ReaderCover(book: book) { EmptyView() } },
            Block(gap: 32) { ReaderOverview(book: book) },
        ]
        for (i, day) in book.days.enumerated() {
            out += blocks(day, number: i + 1, book: book, pages: split.byDate[day.date] ?? [])
        }
        if !split.free.isEmpty {
            out.append(Block(gap: 32, startsPage: true) {
                Text(Copy.book.reader.pages).readerFont(.dayTitle).foregroundStyle(.tp(.ink))
            })
            for page in split.free { out += blocks(page) }
        }
        return out
    }

    private static func blocks(_ day: ReaderBook.Day, number: Int, book: ReaderBook, pages: [ReaderBook.Page]) -> [Block] {
        var out: [Block] = [Block(gap: 32, startsPage: true) { ReaderDayHeading(day: day, number: number) }]
        if day.photo != nil { out.append(Block(photo: day.photo) { ReaderFigure(photo: day.photo, label: "") }) }
        if day.items.isEmpty {
            out.append(Block { ReaderDayItems(day: day, photos: [:]) })
        } else {
            let earlier = TimeOrder.periodsOutOfOrder(day.items.map { ($0.id, $0.time) })
            for entry in ReaderLogic.sequence(items: day.items, legs: day.legs) {
                var photo: ReaderBook.Photo?
                if case .item(let item) = entry { photo = book.itemPhotos[item.id] }
                out.append(Block(photo: photo) {
                    ReaderDayEntryView(entry: entry, photos: book.itemPhotos, earlier: earlier)
                })
            }
        }
        for page in pages { out += blocks(page) }
        if !day.journals.isEmpty {
            out.append(Block(gap: 24) { Text(Copy.book.reader.journals).readerFont(.journalsTitle).foregroundStyle(.tp(.ink)) })
            for entry in day.journals {
                let person = book.members.first { $0.id == entry.memberID }
                let name = person?.name ?? Copy.book.reader.untitledMember
                out.append(Block { Text(name).readerFont(.person, .semibold).foregroundStyle(.tp(.ink)) })
                out += blocks(entry.body, title: nil, style: .journal)
            }
        }
        return out
    }

    private static func blocks(_ page: ReaderBook.Page) -> [Block] {
        [Block(gap: 24) { Text(page.title).readerFont(.pageTitle).foregroundStyle(.tp(.ink)) }]
            + blocks(page.body, title: page.title, style: .page)
    }

    /// 正文：列表一条一块，表格一行一块，长的段落再分开。
    private static func blocks(_ source: String, title: String?, style: TPReaderStyle) -> [Block] {
        let parsed = Markdown.parse(title.map { Markdown.stripLeadingTitle(source, title: $0) } ?? source)
        return parsed.flatMap { block -> [Block] in
            switch block {
            case .paragraph(let content):
                return pieces(content).enumerated().map { i, piece in
                    Block(gap: i == 0 ? 12 : 0) { ReaderText(piece, style: style) }
                }
            case .list(let ordered, let start, let items):
                return items.enumerated().map { i, item in
                    Block(gap: i == 0 ? 12 : 4) {
                        MarkdownListItem(number: ordered ? start + i : nil, content: item, style: style)
                    }
                }
            case .table(let head, let rows):
                let widths = TableLayout.columnWidths(
                    floors: head.map { _ in 0 }, widest: TableLayout.widest(head, rows), em: TPReaderStyle.table.size,
                    padding: MarkdownTable.padding, available: contentWidth)
                return [Block(gap: 12) { MarkdownTableRow(cells: head, widths: widths, header: true) }]
                    + rows.map { row in Block(gap: 0) { MarkdownTableRow(cells: row, widths: widths, header: false) } }
            case .heading, .quote:
                return [Block(gap: 12) { MarkdownBlockView(block: block, style: style) }]
            }
        }
    }

    /// 一段字太长（可能超过一页）时在换行处分成几块，每块最多大约半页；没有换行可分的整段留着。
    static func pieces(_ content: [MarkdownInline], limit: Int = 700) -> [[MarkdownInline]] {
        var out: [[MarkdownInline]] = [[]]
        var length = 0
        for piece in content {
            if piece == .lineBreak {
                length += 40
                if length > limit {
                    out.append([])
                    length = 0
                    continue
                }
            } else {
                length += Markdown.flat([piece]).count
            }
            out[out.count - 1].append(piece)
        }
        return out.filter { !$0.isEmpty }
    }
}
