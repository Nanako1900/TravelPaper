import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// iOS 03 第二部分 B 对着真的后端：改旅行日期、改入住日、换类型、两个人同时改。
    /// 走的都是 App 真正用的那几样：编辑面板的 `ItemEditorModel`、设置页的 `SettingsStore`。
    @Suite(.serialized) @MainActor struct EditComplete {
        static let d = ["2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13", "2026-12-14"]

        /// 12/10 到 12/14 的一本书（开的时候只有三天，走设置改长：改日期先成功一次）。
        func trip() async throws -> RealTrip {
            let trip = try await RealTrip.make("示例之旅：编辑", phones: try await RealTrip.pair())
            #expect(await setDates(trip, end: Self.d[4]) != nil)
            #expect(trip.me.env.toasts.current?.message == "已改旅行日期")
            #expect(trip.store.book?.endDate == Self.d[4])
            return trip
        }

        @discardableResult
        func setDates(_ trip: RealTrip, start: String = d[0], end: String, seen: Book? = nil) async -> SettingsStore.Sent? {
            guard let book = seen ?? trip.store.book, let write = SettingsWrite.dates(book, start: start, end: end) else { return nil }
            return await trip.store.settings.run(write, key: TripDatesSection.key, done: Copy.ios.dates.saved, undoable: true)
        }

        func dates(_ trip: RealTrip) async throws -> [String?] {
            let b = try await trip.me.call(.get, trip.path)["book"]
            return [b["start_date"].text, b["end_date"].text]
        }

        /// 小禾用接口加的一项（能写面板里没有的，比如备选）。
        func add(_ trip: RealTrip, _ title: String, on date: String, _ more: [String: JSONValue] = [:]) async throws -> Item {
            var body: [String: JSONValue] = ["date": .string(date), "title": .string(title), "type": .string("other")]
            body.merge(more) { $1 }
            let made = try await trip.friend.call(.post, "\(trip.path)/items", body)
            await trip.store.itinerary.day(date).load()
            return try await trip.theirs.itinerary.item(made.id)
        }

        func stay(_ into: String, _ out: String) -> JSONValue {
            .object(["check_in_date": .string(into), "check_out_date": .string(out)])
        }

        static let ride: JSONValue = .object(["from": .string("雾川"), "to": .string("星原"), "service": .string("特急"),
                                              "number": .string("星风 3 号"), "pax": .int(3), "seats": .string("3 车 5A")])

        // MARK: - 旅行日期

        @Test func theDaysOutsideAreListedThenTheDatesChange() async throws {
            let trip = try await trip(), days = Self.d
            _ = try await add(trip, "山庄", on: days[2], ["type": .string("stay"), "stay": stay(days[2], days[3])])
            _ = try await add(trip, "最后一晚住哪", on: days[1], ["type": .string("stay"), "candidates": .array([
                .object(["name": .string("湖边小屋"), "stay": stay(days[1], days[4])]),
                .object(["name": .string("站前旅店"), "stay": stay(days[1], days[2])]),
            ])])
            let shop = try await add(trip, "买点心", on: days[3])
            try await trip.friend.call(.put, "\(trip.path)/legs", ["date": .string(days[3]), "from_item_id": .string(shop.id),
                                                                  "to_item_id": .null, "mode": .string("walk")])
            try await trip.friend.call(.patch, "\(trip.path)/days/\(days[4])", ["title": .string("回家")], version: 0)
            try await trip.friend.call(.put, "\(trip.path)/journal/\(days[4])", ["body_md": .string("下次再来")], version: 0)
            let page = try await trip.friend.call(.post, "\(trip.path)/pages", ["title": .string("带什么"), "pinned_date": .string(days[4])])
            let png = try #require(SamplePhotos.make(width: 64, height: 48, rgb: (120, 170, 210)))
            _ = try await AttachmentAPI.addPhoto(api: trip.friend.api, bookID: trip.id, file: LocalFile(data: png, name: "示例.png", mime: "image/png"),
                                                 target: .init(_type: .day, id: days[3]), credit: .init(origin: .own), key: APIClient.idempotencyKey())

            #expect(await setDates(trip, end: days[2]) == nil)
            let out = try #require(trip.store.settings.outside)
            #expect(out.days == [
                .init(date: days[1], what: ["备选「湖边小屋」12/14 周一 才退房"]),
                .init(date: days[2], what: ["「山庄」12/13 周日 才退房"]),
                .init(date: days[3], what: ["1 项日程", "1 段路", "配图"]),
                .init(date: days[4], what: ["这一天的城市或标题", "1 篇手记", "页面「带什么」挂在这一天"]),
            ])
            #expect(!out.partly && !out.hidden)
            #expect(try await dates(trip) == [days[0], days[4]])
            #expect(try await trip.server(shop).title == "买点心", "不替人删")

            // 只收到 12/13：剩下 12/14 的，和退房在 12/14 的。
            #expect(await setDates(trip, end: days[3]) == nil)
            #expect(trip.store.settings.outside?.days.map(\.date) == [days[1], days[4]])
            _ = page
        }

        /// 收短成功、撤回；对方同时改另一头，两头都留着；我改过、回答丢了，再点说已经改好。
        @Test func theDatesChangeUndoAndKeepBothSides() async throws {
            let trip = try await trip(), days = Self.d
            #expect(await setDates(trip, end: days[3]) != nil)
            #expect(try await dates(trip) == [days[0], days[3]])
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await dates(trip) == [days[0], days[4]] && trip.store.book?.endDate == days[4])

            let seen = try #require(trip.store.book)
            try await trip.friend.call(.patch, trip.path, ["start_date": .string("2026-12-09")], version: seen.version)
            #expect(await setDates(trip, end: "2026-12-16", seen: seen) == nil)
            let c = try #require(trip.store.settings.conflict)
            #expect(SettingsLogic.theirs(c) == "现在是 12/9 周三 到 12/14 周一\n你填的是 12/9 周三 到 12/16 周三")
            #expect(await trip.store.settings.useMine() != nil)
            #expect(try await dates(trip) == ["2026-12-09", "2026-12-16"])

            try await RealBackend.next(.lose, "PATCH", "/books/[^/]+$")
            let before = try #require(trip.store.book)
            #expect(await setDates(trip, start: "2026-12-09", end: "2026-12-17", seen: before) == nil)
            #expect(await setDates(trip, start: "2026-12-09", end: "2026-12-17", seen: before) != nil)
            #expect(trip.store.settings.conflict == nil)
            #expect(try await trip.me.call(.get, trip.path)["book"]["version"].int == before.version + 1)
        }

        /// 定下来之前这一项自己写的住宿日期服务端也算，接口里看不到：说一句，不给空单子。
        @Test func whatCannotBeSeenIsSaidInWords() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await add(trip, "住哪", on: days[1], ["type": .string("stay"), "stay": stay(days[1], days[4]), "candidates": .array([
                .object(["name": .string("湖边小屋"), "stay": stay(days[1], days[2])]),
                .object(["name": .string("站前旅店"), "stay": stay(days[1], days[2])]),
            ])])
            let pick = try #require(item.candidates?.first)
            #expect(await trip.store.itinerary.choose(item, pick, env: trip.me.env, overview: trip.store.overview))
            #expect(await setDates(trip, end: days[2]) == nil)
            let out = try #require(trip.store.settings.outside)
            #expect(out.days.isEmpty && out.hidden && out.headline.hasPrefix("没有改成 12/10 周四 到 12/12 周六：有内容在新的日期之外"))
        }

        // MARK: - 改入住日

        func inn(_ trip: RealTrip, _ into: String, _ out: String) async throws -> Item {
            try await add(trip, "山庄", on: into, ["type": .string("stay"), "stay": .object([
                "check_in_date": .string(into), "check_out_date": .string(out), "check_in_time": .string("15:00"),
                "room": .string("三人间"), "confirmation_no": .string("SAMPLE-1")])])
        }

        @Test func movingTheCheckInDayWithOtherChanges() async throws {
            let trip = try await trip(), days = Self.d
            // 往后挪、少住几晚：先写别的再挪，中间不会超出旅行。往前挪、多住几晚反过来。
            for (from, out, to, until) in [(1, 4, 3, 4), (3, 4, 0, 4)] {
                let item = try await inn(trip, days[from], days[out]), editor = trip.editor(item)
                editor.values.stay.checkIn = days[to]
                editor.values.stay.checkOut = days[until]
                editor.values.note = "带伞"
                #expect(await editor.submit(env: trip.me.env) == .done, "\(trip.store.edits.error ?? "")")
                var now = try await trip.server(item)
                #expect(now.date == days[to] && now.stay?.checkInDate == days[to] && now.stay?.checkOutDate == days[until])
                #expect(now.note == "带伞" && now.stay?.room == "三人间" && now.stay?.confirmationNo == "SAMPLE-1")
                // 两步一次撤回。
                #expect(await trip.me.undo() == Copy.common.revert.done)
                now = try await trip.server(item)
                #expect(now.date == days[from] && now.stay?.checkOutDate == days[out] && now.note == nil)
            }
        }

        /// 挪好了、第二步没发出去：再点只存剩下的，不会再挪；挪的回答丢了也只挪一次。
        @Test func theSecondHalfIsRetriedWithoutMovingAgain() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await inn(trip, days[2], days[3]), editor = trip.editor(item)
            editor.values.stay = ItemForm.changingCheckIn(editor.values.stay, to: days[1])
            editor.values.note = "带伞"
            try await RealBackend.next(.refuse, "PATCH", "/items/")
            #expect(await editor.submit(env: trip.me.env) == .failed)
            #expect(trip.store.edits.error?.hasPrefix("入住日已经改到 12/11 周五，别的改动还没存上：") == true)
            var now = try await trip.server(item)
            #expect(now.date == days[1] && now.note == nil)
            #expect(await editor.submit(env: trip.me.env) == .done)
            now = try await trip.server(item)
            #expect(now.date == days[1] && now.note == "带伞" && now.version == item.version + 2)
            #expect(try await RealBackend.seen("POST", "/items/[^/]+/move$").count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).date == days[2])

            now = try await trip.server(item)
            let again = trip.editor(now)
            again.values.stay = ItemForm.changingCheckIn(again.values.stay, to: days[3])
            try await RealBackend.next(.lose, "POST", "/move$")
            #expect(await again.submit(env: trip.me.env) == .failed)
            #expect(await again.submit(env: trip.me.env) == .done)
            let moved = try await trip.server(item)
            #expect(moved.date == days[3] && moved.stay?.checkOutDate == days[4] && moved.version == now.version + 1)
        }

        // MARK: - 换类型

        @Test func changingTheTypeClearsWhatDoesNotFit() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await inn(trip, days[1], days[2]), editor = trip.editor(item)
            editor.values.type = .food
            #expect(await editor.submit(env: trip.me.env) == .done)
            var now = try await trip.server(item)
            #expect(now._type == .food && now.stay == nil)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).stay?.confirmationNo == "SAMPLE-1", "撤回时清掉的都回来")

            // 吃 → 交通 → 住宿：新的一份整个写上，旧的在同一个补丁里清掉。
            let plain = try await add(trip, "去星原", on: days[1]), ride = trip.editor(plain)
            ride.values.type = .transport
            ride.values.transport = TransportValues(from: "雾川", to: "星原", service: "特急", number: "星风 3 号", departTime: "11:12", seats: "3 车 5A")
            #expect(await ride.submit(env: trip.me.env) == .done, "\(trip.store.edits.error ?? "")")
            now = try await trip.server(plain)
            #expect(now.transport?.number == "星风 3 号" && now.transport?.departTime == "11:12" && now.transport?.pax == trip.activeIDs.count)
            let back = trip.editor(now)
            back.values.type = .stay
            back.values.stay.checkOut = days[2]
            #expect(await back.submit(env: trip.me.env) == .done, "\(trip.store.edits.error ?? "")")
            now = try await trip.server(plain)
            #expect(now.transport == nil && now.stay?.checkInDate == days[1] && now.stay?.checkOutDate == days[2])
        }

        // MARK: - 两个人同时改

        /// 小禾改每一样，我改同一样里的另一栏：说明里两边都有，「还是用我的」之后两边都在；撤回只撤我的。
        @Test func bothSidesOfEveryNewFieldSurvive() async throws {
            let trip = try await trip(), days = Self.d
            let bed = try await inn(trip, days[1], days[2])
            let train = try await add(trip, "去星原", on: days[1], ["type": .string("transport"), "transport": Self.ride])

            let a = trip.editor(bed)
            try await trip.friend.call(.patch, "\(trip.path)/items/\(bed.id)", [
                "stay": .object(["check_out_date": .string(days[3]), "check_in_time": .string("17:00")]),
                "links": .array([.object(["label": .string("旅舍主页"), "url": .string("https://example.org/inn")])]),
                "estimate": EditCompleteTests.money(1000, 2000, "JPY"), "estimate_per_person": .bool(true)], version: bed.version)
            a.values.stay.checkOutTime = "10:00"
            a.values.note = "带伞"
            #expect(await a.submit(env: trip.me.env) == .conflict)
            let said = a.theirsText(try #require(trip.store.edits.itemConflict), members: trip.store.members)
            for part in ["预估花费：JP¥1,000–2,000 每人", "链接：旅舍主页（https://example.org/inn）", "入住：12/11 周五 17:00 起", "退房：12/13 周日"] {
                #expect(said.contains(part), "\(said)")
            }
            #expect(await a.keepMine(env: trip.me.env) == .done)
            var now = try await trip.server(bed)
            #expect(now.stay?.checkOutDate == days[3] && now.stay?.checkInTime == "17:00" && now.stay?.checkOutTime == "10:00")
            #expect(now.links.count == 1 && now.estimate?.max == 2000 && now.estimatePerPerson && now.note == "带伞")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try await trip.server(bed)
            #expect(now.note == nil && now.stay?.checkInTime == "17:00" && now.links.count == 1)

            // 同一栏：选了「还是用我的」才换成我的。
            let b = trip.editor(train)
            try await trip.friend.call(.patch, "\(trip.path)/items/\(train.id)", [
                "transport": .object(["number": .string("星风 7 号"), "seat_class": .string("自由席")])], version: train.version)
            b.values.transport.number = "星风 5 号"
            #expect(await b.submit(env: trip.me.env) == .conflict)
            #expect(try await trip.server(train).transport?.number == "星风 7 号", "没问就盖掉了")
            #expect(await b.keepMine(env: trip.me.env) == .done)
            now = try await trip.server(train)
            #expect(now.transport?.number == "星风 5 号" && now.transport?.seatClass == "自由席" && now.transport?.pax == 3)
        }

        /// 备注先存好、挪动没成，小禾把备注改掉：「还是用我的」之后存下的是我的。
        @Test func keepingMineAfterHalfWasSaved() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await inn(trip, days[1], days[2]), editor = trip.editor(item)
            editor.values.stay = ItemForm.changingCheckIn(editor.values.stay, to: days[2])
            editor.values.note = "我的备注"
            try await RealBackend.next(.refuse, "POST", "/move$")
            #expect(await editor.submit(env: trip.me.env) == .failed)
            let half = try await trip.server(item)
            #expect(half.note == "我的备注" && half.date == days[1])
            try await trip.friend.call(.patch, "\(trip.path)/items/\(item.id)", ["note": .string("对方的备注")], version: half.version)
            #expect(await editor.submit(env: trip.me.env) == .conflict)
            #expect(await editor.keepMine(env: trip.me.env) == .done)
            let now = try await trip.server(item)
            #expect(now.note == "我的备注" && now.date == days[2])
        }

        /// 我把「玩」改成「住」，小禾把它挪到了另一天，还换了链接；我加了一行没填的链接。都留着她的。
        @Test func whatIDidNotChangeStaysTheirs() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await add(trip, "山庄", on: days[0], ["type": .string("sight")]), editor = trip.editor(item)
            try await trip.friend.call(.post, "\(trip.path)/items/\(item.id)/move", ["date": .string(days[1]), "after_item_id": .null], version: item.version)
            try await trip.friend.call(.patch, "\(trip.path)/items/\(item.id)", [
                "links": .array([.object(["label": .string("新主页"), "url": .string("https://example.org/new")])])], version: item.version + 1)
            editor.values.type = .stay
            editor.values.stay.checkOut = days[2]
            editor.values.links.append(LinkValues())
            #expect(await editor.submit(env: trip.me.env) == .conflict)
            #expect(await editor.keepMine(env: trip.me.env) == .done, "\(trip.store.edits.error ?? "")")
            let now = try await trip.server(item)
            #expect(now.date == days[1] && now._type == .stay && now.stay?.checkOutDate == days[2] && now.links.map(\.label) == ["新主页"])
        }

        /// 第一步存上了、回答丢了：再点存完剩下的，一次「撤回」两步都撤。
        @Test func undoCoversTheStepWhoseAnswerWasLost() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await inn(trip, days[1], days[2]), editor = trip.editor(item)
            editor.values.stay = ItemForm.changingCheckIn(editor.values.stay, to: days[2])
            editor.values.note = "带伞"
            try await RealBackend.next(.lose, "PATCH", "/items/")
            #expect(await editor.submit(env: trip.me.env) == .failed)
            #expect(await editor.submit(env: trip.me.env) == .done)
            var now = try await trip.server(item)
            #expect(now.date == days[2] && now.note == "带伞")
            #expect(trip.me.env.toasts.current?.message == "已保存，这一项在 12/12 周六")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try await trip.server(item)
            #expect(now.date == days[1] && now.stay?.checkOutDate == days[2] && now.note == nil, "只撤了一半")
        }

        /// 放了几个备选的住宿：定没定下来，服务端都不让换类型；App 在保存之前就说清怎么办。
        @Test func aStayWithOptionsCannotChangeItsType() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await add(trip, "住哪", on: days[0], ["type": .string("stay"), "candidates": .array(["甲", "乙"].map {
                .object(["name": .string($0), "stay": stay(days[0], days[1])])
            })])
            for chosen in [false, true] {
                if chosen {
                    let id = try #require(item.candidates?.first?.id), version = try await trip.server(item).version
                    try await trip.friend.call(.put, "\(trip.path)/items/\(item.id)/choice", ["candidate_id": .string(id)], version: version)
                    await trip.store.itinerary.day(days[0]).load()
                }
                let now = try await trip.server(item)
                #expect((now.chosenCandidateId != nil) == chosen)
                let refused = try await trip.friend.call(.patch, "\(trip.path)/items/\(item.id)", ["type": .string("food"), "stay": .null],
                                                         version: now.version, expect: nil)
                #expect(refused.status == 422, "服务端现在让换了，App 不该再拦")
                let editor = trip.editor(now)
                editor.values.type = .food
                #expect(await editor.submit(env: trip.me.env) == .failed)
                #expect(editor.errors[.type] == Copy.ios.editor.typeHasOptions)
                #expect(try await trip.server(item).version == now.version)
            }
        }

        /// 小禾先挪了入住日，我也在改入住日。
        @Test func bothMovedTheCheckInDay() async throws {
            let trip = try await trip(), days = Self.d
            let item = try await inn(trip, days[1], days[2]), editor = trip.editor(item)
            try await trip.friend.call(.post, "\(trip.path)/items/\(item.id)/move", ["date": .string(days[2]), "after_item_id": .null], version: item.version)
            editor.values.stay = ItemForm.changingCheckIn(editor.values.stay, to: days[0])
            #expect(await editor.submit(env: trip.me.env) == .conflict)
            #expect(editor.theirsText(try #require(trip.store.edits.itemConflict), members: []).contains("入住：12/12 周六"))
            #expect(await editor.keepMine(env: trip.me.env) == .done)
            let now = try await trip.server(item)
            #expect(now.date == days[0] && now.stay?.checkOutDate == days[1])
        }
    }
}
