import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 把图册里的照片放进阅读页（B）：小禾拍的，阿树放；撤回后恢复原来的主图；删掉原图以后阅读页那张还在；
    /// 只读链接里看不看得到，和确认前说的一样。
    @Suite(.serialized) @MainActor struct PutInReader {
        static let landscape = SamplePhotos.make(width: 1200, height: 800, rgb: (120, 170, 210), type: .jpeg, landscape: true)!
        static let other = SamplePhotos.make(width: 1200, height: 800, rgb: (210, 170, 120), type: .jpeg, landscape: true)!

        /// 小禾传一张到这一天，阿树的手机上读到它，大图也好了。
        func upload(_ trip: RealTrip, _ data: Data, _ name: String) async throws -> AlbumPhoto {
            await trip.theirs.album.summary.load()
            trip.theirs.album.add([try trip.friend.pick(data, name)], to: .day(RealTrip.days[1]))
            await eventuallyReal("传好") { trip.theirs.album.uploads.allSatisfy(\.isFinished) }
            let pages = trip.store.album.pages(AlbumFilter())
            for _ in 0..<40 {
                await pages.reload()
                if let photo = pages.items.first(where: { $0.filename == name }), photo.preview == .ready { return photo }
                try await Task.sleep(for: .milliseconds(250))
            }
            Issue.record("大图一直没好")
            throw CancellationError()
        }

        func put(_ trip: RealTrip, _ photo: AlbumPhoto, at place: AlbumPlace) async -> Bool {
            let model = ReaderPhotoModel(photo, book: trip.store)
            model.pick(place)
            await model.load()
            let ok = await model.confirm(env: trip.me.env)
            #expect(model.error == nil && model.problem == nil)
            return ok
        }

        /// 阅读页上这一天、这一项画的是哪一张。
        func shown(_ trip: RealTrip, _ item: String? = nil) async throws -> String? {
            await trip.store.reader.load(force: true)
            let book = try #require(trip.store.reader.book)
            let photo = item.map { book.itemPhotos[$0] } ?? book.days.first { $0.date == RealTrip.days[1] }?.photo
            return photo?.path
        }

        @Test func aFriendsPhotoOnTheDayUndoneAndKeptAfterTheOriginalIsDeleted() async throws {
            let trip = try await RealTrip.make("示例之旅：放进阅读页", phones: try await RealTrip.pair()), day = AlbumPlace.day(RealTrip.days[1])
            // 那一天原来就有一张配图。
            _ = try await AttachmentAPI.addPhoto(api: trip.me.api, bookID: trip.id,
                                                 file: LocalFile(data: Self.other, name: "原来的.jpg", mime: "image/jpeg"),
                                                 target: .init(_type: .day, id: RealTrip.days[1]), credit: .init(origin: .own),
                                                 key: APIClient.idempotencyKey())
            let before = try #require(try await shown(trip))
            let photo = try await upload(trip, Self.landscape, "湖.jpg")
            #expect(photo.uploadedByMemberId != trip.store.book?.me)

            #expect(await put(trip, photo, at: day))
            let now = try #require(try await shown(trip))
            #expect(now != before)
            #expect(try Data(contentsOf: try await trip.me.api.download(now, fallbackName: "a.jpg")).count > 1000)
            // 撤回：原来的主图回来，图册里的原图没动。
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await shown(trip) == before)
            #expect(try await trip.me.list("\(trip.path)/album/photos").count == 1)

            // 再放一次，小禾删掉原图：阅读页那张还在，也还取得到。
            #expect(await put(trip, photo, at: day))
            let kept = try #require(try await shown(trip))
            #expect(await trip.theirs.album.delete(trip.theirs.album.pages(AlbumFilter()).items.isEmpty
                ? [photo] : trip.theirs.album.pages(AlbumFilter()).items))
            #expect(try await trip.me.list("\(trip.path)/album/photos").isEmpty)
            #expect(try await shown(trip) == kept)
            #expect(try Data(contentsOf: try await trip.me.api.download(kept, fallbackName: "a.jpg")).count > 1000)
        }

        /// 有备选的一项服务端真的不收；对方刚改过同一天时没放，说是谁。
        @Test func whatTheServerRefuses() async throws {
            let trip = try await RealTrip.make("示例之旅：放进阅读页", phones: try await RealTrip.pair()), date = RealTrip.days[1]
            let photo = try await upload(trip, Self.landscape, "湖.jpg")
            let open = try await trip.me.call(.post, "\(trip.path)/items", [
                "date": .string(date), "type": .string("food"), "title": .string("晚饭吃什么"),
                "candidates": .array(["湖边小馆", "老街面店"].map { .object(["name": .string($0)]) })])
            let refused = await trip.store.putInReader(photo, at: .item(date: date, itemID: open.id), version: open.version, env: trip.me.env)
            guard case .failed = refused else { Issue.record("有备选的一项收下了：\(refused)"); return }

            let model = ReaderPhotoModel(photo, book: trip.store)
            await model.load()
            #expect(model.itemsWithOptions.map(\.id) == [open.id])
            try await trip.friend.call(.patch, "\(trip.path)/days/\(date)", ["title": .string("小禾改的")], version: 0)
            #expect(await model.confirm(env: trip.me.env) == false)
            #expect(model.error == Copy.ios.readerPhoto.changed("小禾"))
            #expect(await model.confirm(env: trip.me.env))
        }

        /// 确认前说的，对着真的只读链接看一遍：放在某一天上外面看得到，放在住宿上、没打开住处名字时看不到。
        @Test func outsidersSeeWhatTheConfirmationSays() async throws {
            let trip = try await RealTrip.make("示例之旅：放进阅读页", phones: try await RealTrip.pair()), date = RealTrip.days[1]
            let lake = try await upload(trip, Self.landscape, "湖.jpg"), room = try await upload(trip, Self.other, "房间.jpg")
            let stay = try await trip.me.call(.post, "\(trip.path)/items", [
                "date": .string(date), "type": .string("stay"), "title": .string("示例旅舍"),
                "stay": .object(["check_in_date": .string(date), "check_out_date": .string(RealTrip.days[2])])])
            let share = try await trip.me.call(.put, "\(trip.path)/share", ["enabled": .bool(true)], version: 0)
            #expect(await put(trip, lake, at: .day(date)))
            #expect(await put(trip, room, at: .item(date: date, itemID: stay.id)))

            func open() async throws -> (day: JSONValue, stay: JSONValue) {
                let book = try await trip.me.call(.get, "/public/books/\(try #require(share["token"].text))")
                let day = try #require(book["days"].array.first { $0["date"].text == date })
                return (day["photo"], try #require(day["items"].array.first { $0["id"].text == stay.id })["photo"])
            }
            func says(_ isStay: Bool) -> String? {
                ReaderPhoto.audience(isStay: isStay, share: trip.store.share.settings.value, now: Date()).first
            }
            var seen = try await open()
            await trip.store.share.settings.load()
            #expect(seen.day != .null && says(false) == Copy.ios.readerPhoto.publicNow)
            #expect(seen.stay == .null && says(true) == Copy.ios.readerPhoto.stayHidden)

            try await trip.me.call(.put, "\(trip.path)/share", ["include": .object(["stay_names": .bool(true)])],
                                   version: trip.store.share.settings.value?.version)
            seen = try await open()
            await trip.store.share.settings.load()
            #expect(seen.stay != .null && says(true) == Copy.ios.readerPhoto.publicNow)
        }
    }
}
