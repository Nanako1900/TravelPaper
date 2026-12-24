import Foundation
import UIKit
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 路上的今天页对着真的后端（iOS 03 第二部分 A）：两台手机两个人，分头行动的那天。
    @Suite(.serialized) @MainActor struct Today {
        private func plan(_ store: BookStore, clock: String) throws -> TodayPlan {
            TodayPlan(detail: try #require(store.itinerary.day(RealTrip.days[0]).value),
                      bookings: store.bookings.list.value?.items ?? [], me: try #require(store.book?.me), clock: clock)
        }

        @Test func eachOfThemSeesTheirOwnNextStopAndOpensTheirTicketOffline() async throws {
            let trip = try await RealTrip.make()
            let workshop = try await trip.item("手作工坊") {
                $0.timeKind = .period
                $0.label = "下午"
                $0.participants = [trip.meID]
            }
            let gallery = try await trip.item("看展") {
                $0.timeKind = .exact
                $0.start = "15:00"
                $0.participants = [trip.friendID]
                $0.placeName = "星原美术馆"
            }
            _ = try await trip.item("晚饭") {
                $0.timeKind = .exact
                $0.start = "19:00"
            }
            let png = try #require(SamplePhotos.make(width: 64, height: 48, rgb: (120, 170, 210), landscape: true))
            _ = try await AttachmentAPI.upload(api: trip.friend.api, bookID: trip.id,
                                               file: LocalFile(data: png, name: "示例-票.png", mime: "image/png"),
                                               target: .init(_type: .item, id: gallery.id), changeSet: nil,
                                               key: APIClient.idempotencyKey())
            for store in [trip.store, trip.theirs] {
                await store.itinerary.day(RealTrip.days[0]).load()
                await store.bookings.list.load()
            }

            let mine = try plan(trip.store, clock: "13:00"), his = try plan(trip.theirs, clock: "13:00")
            #expect(mine.next?.id == workshop.id && his.next?.id == gallery.id)
            #expect(mine.isSplit && his.isSplit)
            #expect(try plan(trip.store, clock: "18:45").next?.title == "晚饭")
            // 真的后端按名字补的链接不当成人贴的。
            let place = try #require(his.next?.place)
            #expect(place.mapsUrl != nil && Maps.navigateURL(place)?.path() == "/maps/dir/")

            // 小禾的票：看过一次今天页，之后附件的请求一个也不通，照样打开；阿树的清单里没有它。
            #expect(mine.toShow.isEmpty)
            let ticket = try #require(his.toShow.first?.vouchers.first)
            #expect(his.toShow.first?.link == .vouchers([ticket]))
            await trip.theirs.keep(vouchers: [ticket], env: trip.friend.env)
            try await RealBackend.next(.refuse, "GET", "attachments", times: 50)
            var shown: [VoucherPage.Opened] = []
            let again = BookStore(bookID: trip.id, env: trip.friend.env)
            await VoucherPage.open(ticket, env: trip.friend.env, bookStore: again) { shown.append($0) }
            guard case .ready(let file, _, let saved) = shown.last else {
                Issue.record("没打开：\(shown)")
                return
            }
            #expect(saved != nil && UIImage(contentsOfFile: file.path) != nil)
        }
    }
}
