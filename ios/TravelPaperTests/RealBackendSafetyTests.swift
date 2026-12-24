import Foundation
import Testing
@testable import TravelPaper

extension RealBackendTests {
    /// 记账、小票、附件、照片：断网、回答丢了、登录过期、换人之后，服务端上不多不少正好一份。
    @Suite(.serialized) @MainActor struct Safety {
        let photo = SamplePhotos.make(width: 640, height: 480, rgb: (120, 170, 210), type: .jpeg, landscape: true)!

        // MARK: - 账

        @Test func anExpenseIsRecordedAndUndone() async throws {
            let trip = try await RealTrip.make()
            let model = try trip.expense("1200", "午饭")
            model.receipt = ReceiptFile(data: photo, name: "小票.jpg", type: "image/jpeg")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(model.error == nil && model.upload == .done)
            let e = try #require(try await trip.expenses().first)
            #expect(e["attachment_ids"].array.count == 1)
            await model.undo(ledger: trip.store.ledger, env: trip.me.env)
            #expect(try await trip.expenses().isEmpty)
            #expect(trip.me.env.toasts.current?.message == Copy.common.revert.done)
        }

        @Test func expensesRecordedOfflineGoOutOnceAndInOrder() async throws {
            let trip = try await RealTrip.make()
            await trip.me.offline(true)
            for (i, name) in ["一", "二", "三"].enumerated() {
                let model = try trip.expense("\(i + 1)00", name)
                if i == 0 { model.receipt = ReceiptFile(data: photo, name: "小票.jpg", type: "image/jpeg") }
                await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
                #expect(model.queued != nil)
            }
            #expect(try await RealBackend.seen("POST", "/expenses$").isEmpty)
            // 关掉重开也还在。
            try await trip.me.relaunch()
            #expect(trip.me.env.outbox.mine(in: trip.id).count == 3)
            await trip.me.offline(false)
            await eventuallyReal("都发出去") { trip.me.env.outbox.mine(in: trip.id).isEmpty }
            let all = try await trip.expenses()
            #expect(Set(all.compactMap { $0["description"].text }) == ["一", "二", "三"] && all.count == 3)
            #expect(all.first { $0["description"].text == "一" }?["attachment_ids"].array.count == 1)
        }

        /// 记一笔的回答、小票的回答都丢了：各再发一次，服务端上一笔账、一张小票，撤回一次两样一起走。
        @Test func anExpenseAndReceiptWhoseAnswersWereLostExistOnce() async throws {
            let trip = try await RealTrip.make()
            try await RealBackend.next(.lose, "POST", "/expenses$")
            try await RealBackend.next(.lose, "POST", "/attachments$")
            let model = try trip.expense("1200", "午饭")
            model.receipt = ReceiptFile(data: photo, name: "小票.jpg", type: "image/jpeg")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            let key = try #require(model.queued?.key)
            #expect(try await trip.expenses().count == 1)
            await trip.me.env.outbox.run(force: true)
            await trip.me.env.outbox.run(force: true)
            await eventuallyReal("发件箱空了") { trip.me.env.outbox.mine(in: trip.id).isEmpty }
            let all = try await trip.expenses()
            #expect(all.count == 1 && all.first?["attachment_ids"].array.count == 1)
            #expect(try await RealBackend.seen("POST", "/expenses$").map(\.status) == [201, 201])
            #expect(try await RealBackend.seen("POST", "/attachments$").map(\.status) == [201, 201])
            guard case .arrived(let changeSet) = trip.me.env.outbox.withdraw(key) else { Issue.record("还在"); return }
            await trip.store.ledger.undo(changeSet, env: trip.me.env)?()
            #expect(try await trip.expenses().isEmpty)
        }

        /// 回答丢了的一笔从「还没同步」里撤回，又在账本里删掉（它其实到了）；再原样记一次是另一笔。
        @Test func recordingItAgainAfterDeletingTheLostOneIsRecorded() async throws {
            let trip = try await RealTrip.make("示例之旅：再记一笔", phones: try await RealTrip.pair()), outbox = trip.me.env.outbox
            try await RealBackend.next(.lose, "POST", "/expenses$")
            let model = try trip.expense("1200", "午饭")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(outbox.withdraw(try #require(model.queued?.key)) == .removed)
            let lost = try #require(try await trip.expenses().first)
            try await trip.me.call(.delete, "\(trip.path)/expenses/\(lost["id"].text ?? "")", version: lost["version"].int)
            #expect(try await trip.expenses().isEmpty)
            let again = try trip.expense("1200", "午饭")
            await again.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(again.saved != nil && again.error == nil)
            #expect(try await trip.expenses().count == 1, "说记上了，服务端一笔也没有")
        }

        /// 冲突 → 用我的 → 断网 → 小禾又改了一次 → 再保存：还是冲突，她的两次改动都在。
        @Test func useMineThenAFailureNeverOverwritesTheirs() async throws {
            let trip = try await RealTrip.make()
            let made = try trip.expense("1200", "午饭")
            await made.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            let e = try #require(made.saved?.expense)
            let path = "\(trip.path)/expenses/\(e.id)"
            let first = try await trip.friend.call(.patch, path, ["category": .string("shop")], version: e.version)
            let model = ExpenseSheetModel(request: .edit(e), book: try #require(trip.store.book), members: trip.store.members,
                                          today: RealTrip.days[0])
            var closed = false
            model.values.amount = "1500"
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            #expect(model.conflict?.theirs.category == .shop)
            try await RealBackend.next(.refuse, "PATCH", "/expenses/")
            await model.useMine(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            #expect(!closed && model.error != nil)
            try await trip.friend.call(.patch, path, ["description": .string("午饭和茶")], version: first.version)
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            #expect(!closed && model.conflict?.theirs.description == "午饭和茶")
            await model.useMine(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            #expect(closed)
            var now = try await trip.me.call(.get, path)
            #expect(now["amount"]["amount"].int == 1500)
            #expect(now["category"].text == "shop" && now["description"].text == "午饭和茶")
            #expect(await trip.me.undo() == Copy.common.revert.done)
            now = try await trip.me.call(.get, path)
            #expect(now["amount"]["amount"].int == 1200 && now["category"].text == "shop")
        }

        @Test func theirExpenseIsKeptWhenIChooseIt() async throws {
            let trip = try await RealTrip.make()
            let made = try trip.expense("1200", "午饭")
            await made.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            let e = try #require(made.saved?.expense), path = "\(trip.path)/expenses/\(e.id)"
            try await trip.friend.call(.patch, path, ["description": .string("茶")], version: e.version)
            let model = ExpenseSheetModel(request: .edit(e), book: try #require(trip.store.book), members: trip.store.members,
                                          today: RealTrip.days[0])
            model.values.amount = "1500"
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            model.useTheirs()
            #expect(model.values.amount == "1200" && model.values.description == "茶")
            #expect(try await trip.me.call(.get, path).version == e.version + 1)
        }

        /// 改一笔的答案丢了：其实改好了。再保存一次不能说是别人改的，也不能改坏。
        @Test func anEditWhoseAnswerWasLost() async throws {
            let trip = try await RealTrip.make()
            let made = try trip.expense("1200", "午饭")
            await made.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            let e = try #require(made.saved?.expense)
            let model = ExpenseSheetModel(request: .edit(e), book: try #require(trip.store.book), members: trip.store.members,
                                          today: RealTrip.days[0])
            model.values.amount = "1500"
            var closed = false
            try await RealBackend.next(.lose, "PATCH", "/expenses/")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            #expect(!closed && model.error != nil)
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) { closed = true }
            if model.conflict != nil {
                #expect(model.conflict?.theirs.updatedByMemberId == trip.meID)
                model.useTheirs()
            }
            #expect(model.values.amount == "1500")
            #expect(try await trip.me.call(.get, "\(trip.path)/expenses/\(e.id)")["amount"]["amount"].int == 1500)
        }

        @Test func aTransferWhoseAnswerWasLostIsMarkedOnce() async throws {
            let trip = try await RealTrip.make()
            let ledger = trip.store.ledger
            // 小禾付的，我该给她。
            try await trip.friend.call(.post, "\(trip.path)/expenses", [
                "amount": .object(["amount": .int(9000), "currency": .string("CNY")]), "category": .string("food")])
            await ledger.loadPage(filters: LedgerFilters())
            let mine = try #require(ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init).first { $0.from == trip.meID })
            let sent = { ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init).filter { $0.status == .sent } ?? [] }
            func mark() async -> String? {
                guard case .failed(let text) = await ledger.transfer("k", .mark(mine, onBehalfOf: nil), env: trip.me.env) else { return nil }
                return text
            }
            // 没送到，重读也没读到（系统会自己重试读，所以多拦几次）；网回来再点：先重读，再标上，只有一笔。
            try await RealBackend.next(.refuse, "POST", "/transfers$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await mark() != nil)
            #expect(ledger.settlement.error != nil)
            try await RealBackend.reset()
            #expect(await mark() == nil)
            #expect(sent().count == 1)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(sent().isEmpty)

            // 送到了、答案丢了，重读也没读到；再点：读到它已经标好了，说一句，不再标。
            try await RealBackend.next(.lose, "POST", "/transfers$")
            try await RealBackend.next(.refuse, "GET", "/settlement$", times: 9)
            #expect(await mark() != nil)
            #expect(ledger.settlement.error != nil)
            try await RealBackend.reset()
            #expect(await mark() == Copy.ios.ledger.transferChanged)
            #expect(sent().count == 1)
            #expect(try await RealBackend.seen("POST", "/transfers$").isEmpty)

            await trip.theirs.ledger.loadPage(filters: LedgerFilters())
            let toConfirm = try #require(trip.theirs.ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init)
                .first { $0.status == .sent })
            // 我同时撤回：她的确认是冲突或者没有了，不会两样都成。
            let marked = try #require(sent().first)
            #expect(await ledger.transfer("k", .cancel(marked, onBehalfOf: nil), env: trip.me.env) == .saved)
            let late = await trip.theirs.ledger.transfer("k", .confirm(toConfirm, onBehalfOf: nil), env: trip.friend.env)
            #expect(late != .saved)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(sent().count == 1)
        }

        @Test func aRateAgreedByTwoPeople() async throws {
            let trip = try await RealTrip.make()
            try await trip.friend.call(.put, "\(trip.path)/rates/JPY", ["rate": .string("0.05")])
            guard case .conflict(let theirs) = await trip.store.ledger.setRate("JPY", rate: "0.048", current: nil, env: trip.me.env) else {
                Issue.record("应该是冲突"); return
            }
            #expect(theirs.rate == "0.05")
            #expect(await trip.store.ledger.setRate("JPY", rate: "0.048", current: theirs, env: trip.me.env) == .saved)
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(trip.store.ledger.rates.value?.rates.first?.rate == "0.05")
        }

        // MARK: - 附件和照片

        @Test func anAttachmentWhoseAnswerWasLostExistsOnce() async throws {
            let trip = try await RealTrip.make()
            let env = trip.me.env, item = try await trip.item("湖边散步")
            try await RealBackend.next(.lose, "POST", "/attachments$")
            let uploads = AttachmentUploads(bookID: trip.id, target: .init(_type: .item, id: item.id), env: env)
            let other = try #require(SamplePhotos.make(width: 200, height: 100, rgb: (9, 9, 9)))
            uploads.add([LocalFile(data: photo, name: "一.jpg"), LocalFile(data: other, name: "二.png")])
            await eventuallyReal("两份都传好") { env.attachments.items.isEmpty }
            #expect(try await trip.server(item).attachmentIds.count == 2)
            #expect(try await RealBackend.seen("POST", "/attachments$").count == 3)
            // 一批是一组：撤回一次都拿回来。
            #expect(await trip.me.undo() == Copy.common.revert.done)
            #expect(try await trip.server(item).attachmentIds.isEmpty)
        }

        /// 登记、原件、预览、complete，哪一步的回答丢了，最后都是一张、收齐的。
        @Test(arguments: [("POST", "/album/photos$"), ("PUT", "/content$"), ("PUT", "/preview$"), ("POST", "/complete$")])
        func anAlbumPhotoWhoseAnswerWasLostExistsOnce(_ step: (method: String, path: String)) async throws {
            let trip = try await RealTrip.make()
            await trip.store.album.summary.load()
            try await RealBackend.next(.lose, step.method, step.path)
            trip.store.album.add([try trip.me.pick(photo, "湖.jpg")], to: .auto)
            await eventuallyReal("传好") { trip.store.album.uploads.allSatisfy(\.isFinished) }
            #expect(trip.store.album.uploads.first?.status == .done)
            let photos = try await trip.friend.list("\(trip.path)/album/photos")
            #expect(photos.count == 1 && photos.first?["state"].text == "ready")
            let sent = try #require(trip.store.album.uploads.first?.photo)
            let original = try #require(await trip.store.album.original(sent))
            #expect(try Data(contentsOf: original) == photo)
        }

        // MARK: - 登录过期、换人

        /// 我在别的设备上退出了这个会话。
        func signOutElsewhere(_ phone: RealPhone) async throws {
            var r = try #require(await phone.api.urlRequest(for: "/auth/logout", method: .post))
            r.httpMethod = "POST"
            let (_, response) = try await URLSession(configuration: .ephemeral).data(for: r)
            #expect((response as? HTTPURLResponse)?.statusCode == 204)
        }

        /// 没发出去的一张附件、一张图册的照片、一笔账。
        func leaveUnsent(_ trip: RealTrip) async throws {
            await trip.store.album.summary.load()
            trip.me.env.network.setSystemOffline(true)
            AttachmentUploads(bookID: trip.id, target: nil, env: trip.me.env).add([LocalFile(data: photo, name: "一.jpg")])
            let model = try trip.expense("1200", "午饭")
            await model.submit(ledger: trip.store.ledger, env: trip.me.env) {}
            #expect(model.queued != nil)
            await eventuallyReal("存到手机上") { trip.me.env.attachments.unsaved.isEmpty }
            try await signOutElsewhere(trip.me)
            trip.me.env.network.setSystemOffline(false)
            trip.store.album.add([try trip.me.pick(photo, "湖.jpg")], to: .auto)
            await trip.me.env.outbox.run(force: true)
            trip.me.env.wakeUploads()
            await eventuallyReal("回到登录页") { trip.me.env.session.state == .loggedOut }
        }

        func counts(_ trip: RealTrip) async throws -> [Int] {
            [try await trip.me.list("\(trip.path)/inbox").count, try await trip.me.list("\(trip.path)/album/photos").count,
             try await trip.expenses().count]
        }

        @Test(arguments: [false, true])
        func afterAnExpiredSessionTheSamePersonsThingsGoOutOnce(background: Bool) async throws {
            let trip = try await RealTrip.make(background: background)
            try await leaveUnsent(trip)
            #expect(trip.me.env.session.state == .loggedOut)
            // 同一个进程里不能有两个同名的后台会话：那一种不重开。
            if !background { try await trip.me.relaunch() }
            try await trip.me.signIn()
            let env = trip.me.env
            await eventuallyReal("都发出去") {
                env.attachments.items.isEmpty && env.outbox.items.isEmpty && env.uploads.items.allSatisfy(\.isFinished)
            }
            #expect(try await counts(trip) == [1, 1, 1])
        }

        /// 小禾（也在这本书里）用我的手机登录：我的什么也不发；我再登录，各发一次，都是我的。
        @Test func anotherPersonSendsNothingOfMine() async throws {
            let trip = try await RealTrip.make()
            try await leaveUnsent(trip)
            try await trip.me.signIn(as: "小禾")
            let env = trip.me.env
            let now = try #require(env.session.account?.id)
            #expect(env.unsent(of: now).isEmpty)
            #expect(env.attachments.othersWaiting && env.outbox.othersWaiting && env.uploads.othersWaiting)
            try await Task.sleep(for: .seconds(2))
            #expect(try await counts(trip) == [0, 0, 0])
            #expect(try await trip.friend.list("\(trip.path)/inbox").isEmpty)

            await env.session.logout()
            try await trip.me.signIn(as: "阿树")
            await eventuallyReal("都发出去") {
                env.attachments.items.isEmpty && env.outbox.items.isEmpty && env.uploads.items.allSatisfy(\.isFinished)
            }
            #expect(try await counts(trip) == [1, 1, 1])
            #expect(try await trip.me.list("\(trip.path)/album/photos").first?["uploaded_by_member_id"].text == trip.meID)
            #expect(try await trip.expenses().first?["payers"].array.first?["member_id"].text == trip.meID)
        }

        // MARK: - 归档、邀请、错误

        @Test func anArchivedBookIsReadOnly() async throws {
            let trip = try await RealTrip.make()
            let env = trip.me.env, store = trip.store, item = try await trip.item("湖边散步")
            await trip.me.offline(true)
            let model = try trip.expense("1200", "午饭")
            await model.submit(ledger: store.ledger, env: env) {}
            await store.overview.load()
            await trip.friend.call(archive: true, trip)
            await trip.me.offline(false)
            // 存着的那笔没记上，说为什么，还在手机上。
            await eventuallyReal("没记上") { env.outbox.mine(in: trip.id).first?.state == .failed }
            #expect(env.outbox.mine(in: trip.id).first?.error?.code == "book_archived")
            let said = Copy.errorMessages["book_archived"]
            let editor = trip.editor(item)
            editor.values.title = "改不了"
            #expect(await editor.submit(env: env) == .failed)
            #expect(store.edits.error == said)
            await store.overview.load()
            #expect(store.archived)
            let csv = try await store.ledger.exportCSV()
            #expect(!csv.isEmpty)
            // 取消归档后再发一次就记上了。
            await trip.friend.call(archive: false, trip)
            env.outbox.retry(try #require(env.outbox.mine(in: trip.id).first?.key))
            await eventuallyReal("记上了") { env.outbox.mine(in: trip.id).isEmpty }
            #expect(try await trip.expenses().count == 1)
        }

        @Test func invitesAndClaims() async throws {
            let trip = try await RealTrip.make()
            let token = try await RealTrip.inviteToken(trip.me, trip.id)
            // 没登录也能看封面。
            let stranger = try RealPhone("团团")
            let cover = InviteStore(token: token, env: stranger.env)
            await cover.cover.load()
            #expect(cover.cover.value?.unclaimed.map(\.name) == ["团团"])
            #expect(cover.cover.value?.myBookId == nil)
            let name = try #require(cover.cover.value?.unclaimed.first)
            try await stranger.signIn()
            let late = try await RealPhone.signedIn("晚到的人")
            let lateInvite = InviteStore(token: token, env: late.env)
            await lateInvite.cover.load()
            #expect(await cover.accept(name) == .joined(trip.id))
            #expect(await lateInvite.accept(name) == .taken)
            #expect(await lateInvite.accept(nil) == .joined(trip.id))
            await cover.cover.load()
            #expect(cover.cover.value?.myBookId == trip.id)
            await trip.store.overview.load()
            #expect(trip.store.members.map(\.name) == ["阿树", "小禾", "团团", "晚到的人"])

            // 链接关了：打不开，说得出为什么。
            #expect(await trip.store.settings.run(.invite(enabled: false, rotate: false), key: "invite", done: "关了") != nil)
            let closed = InviteStore(token: token, env: late.env)
            await closed.cover.load()
            #expect(closed.cover.error?.code == .notFound)
        }

        /// 真的后端回的每一种错误，说出来都是中文，不是「出错了」这种不认识的那一句，也没有后端的英文。
        @Test func errorsAreSaidInChinese() async throws {
            let trip = try await RealTrip.make()
            let api = trip.me.api, bookID = trip.id, item = try await trip.item("湖边散步")
            var errors: [(String, APIError)] = []
            func attempt(_ what: String, _ body: @Sendable (Client) async throws -> Void) async {
                do {
                    try await api.call(body)
                    Issue.record("\(what) 应该失败")
                } catch { errors.append((what, error)) }
            }
            let csrf = APIClient.csrfFromSession, day = RealTrip.days[0]
            await attempt("不存在的书") { _ = try await $0.getBook(path: .init(bookId: "0195f000-0000-7000-8000-000000000001")).ok }
            await attempt("不对的字段") {
                _ = try await $0.createItem(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf),
                                            body: .json(.init(date: day, title: ""))).created
            }
            await attempt("版本冲突") {
                _ = try await $0.deleteItem(path: .init(bookId: bookID, itemId: item.id),
                                            headers: .init(xTpCsrf: csrf, ifMatch: "\"99\"")).noContent
            }
            await attempt("旅行之外的日子") {
                _ = try await $0.createItem(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf),
                                            body: .json(.init(date: "2027-01-01", title: "太晚"))).created
            }
            let key = APIClient.idempotencyKey()
            for title in ["一", "二"] {
                let one: @Sendable (Client) async throws -> Void = {
                    _ = try await $0.createItem(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf, idempotencyKey: key),
                                                body: .json(.init(date: day, title: title))).created
                }
                if title == "一" { try await api.call(one) } else { await attempt("同一个键", one) }
            }
            do {
                _ = try await AttachmentAPI.upload(api: api, bookID: bookID, file: LocalFile(data: Data("不是图".utf8), name: "x.png", mime: "image/png"),
                                                   target: nil, changeSet: nil, key: APIClient.idempotencyKey())
                Issue.record("不是图应该不收")
            } catch {
                #expect(AttachmentAPI.failureText(error, offline: false) == Copy.attachments.upload.invalidFile)
            }
            #expect(errors.map(\.1.code) == [.notFound, .invalidRequest, .versionConflict, .ruleViolation, .ruleViolation]
                || errors.map(\.1.code) == [.notFound, .invalidRequest, .versionConflict, .invalidRequest, .ruleViolation])
            let unknown = Copy.errorMessages["unknown"]
            for (what, e) in errors {
                let text = ErrorText.text(for: e)
                #expect(text != unknown, "\(what)")
                #expect(!text.contains(e.message), "\(what)")
                #expect(text.unicodeScalars.contains { (0x4E00...0x9FFF).contains($0.value) }, "\(what)")
                if let rule = e.rule { #expect(LIfPresent("ruleMessages.\(rule)") != nil, "\(rule)") }
            }
        }
    }
}

extension RealPhone {
    func call(archive: Bool, _ trip: RealTrip) async {
        do {
            let version = try await call(.get, trip.path)["book"]["version"].int
            try await call(.post, "\(trip.path)/\(archive ? "archive" : "unarchive")", [:], version: version)
        } catch { Issue.record(error) }
    }
}
