import Foundation
import Observation

/// 把图册里的一张放进阅读页（B，NNK-32 的方案）：设成某一天或者某项日程的主图，阅读页显示的就是主图，每天、每项一张。
/// 服务端用大图另做一张不带位置信息的配图（契约 useAlbumPhoto），图册里的原图不受影响，删掉原图它也还在。
enum ReaderPhoto {
    /// 默认放在照片自己归到的那里；没归类、那一天已经不在旅行里的，让人自己选。
    static func home(of photo: AlbumPhoto, dates: [String]) -> AlbumPlace? {
        guard let date = photo.date, dates.contains(date) else { return nil }
        return AlbumPlace(date: date, itemID: photo.itemId)
    }

    /// 选的那里现在的样子：带着写的版本、现在的主图、有几张配图、是不是住宿。
    struct Spot: Equatable {
        let version: Int
        let primaryID: String?
        let photoIDs: [String]
        var isStay = false

        var full: Bool { photoIDs.count >= PhotoSlot.maxPhotos }
    }

    /// nil：放不了（那一项已经不在这一天了，或者它有几个备选：配图跟着备选走，服务端不收）。
    static func spot(_ place: AlbumPlace, in detail: DayDetail) -> Spot? {
        switch place {
        case .day:
            return Spot(version: detail.day.version, primaryID: detail.day.photoId, photoIDs: detail.day.photoIds ?? [])
        case .item(_, let id):
            guard let item = detail.items.first(where: { $0.id == id }), takesPhotos(item) else { return nil }
            return Spot(version: item.version, primaryID: item.coverPhotoId, photoIDs: item.photoIds ?? [],
                        isStay: item._type == .stay)
        case .auto, .unsorted:
            return nil
        }
    }

    static func takesPhotos(_ item: Item) -> Bool { item.candidates == nil }

    /// 确认之前要说清楚的，一行一件：谁拍的，外面的人看不看得到，会换下什么，删了原图会怎样。
    static func notes(by name: String, spot: Spot, share: ShareSettings?, now: Date) -> [String] {
        let t = Copy.ios.readerPhoto.self
        return [t.by(name)] + audience(isStay: spot.isStay, share: share, now: now)
            + (spot.primaryID == nil ? [] : [t.replaces]) + [t.keeps]
    }

    /// 外面的人看不看得到（契约 PublicDay、PublicItem、ShareInclude；后端 publicbook/photos.go）。
    /// - 住宿：没打开「住处的名字和地址」时，它的配图不公开。
    /// - 别的日程和某一天：跟着只读链接走，拍到住处也一样，那个开关管不到。
    /// - 停在定稿的，给人看的是定稿那一版，新放的要再定一次稿才在里面。
    ///
    /// 设置没读到时只说条件，不猜现在开没开。
    static func audience(isStay: Bool, share: ShareSettings?, now: Date) -> [String] {
        let t = Copy.ios.readerPhoto.self
        guard let share else { return isStay ? [t.stayUnknown] : [t.publicUnknown, t.lodging] }
        let named = share.include.stayNames
        if isStay && !named { return [t.stayHidden] }
        let open = share.enabled && share.expiresAt.map { $0 > now } ?? true
        let who = !open ? t.publicLater : share.mode == .final ? t.publicFinal : t.publicNow
        return isStay || named ? [who] : [who, t.lodging]
    }

    /// 没放成的原因。
    static func failure(_ error: APIError, offline: Bool) -> String {
        if error.code == .previewNotReady { return Copy.ios.readerPhoto.pending }
        return AttachmentAPI.photoFailureText(error, offline: offline)
    }
}

extension BookStore {
    enum ReaderPhotoOutcome: Equatable {
        case done
        /// 别人刚改过那里：没放，已经读到最新的。
        case changed(by: String?)
        case failed(String)
        /// 等的时候换了人登录：什么也不说。
        case ownerChanged
    }

    /// 放进阅读页，成功后「已放进阅读页 · 撤回」；撤回整组，那里原来的主图就回来了。
    func putInReader(_ photo: AlbumPhoto, at place: AlbumPlace, version: Int, env: AppEnvironment) async -> ReaderPhotoOutcome {
        guard let api = env.api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        let sent = await SendAs.me(env.outbox) { () async -> Result<String?, APIError> in
            do {
                return .success(try await sendReaderPhoto(photo, at: place, version: version, owner: env.outbox.owner(), api: api))
            } catch {
                return .failure(error.asAPIError)
            }
        }
        guard sent.stillMe else { return .ownerChanged }
        switch sent.result {
        case .success(let changeSet):
            album.readerPhotoTry = nil
            Haptics.success()
            env.toasts.show(Copy.ios.readerPhoto.done, undo: ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in
                await self?.refreshAfterReaderPhoto()
            })
            await refreshAfterReaderPhoto()
            return .done
        case .failure(let error):
            // 没等到回答的可能已经放上了：再点时用同一个键。拒收的是确定没放。
            if OutboxSync.failureOf(error) == .refused { album.readerPhotoTry = nil }
            if error.code != .network, let date = place.date { await itinerary.day(date).load() }
            if error.isConflict {
                let by = error.current(as: VersionedBy.self).flatMap { edits.name($0.updatedByMemberId) }
                return .changed(by: by)
            }
            return .failed(ReaderPhoto.failure(error, offline: !env.network.isOnline))
        }
    }

    /// 发一次，返回改动组。用的是上次没等到回答的键时，服务端回的可能是上一次的结果，而它后来被撤回了：
    /// 重新读一遍那一天，不在就换新的键真的放。
    private func sendReaderPhoto(_ photo: AlbumPhoto, at place: AlbumPlace, version: Int, owner: String?,
                                 api: APIClient) async throws(APIError) -> String? {
        let old = album.readerPhotoTry.flatMap { $0.photoID == photo.id && $0.place == place && $0.owner == owner ? $0 : nil }
        let try1 = old ?? .init(photoID: photo.id, place: place, owner: owner, version: version, key: APIClient.idempotencyKey())
        album.readerPhotoTry = try1
        let first = try await album.usePhoto(try1, api: api)
        guard old != nil, let date = place.date else { return first.changeSet }
        let day = itinerary.day(date)
        await day.load()
        if let error = day.error { throw error }
        let now = day.value.flatMap { ReaderPhoto.spot(place, in: $0) }
        if now?.photoIDs.contains(first.photoID) == true || now?.primaryID == first.photoID { return first.changeSet }
        let try2 = AlbumStore.ReaderPhotoTry(photoID: photo.id, place: place, owner: owner, version: now?.version ?? version,
                                             key: APIClient.idempotencyKey())
        album.readerPhotoTry = try2
        return try await album.usePhoto(try2, api: api).changeSet
    }

    /// 那一天和概览重新读，阅读页补上新的配图（它半分钟内不整本重读）。
    private func refreshAfterReaderPhoto() async {
        await refreshAfterAttachments()
        await reader.reload()
    }
}

extension AlbumStore {
    /// 放进阅读页的一次：原样再来一次时用同一个版本和幂等键，服务端收到过就不会多出一张。
    struct ReaderPhotoTry: Equatable {
        let photoID: String
        let place: AlbumPlace
        let owner: String?
        let version: Int
        let key: String
    }

    /// `POST …/album/photos/{id}/use-as-cover`（契约 useAlbumPhoto）：If-Match 是目标的版本，没编辑过的日期是 0。
    func usePhoto(_ t: ReaderPhotoTry, api: APIClient) async throws(APIError) -> (photoID: String, changeSet: String?) {
        let target: Components.Schemas.AlbumCover.TargetPayload
        switch t.place {
        case .day(let date): target = .case1(.init(_type: .day, id: date))
        case .item(_, let id): target = .case2(.init(_type: .item, id: id))
        case .auto, .unsorted: throw APIError(status: 0, code: .invalidRequest, message: "no place")
        }
        let bookID = bookID
        return try await api.call {
            let made = try await $0.useAlbumPhoto(
                path: .init(bookId: bookID, id: t.photoID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(t.version), idempotencyKey: t.key),
                body: .json(.init(target: target))).created
            return (try made.body.json.id, made.headers.xChangeSet)
        }
    }
}

/// 「放进阅读页」面板：选哪一天、哪一项，确认，放。
@MainActor
@Observable
final class ReaderPhotoModel {
    let photo: AlbumPhoto
    /// 选的那里；nil 是还没选。
    private(set) var place: AlbumPlace?
    private(set) var busy = false
    private(set) var error: String?
    /// 面板还开着吗。关掉以后才到的结果改用提示说。
    @ObservationIgnored var isOpen: () -> Bool = { true }

    @ObservationIgnored private let book: BookStore

    init(_ photo: AlbumPhoto, book: BookStore) {
        self.photo = photo
        self.book = book
        place = ReaderPhoto.home(of: photo, dates: book.overview.value?.days.map(\.date) ?? [])
    }

    func pick(_ place: AlbumPlace) {
        guard !busy else { return }
        self.place = place
        error = nil
    }

    var day: Resource<DayDetail>? { place?.date.map(book.itinerary.day) }
    /// 选的那一天能放的日程。
    var items: [Item] { (day?.value?.items ?? []).filter(ReaderPhoto.takesPhotos) }
    /// 有备选、放不了的那几项。
    var itemsWithOptions: [Item] { (day?.value?.items ?? []).filter { !ReaderPhoto.takesPhotos($0) } }
    var spot: ReaderPhoto.Spot? {
        guard let place, let detail = day?.value else { return nil }
        return ReaderPhoto.spot(place, in: detail)
    }

    /// 现在放不了的原因（不用等服务端说的那几种）。
    var problem: String? {
        if photo.preview == .none { return Copy.ios.readerPhoto.noPreview }
        if spot?.full == true { return Copy.photos.rule.photo_limit }
        // 那一天读到了，选的那一项却放不了：有备选，或者刚被删掉、挪走了。
        if case .item(_, let id) = place, let detail = day?.value, spot == nil {
            return detail.items.first { $0.id == id }.map { Copy.ios.readerPhoto.hasOptions($0.title) } ?? Copy.ios.readerPhoto.gone
        }
        return nil
    }

    var ready: Bool { !busy && spot != nil && problem == nil }

    func load() async {
        async let s: Void = book.share.settings.load()
        async let d: Void? = day?.load()
        _ = await (s, d)
    }

    /// true：放好了，面板可以收起。
    func confirm(env: AppEnvironment) async -> Bool {
        guard ready, let place, let spot else { return false }
        busy = true
        error = nil
        defer { busy = false }
        switch await book.putInReader(photo, at: place, version: spot.version, env: env) {
        case .done: return isOpen()
        case .changed(let who): say(Copy.ios.readerPhoto.changed(who ?? Copy.candidates.someone), env: env)
        case .failed(let text): say(text, env: env)
        case .ownerChanged: break
        }
        return false
    }

    private func say(_ text: String, env: AppEnvironment) {
        if isOpen() { error = text } else { env.toasts.show(text) }
    }
}
