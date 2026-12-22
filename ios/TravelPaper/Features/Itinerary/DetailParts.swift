import SwiftUI

/// 详情里带标题的一块（网页 DetailSection）：标题 15/21 半粗，下面隔 8。
struct DetailSection<Content: View>: View {
    let title: String
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
            content
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 「复制」：放进剪贴板，按钮上就地说「已复制」（网页 CopyButton）。
struct CopyButton: View {
    let text: String
    let label: String
    var name: String?
    @State private var copied = false

    var body: some View {
        Button {
            UIPasteboard.general.string = text
            copied = true
            Haptics.light()
            UIAccessibility.post(notification: .announcement, argument: Copy.itemDetail.place.copied)
        } label: {
            // 「复制」两个字只有 28 宽：能点的地方补到 44。
            Text(copied ? Copy.itemDetail.place.copied : label)
                .frame(minWidth: TPSpace.target, alignment: .leading)
        }
        .buttonStyle(.tp(.link))
        .accessibilityLabel(name ?? label)
    }
}

/// 标签和值一行一个（网页 FactList）：中性底，圆角 10；柜台上要念的号码加粗，可以复制。
struct FactList: View {
    let facts: [Fact]
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private func name(_ f: Fact) -> some View {
        Text(f.label).tpFont(.secondary).foregroundStyle(.tp(.ink3))
    }

    private func value(_ f: Fact) -> some View {
        AdaptiveStack(alignment: .firstTextBaseline, verticalSpacing: 0) {
            Text(f.value)
                .tpFont(.body, f.copyable ? .semibold : .regular, digits: f.tabular)
                .foregroundStyle(.tp(.ink))
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
            if f.copyable {
                CopyButton(text: f.value, label: Copy.itemDetail.place.copy,
                           name: Copy.itemDetail.place.copyNamed(f.label))
            }
        }
    }

    var body: some View {
        if !facts.isEmpty {
            Group {
                if dynamicTypeSize.isAccessibilitySize {
                    // 两列时右边只剩半个屏幕，金额和确认号会从中间断开：名字放在上面。
                    VStack(alignment: .leading, spacing: 8) {
                        ForEach(facts, id: \.self) { f in
                            VStack(alignment: .leading, spacing: 0) {
                                name(f)
                                value(f)
                            }
                        }
                    }
                } else {
                    Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 16, verticalSpacing: 4) {
                        ForEach(facts, id: \.self) { f in
                            GridRow {
                                name(f)
                                value(f)
                                    .frame(minHeight: 28, alignment: .leading)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                    }
                }
            }
            .padding(.vertical, 10)
            .padding(.horizontal, 12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        }
    }
}

/// 详情顶上的配图（网页 DetailPhotos）：整宽 4:3，几张时左右滑、右下「1 / 2」，点开看大图；
/// 下面是正在看的那张的来源（自己拍的不写）。没有图时什么也不画，详情从标题开始。
struct DetailPhotos: View {
    let ids: [String]
    let title: String
    @Environment(BookStore.self) private var bookStore
    @State private var viewer: ViewerRequest?

    var body: some View {
        let entries = ids.map { bookStore.itinerary.attachment($0) }
        // 中途删掉的（404）不画；还在读的先留位置。
        let shown = entries.filter { !($0.error?.code == .notFound) }
        let loaded = shown.compactMap(\.value)
        let alt = Copy.photos.itemAlt(title)
        Group {
            if !loaded.isEmpty {
                Figure(photos: loaded.enumerated().map { i, a in
                    Figure.Photo(id: a.id, path: a.urls.content,
                                 origin: a.photo.map { PhotoCredit.Origin($0.origin) } ?? .own,
                                 sourceName: a.photo?.sourceName ?? "",
                                 sourceURL: DetailFacts.safeHTTPURL(a.photo?.sourceUrl),
                                 label: ItineraryCopy.openPhoto(i + 1, of: loaded.count))
                }) { index in
                    viewer = ViewerRequest(photos: loaded.enumerated().map { i, a in
                        .init(id: a.id, path: a.urls.content,
                              label: loaded.count > 1 ? Copy.photos.nth(alt, i + 1) : alt)
                    }, index: index)
                }
            } else if shown.contains(where: { $0.value == nil && $0.error == nil }) {
                SkeletonBlock(height: 0, radius: 0).aspectRatio(4.0 / 3.0, contentMode: .fit)
                    .frame(maxWidth: .infinity)
            }
        }
        .task(id: ids) {
            await ItineraryStore.loadAll(entries)
        }
        .fullScreenCover(item: $viewer) { PhotoViewer(photos: $0.photos, index: $0.index) }
    }
}

/// 地点：名字，地址和「复制地址」（网页 PlaceBlock）。
struct PlaceBlock: View {
    let place: Components.Schemas.Place

    var body: some View {
        DetailSection(title: Copy.itemDetail.place.heading) {
            VStack(alignment: .leading, spacing: 2) {
                Text(place.name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                if let address = place.address?.trimmingCharacters(in: .whitespacesAndNewlines), !address.isEmpty {
                    AdaptiveStack(spacing: 12, verticalSpacing: 0) {
                        Text(address).tpFont(.body).foregroundStyle(.tp(.ink2)).selectableText()
                            .fixedSize(horizontal: false, vertical: true)
                        CopyButton(text: address, label: Copy.itemDetail.place.copyAddress)
                    }
                }
            }
        }
    }
}

/// 预订：谁订、截止、已付、预订码，备注，「在预订清单里看」（网页 BookingBlock）。
struct BookingBlock: View {
    let booking: Booking
    let overview: BookOverview
    let money: MoneyBook
    @Environment(AppRouter.self) private var router

    var body: some View {
        DetailSection(title: Copy.itemDetail.booking.heading) {
            FactList(facts: DetailFacts.booking(booking, me: overview.book.me, members: overview.members, book: money))
            if let note = booking.note, !note.isEmpty {
                Text(note).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            Button { router.follow(.bookings) } label: {
                Text(Copy.itemDetail.booking.toList)
                    .tpFont(.control, .medium)
                    .foregroundStyle(.tp(.accent))
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
        }
    }
}

/// 凭证（网页 DetailVouchers）：这一项和它的预订的订单截图、车票、PDF，大到在柜台上好找；点开看（存在手机上，
/// 离线也能打开，方块上写「已存到手机」）。加凭证走普通的上传（拍一张、选文件，传到这一项上）；删在编辑面板里。
/// 归档的书没有凭证时整块不画。
struct VouchersBlock: View {
    let ids: [String]
    let itemID: String
    let archived: Bool
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var uploads: AttachmentUploads?

    var body: some View {
        let all = AttachmentsSection.unique(ids + (uploads?.uploaded ?? []))
        let entries = all.map { bookStore.itinerary.attachment($0) }
        let loaded = entries.contains { $0.value != nil }
        let pending = entries.contains { $0.value == nil && $0.error == nil }
        let failed = entries.contains { $0.value == nil && $0.error != nil && $0.error?.code != .notFound }
        if !(archived && !pending && !failed && !loaded) {
            DetailSection(title: Copy.itemDetail.vouchers.heading) {
                if !all.isEmpty { VoucherGrid(ids: all) }
                if !archived {
                    if !pending && !loaded {
                        Text(Copy.itemDetail.vouchers.hint).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                    if let uploads {
                        FilePickers(identifier: "vouchers") { uploads.add($0) }
                        UploadList(uploads: uploads)
                    }
                }
            }
            .onAppear(perform: start)
        }
    }

    private func start() {
        guard uploads == nil else { return }
        let book = bookStore
        let u = AttachmentUploads(bookID: book.bookID, target: .init(_type: .item, id: itemID), env: env)
        u.onUploaded = { book.itinerary.attachment($0.id).set($0) }
        u.refresh = { await book.refreshAfterAttachments() }
        uploads = u
    }
}

/// 备注、链接、预估花费（网页 MoreBlocks）。
struct MoreBlocks: View {
    let item: Item
    let money: MoneyBook

    var body: some View {
        let m = Copy.itemDetail.more.self
        if let note = item.note?.trimmingCharacters(in: .whitespacesAndNewlines), !note.isEmpty {
            DetailSection(title: m.note) {
                Text(note).tpFont(.body).foregroundStyle(.tp(.ink)).selectableText()
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        let links = DetailFacts.links(item.links)
        if !links.isEmpty {
            DetailSection(title: m.links) {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(links, id: \.url) { l in
                        Link(destination: l.url) {
                            Text(l.label).tpFont(.body).foregroundStyle(.tp(.accent))
                                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                                .contentShape(Rectangle())
                        }
                    }
                }
            }
        }
        if let estimate = item.estimate {
            DetailSection(title: m.estimate) {
                Text(MoneyFormat.formatRange(min: estimate.min, max: estimate.max, currency: estimate.currency, book: money)
                     + (item.estimatePerPerson ? " \(m.perPerson)" : ""))
                    .tpFont(.body, digits: true)
                    .foregroundStyle(.tp(.ink))
            }
        }
    }
}

/// 接下来：去下一站怎么走（网页 NextLegLine）。路段自己的地图链接齐全时右边「看这一段」。
struct NextLegBlock: View {
    let leg: Leg
    let to: String
    let money: MoneyBook
    @Environment(\.openURL) private var openURL

    var body: some View {
        let url = DetailFacts.isCompleteMapsURL(leg.mapsUrl, needsOrigin: true) ? DetailFacts.safeHTTPURL(leg.mapsUrl) : nil
        DetailSection(title: Copy.itemDetail.more.next) {
            HStack(alignment: .top, spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(Copy.itemDetail.more.nextTo(to)).tpFont(.body, .medium).foregroundStyle(.tp(.ink))
                    Text(line).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                    if let note = leg.note, !note.isEmpty {
                        Text(note).tpFont(.label).foregroundStyle(.tp(.ink3))
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if let url {
                    Button(Copy.ui.leg.view) { openURL(url) }
                        .tpFont(.secondary, .semibold)
                        .foregroundStyle(.tp(.accent))
                        .buttonStyle(.tapTarget)
                }
            }
            .padding(.vertical, 8)
            .padding(.horizontal, 12)
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                    .strokeBorder(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 1, dash: [4, 3]))
            }
            .accessibilityElement(children: .combine)
        }
    }

    /// 「巴士 · 约 35 分钟 · JP¥600 每人」，金额加粗。
    private var line: AttributedString {
        let parts = [Copy.ui.leg.modes[leg.mode.rawValue], leg.minutes.map { Copy.ui.leg.minutes($0) }].compactMap { $0 }
        var text = AttributedString(parts.joined(separator: " · "))
        if let cost = leg.cost {
            text.append(AttributedString(" · "))
            var amount = AttributedString(MoneyFormat.format(cost.value, book: money))
            amount.inlinePresentationIntent = .stronglyEmphasized
            text.append(amount)
            if leg.costPerPerson { text.append(AttributedString(" \(Copy.ui.leg.perPerson)")) }
        }
        return text
    }
}
