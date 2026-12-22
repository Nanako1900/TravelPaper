import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 手动改行程和预订：写、撤回，两个人同时改一样东西时谁的都不丢。
    @Suite(.serialized) @MainActor struct Writing {
        let day = RealTrip.days[0]

        /// 编辑面板里保存：只发和打开时不同的。
        func save(_ trip: RealTrip, _ base: Item, _ change: (inout ItemFormValues) -> Void) async -> ItineraryEdits.Outcome {
            var v = ItemForm.values(base, activeIDs: trip.activeIDs)
            change(&v)
            return await trip.store.edits.save(base, fields: ItemForm.fields(v, activeIDs: trip.activeIDs), env: trip.me.env)
        }

        @Test func anItemIsAddedEditedAndUndone() async throws {
            let trip = try await RealTrip.make()
            let item = try await trip.item("湖边散步") {
                $0.timeKind = .range; $0.start = "9:00"; $0.end = "1030"
                $0.placeName = "雾川湖"; $0.note = "带伞"
                $0.participants = [trip.meID]
            }
            #expect(item.time.start == "09:00" && item.time.end == "10:30")
            #expect(item.participantIds == [trip.meID])
            // 服务端自动生成的地图链接不当成人填的，改了名字它跟着换。
            let made = try #require(item.place?.mapsUrl)
            #expect(Maps.isAutomaticSearch(made, name: "雾川湖"))
            #expect(await save(trip, item) { $0.placeName = "星原湖" } == .done)
            var now = try await trip.server(item)
            #expect(now.place?.name == "星原湖")
            #expect(now.place.map { Maps.isAutomaticSearch($0.mapsUrl, name: "星原湖") } == true)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try await trip.server(item)
            #expect(now.place?.name == "雾川湖" && now.note == "带伞")

            #expect(await trip.store.edits.remove(now, env: trip.me.env) == .done)
            #expect(try await trip.me.call(.get, "\(trip.path)/items/\(item.id)", expect: nil).status == 404)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).title == "湖边散步")
        }

        @Test func bothChangesToAnItemSurviveUseMine() async throws {
            let trip = try await RealTrip.make()
            let item = try await trip.item("湖边散步")
            try await trip.friend.call(.patch, "\(trip.path)/items/\(item.id)", ["note": .string("小禾写的")], version: item.version)
            #expect(await save(trip, item) { $0.title = "湖边骑车" } == .conflict)
            let theirs = try #require(trip.store.edits.itemConflict?.theirs)
            #expect(theirs.note == "小禾写的")
            #expect(trip.store.edits.name(theirs.updatedByMemberId) == "小禾")
            #expect(await trip.store.edits.useMineItem(env: trip.me.env) == .done)
            var now = try await trip.server(item)
            #expect(now.title == "湖边骑车" && now.note == "小禾写的")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try await trip.server(item)
            #expect(now.title == "湖边散步" && now.note == "小禾写的")
        }

        @Test func useTheirsWritesNothing() async throws {
            let trip = try await RealTrip.make()
            let item = try await trip.item("湖边散步")
            try await trip.friend.call(.patch, "\(trip.path)/items/\(item.id)", ["title": .string("小禾改的")], version: item.version)
            #expect(await save(trip, item) { $0.title = "我改的" } == .conflict)
            #expect(trip.store.edits.useTheirsItem()?.title == "小禾改的")
            #expect(try await trip.server(item).version == item.version + 1)
            #expect(trip.store.itinerary.day(day).value?.items.first?.title == "小禾改的")
        }

        /// 要删、要挪的那一项别人刚改过：先让人看见，选了「还是」才做。
        @Test func deletingAndMovingAskFirstToo() async throws {
            let trip = try await RealTrip.make()
            let a = try await trip.item("一"), b = try await trip.item("二")
            try await trip.friend.call(.patch, "\(trip.path)/items/\(a.id)", ["note": .string("别删")], version: a.version)
            #expect(await trip.store.edits.remove(a, env: trip.me.env) == .conflict)
            #expect(await trip.store.edits.useMineItem(env: trip.me.env) == .done)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(a).note == "别删")

            try await trip.friend.call(.patch, "\(trip.path)/items/\(b.id)", ["note": .string("在路上")], version: b.version)
            #expect(await trip.store.edits.moveToDay(b, date: RealTrip.days[1], env: trip.me.env) == .conflict)
            #expect(await trip.store.edits.useMineItem(env: trip.me.env) == .done)
            let moved = try await trip.server(b)
            #expect(moved.date == RealTrip.days[1] && moved.note == "在路上")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(b).date == day)
        }

        /// 加一项的回答丢了，再点「加上」：只有一项。
        @Test func anItemWhoseAnswerWasLostIsAddedOnce() async throws {
            let trip = try await RealTrip.make()
            let body = ItemForm.createBody(ItemFormValues(title: "只有一项", participants: trip.activeIDs),
                                           activeIDs: trip.activeIDs, date: day)
            let key = APIClient.idempotencyKey()
            try await RealBackend.next(.lose, "POST", "/items$")
            #expect(await trip.store.edits.add(body, date: day, key: key, env: trip.me.env) == nil)
            #expect(trip.store.edits.error != nil)
            #expect(await trip.store.edits.add(body, date: day, key: key, env: trip.me.env) != nil)
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["items"].array.count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
        }

        /// 我只改标题，小禾同时改了城市：「用我的」不能把她的城市改回去。
        @Test func bothChangesToADaySurviveUseMine() async throws {
            let trip = try await RealTrip.make()
            let base = try #require(trip.store.itinerary.day(day).value?.day)
            try await trip.friend.call(.patch, "\(trip.path)/days/\(day)", ["city": .string("星原")], version: base.version)
            let patch = DayForm.patch(base, city: base.city ?? "", title: "到雾川")
            #expect(await trip.store.edits.saveDay(base, patch: patch, env: trip.me.env) == .conflict)
            #expect(trip.store.edits.dayConflict?.theirs.city == "星原")
            #expect(await trip.store.edits.useMineDay(env: trip.me.env) == .done)
            let now = try await trip.me.call(.get, "\(trip.path)/days/\(day)")["day"]
            #expect(now["title"].text == "到雾川")
            #expect(now["city"].text == "星原")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            let undone = try await trip.me.call(.get, "\(trip.path)/days/\(day)")["day"]
            #expect(undone["title"].text == nil)
            #expect(undone["city"].text == "星原")
        }

        @Test func bothChangesToALegSurviveUseMine() async throws {
            let trip = try await RealTrip.make()
            let a = try await trip.item("一"), b = try await trip.item("二")
            var target = LegTarget(date: day, fromItemID: a.id, toItemID: b.id)
            var v = LegFormValues()
            v.mode = .bus; v.line = "1 路"; v.minutes = "20"; v.cost = "300"; v.costScope = .person
            let body = try #require(LegForm.upsertBody(v, target: target, currency: "JPY"))
            #expect(await trip.store.edits.saveLeg(body, existing: nil, date: day, env: trip.me.env) == .done)
            let leg = try #require(trip.store.itinerary.day(day).value?.legs.first)
            // 写新的一段时回答丢了、又保存一次，就是这样再发一遍：说已保存，不多一段。
            #expect(await trip.store.edits.saveLeg(body, existing: nil, date: day, env: trip.me.env) == .done)
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["legs"].array.count == 1)
            #expect(leg.cost?.amount == 300 && leg.costPerPerson && leg.line == "1 路")

            // 小禾改了要多久，我改了备注。
            try await trip.friend.call(.patch, "\(trip.path)/legs/\(leg.id)", ["minutes": .int(35)], version: leg.version)
            target.leg = leg
            v = LegForm.values(leg)
            v.note = "坐左边"
            let mine = try #require(LegForm.upsertBody(v, target: target, currency: "JPY"))
            #expect(await trip.store.edits.saveLeg(mine, existing: leg, date: day, env: trip.me.env) == .conflict)
            #expect(await trip.store.edits.useMineLeg(env: trip.me.env) == .done)
            let now = try await trip.me.call(.get, "\(trip.path)/days/\(day)")["legs"].array.first
            #expect(now?["note"].text == "坐左边")
            #expect(now?["minutes"].int == 35)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            let undone = try await trip.me.call(.get, "\(trip.path)/days/\(day)")["legs"].array.first
            #expect(undone?["note"].text == nil)
            #expect(undone?["minutes"].int == 35)
        }

        /// 两个人同时写了新的一段：我空着的那几栏不清掉他写的；也可以用他的。
        @Test func bothWroteTheSameNewLeg() async throws {
            let trip = try await RealTrip.make()
            let a = try await trip.item("一"), b = try await trip.item("二"), c = try await trip.item("三")
            for (from, to, mine) in [(a, b, true), (b, c, false)] {
                try await trip.friend.call(.put, "\(trip.path)/legs", [
                    "date": .string(day), "from_item_id": .string(from.id), "to_item_id": .string(to.id),
                    "mode": .string("bus"), "line": .string("1 路"), "minutes": .int(20)])
                let target = LegTarget(date: day, fromItemID: from.id, toItemID: to.id)
                let body = try #require(LegForm.upsertBody(LegFormValues(mode: .taxi, minutes: "9"), target: target, currency: "JPY"))
                #expect(await trip.store.edits.saveLeg(body, existing: nil, date: day, env: trip.me.env) == .conflict)
                if mine {
                    #expect(await trip.store.edits.useMineLeg(env: trip.me.env) == .done)
                } else {
                    #expect(trip.store.edits.useTheirsLeg()?.mode == .bus)
                }
                let now = try await trip.me.call(.get, "\(trip.path)/days/\(day)")["legs"].array
                    .first { $0["from_item_id"].text == from.id }
                #expect(now?["mode"].text == (mine ? "taxi" : "bus") && now?["minutes"].int == (mine ? 9 : 20))
                #expect(now?["line"].text == "1 路")
            }
        }

        @Test func aBookingIsAddedEditedBookedAndUndone() async throws {
            let trip = try await RealTrip.make()
            let env = trip.me.env, store = trip.store
            let problem = await store.bookings.create(BookingForm.addBody(.init(title: "买火车票", dueDate: day, note: "")),
                                                      env: env, overview: store.overview)
            #expect(problem == nil)
            let made = try #require(store.bookings.list.value?.items.first)
            #expect(made.title == "买火车票" && made.dueDate == day)

            // 小禾认领了，我改备注。
            try await trip.friend.call(.post, "\(trip.path)/bookings/\(made.id)/claim", [:], version: made.version)
            var v = BookingForm.editDefaults(made, currency: "JPY")
            v.note = "靠窗"
            let edit = BookingsStore.Write.edit(BookingForm.editPatch(made, v))
            #expect(await store.bookings.run(made, edit, env: env, overview: store.overview) == .conflict)
            await store.bookings.useMine(env: env, overview: store.overview)
            var now = try #require(store.bookings.list.value?.items.first)
            #expect(now.note == "靠窗" && now.assigneeMemberId == trip.friendID)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try #require(store.bookings.list.value?.items.first)
            #expect(now.note == nil && now.assigneeMemberId == trip.friendID)

            // 标为已订并记到账本：撤回时两样一起回去。
            let booked = await store.bookings.run(now, .markBooked(.init(
                paid: .init(amount: 4500, currency: "JPY"), confirmationNo: "AB12", recordExpense: true)),
                env: env, overview: store.overview)
            guard case .saved(let b) = booked else { Issue.record("\(booked)"); return }
            #expect(b.status == .booked && b.expenseId != nil)
            #expect(try await trip.expenses().count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.expenses().isEmpty)
            #expect(store.bookings.list.value?.items.first?.status == .todo)

            #expect(await store.bookings.run(store.bookings.list.value!.items[0], .delete, env: env, overview: store.overview) == .removed)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(store.bookings.list.value?.items.count == 1)
        }

        @Test func aCandidateIsChosenAndTakenBack() async throws {
            let trip = try await RealTrip.make()
            let made = try await trip.friend.call(.post, "\(trip.path)/items", [
                "date": .string(day), "type": .string("food"), "title": .string("晚饭"),
                "candidates": .array(["湖边小馆", "老街面店"].map { .object(["name": .string($0)]) })])
            await trip.store.itinerary.day(day).load()
            let item = try #require(trip.store.itinerary.day(day).value?.items.first { $0.id == made.id })
            let pick = try #require(item.candidates?.first { $0.name == "老街面店" })
            let env = trip.me.env, store = trip.store
            #expect(await store.itinerary.choose(item, pick, env: env, overview: store.overview))
            #expect(try await trip.server(item).chosenCandidateId == pick.id)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).chosenCandidateId == nil)
        }

        @Test func pagesJournalsNamesAndTheShareLink() async throws {
            let trip = try await RealTrip.make()
            let store = trip.store
            #expect(await store.pages.run(.create(["title": .string("带什么"), "body_md": .string("雨伞")])) == .done)
            let page = try #require(store.pages.list.value?.items.first)
            try await trip.friend.call(.patch, "\(trip.path)/pages/\(page.id)", ["body_md": .string("雨伞、外套")], version: page.version)
            #expect(await store.pages.run(.edit(page, patch: ["title": .string("行李")])) == .conflict)
            #expect(await store.pages.useMine() == .done)
            let now = try #require(store.pages.list.value?.items.first)
            #expect(now.title == "行李" && now.bodyMd == "雨伞、外套")
            #expect(await trip.me.undo() == Copy.common.revert.done)

            await store.journal.day(day).load()
            store.journal.edit(day, text: "到雾川了。", me: trip.meID)
            #expect(await store.journal.save(day, me: trip.meID) == .done)
            store.journal.edit(day, text: "到雾川了，下雨。", me: trip.meID)
            #expect(await store.journal.save(day, me: trip.meID) == .done)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(store.journal.text(day, me: trip.meID) == "到雾川了。")

            let book = try #require(store.book)
            #expect(await store.settings.run(.renameBook(book, title: "示例之旅（二）"), key: "book-name", done: "好", undoable: true) != nil)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.me.call(.get, trip.path)["book"]["title"].text == "示例之旅")

            await store.share.settings.load()
            let share = try #require(store.share.settings.value)
            #expect(await store.share.run(["enabled": .bool(true)], on: share) == .done)
            #expect(store.share.settings.value?.version == share.version + 1)
        }

        /// 离定稿改了几处、恢复一版、撤回恢复。
        @Test func aVersionIsSavedAndRestored() async throws {
            let trip = try await RealTrip.make()
            let item = try await trip.item("原来的")
            #expect(await trip.store.history.save(name: "出发前", final: true))
            #expect(await save(trip, item) { $0.title = "改过的" } == .done)
            await trip.store.history.reload()
            let version = try #require(trip.store.history.snapshots.value?.items.first)
            #expect(await trip.store.history.restoreVersion(version, scopes: [.itinerary]))
            #expect(try await trip.server(item).title == "原来的")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).title == "改过的")
        }

        /// 我的 AI 改的先等我确认：生效、撤回；另一组丢弃，什么也没留下。别人确认不了。
        @Test func changesOfMyAIWaitForMe() async throws {
            let trip = try await RealTrip.make()
            let ai = try await RealAI.connect(trip.me, book: trip.id), activity = trip.store.activity
            #expect(try await ai.add("AI 加的", to: trip.id, date: day) == 202)
            await activity.load()
            let first = try #require(activity.heldItems.first)
            await trip.theirs.activity.load()
            if let seen = trip.theirs.activity.heldItems.first { await trip.theirs.activity.confirm(seen, text: "", ops: []) }
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["items"].array.isEmpty)
            await activity.confirm(first, text: "", ops: [])
            #expect(trip.me.env.toasts.current?.message == Copy.activity.held.confirmed)
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["items"].array.count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["items"].array.isEmpty)
            #expect(try await ai.add("不要的", to: trip.id, date: day) == 202)
            await activity.load()
            await activity.discard(try #require(activity.heldItems.first))
            #expect(activity.heldItems.isEmpty)
            #expect(try await trip.me.call(.get, "\(trip.path)/days/\(day)")["items"].array.isEmpty)
        }

        /// 待整理归到一笔账、图册的移动和删除、回收站、改名字、退出、AI 连接：每一种写入都走一次，能撤回的撤回。
        @Test func theOtherWrites() async throws {
            let trip = try await RealTrip.make()
            let env = trip.me.env, store = trip.store, toasts = env.toasts
            let png = try #require(SamplePhotos.make(width: 320, height: 240, rgb: (210, 170, 120)))

            let model = try trip.expense("1200", "午饭")
            await model.submit(ledger: store.ledger, env: env) {}
            let expense = try #require(model.saved?.expense)
            store.inbox.uploads.add([LocalFile(data: png, name: "小票.png")])
            await eventuallyReal("待整理传好") { env.attachments.items.isEmpty && toasts.current?.undo != nil }
            await store.inbox.reload()
            let photo = try #require(store.inbox.items.first)
            #expect(await store.inbox.file(photo, to: .init(_type: .expense, id: expense.id)))
            #expect(store.inbox.items.isEmpty)
            #expect(try await trip.expenses().first?["attachment_ids"].array.count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(store.inbox.items.count == 1)
            #expect(await store.inbox.remove(try #require(store.inbox.items.first)))
            #expect(await trip.me.undo() == Copy.common.revert.done)

            await store.album.summary.load()
            store.album.add([try trip.me.pick(png, "山.png")], to: .day(day))
            await eventuallyReal("图册传好") { store.album.uploads.allSatisfy(\.isFinished) }
            let pages = store.album.pages(AlbumFilter())
            await pages.reload()
            var shot = try #require(pages.first.value?.items.first)
            #expect(await store.album.move([shot], to: .unsorted))
            #expect(!(await store.album.move([shot], to: .day(day))), "旧的版本")
            #expect(toasts.current?.message == Copy.errorMessages["version_conflict"])
            shot = try #require(pages.first.value?.items.first)
            #expect(shot.date == nil)
            #expect(await store.album.delete([shot]))
            #expect(pages.first.value?.items.isEmpty == true)
            #expect(await trip.me.undo() == Copy.album.select.restored(1))
            #expect(pages.first.value?.items.count == 1)

            let item = try await trip.item("不去了")
            #expect(await store.edits.remove(item, env: env) == .done)
            await store.activity.load()
            await store.activity.restore(try #require(store.activity.trash.value?.items.first))
            #expect(try await trip.server(item).title == "不去了")

            let member = try #require(store.members.first { $0.name == "团团" })
            try await trip.friend.call(.patch, "\(trip.path)/members/\(member.id)", ["name": .string("团子")], version: member.version)
            #expect(await store.settings.run(.renameMember(member, name: "小团"), key: "member:\(member.id)", done: "好", undoable: true) == nil)
            #expect(store.settings.conflict?.current.name == "团子")
            #expect(await store.settings.useMine() != nil)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            await store.overview.load()
            #expect(store.members.contains { $0.id == member.id && $0.name == "团子" })

            _ = try await RealAI.connect(trip.me, book: trip.id)
            let ai = AIConnectionsStore(env: env)
            await ai.load()
            let conn = try #require(ai.items.first { $0.bookIds.contains(trip.id) })
            await ai.setHold(conn, on: false)
            #expect(ai.items.first { $0.id == conn.id }?.holdChanges == false)
            await trip.me.undo()
            #expect(ai.items.first { $0.id == conn.id }?.holdChanges == true)
            await ai.disconnect(try #require(ai.items.first { $0.id == conn.id }))
            #expect(!ai.items.contains { $0.id == conn.id })

            // 小禾退出：她再也读不到，说得出中文。
            let mine = try #require(trip.theirs.members.first { $0.id == trip.friendID })
            #expect(await trip.theirs.settings.run(.leave(mine), key: "leave", done: "好") != nil)
            await trip.theirs.overview.load()
            #expect(trip.theirs.overview.value == nil && trip.theirs.overview.error?.isNoAccess == true)
        }
    }
}
