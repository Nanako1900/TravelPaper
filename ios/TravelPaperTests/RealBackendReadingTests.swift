import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 每一页要读的都从真的后端读一遍：解得出，也没有「这一版不认识」的东西。
    @Suite(.serialized) @MainActor struct Reading {
        /// 读到了，里面没有不认识的枚举值和不认识的一种。
        /// `knownOnly` 是 false：附件的 `target` 是两种的并集（凭证的、配图的），生成的类型两种都读，另一种的 `type`
        /// 本来就「不认识」。
        func check<T>(_ r: Resource<T>, _ what: String, knownOnly: Bool = true, sourceLocation: SourceLocation = #_sourceLocation) {
            let key = r.key?.parts.dropFirst(2).joined(separator: "/") ?? ""
            #expect(r.error == nil, "\(what) \(key)", sourceLocation: sourceLocation)
            guard let value = r.value else {
                Issue.record("没读到：\(what) \(key)", sourceLocation: sourceLocation)
                return
            }
            let encoder = JSONEncoder()
            encoder.userInfo[.keepsUnknownValues] = true
            let text = (try? encoder.encode(value)).map { String(decoding: $0, as: UTF8.self) }
            #expect(!knownOnly || text?.contains(TolerantValue.unknownRaw) == false, "\(what) \(key)", sourceLocation: sourceLocation)
            #expect(!Self.hasUnknown(value), "\(what) \(key)", sourceLocation: sourceLocation)
        }

        static func hasUnknown(_ value: Any) -> Bool {
            if value is Components.Schemas.UnknownVariant { return true }
            return Mirror(reflecting: value).children.contains { hasUnknown($0.value) }
        }

        /// 示例之旅里没有的几样补上：备选、自由页面、手记、配图、凭证、待整理、图册、外币账、退税、已转、历史、分享、回收站。
        func enrich(_ phone: RealPhone, _ store: BookStore) async throws {
            let p = "/books/\(store.bookID)", date = try #require(store.overview.value?.days.first?.date)
            let me = try #require(store.book?.me)
            guard try await phone.list("\(p)/pages").isEmpty else { return }
            try await phone.call(.post, "\(p)/items", [
                "date": .string(date), "type": .string("food"), "title": .string("晚饭吃什么"),
                "candidates": .array(["湖边小馆", "老街面店"].map { .object(["name": .string($0)]) })])
            let gone = try await phone.call(.post, "\(p)/items", ["date": .string(date), "title": .string("不去了")])
            try await phone.call(.delete, "\(p)/items/\(gone.id)", version: gone.version)
            try await phone.call(.post, "\(p)/pages", ["title": .string("带什么"), "body_md": .string("## 清单\n- 雨伞")])
            try await phone.call(.put, "\(p)/journal/\(date)", ["body_md": .string("到雾川了。")])
            let tax = ExpenseSheetModel(request: .create(ExpensePrefill(taxRefund: true)), book: try #require(store.book),
                                        members: store.members, today: date)
            tax.values.amount = "11000"
            tax.values.category = "shop"
            tax.values.trStore = "示例商店"
            tax.values.trIncluded = "11000"
            tax.followEstimate()
            await tax.submit(ledger: store.ledger, env: phone.env) {}
            #expect(ExpenseForm.issues(tax.values).isEmpty && tax.error == nil)
            try await phone.call(.post, "\(p)/snapshots", ["name": .string("出发前"), "final": .bool(true)])
            try await phone.call(.put, "\(p)/share", ["enabled": .bool(true)], version: 0)
            await store.ledger.loadPage(filters: LedgerFilters())
            if let s = store.ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init).first(where: { $0.from == me }) {
                #expect(await store.ledger.transfer("t", .mark(s, onBehalfOf: nil), env: phone.env) == .saved)
            }
            let png = try #require(SamplePhotos.make(width: 640, height: 480, rgb: (120, 170, 210), landscape: true))
            let file = LocalFile(data: png, name: "示例-湖.png", mime: "image/png")
            let item = try #require(store.itinerary.day(date).value?.items.first)
            let booking = try #require(store.bookings.list.value?.items.first)
            _ = try await AttachmentAPI.addPhoto(api: phone.api, bookID: store.bookID, file: file,
                                                 target: .init(_type: .item, id: item.id),
                                                 credit: .init(origin: .own), key: APIClient.idempotencyKey())
            _ = try await AttachmentAPI.upload(api: phone.api, bookID: store.bookID, file: file,
                                               target: .init(_type: .booking, id: booking.id), changeSet: nil,
                                               key: APIClient.idempotencyKey())
            _ = try await AttachmentAPI.upload(api: phone.api, bookID: store.bookID, file: file, target: nil,
                                               changeSet: nil, key: APIClient.idempotencyKey())
            await store.album.summary.load()
            store.album.add([try phone.pick(png, "示例-湖.png")], to: .auto)
            await eventuallyReal("图册传好") { store.album.uploads.allSatisfy(\.isFinished) }
        }

        @Test func everyPageOfTheSampleTrip() async throws {
            try await RealBackend.reset()
            let phone = try await RealPhone.signedIn("阿树")
            let ai = AIConnectionsStore(env: phone.env)
            await ai.load()
            check(ai.books, "我的旅书")
            check(ai.connections, "AI 连接")
            let book = try #require(ai.books.value?.items.first { $0.title == "示例之旅" })
            let store = BookStore(bookID: book.id, env: phone.env)
            await store.overview.load()
            check(store.overview, "概览")
            let dates = store.overview.value?.days.map(\.date) ?? []
            #expect(dates.count == 5)
            await store.itinerary.day(dates[0]).load()
            await store.bookings.list.load()
            try await enrich(phone, store)
            await store.refreshAfterChange()

            for date in dates {
                await store.itinerary.day(date).load()
                await store.itinerary.completeness(date).load()
                await store.journal.day(date).load()
                check(store.itinerary.day(date), "某一天")
                check(store.itinerary.completeness(date), "缺口")
                check(store.journal.day(date), "手记")
            }
            check(store.bookings.list, "预订")
            let today = TodayStore(bookID: book.id, env: phone.env, bookings: store.bookings.list,
                                   itinerary: store.itinerary, ledger: store.ledger)
            await today.attention.load()
            check(today.attention, "提醒")
            await store.ledger.loadPage(filters: LedgerFilters())
            await store.ledger.taxRefunds.load()
            check(store.ledger.balances, "余额")
            check(store.ledger.settlement, "怎么结清")
            check(store.ledger.rates, "汇率")
            check(store.ledger.budget, "预算")
            check(store.ledger.expenses, "明细")
            check(store.ledger.members, "同行人")
            check(store.ledger.taxRefunds, "退税")
            check(store.ledger.pages(LedgerFilters()).first, "明细一页")
            let filter = AlbumFilter()
            await store.album.load(filter, archived: false)
            check(store.album.summary, "图册")
            check(store.album.pending, "没传完的")
            check(store.album.deleted, "删掉的")
            check(store.album.pages(filter).first, "照片")
            await store.inbox.list.load()
            check(store.inbox.list, "待整理")
            await store.activity.load()
            check(store.activity.feed, "动态")
            check(store.activity.held, "等确认")
            check(store.activity.trash, "回收站")
            for cs in store.activity.items { await store.activity.loadDetail(cs.id) }
            #expect(store.activity.detailErrors.isEmpty)
            #expect(store.activity.details.values.allSatisfy { !Self.hasUnknown($0) })
            await store.history.reload()
            check(store.history.snapshots, "历史")
            let version = try #require(store.history.snapshots.value?.items.first)
            let compare = store.history.compare(from: version.id, params: CompareParams())
            await compare.load()
            check(compare, "对比")
            // 我的 AI 等确认的一组和它的连接。
            let assistant = try await RealAI.connect(phone, book: book.id)
            #expect(try await assistant.add("AI 加的", to: book.id, date: dates[1]) == 202)
            await store.activity.load()
            #expect(store.activity.heldItems.count == 1)
            check(store.activity.held, "等确认")
            for cs in store.activity.heldItems { await store.activity.loadDetail(cs.id) }
            #expect(store.activity.details.values.allSatisfy { !Self.hasUnknown($0) })
            await ai.load()
            #expect(ai.items.count == 1)
            check(ai.connections, "AI 连接")
            await store.settings.invite.load()
            check(store.settings.invite, "邀请")
            await store.share.settings.load()
            check(store.share.settings, "分享")
            await store.pages.list.load()
            check(store.pages.list, "自由页面")
            await store.reader.load()
            check(store.reader.pages, "阅读页")

            // 附件的信息和图片。
            var ids = Set((store.bookings.list.value?.items ?? []).flatMap { $0.attachmentIds ?? [] })
            for date in dates {
                for item in store.itinerary.day(date).value?.items ?? [] { ids.formUnion((item.photoIds ?? []) + item.attachmentIds) }
            }
            #expect(ids.count >= 2)
            for id in ids {
                let a = store.itinerary.attachment(id)
                await a.load()
                check(a, "附件", knownOnly: false)
                #expect(a.value?.role.isKnown == true && a.value?.mime.isKnown == true)
                let path = try #require(a.value?.urls.thumb)
                let image = try await phone.api.download(path, fallbackName: "thumb.jpg")
                #expect(try Data(contentsOf: image).count > 100)
            }
        }

        @Test func exportsAndDownloads() async throws {
            let trip = try await RealTrip.make()
            _ = try await trip.item("老街和码头")
            let model = try trip.expense("1200", "午饭")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(model.saved != nil)
            let csv = try await trip.store.ledger.exportCSV()
            #expect(csv.starts(with: [0xEF, 0xBB, 0xBF]))
            #expect(String(decoding: csv, as: UTF8.self).contains("午饭"))

            let png = try #require(SamplePhotos.make(width: 320, height: 240, rgb: (210, 170, 120)))
            await trip.store.album.summary.load()
            trip.store.album.add([try trip.me.pick(png, "山.png")], to: .day(RealTrip.days[1]))
            await eventuallyReal("图册传好") { trip.store.album.uploads.allSatisfy(\.isFinished) }
            let photo = try #require(trip.store.album.uploads.first?.photo)
            #expect(trip.store.album.uploads.first?.status == .done)
            let original = try #require(await trip.store.album.original(photo))
            #expect(try Data(contentsOf: original) == png)
            let zip = try #require(await trip.store.album.zip(.ids([photo.id]), tag: "t"))
            #expect(try Data(contentsOf: zip).starts(with: [0x50, 0x4B]))

            let exporter = BookExporter(bookID: trip.id, api: trip.me.api)
            await exporter.run(.markdown)
            #expect(exporter.error == nil)
            let text = try #require(exporter.file?.url)
            let markdown = try String(contentsOf: text, encoding: .utf8)
            #expect(markdown.contains("老街和码头"))
            await exporter.run(.archive)
            #expect(exporter.error == nil)
            let archive = try #require(exporter.file?.url)
            #expect(try Data(contentsOf: archive).starts(with: [0x50, 0x4B]))
        }
    }
}

extension RealPhone {
    /// 从相册选了一张：原件已经在上传队列自己的文件夹里。
    func pick(_ data: Data, _ name: String) throws -> PickedFile {
        let store = env.uploads.store, path = store.newFilePath(name: name)
        let url = store.url(path)
        try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        try data.write(to: url)
        return PickedFile(file: path, name: name, size: data.count, mime: name.hasSuffix(".png") ? "image/png" : "image/jpeg")
    }
}
