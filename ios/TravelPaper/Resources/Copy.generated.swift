// 由 ios/Tools/Copy/export-copy.mjs 从 frontend/src/copy 生成，不要手改。
// swiftlint:disable all

/// 全部界面文案。值在 Localizable.xcstrings 里，键与网页 src/copy 的导出名和路径相同。
enum Copy {
    enum activity {
        static subscript(_ key: String) -> String { L("activity.\(key)") }
        static var collapse: String { L("activity.collapse") }
        static var compareFinal: String { L("activity.compareFinal") }
        static func count(_ a1: some CustomStringConvertible) -> String { L("activity.count", a1) }
        static func dayTitle(_ a1: some CustomStringConvertible) -> String { L("activity.dayTitle", a1) }
        static var empty: String { L("activity.empty") }
        static var end: String { L("activity.end") }
        enum entity {
            static subscript(_ key: String) -> String { L("activity.entity.\(key)") }
            static var attachment: String { L("activity.entity.attachment") }
            static var book: String { L("activity.entity.book") }
            static var booking: String { L("activity.entity.booking") }
            static var day: String { L("activity.entity.day") }
            static var expense: String { L("activity.entity.expense") }
            static var item: String { L("activity.entity.item") }
            static var journal: String { L("activity.entity.journal") }
            static var leg: String { L("activity.entity.leg") }
            static var member: String { L("activity.entity.member") }
            static var other: String { L("activity.entity.other") }
            static var page: String { L("activity.entity.page") }
            static var rate: String { L("activity.entity.rate") }
            static var snapshot: String { L("activity.entity.snapshot") }
            static var transfer: String { L("activity.entity.transfer") }
        }
        static var expand: String { L("activity.expand") }
        enum fields {
            static subscript(_ key: String) -> String { L("activity.fields.\(key)") }
            static var amount: String { L("activity.fields.amount") }
            static var archived: String { L("activity.fields.archived") }
            static var assignee_member_id: String { L("activity.fields.assignee_member_id") }
            static var body_md: String { L("activity.fields.body_md") }
            static var category: String { L("activity.fields.category") }
            static var charged: String { L("activity.fields.charged") }
            static var city: String { L("activity.fields.city") }
            static var confirmation_no: String { L("activity.fields.confirmation_no") }
            static var cost: String { L("activity.fields.cost") }
            static var cover_photo_id: String { L("activity.fields.cover_photo_id") }
            static var date: String { L("activity.fields.date") }
            static var description: String { L("activity.fields.description") }
            static var due_date: String { L("activity.fields.due_date") }
            static var estimate: String { L("activity.fields.estimate") }
            static var filename: String { L("activity.fields.filename") }
            static var free_cancel_until: String { L("activity.fields.free_cancel_until") }
            static var from_item_id: String { L("activity.fields.from_item_id") }
            static var from_member_id: String { L("activity.fields.from_member_id") }
            static var highlight: String { L("activity.fields.highlight") }
            static var kind: String { L("activity.fields.kind") }
            static var links: String { L("activity.fields.links") }
            static var maps_url: String { L("activity.fields.maps_url") }
            static var member_id: String { L("activity.fields.member_id") }
            static var minutes: String { L("activity.fields.minutes") }
            static var mode: String { L("activity.fields.mode") }
            static var name: String { L("activity.fields.name") }
            static var needs_booking: String { L("activity.fields.needs_booking") }
            static var note: String { L("activity.fields.note") }
            static var paid: String { L("activity.fields.paid") }
            static var participant_ids: String { L("activity.fields.participant_ids") }
            static var payers: String { L("activity.fields.payers") }
            static var pending_deletion: String { L("activity.fields.pending_deletion") }
            static var pending_removal: String { L("activity.fields.pending_removal") }
            static var photo: String { L("activity.fields.photo") }
            static var photo_id: String { L("activity.fields.photo_id") }
            static var pinned_date: String { L("activity.fields.pinned_date") }
            static var place: String { L("activity.fields.place") }
            static var rate: String { L("activity.fields.rate") }
            static var role: String { L("activity.fields.role") }
            static var sort: String { L("activity.fields.sort") }
            static var split: String { L("activity.fields.split") }
            static var status: String { L("activity.fields.status") }
            static var stay: String { L("activity.fields.stay") }
            static var taken_at: String { L("activity.fields.taken_at") }
            static var target: String { L("activity.fields.target") }
            static var tax_refund: String { L("activity.fields.tax_refund") }
            static var time: String { L("activity.fields.time") }
            static var title: String { L("activity.fields.title") }
            static var to_item_id: String { L("activity.fields.to_item_id") }
            static var to_member_id: String { L("activity.fields.to_member_id") }
            static var transport: String { L("activity.fields.transport") }
            static var type: String { L("activity.fields.type") }
            static var visibility: String { L("activity.fields.visibility") }
        }
        enum held {
            static subscript(_ key: String) -> String { L("activity.held.\(key)") }
            static var body: String { L("activity.held.body") }
            static var confirm: String { L("activity.held.confirm") }
            static var confirmed: String { L("activity.held.confirmed") }
            static func confirmedSome(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.held.confirmedSome", a1, a2) }
            static var discard: String { L("activity.held.discard") }
            static var discarded: String { L("activity.held.discarded") }
            static func forbidden(_ a1: some CustomStringConvertible) -> String { L("activity.held.forbidden", a1) }
            static var heading: String { L("activity.held.heading") }
            static func loadAll(_ a1: some CustomStringConvertible) -> String { L("activity.held.loadAll", a1) }
            static var loadingAll: String { L("activity.held.loadingAll") }
            static var noneApplied: String { L("activity.held.noneApplied") }
            static func notAllLoaded(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.held.notAllLoaded", a1, a2) }
            enum outcome {
                static subscript(_ key: String) -> String { L("activity.held.outcome.\(key)") }
                static func anchorMissing(_ a1: some CustomStringConvertible) -> String { L("activity.held.outcome.anchorMissing", a1) }
                static func applied(_ a1: some CustomStringConvertible) -> String { L("activity.held.outcome.applied", a1) }
                static var none: String { L("activity.held.outcome.none") }
                static func settled(_ a1: some CustomStringConvertible) -> String { L("activity.held.outcome.settled", a1) }
                static func skipped(_ a1: some CustomStringConvertible) -> String { L("activity.held.outcome.skipped", a1) }
            }
            static func waitingFor(_ a1: some CustomStringConvertible) -> String { L("activity.held.waitingFor", a1) }
        }
        static var intro: String { L("activity.intro") }
        static func journalTitle(_ a1: some CustomStringConvertible) -> String { L("activity.journalTitle", a1) }
        static var loadMore: String { L("activity.loadMore") }
        static var loadingMore: String { L("activity.loadingMore") }
        static var noOps: String { L("activity.noOps") }
        static var nothingUndone: String { L("activity.nothingUndone") }
        static var opReverted: String { L("activity.opReverted") }
        static var opsLoadFailed: String { L("activity.opsLoadFailed") }
        static var otherField: String { L("activity.otherField") }
        enum outcome {
            static subscript(_ key: String) -> String { L("activity.outcome.\(key)") }
            static func done(_ a1: some CustomStringConvertible) -> String { L("activity.outcome.done", a1) }
            static var separator: String { L("activity.outcome.separator") }
            static func skipped(_ a1: some CustomStringConvertible) -> String { L("activity.outcome.skipped", a1) }
        }
        enum phrase {
            static subscript(_ key: String) -> String { L("activity.phrase.\(key)") }
            static func day(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("activity.phrase.day", a1, a2, a3) }
            static var fieldSeparator: String { L("activity.phrase.fieldSeparator") }
            static func fields(_ a1: some CustomStringConvertible) -> String { L("activity.phrase.fields", a1) }
            static func journal(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.phrase.journal", a1, a2) }
            static var listSeparator: String { L("activity.phrase.listSeparator") }
            static func named(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("activity.phrase.named", a1, a2, a3) }
            static func quoted(_ a1: some CustomStringConvertible) -> String { L("activity.phrase.quoted", a1) }
            static func unnamed(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.phrase.unnamed", a1, a2) }
            enum verb {
                static subscript(_ key: String) -> String { L("activity.phrase.verb.\(key)") }
                static var create: String { L("activity.phrase.verb.create") }
                static var delete: String { L("activity.phrase.verb.delete") }
                static var move: String { L("activity.phrase.verb.move") }
                static var update: String { L("activity.phrase.verb.update") }
            }
        }
        static func selectOp(_ a1: some CustomStringConvertible) -> String { L("activity.selectOp", a1) }
        static var skippedOp: String { L("activity.skippedOp") }
        enum status {
            static subscript(_ key: String) -> String { L("activity.status.\(key)") }
            static var discarded: String { L("activity.status.discarded") }
            static var held: String { L("activity.status.held") }
            static var partially_reverted: String { L("activity.status.partially_reverted") }
            static var reverted: String { L("activity.status.reverted") }
        }
        static var title: String { L("activity.title") }
        enum trash {
            static subscript(_ key: String) -> String { L("activity.trash.\(key)") }
            static var body: String { L("activity.trash.body") }
            static func deletedBy(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.trash.deletedBy", a1, a2) }
            static var empty: String { L("activity.trash.empty") }
            static var heading: String { L("activity.trash.heading") }
            static func restorableUntil(_ a1: some CustomStringConvertible) -> String { L("activity.trash.restorableUntil", a1) }
            static var restore: String { L("activity.trash.restore") }
            static func restoreLabel(_ a1: some CustomStringConvertible) -> String { L("activity.trash.restoreLabel", a1) }
            static var restored: String { L("activity.trash.restored") }
        }
        static var undoGroup: String { L("activity.undoGroup") }
        static var undoOne: String { L("activity.undoOne") }
        static func undoSelected(_ a1: some CustomStringConvertible) -> String { L("activity.undoSelected", a1) }
        static func undoneToast(_ a1: some CustomStringConvertible) -> String { L("activity.undoneToast", a1) }
        static func untitled(_ a1: some CustomStringConvertible) -> String { L("activity.untitled", a1) }
        enum value {
            static subscript(_ key: String) -> String { L("activity.value.\(key)") }
            enum bookingStatus {
                static subscript(_ key: String) -> String { L("activity.value.bookingStatus.\(key)") }
                static var booked: String { L("activity.value.bookingStatus.booked") }
                static var confirmed: String { L("activity.value.bookingStatus.confirmed") }
                static var dropped: String { L("activity.value.bookingStatus.dropped") }
                static var sent: String { L("activity.value.bookingStatus.sent") }
                static var todo: String { L("activity.value.bookingStatus.todo") }
            }
            static var changed: String { L("activity.value.changed") }
            static var empty: String { L("activity.value.empty") }
            static func items(_ a1: some CustomStringConvertible) -> String { L("activity.value.items", a1) }
            static func minutes(_ a1: some CustomStringConvertible) -> String { L("activity.value.minutes", a1) }
            static var no: String { L("activity.value.no") }
            static var noTime: String { L("activity.value.noTime") }
            static func range(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.value.range", a1, a2) }
            static var yes: String { L("activity.value.yes") }
        }
        static func viaAi(_ a1: some CustomStringConvertible) -> String { L("activity.viaAi", a1) }
        enum who {
            static subscript(_ key: String) -> String { L("activity.who.\(key)") }
            static func ai(_ a1: some CustomStringConvertible) -> String { L("activity.who.ai", a1) }
            static func aiNamed(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("activity.who.aiNamed", a1, a2) }
            static var unknown: String { L("activity.who.unknown") }
            static var you: String { L("activity.who.you") }
            static var yourAi: String { L("activity.who.yourAi") }
            static func yourAiNamed(_ a1: some CustomStringConvertible) -> String { L("activity.who.yourAiNamed", a1) }
        }
    }
    enum ai {
        static subscript(_ key: String) -> String { L("ai.\(key)") }
        enum card {
            static subscript(_ key: String) -> String { L("ai.card.\(key)") }
            static var bookSeparator: String { L("ai.card.bookSeparator") }
            static func books(_ a1: some CustomStringConvertible) -> String { L("ai.card.books", a1) }
            static var canCreate: String { L("ai.card.canCreate") }
            static func conflictTheirs(_ a1: some CustomStringConvertible) -> String { L("ai.card.conflictTheirs", a1) }
            static func connectedAt(_ a1: some CustomStringConvertible) -> String { L("ai.card.connectedAt", a1) }
            static var disconnect: String { L("ai.card.disconnect") }
            static var editScope: String { L("ai.card.editScope") }
            static var hold: String { L("ai.card.hold") }
            static var holdOff: String { L("ai.card.holdOff") }
            static var holdOn: String { L("ai.card.holdOn") }
            static var holdReadOnly: String { L("ai.card.holdReadOnly") }
            static func lastUsed(_ a1: some CustomStringConvertible) -> String { L("ai.card.lastUsed", a1) }
            static var neverUsed: String { L("ai.card.neverUsed") }
            static var noBooks: String { L("ai.card.noBooks") }
            static var read: String { L("ai.card.read") }
            static var unknownBook: String { L("ai.card.unknownBook") }
            static var write: String { L("ai.card.write") }
        }
        enum disconnectSheet {
            static subscript(_ key: String) -> String { L("ai.disconnectSheet.\(key)") }
            static var body: String { L("ai.disconnectSheet.body") }
            static var cancel: String { L("ai.disconnectSheet.cancel") }
            static var confirm: String { L("ai.disconnectSheet.confirm") }
            static func title(_ a1: some CustomStringConvertible) -> String { L("ai.disconnectSheet.title", a1) }
        }
        static var intro: String { L("ai.intro") }
        enum list {
            static subscript(_ key: String) -> String { L("ai.list.\(key)") }
            static func count(_ a1: some CustomStringConvertible) -> String { L("ai.list.count", a1) }
            static var empty: String { L("ai.list.empty") }
            static var heading: String { L("ai.list.heading") }
            static var loadFailed: String { L("ai.list.loadFailed") }
        }
        enum reach {
            static subscript(_ key: String) -> String { L("ai.reach.\(key)") }
            static var addBook: String { L("ai.reach.addBook") }
            static var connect: String { L("ai.reach.connect") }
            static var manage: String { L("ai.reach.manage") }
            static var none: String { L("ai.reach.none") }
            static var notThisBook: String { L("ai.reach.notThisBook") }
            static func ready(_ a1: some CustomStringConvertible) -> String { L("ai.reach.ready", a1) }
        }
        enum scope {
            static subscript(_ key: String) -> String { L("ai.scope.\(key)") }
            static var access: String { L("ai.scope.access") }
            static var books: String { L("ai.scope.books") }
            static var booksHint: String { L("ai.scope.booksHint") }
            static var booksLoadFailed: String { L("ai.scope.booksLoadFailed") }
            static var booksUnread: String { L("ai.scope.booksUnread") }
            static var booksUpdated: String { L("ai.scope.booksUpdated") }
            static var canCreate: String { L("ai.scope.canCreate") }
            static var canCreateNeedsWrite: String { L("ai.scope.canCreateNeedsWrite") }
            static var noBooksYet: String { L("ai.scope.noBooksYet") }
            static var read: String { L("ai.scope.read") }
            static var save: String { L("ai.scope.save") }
            static var saving: String { L("ai.scope.saving") }
            static func title(_ a1: some CustomStringConvertible) -> String { L("ai.scope.title", a1) }
            static var write: String { L("ai.scope.write") }
        }
        enum steps {
            static subscript(_ key: String) -> String { L("ai.steps.\(key)") }
            static var addBody: String { L("ai.steps.addBody") }
            static var addTitle: String { L("ai.steps.addTitle") }
            static var addressLabel: String { L("ai.steps.addressLabel") }
            static var consentBody: String { L("ai.steps.consentBody") }
            static var consentTitle: String { L("ai.steps.consentTitle") }
            static var copied: String { L("ai.steps.copied") }
            static var copy: String { L("ai.steps.copy") }
            static var copyFailed: String { L("ai.steps.copyFailed") }
            static var copyTitle: String { L("ai.steps.copyTitle") }
            static var heading: String { L("ai.steps.heading") }
            static var headingMore: String { L("ai.steps.headingMore") }
        }
        static var title: String { L("ai.title") }
        enum toast {
            static subscript(_ key: String) -> String { L("ai.toast.\(key)") }
            static func disconnected(_ a1: some CustomStringConvertible) -> String { L("ai.toast.disconnected", a1) }
            static var holdOff: String { L("ai.toast.holdOff") }
            static var holdOn: String { L("ai.toast.holdOn") }
            static var scopeSaved: String { L("ai.toast.scopeSaved") }
            static var undone: String { L("ai.toast.undone") }
        }
    }
    enum album {
        static subscript(_ key: String) -> String { L("album.\(key)") }
        static func count(_ a1: some CustomStringConvertible) -> String { L("album.count", a1) }
        enum deleted {
            static subscript(_ key: String) -> String { L("album.deleted.\(key)") }
            static var heading: String { L("album.deleted.heading") }
            static var hint: String { L("album.deleted.hint") }
            static var restore: String { L("album.deleted.restore") }
        }
        enum dest {
            static subscript(_ key: String) -> String { L("album.dest.\(key)") }
            static var auto: String { L("album.dest.auto") }
            static var confirm: String { L("album.dest.confirm") }
            static var dayOnly: String { L("album.dest.dayOnly") }
            static var loadingPlaces: String { L("album.dest.loadingPlaces") }
            static var move: String { L("album.dest.move") }
            static func moveTitle(_ a1: some CustomStringConvertible) -> String { L("album.dest.moveTitle", a1) }
            static var pickDay: String { L("album.dest.pickDay") }
            static var pickPlace: String { L("album.dest.pickPlace") }
            static var title: String { L("album.dest.title") }
            static var unsorted: String { L("album.dest.unsorted") }
        }
        enum download {
            static subscript(_ key: String) -> String { L("album.download.\(key)") }
            static var all: String { L("album.download.all") }
            static var checking: String { L("album.download.checking") }
            static var day: String { L("album.download.day") }
            static var heading: String { L("album.download.heading") }
            static var hint: String { L("album.download.hint") }
            static var place: String { L("album.download.place") }
            static var standalone: String { L("album.download.standalone") }
            static var started: String { L("album.download.started") }
            static var unsorted: String { L("album.download.unsorted") }
        }
        static var empty: String { L("album.empty") }
        static var emptyFiltered: String { L("album.emptyFiltered") }
        enum entry {
            static subscript(_ key: String) -> String { L("album.entry.\(key)") }
            static var bookHint: String { L("album.entry.bookHint") }
            static var upload: String { L("album.entry.upload") }
            static func uploading(_ a1: some CustomStringConvertible) -> String { L("album.entry.uploading", a1) }
        }
        static func eyebrow(_ a1: some CustomStringConvertible) -> String { L("album.eyebrow", a1) }
        enum filter {
            static subscript(_ key: String) -> String { L("album.filter.\(key)") }
            static var all: String { L("album.filter.all") }
            static func clearPlace(_ a1: some CustomStringConvertible) -> String { L("album.filter.clearPlace", a1) }
            static func day(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.filter.day", a1, a2) }
            static var label: String { L("album.filter.label") }
            static func place(_ a1: some CustomStringConvertible) -> String { L("album.filter.place", a1) }
            static var unsorted: String { L("album.filter.unsorted") }
        }
        enum group {
            static subscript(_ key: String) -> String { L("album.group.\(key)") }
            static func day(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.group.day", a1, a2) }
            static var goneItem: String { L("album.group.goneItem") }
            static var noPlace: String { L("album.group.noPlace") }
            static func otherDay(_ a1: some CustomStringConvertible) -> String { L("album.group.otherDay", a1) }
            static var unsorted: String { L("album.group.unsorted") }
        }
        static var loadMore: String { L("album.loadMore") }
        enum pending {
            static subscript(_ key: String) -> String { L("album.pending.\(key)") }
            static var heading: String { L("album.pending.heading") }
            static var hint: String { L("album.pending.hint") }
            static func row(_ a1: some CustomStringConvertible) -> String { L("album.pending.row", a1) }
        }
        enum queue {
            static subscript(_ key: String) -> String { L("album.queue.\(key)") }
            static var clearDone: String { L("album.queue.clearDone") }
            enum error {
                static subscript(_ key: String) -> String { L("album.queue.error.\(key)") }
                static func album_full(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.queue.error.album_full", a1, a2) }
                static var book_archived: String { L("album.queue.error.book_archived") }
                static var checksum_mismatch: String { L("album.queue.error.checksum_mismatch") }
                static func payload_too_large(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.queue.error.payload_too_large", a1, a2) }
                static var unsupported_album_file: String { L("album.queue.error.unsupported_album_file") }
                static var upload_reservation_limit: String { L("album.queue.error.upload_reservation_limit") }
                static var video_not_supported: String { L("album.queue.error.video_not_supported") }
            }
            static var giveUp: String { L("album.queue.giveUp") }
            static var heading: String { L("album.queue.heading") }
            static var keepOpen: String { L("album.queue.keepOpen") }
            static var pickAgain: String { L("album.queue.pickAgain") }
            static var remove: String { L("album.queue.remove") }
            static var retry: String { L("album.queue.retry") }
            enum status {
                static subscript(_ key: String) -> String { L("album.queue.status.\(key)") }
                static var done: String { L("album.queue.status.done") }
                static var finishing: String { L("album.queue.status.finishing") }
                static var needsFile: String { L("album.queue.status.needsFile") }
                static var preparing: String { L("album.queue.status.preparing") }
                static var queued: String { L("album.queue.status.queued") }
                static var registering: String { L("album.queue.status.registering") }
                static var skipped: String { L("album.queue.status.skipped") }
                static var skippedDeleted: String { L("album.queue.status.skippedDeleted") }
                static func uploading(_ a1: some CustomStringConvertible) -> String { L("album.queue.status.uploading", a1) }
            }
            static func summary(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.queue.summary", a1, a2) }
            enum wait {
                static subscript(_ key: String) -> String { L("album.queue.wait.\(key)") }
                static func busy(_ a1: some CustomStringConvertible) -> String { L("album.queue.wait.busy", a1) }
                static func network(_ a1: some CustomStringConvertible) -> String { L("album.queue.wait.network", a1) }
                static var offline: String { L("album.queue.wait.offline") }
                static var reservation: String { L("album.queue.wait.reservation") }
            }
        }
        enum select {
            static subscript(_ key: String) -> String { L("album.select.\(key)") }
            static var all: String { L("album.select.all") }
            static var delete: String { L("album.select.delete") }
            static func deleted(_ a1: some CustomStringConvertible) -> String { L("album.select.deleted", a1) }
            static var done: String { L("album.select.done") }
            static var download: String { L("album.select.download") }
            static var move: String { L("album.select.move") }
            static func moved(_ a1: some CustomStringConvertible) -> String { L("album.select.moved", a1) }
            static var none: String { L("album.select.none") }
            static var notMine: String { L("album.select.notMine") }
            static func restored(_ a1: some CustomStringConvertible) -> String { L("album.select.restored", a1) }
            static var start: String { L("album.select.start") }
            static var tooMany: String { L("album.select.tooMany") }
        }
        enum tile {
            static subscript(_ key: String) -> String { L("album.tile.\(key)") }
            static func kind(_ a1: some CustomStringConvertible) -> String { L("album.tile.kind", a1) }
            static var none: String { L("album.tile.none") }
            static func `open`(_ a1: some CustomStringConvertible) -> String { L("album.tile.open", a1) }
            static var pending: String { L("album.tile.pending") }
            static func select(_ a1: some CustomStringConvertible) -> String { L("album.tile.select", a1) }
        }
        static var title: String { L("album.title") }
        enum upload {
            static subscript(_ key: String) -> String { L("album.upload.\(key)") }
            static var archived: String { L("album.upload.archived") }
            static var auto: String { L("album.upload.auto") }
            static var camera: String { L("album.upload.camera") }
            static var change: String { L("album.upload.change") }
            static func destDay(_ a1: some CustomStringConvertible) -> String { L("album.upload.destDay", a1) }
            static func destPlace(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.upload.destPlace", a1, a2) }
            static var fromLibrary: String { L("album.upload.fromLibrary") }
            static var heading: String { L("album.upload.heading") }
            static var original: String { L("album.upload.original") }
            static var to: String { L("album.upload.to") }
        }
        static func usage(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.usage", a1, a2) }
        enum view {
            static subscript(_ key: String) -> String { L("album.view.\(key)") }
            static var byDay: String { L("album.view.byDay") }
            static var byPlace: String { L("album.view.byPlace") }
            static var label: String { L("album.view.label") }
        }
        enum viewer {
            static subscript(_ key: String) -> String { L("album.viewer.\(key)") }
            static func by(_ a1: some CustomStringConvertible) -> String { L("album.viewer.by", a1) }
            static var close: String { L("album.viewer.close") }
            static var delete: String { L("album.viewer.delete") }
            static var download: String { L("album.viewer.download") }
            static func label(_ a1: some CustomStringConvertible) -> String { L("album.viewer.label", a1) }
            static var left: String { L("album.viewer.left") }
            static var move: String { L("album.viewer.move") }
            static var next: String { L("album.viewer.next") }
            static var noPreview: String { L("album.viewer.noPreview") }
            static var noTime: String { L("album.viewer.noTime") }
            static func original(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.viewer.original", a1, a2) }
            static var pendingPreview: String { L("album.viewer.pendingPreview") }
            static func position(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("album.viewer.position", a1, a2) }
            static var prev: String { L("album.viewer.prev") }
            static var save: String { L("album.viewer.save") }
            static func saving(_ a1: some CustomStringConvertible) -> String { L("album.viewer.saving", a1) }
            static var share: String { L("album.viewer.share") }
            static var shareHint: String { L("album.viewer.shareHint") }
            static func taken(_ a1: some CustomStringConvertible) -> String { L("album.viewer.taken", a1) }
            static var unsorted: String { L("album.viewer.unsorted") }
            static func uploaded(_ a1: some CustomStringConvertible) -> String { L("album.viewer.uploaded", a1) }
            static var `where`: String { L("album.viewer.where") }
        }
    }
    enum attachments {
        static subscript(_ key: String) -> String { L("attachments.\(key)") }
        static var add: String { L("attachments.add") }
        static func addedAt(_ a1: some CustomStringConvertible) -> String { L("attachments.addedAt", a1) }
        enum check {
            static subscript(_ key: String) -> String { L("attachments.check.\(key)") }
            static func empty(_ a1: some CustomStringConvertible) -> String { L("attachments.check.empty", a1) }
            static func size(_ a1: some CustomStringConvertible) -> String { L("attachments.check.size", a1) }
            static func type(_ a1: some CustomStringConvertible) -> String { L("attachments.check.type", a1) }
        }
        static var chooseFile: String { L("attachments.chooseFile") }
        static var heading: String { L("attachments.heading") }
        static var headingReceipt: String { L("attachments.headingReceipt") }
        static var loadFailed: String { L("attachments.loadFailed") }
        static var none: String { L("attachments.none") }
        static func `open`(_ a1: some CustomStringConvertible) -> String { L("attachments.open", a1) }
        static func openPdf(_ a1: some CustomStringConvertible) -> String { L("attachments.openPdf", a1) }
        static var pdf: String { L("attachments.pdf") }
        static var privateHint: String { L("attachments.privateHint") }
        static var remove: String { L("attachments.remove") }
        static func removeNamed(_ a1: some CustomStringConvertible) -> String { L("attachments.removeNamed", a1) }
        static var sharedHint: String { L("attachments.sharedHint") }
        static var takePhoto: String { L("attachments.takePhoto") }
        static var thumbFailed: String { L("attachments.thumbFailed") }
        enum toast {
            static subscript(_ key: String) -> String { L("attachments.toast.\(key)") }
            static var filed: String { L("attachments.toast.filed") }
            static var removed: String { L("attachments.toast.removed") }
            static var uploaded: String { L("attachments.toast.uploaded") }
        }
        enum upload {
            static subscript(_ key: String) -> String { L("attachments.upload.\(key)") }
            static var dismiss: String { L("attachments.upload.dismiss") }
            static func dismissNamed(_ a1: some CustomStringConvertible) -> String { L("attachments.upload.dismissNamed", a1) }
            static var failed: String { L("attachments.upload.failed") }
            static var heading: String { L("attachments.upload.heading") }
            static var invalidFile: String { L("attachments.upload.invalidFile") }
            static func progress(_ a1: some CustomStringConvertible) -> String { L("attachments.upload.progress", a1) }
            static var retry: String { L("attachments.upload.retry") }
            enum rule {
                static subscript(_ key: String) -> String { L("attachments.upload.rule.\(key)") }
                static var attachment_limit: String { L("attachments.upload.rule.attachment_limit") }
            }
            static var waiting: String { L("attachments.upload.waiting") }
        }
        enum viewer {
            static subscript(_ key: String) -> String { L("attachments.viewer.\(key)") }
            static var openFailed: String { L("attachments.viewer.openFailed") }
            static var reset: String { L("attachments.viewer.reset") }
            static var title: String { L("attachments.viewer.title") }
            static var zoomIn: String { L("attachments.viewer.zoomIn") }
            static func zoomLevel(_ a1: some CustomStringConvertible) -> String { L("attachments.viewer.zoomLevel", a1) }
            static var zoomOut: String { L("attachments.viewer.zoomOut") }
        }
    }
    enum attention {
        static subscript(_ key: String) -> String { L("attention.\(key)") }
        static func booking_due(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.booking_due", a1, a2) }
        static func booking_overdue(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.booking_overdue", a1, a2) }
        static func decision_due(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.decision_due", a1, a2) }
        static func deletion_needed(_ a1: some CustomStringConvertible) -> String { L("attention.deletion_needed", a1) }
        static func expense_changed(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.expense_changed", a1, a2) }
        static func final_set(_ a1: some CustomStringConvertible) -> String { L("attention.final_set", a1) }
        static func free_cancel_due(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.free_cancel_due", a1, a2) }
        static var held_change_set: String { L("attention.held_change_set") }
        static func reassigned(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.reassigned", a1, a2) }
        static func removal_needed(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.removal_needed", a1, a2) }
        static func restored(_ a1: some CustomStringConvertible) -> String { L("attention.restored", a1) }
        static func sale_opens(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.sale_opens", a1, a2) }
        static var someone: String { L("attention.someone") }
        static var someoneElse: String { L("attention.someoneElse") }
        static func transfer_received(_ a1: some CustomStringConvertible) -> String { L("attention.transfer_received", a1) }
        static func transfer_to_confirm(_ a1: some CustomStringConvertible) -> String { L("attention.transfer_to_confirm", a1) }
        static func transfer_to_confirm_for(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("attention.transfer_to_confirm_for", a1, a2) }
        static func unclaimed(_ a1: some CustomStringConvertible) -> String { L("attention.unclaimed", a1) }
        static var untitled: String { L("attention.untitled") }
    }
    enum book {
        static subscript(_ key: String) -> String { L("book.\(key)") }
        enum export {
            static subscript(_ key: String) -> String { L("book.export.\(key)") }
            static var archive: String { L("book.export.archive") }
            static var archiveHint: String { L("book.export.archiveHint") }
            static func done(_ a1: some CustomStringConvertible) -> String { L("book.export.done", a1) }
            static var intro: String { L("book.export.intro") }
            static var markdown: String { L("book.export.markdown") }
            static var markdownHint: String { L("book.export.markdownHint") }
            static var title: String { L("book.export.title") }
            static var working: String { L("book.export.working") }
        }
        enum journal {
            static subscript(_ key: String) -> String { L("book.journal.\(key)") }
            static var back: String { L("book.journal.back") }
            static var conflictBy: String { L("book.journal.conflictBy") }
            static var intro: String { L("book.journal.intro") }
            static var mine: String { L("book.journal.mine") }
            static var mineHint: String { L("book.journal.mineHint") }
            static var mineLabel: String { L("book.journal.mineLabel") }
            static var next: String { L("book.journal.next") }
            static var nobody: String { L("book.journal.nobody") }
            static var notMember: String { L("book.journal.notMember") }
            static var nothingYet: String { L("book.journal.nothingYet") }
            static var others: String { L("book.journal.others") }
            static var prev: String { L("book.journal.prev") }
            static var save: String { L("book.journal.save") }
            static func savedAt(_ a1: some CustomStringConvertible) -> String { L("book.journal.savedAt", a1) }
            static var saving: String { L("book.journal.saving") }
            static func title(_ a1: some CustomStringConvertible) -> String { L("book.journal.title", a1) }
            static var toastRemoved: String { L("book.journal.toastRemoved") }
            static var toastSaved: String { L("book.journal.toastSaved") }
            static var tooLong: String { L("book.journal.tooLong") }
            static var unsaved: String { L("book.journal.unsaved") }
        }
        enum pages {
            static subscript(_ key: String) -> String { L("book.pages.\(key)") }
            static var add: String { L("book.pages.add") }
            static var back: String { L("book.pages.back") }
            static var down: String { L("book.pages.down") }
            static func edit(_ a1: some CustomStringConvertible) -> String { L("book.pages.edit", a1) }
            static var editShort: String { L("book.pages.editShort") }
            enum editor {
                static subscript(_ key: String) -> String { L("book.pages.editor.\(key)") }
                static var add: String { L("book.pages.editor.add") }
                static var body: String { L("book.pages.editor.body") }
                static var bodyHint: String { L("book.pages.editor.bodyHint") }
                static var bodyTooLong: String { L("book.pages.editor.bodyTooLong") }
                static var editTitle: String { L("book.pages.editor.editTitle") }
                static var newTitle: String { L("book.pages.editor.newTitle") }
                static var pinned: String { L("book.pages.editor.pinned") }
                static var preview: String { L("book.pages.editor.preview") }
                static var previewEmpty: String { L("book.pages.editor.previewEmpty") }
                static var save: String { L("book.pages.editor.save") }
                static var title: String { L("book.pages.editor.title") }
                static var titleRequired: String { L("book.pages.editor.titleRequired") }
                static var titleTooLong: String { L("book.pages.editor.titleTooLong") }
            }
            static var empty: String { L("book.pages.empty") }
            static var intro: String { L("book.pages.intro") }
            static func lastBy(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("book.pages.lastBy", a1, a2) }
            static var listLabel: String { L("book.pages.listLabel") }
            static func moveDown(_ a1: some CustomStringConvertible) -> String { L("book.pages.moveDown", a1) }
            static func moveUp(_ a1: some CustomStringConvertible) -> String { L("book.pages.moveUp", a1) }
            static var notPinned: String { L("book.pages.notPinned") }
            static var original: String { L("book.pages.original") }
            static func pinnedTo(_ a1: some CustomStringConvertible) -> String { L("book.pages.pinnedTo", a1) }
            static func remove(_ a1: some CustomStringConvertible) -> String { L("book.pages.remove", a1) }
            static var removeShort: String { L("book.pages.removeShort") }
            static func theirs(_ a1: some CustomStringConvertible) -> String { L("book.pages.theirs", a1) }
            static var title: String { L("book.pages.title") }
            enum toast {
                static subscript(_ key: String) -> String { L("book.pages.toast.\(key)") }
                static var create: String { L("book.pages.toast.create") }
                static var delete: String { L("book.pages.toast.delete") }
                static var edit: String { L("book.pages.toast.edit") }
                static var move: String { L("book.pages.toast.move") }
            }
            static var up: String { L("book.pages.up") }
        }
        enum _public {
            static subscript(_ key: String) -> String { L("book.public.\(key)") }
            static func final(_ a1: some CustomStringConvertible) -> String { L("book.public.final", a1) }
            static var footer: String { L("book.public.footer") }
            static var notFound: String { L("book.public.notFound") }
            static var notFoundBody: String { L("book.public.notFoundBody") }
            static func pageTitle(_ a1: some CustomStringConvertible) -> String { L("book.public.pageTitle", a1) }
            static var rateLimited: String { L("book.public.rateLimited") }
        }
        enum reader {
            static subscript(_ key: String) -> String { L("book.reader.\(key)") }
            static var actionsLabel: String { L("book.reader.actionsLabel") }
            static func dates(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("book.reader.dates", a1, a2, a3) }
            static var dayEmpty: String { L("book.reader.dayEmpty") }
            static func dayMeta(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("book.reader.dayMeta", a1, a2) }
            static func dayNumber(_ a1: some CustomStringConvertible) -> String { L("book.reader.dayNumber", a1) }
            static var dayPages: String { L("book.reader.dayPages") }
            static var edit: String { L("book.reader.edit") }
            static func editItinerary(_ a1: some CustomStringConvertible) -> String { L("book.reader.editItinerary", a1) }
            static var editJournal: String { L("book.reader.editJournal") }
            static var editPages: String { L("book.reader.editPages") }
            static var empty: String { L("book.reader.empty") }
            static var emptyAdd: String { L("book.reader.emptyAdd") }
            static var exportLabel: String { L("book.reader.exportLabel") }
            static var eyebrow: String { L("book.reader.eyebrow") }
            static var fromStay: String { L("book.reader.fromStay") }
            static var highlight: String { L("book.reader.highlight") }
            static func journalOf(_ a1: some CustomStringConvertible) -> String { L("book.reader.journalOf", a1) }
            static var journals: String { L("book.reader.journals") }
            static func leg(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("book.reader.leg", a1, a2) }
            static var managePages: String { L("book.reader.managePages") }
            static var mapLink: String { L("book.reader.mapLink") }
            static var noJournal: String { L("book.reader.noJournal") }
            static var overview: String { L("book.reader.overview") }
            static func overviewNights(_ a1: some CustomStringConvertible) -> String { L("book.reader.overviewNights", a1) }
            static func overviewPeople(_ a1: some CustomStringConvertible) -> String { L("book.reader.overviewPeople", a1) }
            static var pages: String { L("book.reader.pages") }
            static var pagesEmpty: String { L("book.reader.pagesEmpty") }
            static var print: String { L("book.reader.print") }
            static var share: String { L("book.reader.share") }
            static var spending: String { L("book.reader.spending") }
            static var spendingPerPerson: String { L("book.reader.spendingPerPerson") }
            static var spendingTotal: String { L("book.reader.spendingTotal") }
            static var stayHidden: String { L("book.reader.stayHidden") }
            static func stayNights(_ a1: some CustomStringConvertible) -> String { L("book.reader.stayNights", a1) }
            static var stayNone: String { L("book.reader.stayNone") }
            static var stayWithheld: String { L("book.reader.stayWithheld") }
            static var staysHeading: String { L("book.reader.staysHeading") }
            static var tableScroll: String { L("book.reader.tableScroll") }
            static var taxConfirmed: String { L("book.reader.taxConfirmed") }
            static var taxPending: String { L("book.reader.taxPending") }
            static var taxRefunded: String { L("book.reader.taxRefunded") }
            static var taxRefunds: String { L("book.reader.taxRefunds") }
            static func ticket(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible) -> String { L("book.reader.ticket", a1, a2, a3, a4) }
            static func ticketTimes(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("book.reader.ticketTimes", a1, a2) }
            static var title: String { L("book.reader.title") }
            static var toStay: String { L("book.reader.toStay") }
            static var toc: String { L("book.reader.toc") }
            static var undecided: String { L("book.reader.undecided") }
            static var untitledMember: String { L("book.reader.untitledMember") }
            static var versionCompare: String { L("book.reader.versionCompare") }
            static func versionFinal(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("book.reader.versionFinal", a1, a2) }
            static var versionLive: String { L("book.reader.versionLive") }
            static var writeJournal: String { L("book.reader.writeJournal") }
        }
        enum share {
            static subscript(_ key: String) -> String { L("book.share.\(key)") }
            static var always: String { L("book.share.always") }
            static var alwaysList: String { L("book.share.alwaysList") }
            static var archived: String { L("book.share.archived") }
            static var back: String { L("book.share.back") }
            static var enabled: String { L("book.share.enabled") }
            static var enabledHint: String { L("book.share.enabledHint") }
            static var expires: String { L("book.share.expires") }
            static var expiresClear: String { L("book.share.expiresClear") }
            static var expiresHint: String { L("book.share.expiresHint") }
            static func expiresOn(_ a1: some CustomStringConvertible) -> String { L("book.share.expiresOn", a1) }
            enum include {
                static subscript(_ key: String) -> String { L("book.share.include.\(key)") }
                static var ledger: String { L("book.share.include.ledger") }
                static var stay_names: String { L("book.share.include.stay_names") }
                static var tax_refunds: String { L("book.share.include.tax_refunds") }
            }
            enum includeHint {
                static subscript(_ key: String) -> String { L("book.share.includeHint.\(key)") }
                static var ledger: String { L("book.share.includeHint.ledger") }
                static var stay_names: String { L("book.share.includeHint.stay_names") }
                static var tax_refunds: String { L("book.share.includeHint.tax_refunds") }
            }
            static var intro: String { L("book.share.intro") }
            static var link: String { L("book.share.link") }
            static var mode: String { L("book.share.mode") }
            static var modeFinal: String { L("book.share.modeFinal") }
            static var modeFinalHint: String { L("book.share.modeFinalHint") }
            static var modeFinalNone: String { L("book.share.modeFinalNone") }
            static var modeLive: String { L("book.share.modeLive") }
            static var modeLiveHint: String { L("book.share.modeLiveHint") }
            static var never: String { L("book.share.never") }
            enum neverList {
                static subscript(_ key: String) -> String { L("book.share.neverList.\(key)") }
            }
            static var off: String { L("book.share.off") }
            static var `open`: String { L("book.share.open") }
            static var optional: String { L("book.share.optional") }
            static var rotate: String { L("book.share.rotate") }
            static var rotateHint: String { L("book.share.rotateHint") }
            static var rotated: String { L("book.share.rotated") }
            static var saved: String { L("book.share.saved") }
            static var title: String { L("book.share.title") }
            static var turnedOff: String { L("book.share.turnedOff") }
            static var turnedOn: String { L("book.share.turnedOn") }
        }
    }
    enum bookings {
        static subscript(_ key: String) -> String { L("bookings.\(key)") }
        enum actions {
            static subscript(_ key: String) -> String { L("bookings.actions.\(key)") }
            static var claim: String { L("bookings.actions.claim") }
            static var delete: String { L("bookings.actions.delete") }
            static var drop: String { L("bookings.actions.drop") }
            static var markBooked: String { L("bookings.actions.markBooked") }
            static func more(_ a1: some CustomStringConvertible) -> String { L("bookings.actions.more", a1) }
            static var moreShort: String { L("bookings.actions.moreShort") }
            static var reopen: String { L("bookings.actions.reopen") }
            static var unclaim: String { L("bookings.actions.unclaim") }
        }
        static var add: String { L("bookings.add") }
        enum anyway {
            static subscript(_ key: String) -> String { L("bookings.anyway.\(key)") }
            static var claim: String { L("bookings.anyway.claim") }
            static var delete: String { L("bookings.anyway.delete") }
            static var drop: String { L("bookings.anyway.drop") }
            static var edit: String { L("bookings.anyway.edit") }
            static var reopen: String { L("bookings.anyway.reopen") }
            static var unclaim: String { L("bookings.anyway.unclaim") }
        }
        static func bookedBy(_ a1: some CustomStringConvertible) -> String { L("bookings.bookedBy", a1) }
        static func by(_ a1: some CustomStringConvertible) -> String { L("bookings.by", a1) }
        static func confirmation(_ a1: some CustomStringConvertible) -> String { L("bookings.confirmation", a1) }
        static func due(_ a1: some CustomStringConvertible) -> String { L("bookings.due", a1) }
        static var emptyBody: String { L("bookings.emptyBody") }
        enum form {
            static subscript(_ key: String) -> String { L("bookings.form.\(key)") }
            static var add: String { L("bookings.form.add") }
            static var addTitle: String { L("bookings.form.addTitle") }
            static func amountInvalid(_ a1: some CustomStringConvertible) -> String { L("bookings.form.amountInvalid", a1) }
            static var assignee: String { L("bookings.form.assignee") }
            static var confirmationNo: String { L("bookings.form.confirmationNo") }
            static var confirmationTooLong: String { L("bookings.form.confirmationTooLong") }
            static var currency: String { L("bookings.form.currency") }
            static var due: String { L("bookings.form.due") }
            static var editTitle: String { L("bookings.form.editTitle") }
            static var freeCancel: String { L("bookings.form.freeCancel") }
            static var markHint: String { L("bookings.form.markHint") }
            static var markSubmit: String { L("bookings.form.markSubmit") }
            static func markTitle(_ a1: some CustomStringConvertible) -> String { L("bookings.form.markTitle", a1) }
            static var noChange: String { L("bookings.form.noChange") }
            static var nobody: String { L("bookings.form.nobody") }
            static var note: String { L("bookings.form.note") }
            static var noteTooLong: String { L("bookings.form.noteTooLong") }
            static var otherActions: String { L("bookings.form.otherActions") }
            static var paid: String { L("bookings.form.paid") }
            static var save: String { L("bookings.form.save") }
            static var title: String { L("bookings.form.title") }
            static var titleRequired: String { L("bookings.form.titleRequired") }
            static var titleTooLong: String { L("bookings.form.titleTooLong") }
            static func youSuffix(_ a1: some CustomStringConvertible) -> String { L("bookings.form.youSuffix", a1) }
        }
        static func freeCancel(_ a1: some CustomStringConvertible) -> String { L("bookings.freeCancel", a1) }
        static func groupCount(_ a1: some CustomStringConvertible) -> String { L("bookings.groupCount", a1) }
        enum groups {
            static subscript(_ key: String) -> String { L("bookings.groups.\(key)") }
            static var closed: String { L("bookings.groups.closed") }
            static var others: String { L("bookings.groups.others") }
            static var yours: String { L("bookings.groups.yours") }
        }
        static var mine: String { L("bookings.mine") }
        static func paid(_ a1: some CustomStringConvertible) -> String { L("bookings.paid", a1) }
        static var someone: String { L("bookings.someone") }
        enum status {
            static subscript(_ key: String) -> String { L("bookings.status.\(key)") }
            static var booked: String { L("bookings.status.booked") }
            static var dropped: String { L("bookings.status.dropped") }
            static var todo: String { L("bookings.status.todo") }
        }
        static var title: String { L("bookings.title") }
        enum toast {
            static subscript(_ key: String) -> String { L("bookings.toast.\(key)") }
            static var claim: String { L("bookings.toast.claim") }
            static var create: String { L("bookings.toast.create") }
            static var delete: String { L("bookings.toast.delete") }
            static var drop: String { L("bookings.toast.drop") }
            static var edit: String { L("bookings.toast.edit") }
            static var reopen: String { L("bookings.toast.reopen") }
            static var unclaim: String { L("bookings.toast.unclaim") }
            static func waitingLost(_ a1: some CustomStringConvertible) -> String { L("bookings.toast.waitingLost", a1) }
        }
        static var unclaimed: String { L("bookings.unclaimed") }
        enum urgency {
            static subscript(_ key: String) -> String { L("bookings.urgency.\(key)") }
            static func past(_ a1: some CustomStringConvertible) -> String { L("bookings.urgency.past", a1) }
            static func soon(_ a1: some CustomStringConvertible) -> String { L("bookings.urgency.soon", a1) }
            static var today: String { L("bookings.urgency.today") }
            static var tomorrow: String { L("bookings.urgency.tomorrow") }
        }
        enum voucher {
            static subscript(_ key: String) -> String { L("bookings.voucher.\(key)") }
            static var add: String { L("bookings.voucher.add") }
            static func count(_ a1: some CustomStringConvertible) -> String { L("bookings.voucher.count", a1) }
            static func label(_ a1: some CustomStringConvertible) -> String { L("bookings.voucher.label", a1) }
            static func title(_ a1: some CustomStringConvertible) -> String { L("bookings.voucher.title", a1) }
        }
    }
    enum candidates {
        static subscript(_ key: String) -> String { L("candidates.\(key)") }
        static var address: String { L("candidates.address") }
        static func by(_ a1: some CustomStringConvertible) -> String { L("candidates.by", a1) }
        static var change: String { L("candidates.change") }
        static var chosen: String { L("candidates.chosen") }
        static func chosenHeading(_ a1: some CustomStringConvertible) -> String { L("candidates.chosenHeading", a1) }
        static var compareHint: String { L("candidates.compareHint") }
        static func conflict(_ a1: some CustomStringConvertible) -> String { L("candidates.conflict", a1) }
        static func deadline(_ a1: some CustomStringConvertible) -> String { L("candidates.deadline", a1) }
        static func deadlinePassed(_ a1: some CustomStringConvertible) -> String { L("candidates.deadlinePassed", a1) }
        static func done(_ a1: some CustomStringConvertible) -> String { L("candidates.done", a1) }
        static var estimate: String { L("candidates.estimate") }
        static func heading(_ a1: some CustomStringConvertible) -> String { L("candidates.heading", a1) }
        static var hideOthers: String { L("candidates.hideOthers") }
        static var links: String { L("candidates.links") }
        static var listLabel: String { L("candidates.listLabel") }
        static func named(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("candidates.named", a1, a2) }
        static var noAddress: String { L("candidates.noAddress") }
        static var noEstimate: String { L("candidates.noEstimate") }
        static var note: String { L("candidates.note") }
        static func option(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("candidates.option", a1, a2, a3) }
        static func overdue(_ a1: some CustomStringConvertible) -> String { L("candidates.overdue", a1) }
        static var perPerson: String { L("candidates.perPerson") }
        static func photoAlt(_ a1: some CustomStringConvertible) -> String { L("candidates.photoAlt", a1) }
        static var sep: String { L("candidates.sep") }
        static func showOthers(_ a1: some CustomStringConvertible) -> String { L("candidates.showOthers", a1) }
        static var someone: String { L("candidates.someone") }
        static func tag(_ a1: some CustomStringConvertible) -> String { L("candidates.tag", a1) }
        static var withdraw: String { L("candidates.withdraw") }
        static var withdrawHint: String { L("candidates.withdrawHint") }
        static var withdrawn: String { L("candidates.withdrawn") }
    }
    enum common {
        static subscript(_ key: String) -> String { L("common.\(key)") }
        static var addOne: String { L("common.addOne") }
        static var appName: String { L("common.appName") }
        static var archivedBanner: String { L("common.archivedBanner") }
        static var askAi: String { L("common.askAi") }
        static var back: String { L("common.back") }
        static var cancel: String { L("common.cancel") }
        static var close: String { L("common.close") }
        static var copied: String { L("common.copied") }
        static var copy: String { L("common.copy") }
        static var loading: String { L("common.loading") }
        static func members(_ a1: some CustomStringConvertible) -> String { L("common.members", a1) }
        enum photoCredit {
            static subscript(_ key: String) -> String { L("common.photoCredit.\(key)") }
            static var ai: String { L("common.photoCredit.ai") }
            static var separator: String { L("common.photoCredit.separator") }
            static var source: String { L("common.photoCredit.source") }
        }
        static var retry: String { L("common.retry") }
        enum revert {
            static subscript(_ key: String) -> String { L("common.revert.\(key)") }
            static var done: String { L("common.revert.done") }
            static var none: String { L("common.revert.none") }
            static var noneSettled: String { L("common.revert.noneSettled") }
            static var `some`: String { L("common.revert.some") }
            static var someSettled: String { L("common.revert.someSettled") }
        }
        static var save: String { L("common.save") }
        static var saved: String { L("common.saved") }
        static var undo: String { L("common.undo") }
        static var viaAi: String { L("common.viaAi") }
        static var you: String { L("common.you") }
    }
    enum completeness {
        static subscript(_ key: String) -> String { L("completeness.\(key)") }
        static var aiHint: String { L("completeness.aiHint") }
        static func candidateOf(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("completeness.candidateOf", a1, a2) }
        enum codes {
            static subscript(_ key: String) -> String { L("completeness.codes.\(key)") }
            static var empty_day: String { L("completeness.codes.empty_day") }
            static func missing_address(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_address", a1) }
            static func missing_booking(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_booking", a1) }
            static func missing_candidate_address(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_candidate_address", a1) }
            static func missing_candidate_estimate(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_candidate_estimate", a1) }
            static func missing_candidate_link(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_candidate_link", a1) }
            static func missing_candidate_photo(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_candidate_photo", a1) }
            static var missing_day_city: String { L("completeness.codes.missing_day_city") }
            static var missing_day_photo: String { L("completeness.codes.missing_day_photo") }
            static var missing_day_title: String { L("completeness.codes.missing_day_title") }
            static func missing_item_photo(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_item_photo", a1) }
            static func missing_time(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.missing_time", a1) }
            static func time_order_conflict(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("completeness.codes.time_order_conflict", a1, a2) }
            static func title_has_city(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.title_has_city", a1) }
            static func title_has_status(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.title_has_status", a1) }
            static func too_few_candidates(_ a1: some CustomStringConvertible) -> String { L("completeness.codes.too_few_candidates", a1) }
        }
        static var connectAi: String { L("completeness.connectAi") }
        static var hide: String { L("completeness.hide") }
        static var listLabel: String { L("completeness.listLabel") }
        static func missingLeg(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("completeness.missingLeg", a1, a2) }
        static func quote(_ a1: some CustomStringConvertible) -> String { L("completeness.quote", a1) }
        static var show: String { L("completeness.show") }
        static var someItem: String { L("completeness.someItem") }
        static var stay: String { L("completeness.stay") }
        static func summary(_ a1: some CustomStringConvertible) -> String { L("completeness.summary", a1) }
        static func undecided(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("completeness.undecided", a1, a2) }
        static var unknown: String { L("completeness.unknown") }
    }
    enum errorCopy {
        static subscript(_ key: String) -> String { L("errorCopy.\(key)") }
        static func conflictBy(_ a1: some CustomStringConvertible) -> String { L("errorCopy.conflictBy", a1) }
        static var conflictLate: String { L("errorCopy.conflictLate") }
        static var conflictTheirs: String { L("errorCopy.conflictTheirs") }
        static var conflictTitle: String { L("errorCopy.conflictTitle") }
        static var loadFailed: String { L("errorCopy.loadFailed") }
        static var useMine: String { L("errorCopy.useMine") }
        static var useTheirs: String { L("errorCopy.useTheirs") }
    }
    enum errorMessages {
        static subscript(_ key: String) -> String { L("errorMessages.\(key)") }
        static var album_busy: String { L("errorMessages.album_busy") }
        static var album_full: String { L("errorMessages.album_full") }
        static var book_archived: String { L("errorMessages.book_archived") }
        static var checksum_mismatch: String { L("errorMessages.checksum_mismatch") }
        static var download_in_progress: String { L("errorMessages.download_in_progress") }
        static var download_limit: String { L("errorMessages.download_limit") }
        static var forbidden: String { L("errorMessages.forbidden") }
        static var human_only: String { L("errorMessages.human_only") }
        static var `internal`: String { L("errorMessages.internal") }
        static var invalid_request: String { L("errorMessages.invalid_request") }
        static var method_not_allowed: String { L("errorMessages.method_not_allowed") }
        static var needs_second_approval: String { L("errorMessages.needs_second_approval") }
        static var network: String { L("errorMessages.network") }
        static var not_found: String { L("errorMessages.not_found") }
        static var payload_too_large: String { L("errorMessages.payload_too_large") }
        static var preview_not_ready: String { L("errorMessages.preview_not_ready") }
        static var rate_limited: String { L("errorMessages.rate_limited") }
        static var rule_violation: String { L("errorMessages.rule_violation") }
        static var transfer_already_sent: String { L("errorMessages.transfer_already_sent") }
        static var unauthenticated: String { L("errorMessages.unauthenticated") }
        static var unavailable: String { L("errorMessages.unavailable") }
        static var unknown: String { L("errorMessages.unknown") }
        static var unsupported_album_file: String { L("errorMessages.unsupported_album_file") }
        static var upload_in_progress: String { L("errorMessages.upload_in_progress") }
        static var upload_reservation_limit: String { L("errorMessages.upload_reservation_limit") }
        static var version_conflict: String { L("errorMessages.version_conflict") }
        static var video_not_supported: String { L("errorMessages.video_not_supported") }
    }
    enum history {
        static subscript(_ key: String) -> String { L("history.\(key)") }
        enum baseline {
            static subscript(_ key: String) -> String { L("history.baseline.\(key)") }
            static func finalOn(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.baseline.finalOn", a1, a2) }
            static var heading: String { L("history.baseline.heading") }
            static var noFinal: String { L("history.baseline.noFinal") }
            static var noFinalBody: String { L("history.baseline.noFinalBody") }
            static var same: String { L("history.baseline.same") }
            static var view: String { L("history.baseline.view") }
            static var viewAi: String { L("history.baseline.viewAi") }
        }
        enum compare {
            static subscript(_ key: String) -> String { L("history.compare.\(key)") }
            static var aiOnly: String { L("history.compare.aiOnly") }
            static var aiOnlyHint: String { L("history.compare.aiOnlyHint") }
            static var allDays: String { L("history.compare.allDays") }
            enum balance {
                static subscript(_ key: String) -> String { L("history.compare.balance.\(key)") }
                static var heading: String { L("history.compare.balance.heading") }
                static func less(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.balance.less", a1, a2) }
                static func more(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.balance.more", a1, a2) }
            }
            enum breakdown {
                static subscript(_ key: String) -> String { L("history.compare.breakdown.\(key)") }
                static func attachments(_ a1: some CustomStringConvertible) -> String { L("history.compare.breakdown.attachments", a1) }
                static func bookings(_ a1: some CustomStringConvertible) -> String { L("history.compare.breakdown.bookings", a1) }
                static func count(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.breakdown.count", a1, a2) }
                static var itinerary: String { L("history.compare.breakdown.itinerary") }
                enum kinds {
                    static subscript(_ key: String) -> String { L("history.compare.breakdown.kinds.\(key)") }
                    static var add: String { L("history.compare.breakdown.kinds.add") }
                    static var modify: String { L("history.compare.breakdown.kinds.modify") }
                    static var move: String { L("history.compare.breakdown.kinds.move") }
                    static var remove: String { L("history.compare.breakdown.kinds.remove") }
                }
                static func ledger(_ a1: some CustomStringConvertible) -> String { L("history.compare.breakdown.ledger", a1) }
                static func pages(_ a1: some CustomStringConvertible) -> String { L("history.compare.breakdown.pages", a1) }
                static var separator: String { L("history.compare.breakdown.separator") }
            }
            static func byAt(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.byAt", a1, a2) }
            static var dayEmpty: String { L("history.compare.dayEmpty") }
            static var from: String { L("history.compare.from") }
            enum groups {
                static subscript(_ key: String) -> String { L("history.compare.groups.\(key)") }
                static var body: String { L("history.compare.groups.body") }
                static func count(_ a1: some CustomStringConvertible) -> String { L("history.compare.groups.count", a1) }
                static var heading: String { L("history.compare.groups.heading") }
                static func label(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.groups.label", a1, a2) }
                static var restore: String { L("history.compare.groups.restore") }
                static func summary(_ a1: some CustomStringConvertible) -> String { L("history.compare.groups.summary", a1) }
                static func viaAi(_ a1: some CustomStringConvertible) -> String { L("history.compare.groups.viaAi", a1) }
            }
            static var heading: String { L("history.compare.heading") }
            static var loadFailed: String { L("history.compare.loadFailed") }
            static var now: String { L("history.compare.now") }
            static func oneDay(_ a1: some CustomStringConvertible) -> String { L("history.compare.oneDay", a1) }
            static var order: String { L("history.compare.order") }
            static var reordered: String { L("history.compare.reordered") }
            static var restore: String { L("history.compare.restore") }
            static func restoreLabel(_ a1: some CustomStringConvertible) -> String { L("history.compare.restoreLabel", a1) }
            static var restoreOnlyNow: String { L("history.compare.restoreOnlyNow") }
            static var same: String { L("history.compare.same") }
            static var sameAi: String { L("history.compare.sameAi") }
            enum sections {
                static subscript(_ key: String) -> String { L("history.compare.sections.\(key)") }
                static var bookings: String { L("history.compare.sections.bookings") }
                static func day(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.compare.sections.day", a1, a2) }
                static var ledger: String { L("history.compare.sections.ledger") }
                static var pages: String { L("history.compare.sections.pages") }
            }
            static var to: String { L("history.compare.to") }
            static var unattributed: String { L("history.compare.unattributed") }
        }
        static var intro: String { L("history.intro") }
        enum name {
            static subscript(_ key: String) -> String { L("history.name.\(key)") }
            static func auto_ai(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.name.auto_ai", a1, a2) }
            static func auto_daily(_ a1: some CustomStringConvertible) -> String { L("history.name.auto_daily", a1) }
            static func auto_import(_ a1: some CustomStringConvertible) -> String { L("history.name.auto_import", a1) }
            static func auto_restore(_ a1: some CustomStringConvertible) -> String { L("history.name.auto_restore", a1) }
            static func final(_ a1: some CustomStringConvertible) -> String { L("history.name.final", a1) }
            static func finalCopy(_ a1: some CustomStringConvertible) -> String { L("history.name.finalCopy", a1) }
            static var someone: String { L("history.name.someone") }
            static var you: String { L("history.name.you") }
        }
        enum outcome {
            static subscript(_ key: String) -> String { L("history.outcome.\(key)") }
            static func item(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.outcome.item", a1, a2) }
            enum reason {
                static subscript(_ key: String) -> String { L("history.outcome.reason.\(key)") }
                static var conflict: String { L("history.outcome.reason.conflict") }
                static var forbidden: String { L("history.outcome.reason.forbidden") }
                static var referenced: String { L("history.outcome.reason.referenced") }
                static var settled: String { L("history.outcome.reason.settled") }
            }
            static func saved(_ a1: some CustomStringConvertible) -> String { L("history.outcome.saved", a1) }
            static var separator: String { L("history.outcome.separator") }
            static func skipped(_ a1: some CustomStringConvertible) -> String { L("history.outcome.skipped", a1) }
        }
        enum restoreSheet {
            static subscript(_ key: String) -> String { L("history.restoreSheet.\(key)") }
            static var body: String { L("history.restoreSheet.body") }
            static var ledgerHint: String { L("history.restoreSheet.ledgerHint") }
            static var noScope: String { L("history.restoreSheet.noScope") }
            enum scope {
                static subscript(_ key: String) -> String { L("history.restoreSheet.scope.\(key)") }
                static var bookings: String { L("history.restoreSheet.scope.bookings") }
                static var itinerary: String { L("history.restoreSheet.scope.itinerary") }
                static var ledger: String { L("history.restoreSheet.scope.ledger") }
                static var pages: String { L("history.restoreSheet.scope.pages") }
            }
            static var scopes: String { L("history.restoreSheet.scopes") }
            static var submit: String { L("history.restoreSheet.submit") }
            static func title(_ a1: some CustomStringConvertible) -> String { L("history.restoreSheet.title", a1) }
        }
        static var save: String { L("history.save") }
        enum saveSheet {
            static subscript(_ key: String) -> String { L("history.saveSheet.\(key)") }
            static var final: String { L("history.saveSheet.final") }
            static var finalHint: String { L("history.saveSheet.finalHint") }
            static var name: String { L("history.saveSheet.name") }
            static var nameHint: String { L("history.saveSheet.nameHint") }
            static var namePlaceholder: String { L("history.saveSheet.namePlaceholder") }
            static var nameRequired: String { L("history.saveSheet.nameRequired") }
            static var nameTooLong: String { L("history.saveSheet.nameTooLong") }
            static var submit: String { L("history.saveSheet.submit") }
            static var title: String { L("history.saveSheet.title") }
        }
        static var title: String { L("history.title") }
        enum toast {
            static subscript(_ key: String) -> String { L("history.toast.\(key)") }
            static var conflict: String { L("history.toast.conflict") }
            static var finalSet: String { L("history.toast.finalSet") }
            static var nothing: String { L("history.toast.nothing") }
            static func restored(_ a1: some CustomStringConvertible) -> String { L("history.toast.restored", a1) }
            static func saved(_ a1: some CustomStringConvertible) -> String { L("history.toast.saved", a1) }
            static var savedFinal: String { L("history.toast.savedFinal") }
        }
        enum versions {
            static subscript(_ key: String) -> String { L("history.versions.\(key)") }
            static func at(_ a1: some CustomStringConvertible) -> String { L("history.versions.at", a1) }
            static var auto: String { L("history.versions.auto") }
            static func by(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("history.versions.by", a1, a2) }
            static var compare: String { L("history.versions.compare") }
            static var current: String { L("history.versions.current") }
            static func diff(_ a1: some CustomStringConvertible) -> String { L("history.versions.diff", a1) }
            static var empty: String { L("history.versions.empty") }
            static var heading: String { L("history.versions.heading") }
            static var loadFailed: String { L("history.versions.loadFailed") }
            static var pastFinal: String { L("history.versions.pastFinal") }
            static var restore: String { L("history.versions.restore") }
            static var setFinal: String { L("history.versions.setFinal") }
        }
    }
    enum home {
        static subscript(_ key: String) -> String { L("home.\(key)") }
        static var archived: String { L("home.archived") }
        enum connectAi {
            static subscript(_ key: String) -> String { L("home.connectAi.\(key)") }
            static var hint: String { L("home.connectAi.hint") }
            static var title: String { L("home.connectAi.title") }
        }
        static func daysCount(_ a1: some CustomStringConvertible) -> String { L("home.daysCount", a1) }
        enum deleted {
            static subscript(_ key: String) -> String { L("home.deleted.\(key)") }
            static var heading: String { L("home.deleted.heading") }
            static var restore: String { L("home.deleted.restore") }
            static func restoreFor(_ a1: some CustomStringConvertible) -> String { L("home.deleted.restoreFor", a1) }
            static var restored: String { L("home.deleted.restored") }
            static func until(_ a1: some CustomStringConvertible) -> String { L("home.deleted.until", a1) }
        }
        enum devLogin {
            static subscript(_ key: String) -> String { L("home.devLogin.\(key)") }
            static var heading: String { L("home.devLogin.heading") }
            static var name: String { L("home.devLogin.name") }
            static var nameRequired: String { L("home.devLogin.nameRequired") }
            static var nameTooLong: String { L("home.devLogin.nameTooLong") }
            static var submit: String { L("home.devLogin.submit") }
        }
        static var empty: String { L("home.empty") }
        static func greeting(_ a1: some CustomStringConvertible) -> String { L("home.greeting", a1) }
        enum loggedOut {
            static subscript(_ key: String) -> String { L("home.loggedOut.\(key)") }
            static var body: String { L("home.loggedOut.body") }
            static var lead: String { L("home.loggedOut.lead") }
            static var login: String { L("home.loggedOut.login") }
        }
        static var logout: String { L("home.logout") }
        static var newBook: String { L("home.newBook") }
        static var pendingDeletion: String { L("home.pendingDeletion") }
        static var title: String { L("home.title") }
    }
    enum inbox {
        static subscript(_ key: String) -> String { L("inbox.\(key)") }
        static var aiLine: String { L("inbox.aiLine") }
        static var connectAi: String { L("inbox.connectAi") }
        static func count(_ a1: some CustomStringConvertible) -> String { L("inbox.count", a1) }
        static var empty: String { L("inbox.empty") }
        static var eyebrow: String { L("inbox.eyebrow") }
        static var intro: String { L("inbox.intro") }
        static func item(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("inbox.item", a1, a2) }
        static var more: String { L("inbox.more") }
        enum picker {
            static subscript(_ key: String) -> String { L("inbox.picker.\(key)") }
            enum bookingStatus {
                static subscript(_ key: String) -> String { L("inbox.picker.bookingStatus.\(key)") }
                static var booked: String { L("inbox.picker.bookingStatus.booked") }
                static var dropped: String { L("inbox.picker.bookingStatus.dropped") }
                static var todo: String { L("inbox.picker.bookingStatus.todo") }
            }
            static var kind: String { L("inbox.picker.kind") }
            enum kinds {
                static subscript(_ key: String) -> String { L("inbox.picker.kinds.\(key)") }
                static var booking: String { L("inbox.picker.kinds.booking") }
                static var expense: String { L("inbox.picker.kinds.expense") }
                static var item: String { L("inbox.picker.kinds.item") }
            }
            static var loading: String { L("inbox.picker.loading") }
            static func more(_ a1: some CustomStringConvertible) -> String { L("inbox.picker.more", a1) }
            static var noDescription: String { L("inbox.picker.noDescription") }
            static var none: String { L("inbox.picker.none") }
            static var noneYet: String { L("inbox.picker.noneYet") }
            static func pick(_ a1: some CustomStringConvertible) -> String { L("inbox.picker.pick", a1) }
            static var search: String { L("inbox.picker.search") }
            static var searchHint: String { L("inbox.picker.searchHint") }
            static var title: String { L("inbox.picker.title") }
        }
        enum sheet {
            static subscript(_ key: String) -> String { L("inbox.sheet.\(key)") }
            static var delete: String { L("inbox.sheet.delete") }
            static var fileTo: String { L("inbox.sheet.fileTo") }
            static var filedAway: String { L("inbox.sheet.filedAway") }
            static var newExpense: String { L("inbox.sheet.newExpense") }
            static var readOnly: String { L("inbox.sheet.readOnly") }
            static var stillInbox: String { L("inbox.sheet.stillInbox") }
            static func theirs(_ a1: some CustomStringConvertible) -> String { L("inbox.sheet.theirs", a1) }
            static var title: String { L("inbox.sheet.title") }
            static var viewLarge: String { L("inbox.sheet.viewLarge") }
        }
        static var title: String { L("inbox.title") }
        enum toast {
            static subscript(_ key: String) -> String { L("inbox.toast.\(key)") }
            static var fileFailed: String { L("inbox.toast.fileFailed") }
            static var filed: String { L("inbox.toast.filed") }
            static var recorded: String { L("inbox.toast.recorded") }
        }
    }
    enum ios {
        static subscript(_ key: String) -> String { L("ios.\(key)") }
        enum activity {
            static subscript(_ key: String) -> String { L("ios.activity.\(key)") }
            static func phraseCount(_ a1: some CustomStringConvertible) -> String { L("ios.activity.phraseCount", a1) }
            static func phraseDayPlain(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.activity.phraseDayPlain", a1, a2) }
            static func phraseList(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.activity.phraseList", a1, a2) }
            static func phraseListMore(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.activity.phraseListMore", a1, a2) }
        }
        enum album {
            static subscript(_ key: String) -> String { L("ios.album.\(key)") }
            static var deleteBody: String { L("ios.album.deleteBody") }
            static var deleteTitle: String { L("ios.album.deleteTitle") }
            static func deleteTitleMany(_ a1: some CustomStringConvertible) -> String { L("ios.album.deleteTitleMany", a1) }
            static var exported: String { L("ios.album.exported") }
            static var here: String { L("ios.album.here") }
            static func hereCount(_ a1: some CustomStringConvertible) -> String { L("ios.album.hereCount", a1) }
            enum queue {
                static subscript(_ key: String) -> String { L("ios.album.queue.\(key)") }
                static var albumFull: String { L("ios.album.queue.albumFull") }
                static var keepsGoing: String { L("ios.album.queue.keepsGoing") }
                static var livePhoto: String { L("ios.album.queue.livePhoto") }
                static var tooLarge: String { L("ios.album.queue.tooLarge") }
            }
            static var saveDenied: String { L("ios.album.saveDenied") }
            static var saveFailed: String { L("ios.album.saveFailed") }
            static var saved: String { L("ios.album.saved") }
            static func selectCount(_ a1: some CustomStringConvertible) -> String { L("ios.album.selectCount", a1) }
            static var selectNone: String { L("ios.album.selectNone") }
            static var thisDay: String { L("ios.album.thisDay") }
            static func thisDayCount(_ a1: some CustomStringConvertible) -> String { L("ios.album.thisDayCount", a1) }
            static func tileLabel(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible, _ a5: some CustomStringConvertible) -> String { L("ios.album.tileLabel", a1, a2, a3, a4, a5) }
            static var zipping: String { L("ios.album.zipping") }
        }
        enum attachments {
            static subscript(_ key: String) -> String { L("ios.attachments.\(key)") }
            static var fromFiles: String { L("ios.attachments.fromFiles") }
            static func uploadedInboxMany(_ a1: some CustomStringConvertible) -> String { L("ios.attachments.uploadedInboxMany", a1) }
            static var uploadedInboxOne: String { L("ios.attachments.uploadedInboxOne") }
        }
        enum attention {
            static subscript(_ key: String) -> String { L("ios.attention.\(key)") }
            static func bookingDueSoon(_ a1: some CustomStringConvertible) -> String { L("ios.attention.bookingDueSoon", a1) }
            static func decisionDueOpen(_ a1: some CustomStringConvertible) -> String { L("ios.attention.decisionDueOpen", a1) }
            static func freeCancelDueSoon(_ a1: some CustomStringConvertible) -> String { L("ios.attention.freeCancelDueSoon", a1) }
            static func saleOpensSoon(_ a1: some CustomStringConvertible) -> String { L("ios.attention.saleOpensSoon", a1) }
            static func transferReceived(_ a1: some CustomStringConvertible) -> String { L("ios.attention.transferReceived", a1) }
        }
        enum bookings {
            static subscript(_ key: String) -> String { L("ios.bookings.\(key)") }
            static var amountWhole: String { L("ios.bookings.amountWhole") }
        }
        enum candidates {
            static subscript(_ key: String) -> String { L("ios.candidates.\(key)") }
            static var chooseThis: String { L("ios.candidates.chooseThis") }
            static var chooseThisPlace: String { L("ios.candidates.chooseThisPlace") }
        }
        enum completeness {
            static subscript(_ key: String) -> String { L("ios.completeness.\(key)") }
            static func undecidedNoDate(_ a1: some CustomStringConvertible) -> String { L("ios.completeness.undecidedNoDate", a1) }
        }
        enum conflict {
            static subscript(_ key: String) -> String { L("ios.conflict.\(key)") }
            static var empty: String { L("ios.conflict.empty") }
        }
        enum dates {
            static subscript(_ key: String) -> String { L("ios.dates.\(key)") }
            static var checking: String { L("ios.dates.checking") }
            static var dayInfo: String { L("ios.dates.dayInfo") }
            static var heading: String { L("ios.dates.heading") }
            static func items(_ a1: some CustomStringConvertible) -> String { L("ios.dates.items", a1) }
            static func journals(_ a1: some CustomStringConvertible) -> String { L("ios.dates.journals", a1) }
            static func legs(_ a1: some CustomStringConvertible) -> String { L("ios.dates.legs", a1) }
            static func mine(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.mine", a1, a2) }
            static func openDay(_ a1: some CustomStringConvertible) -> String { L("ios.dates.openDay", a1) }
            static func option(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.option", a1, a2) }
            static func outside(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.outside", a1, a2) }
            static var outsideMore: String { L("ios.dates.outsideMore") }
            static var outsidePartly: String { L("ios.dates.outsidePartly") }
            static func outsideUnknown(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.outsideUnknown", a1, a2) }
            static func page(_ a1: some CustomStringConvertible) -> String { L("ios.dates.page", a1) }
            static var photos: String { L("ios.dates.photos") }
            static var save: String { L("ios.dates.save") }
            static var saved: String { L("ios.dates.saved") }
            static func stay(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.stay", a1, a2) }
            static func theirs(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.dates.theirs", a1, a2) }
            static var tooLong: String { L("ios.dates.tooLong") }
        }
        enum dayEditor {
            static subscript(_ key: String) -> String { L("ios.dayEditor.\(key)") }
            static var noTitle: String { L("ios.dayEditor.noTitle") }
        }
        enum editor {
            static subscript(_ key: String) -> String { L("ios.editor.\(key)") }
            static var amountInvalid: String { L("ios.editor.amountInvalid") }
            static var arriveTime: String { L("ios.editor.arriveTime") }
            static func changeTypeBody(_ a1: some CustomStringConvertible) -> String { L("ios.editor.changeTypeBody", a1) }
            static var changeTypeConfirm: String { L("ios.editor.changeTypeConfirm") }
            static func changeTypeTitle(_ a1: some CustomStringConvertible) -> String { L("ios.editor.changeTypeTitle", a1) }
            static var checkInDate: String { L("ios.editor.checkInDate") }
            static var checkInTime: String { L("ios.editor.checkInTime") }
            static var checkOutDate: String { L("ios.editor.checkOutDate") }
            static var checkOutOrder: String { L("ios.editor.checkOutOrder") }
            static var checkOutRequired: String { L("ios.editor.checkOutRequired") }
            static var checkOutTime: String { L("ios.editor.checkOutTime") }
            static var currency: String { L("ios.editor.currency") }
            static func dayMoveOutside(_ a1: some CustomStringConvertible) -> String { L("ios.editor.dayMoveOutside", a1) }
            static func dayMoveStay(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.editor.dayMoveStay", a1, a2) }
            static var departTime: String { L("ios.editor.departTime") }
            static var estimate: String { L("ios.editor.estimate") }
            static var estimateFrom: String { L("ios.editor.estimateFrom") }
            static var estimateFromRequired: String { L("ios.editor.estimateFromRequired") }
            static var estimateOrder: String { L("ios.editor.estimateOrder") }
            static var estimateTo: String { L("ios.editor.estimateTo") }
            static var estimateToHint: String { L("ios.editor.estimateToHint") }
            static var from: String { L("ios.editor.from") }
            static var fromRequired: String { L("ios.editor.fromRequired") }
            static var lateConflict: String { L("ios.editor.lateConflict") }
            static func latePartMoved(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.editor.latePartMoved", a1, a2) }
            static func latePartSaved(_ a1: some CustomStringConvertible) -> String { L("ios.editor.latePartSaved", a1) }
            static var linkAdd: String { L("ios.editor.linkAdd") }
            static var linkInvalid: String { L("ios.editor.linkInvalid") }
            static func linkName(_ a1: some CustomStringConvertible) -> String { L("ios.editor.linkName", a1) }
            static var linkNameHint: String { L("ios.editor.linkNameHint") }
            static var linkNameTooLong: String { L("ios.editor.linkNameTooLong") }
            static func linkRemove(_ a1: some CustomStringConvertible) -> String { L("ios.editor.linkRemove", a1) }
            static func linkURL(_ a1: some CustomStringConvertible) -> String { L("ios.editor.linkURL", a1) }
            static var links: String { L("ios.editor.links") }
            static var linksHint: String { L("ios.editor.linksHint") }
            static var mineLinks: String { L("ios.editor.mineLinks") }
            static var number: String { L("ios.editor.number") }
            static func optionOutside(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.editor.optionOutside", a1, a2) }
            static var optional: String { L("ios.editor.optional") }
            static var optionsMoveToo: String { L("ios.editor.optionsMoveToo") }
            static func outsideTrip(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.editor.outsideTrip", a1, a2) }
            static var partConflict: String { L("ios.editor.partConflict") }
            static func partMoved(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.editor.partMoved", a1, a2) }
            static func partSaved(_ a1: some CustomStringConvertible) -> String { L("ios.editor.partSaved", a1) }
            static func paxNote(_ a1: some CustomStringConvertible) -> String { L("ios.editor.paxNote", a1) }
            static func savedAndMoved(_ a1: some CustomStringConvertible) -> String { L("ios.editor.savedAndMoved", a1) }
            static var seatClass: String { L("ios.editor.seatClass") }
            static var seats: String { L("ios.editor.seats") }
            static var seatsHint: String { L("ios.editor.seatsHint") }
            static var service: String { L("ios.editor.service") }
            static var serviceHint: String { L("ios.editor.serviceHint") }
            static var serviceRequired: String { L("ios.editor.serviceRequired") }
            static var timeInvalid: String { L("ios.editor.timeInvalid") }
            static var to: String { L("ios.editor.to") }
            static var toRequired: String { L("ios.editor.toRequired") }
            static func tooLong(_ a1: some CustomStringConvertible) -> String { L("ios.editor.tooLong", a1) }
            static var typeHasOptions: String { L("ios.editor.typeHasOptions") }
            static var undoOnlyLast: String { L("ios.editor.undoOnlyLast") }
            static func undoOnlyMove(_ a1: some CustomStringConvertible) -> String { L("ios.editor.undoOnlyMove", a1) }
            static func undoOnlyRest(_ a1: some CustomStringConvertible) -> String { L("ios.editor.undoOnlyRest", a1) }
            static func willAddOn(_ a1: some CustomStringConvertible) -> String { L("ios.editor.willAddOn", a1) }
            static func willMove(_ a1: some CustomStringConvertible) -> String { L("ios.editor.willMove", a1) }
            static func willMoveStay(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ios.editor.willMoveStay", a1, a2, a3) }
        }
        enum form {
            static subscript(_ key: String) -> String { L("ios.form.\(key)") }
            static func clearDate(_ a1: some CustomStringConvertible) -> String { L("ios.form.clearDate", a1) }
        }
        enum held {
            static subscript(_ key: String) -> String { L("ios.held.\(key)") }
            static var gone: String { L("ios.held.gone") }
            static var look: String { L("ios.held.look") }
            static var mine: String { L("ios.held.mine") }
            static var review: String { L("ios.held.review") }
            static func theirs(_ a1: some CustomStringConvertible) -> String { L("ios.held.theirs", a1) }
        }
        enum history {
            static subscript(_ key: String) -> String { L("ios.history.\(key)") }
            static func changedAi(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.history.changedAi", a1, a2) }
            static func changedManual(_ a1: some CustomStringConvertible) -> String { L("ios.history.changedManual", a1) }
            static var diffSame: String { L("ios.history.diffSame") }
            static func finalOnPlain(_ a1: some CustomStringConvertible) -> String { L("ios.history.finalOnPlain", a1) }
            static var restoredNone: String { L("ios.history.restoredNone") }
            static func restoredSome(_ a1: some CustomStringConvertible) -> String { L("ios.history.restoredSome", a1) }
            static func summary(_ a1: some CustomStringConvertible) -> String { L("ios.history.summary", a1) }
            static func summaryAi(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.history.summaryAi", a1, a2) }
        }
        enum inbox {
            static subscript(_ key: String) -> String { L("ios.inbox.\(key)") }
            static func attentionMany(_ a1: some CustomStringConvertible) -> String { L("ios.inbox.attentionMany", a1) }
            static var attentionOne: String { L("ios.inbox.attentionOne") }
        }
        enum itemDetail {
            static subscript(_ key: String) -> String { L("ios.itemDetail.\(key)") }
            static var photoOpen: String { L("ios.itemDetail.photoOpen") }
            static func photoOpenNth(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.itemDetail.photoOpenNth", a1, a2) }
        }
        enum itinerary {
            static subscript(_ key: String) -> String { L("ios.itinerary.\(key)") }
            static var longTransitPlain: String { L("ios.itinerary.longTransitPlain") }
            static var tightConnectionPlain: String { L("ios.itinerary.tightConnectionPlain") }
        }
        enum join {
            static subscript(_ key: String) -> String { L("ios.join.\(key)") }
            static func alreadyIn(_ a1: some CustomStringConvertible) -> String { L("ios.join.alreadyIn", a1) }
            static var invitedBySomeone: String { L("ios.join.invitedBySomeone") }
            static func span(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ios.join.span", a1, a2, a3) }
            static func spanSameDay(_ a1: some CustomStringConvertible) -> String { L("ios.join.spanSameDay", a1) }
        }
        enum ledger {
            static subscript(_ key: String) -> String { L("ios.ledger.\(key)") }
            static var amountWhole: String { L("ios.ledger.amountWhole") }
            static func confirmOther(_ a1: some CustomStringConvertible) -> String { L("ios.ledger.confirmOther", a1) }
            static func otherAmount(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ios.ledger.otherAmount", a1, a2, a3) }
            static var otherLater: String { L("ios.ledger.otherLater") }
            static var received: String { L("ios.ledger.received") }
            static var receivedCancel: String { L("ios.ledger.receivedCancel") }
            static var receivedCancelForbidden: String { L("ios.ledger.receivedCancelForbidden") }
            static var receivedCancelled: String { L("ios.ledger.receivedCancelled") }
            static func receivedExisting(_ a1: some CustomStringConvertible) -> String { L("ios.ledger.receivedExisting", a1) }
            static var receivedHint: String { L("ios.ledger.receivedHint") }
            static var receivedNew: String { L("ios.ledger.receivedNew") }
            static var receivedTooMuchStale: String { L("ios.ledger.receivedTooMuchStale") }
            static func settleMissingRate(_ a1: some CustomStringConvertible) -> String { L("ios.ledger.settleMissingRate", a1) }
            static var sharerIn: String { L("ios.ledger.sharerIn") }
            static var sharerOut: String { L("ios.ledger.sharerOut") }
            static var transferChanged: String { L("ios.ledger.transferChanged") }
        }
        enum login {
            static subscript(_ key: String) -> String { L("ios.login.\(key)") }
            static var notYet: String { L("ios.login.notYet") }
        }
        enum outbox {
            static subscript(_ key: String) -> String { L("ios.outbox.\(key)") }
            static var broken: String { L("ios.outbox.broken") }
            static var brokenSeen: String { L("ios.outbox.brokenSeen") }
            static var cannotWrite: String { L("ios.outbox.cannotWrite") }
            static var notKept: String { L("ios.outbox.notKept") }
            static var notKeptUnsure: String { L("ios.outbox.notKeptUnsure") }
            static var receiptNotKept: String { L("ios.outbox.receiptNotKept") }
            static var recordAgain: String { L("ios.outbox.recordAgain") }
            static var removed: String { L("ios.outbox.removed") }
            static var unreadable: String { L("ios.outbox.unreadable") }
        }
        enum photos {
            static subscript(_ key: String) -> String { L("ios.photos.\(key)") }
            static var folded: String { L("ios.photos.folded") }
            static var opened: String { L("ios.photos.opened") }
            static var pick: String { L("ios.photos.pick") }
            static func picked(_ a1: some CustomStringConvertible) -> String { L("ios.photos.picked", a1) }
            static var repick: String { L("ios.photos.repick") }
        }
        enum reader {
            static subscript(_ key: String) -> String { L("ios.reader.\(key)") }
            static var emptyArchived: String { L("ios.reader.emptyArchived") }
            static var routeSeparator: String { L("ios.reader.routeSeparator") }
            static func ticketNoNumber(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ios.reader.ticketNoNumber", a1, a2, a3) }
            static func versionFinalNone(_ a1: some CustomStringConvertible) -> String { L("ios.reader.versionFinalNone", a1) }
        }
        enum readerPhoto {
            static subscript(_ key: String) -> String { L("ios.readerPhoto.\(key)") }
            static var action: String { L("ios.readerPhoto.action") }
            static func by(_ a1: some CustomStringConvertible) -> String { L("ios.readerPhoto.by", a1) }
            static func changed(_ a1: some CustomStringConvertible) -> String { L("ios.readerPhoto.changed", a1) }
            static var confirm: String { L("ios.readerPhoto.confirm") }
            static func confirmTitle(_ a1: some CustomStringConvertible) -> String { L("ios.readerPhoto.confirmTitle", a1) }
            static var done: String { L("ios.readerPhoto.done") }
            static var gone: String { L("ios.readerPhoto.gone") }
            static func hasOptions(_ a1: some CustomStringConvertible) -> String { L("ios.readerPhoto.hasOptions", a1) }
            static var keeps: String { L("ios.readerPhoto.keeps") }
            static var lodging: String { L("ios.readerPhoto.lodging") }
            static var noPreview: String { L("ios.readerPhoto.noPreview") }
            static var onTheDay: String { L("ios.readerPhoto.onTheDay") }
            static var pending: String { L("ios.readerPhoto.pending") }
            static var pickFirst: String { L("ios.readerPhoto.pickFirst") }
            static var pickPlace: String { L("ios.readerPhoto.pickPlace") }
            static var publicFinal: String { L("ios.readerPhoto.publicFinal") }
            static var publicLater: String { L("ios.readerPhoto.publicLater") }
            static var publicNow: String { L("ios.readerPhoto.publicNow") }
            static var publicUnknown: String { L("ios.readerPhoto.publicUnknown") }
            static var replaces: String { L("ios.readerPhoto.replaces") }
            static var stayHidden: String { L("ios.readerPhoto.stayHidden") }
            static var stayUnknown: String { L("ios.readerPhoto.stayUnknown") }
        }
        enum refunds {
            static subscript(_ key: String) -> String { L("ios.refunds.\(key)") }
            static func below(_ a1: some CustomStringConvertible) -> String { L("ios.refunds.below", a1) }
            static var heading: String { L("ios.refunds.heading") }
            static func inTransit(_ a1: some CustomStringConvertible) -> String { L("ios.refunds.inTransit", a1) }
            static var mine: String { L("ios.refunds.mine") }
            static func missingRate(_ a1: some CustomStringConvertible) -> String { L("ios.refunds.missingRate", a1) }
            static var overlap: String { L("ios.refunds.overlap") }
            static var shared: String { L("ios.refunds.shared") }
            static func unknownThreshold(_ a1: some CustomStringConvertible) -> String { L("ios.refunds.unknownThreshold", a1) }
        }
        enum route {
            static subscript(_ key: String) -> String { L("ios.route.\(key)") }
            enum stay {
                static subscript(_ key: String) -> String { L("ios.route.stay.\(key)") }
                static func checkInDate(_ a1: some CustomStringConvertible) -> String { L("ios.route.stay.checkInDate", a1) }
                static func checkOutDate(_ a1: some CustomStringConvertible) -> String { L("ios.route.stay.checkOutDate", a1) }
                static func guests(_ a1: some CustomStringConvertible) -> String { L("ios.route.stay.guests", a1) }
            }
            static var stayNameDefault: String { L("ios.route.stayNameDefault") }
            static func stayTonight(_ a1: some CustomStringConvertible) -> String { L("ios.route.stayTonight", a1) }
            enum ticket {
                static subscript(_ key: String) -> String { L("ios.route.ticket.\(key)") }
                static func arrives(_ a1: some CustomStringConvertible) -> String { L("ios.route.ticket.arrives", a1) }
                static func departs(_ a1: some CustomStringConvertible) -> String { L("ios.route.ticket.departs", a1) }
                static func fillInNoSeat(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible) -> String { L("ios.route.ticket.fillInNoSeat", a1, a2, a3, a4) }
            }
        }
        enum server {
            static subscript(_ key: String) -> String { L("ios.server.\(key)") }
            static var missing: String { L("ios.server.missing") }
        }
        enum share {
            static subscript(_ key: String) -> String { L("ios.share.\(key)") }
            static var linkOff: String { L("ios.share.linkOff") }
            static var linkOn: String { L("ios.share.linkOn") }
        }
        enum taxRefunds {
            static subscript(_ key: String) -> String { L("ios.taxRefunds.\(key)") }
            enum rules {
                static subscript(_ key: String) -> String { L("ios.taxRefunds.rules.\(key)") }
                static var item1: String { L("ios.taxRefunds.rules.item1") }
                static func item2(_ a1: some CustomStringConvertible) -> String { L("ios.taxRefunds.rules.item2", a1) }
                static var item3: String { L("ios.taxRefunds.rules.item3") }
                static var item4: String { L("ios.taxRefunds.rules.item4") }
                static var item5: String { L("ios.taxRefunds.rules.item5") }
            }
        }
        enum today {
            static subscript(_ key: String) -> String { L("ios.today.\(key)") }
            static var allBooked: String { L("ios.today.allBooked") }
            static var compareAllAi: String { L("ios.today.compareAllAi") }
            static func compareChanged(_ a1: some CustomStringConvertible) -> String { L("ios.today.compareChanged", a1) }
            static func compareChangedAi(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.today.compareChangedAi", a1, a2) }
            static func compareManual(_ a1: some CustomStringConvertible) -> String { L("ios.today.compareManual", a1) }
            static var countdownToday: String { L("ios.today.countdownToday") }
            static var countdownTomorrow: String { L("ios.today.countdownTomorrow") }
            static func dueMany(_ a1: some CustomStringConvertible) -> String { L("ios.today.dueMany", a1) }
            static func duringHeadingCity(_ a1: some CustomStringConvertible) -> String { L("ios.today.duringHeadingCity", a1) }
            static var duringHeadingPlain: String { L("ios.today.duringHeadingPlain") }
            static var everyone: String { L("ios.today.everyone") }
            static var longTransitPlain: String { L("ios.today.longTransitPlain") }
            static var mine: String { L("ios.today.mine") }
            static var noneMine: String { L("ios.today.noneMine") }
            static var openItem: String { L("ios.today.openItem") }
            static var tightConnectionPlain: String { L("ios.today.tightConnectionPlain") }
            static var whose: String { L("ios.today.whose") }
        }
        enum ui {
            static subscript(_ key: String) -> String { L("ios.ui.\(key)") }
            static func diffByAi(_ a1: some CustomStringConvertible) -> String { L("ios.ui.diffByAi", a1) }
        }
        enum unknown {
            static subscript(_ key: String) -> String { L("ios.unknown.\(key)") }
            static func attention(_ a1: some CustomStringConvertible) -> String { L("ios.unknown.attention", a1) }
            static var notice: String { L("ios.unknown.notice") }
            static var split: String { L("ios.unknown.split") }
            static var value: String { L("ios.unknown.value") }
        }
        enum uploads {
            static subscript(_ key: String) -> String { L("ios.uploads.\(key)") }
            static var check: String { L("ios.uploads.check") }
            static var discard: String { L("ios.uploads.discard") }
            static func discardNamed(_ a1: some CustomStringConvertible) -> String { L("ios.uploads.discardNamed", a1) }
            static var diskFull: String { L("ios.uploads.diskFull") }
            static var elsewhere: String { L("ios.uploads.elsewhere") }
            static var fileMissing: String { L("ios.uploads.fileMissing") }
            static var keepElsewhere: String { L("ios.uploads.keepElsewhere") }
            static func keepElsewhereNamed(_ a1: some CustomStringConvertible) -> String { L("ios.uploads.keepElsewhereNamed", a1) }
            static var keepsTrying: String { L("ios.uploads.keepsTrying") }
            static var notSaved: String { L("ios.uploads.notSaved") }
            static var othersWaiting: String { L("ios.uploads.othersWaiting") }
            static func pickFailed(_ a1: some CustomStringConvertible) -> String { L("ios.uploads.pickFailed", a1) }
            static var saved: String { L("ios.uploads.saved") }
            static var saving: String { L("ios.uploads.saving") }
            static var seen: String { L("ios.uploads.seen") }
            static var sendAgain: String { L("ios.uploads.sendAgain") }
            static func signOutBoth(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ios.uploads.signOutBoth", a1, a2) }
            static func signOutPhotos(_ a1: some CustomStringConvertible) -> String { L("ios.uploads.signOutPhotos", a1) }
            static var toInbox: String { L("ios.uploads.toInbox") }
            static var unreachableBody: String { L("ios.uploads.unreachableBody") }
            static var unreachableHeading: String { L("ios.uploads.unreachableHeading") }
        }
    }
    enum itemDetail {
        static subscript(_ key: String) -> String { L("itemDetail.\(key)") }
        static var back: String { L("itemDetail.back") }
        static var backToDetail: String { L("itemDetail.backToDetail") }
        enum booking {
            static subscript(_ key: String) -> String { L("itemDetail.booking.\(key)") }
            static var confirmation: String { L("itemDetail.booking.confirmation") }
            static var due: String { L("itemDetail.booking.due") }
            static var freeCancel: String { L("itemDetail.booking.freeCancel") }
            static var heading: String { L("itemDetail.booking.heading") }
            static var owner: String { L("itemDetail.booking.owner") }
            static var paid: String { L("itemDetail.booking.paid") }
            static var toList: String { L("itemDetail.booking.toList") }
            static var unclaimed: String { L("itemDetail.booking.unclaimed") }
        }
        static var edit: String { L("itemDetail.edit") }
        static func editNamed(_ a1: some CustomStringConvertible) -> String { L("itemDetail.editNamed", a1) }
        static var editTitle: String { L("itemDetail.editTitle") }
        static var gone: String { L("itemDetail.gone") }
        static func label(_ a1: some CustomStringConvertible) -> String { L("itemDetail.label", a1) }
        enum more {
            static subscript(_ key: String) -> String { L("itemDetail.more.\(key)") }
            static var estimate: String { L("itemDetail.more.estimate") }
            static var links: String { L("itemDetail.more.links") }
            static var next: String { L("itemDetail.more.next") }
            static func nextTo(_ a1: some CustomStringConvertible) -> String { L("itemDetail.more.nextTo", a1) }
            static var note: String { L("itemDetail.more.note") }
            static var perPerson: String { L("itemDetail.more.perPerson") }
        }
        enum photos {
            static subscript(_ key: String) -> String { L("itemDetail.photos.\(key)") }
            static func count(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itemDetail.photos.count", a1, a2) }
        }
        enum place {
            static subscript(_ key: String) -> String { L("itemDetail.place.\(key)") }
            static var copied: String { L("itemDetail.place.copied") }
            static var copy: String { L("itemDetail.place.copy") }
            static var copyAddress: String { L("itemDetail.place.copyAddress") }
            static var copyFailed: String { L("itemDetail.place.copyFailed") }
            static func copyNamed(_ a1: some CustomStringConvertible) -> String { L("itemDetail.place.copyNamed", a1) }
            static var heading: String { L("itemDetail.place.heading") }
            static var openMap: String { L("itemDetail.place.openMap") }
        }
        enum stay {
            static subscript(_ key: String) -> String { L("itemDetail.stay.\(key)") }
            static var checkIn: String { L("itemDetail.stay.checkIn") }
            static var checkOut: String { L("itemDetail.stay.checkOut") }
            static var confirmation: String { L("itemDetail.stay.confirmation") }
            static func from(_ a1: some CustomStringConvertible) -> String { L("itemDetail.stay.from", a1) }
            static func guests(_ a1: some CustomStringConvertible) -> String { L("itemDetail.stay.guests", a1) }
            static var heading: String { L("itemDetail.stay.heading") }
            static var room: String { L("itemDetail.stay.room") }
            static func until(_ a1: some CustomStringConvertible) -> String { L("itemDetail.stay.until", a1) }
        }
        static func time(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itemDetail.time", a1, a2) }
        enum transport {
            static subscript(_ key: String) -> String { L("itemDetail.transport.\(key)") }
            static var arrive: String { L("itemDetail.transport.arrive") }
            static var depart: String { L("itemDetail.transport.depart") }
            static var fare: String { L("itemDetail.transport.fare") }
            static var farePerPerson: String { L("itemDetail.transport.farePerPerson") }
            static var heading: String { L("itemDetail.transport.heading") }
            static var pax: String { L("itemDetail.transport.pax") }
            static func paxValue(_ a1: some CustomStringConvertible) -> String { L("itemDetail.transport.paxValue", a1) }
            static var pickup: String { L("itemDetail.transport.pickup") }
            static var reservation: String { L("itemDetail.transport.reservation") }
            static func route(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itemDetail.transport.route", a1, a2) }
            static var seatClass: String { L("itemDetail.transport.seatClass") }
            static var seats: String { L("itemDetail.transport.seats") }
            static var service: String { L("itemDetail.transport.service") }
        }
        enum vouchers {
            static subscript(_ key: String) -> String { L("itemDetail.vouchers.\(key)") }
            static var heading: String { L("itemDetail.vouchers.heading") }
            static var hint: String { L("itemDetail.vouchers.hint") }
            static var show: String { L("itemDetail.vouchers.show") }
            static func showCount(_ a1: some CustomStringConvertible) -> String { L("itemDetail.vouchers.showCount", a1) }
        }
    }
    enum itinerary {
        static subscript(_ key: String) -> String { L("itinerary.\(key)") }
        static var addItem: String { L("itinerary.addItem") }
        enum askAi {
            static subscript(_ key: String) -> String { L("itinerary.askAi.\(key)") }
            static var body: String { L("itinerary.askAi.body") }
            static var connect: String { L("itinerary.askAi.connect") }
            static var copied: String { L("itinerary.askAi.copied") }
            static var copy: String { L("itinerary.askAi.copy") }
            static func prompt(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itinerary.askAi.prompt", a1, a2) }
            static var title: String { L("itinerary.askAi.title") }
        }
        enum checks {
            static subscript(_ key: String) -> String { L("itinerary.checks.\(key)") }
            static var late_return: String { L("itinerary.checks.late_return") }
            static func long_transit(_ a1: some CustomStringConvertible) -> String { L("itinerary.checks.long_transit", a1) }
            static func tight_connection(_ a1: some CustomStringConvertible) -> String { L("itinerary.checks.tight_connection", a1) }
        }
        enum day {
            static subscript(_ key: String) -> String { L("itinerary.day.\(key)") }
            static func city(_ a1: some CustomStringConvertible) -> String { L("itinerary.day.city", a1) }
            static func drift(_ a1: some CustomStringConvertible) -> String { L("itinerary.day.drift", a1) }
            static var edit: String { L("itinerary.day.edit") }
            static func heading(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itinerary.day.heading", a1, a2) }
            static var noCity: String { L("itinerary.day.noCity") }
            static var noStay: String { L("itinerary.day.noStay") }
            static var route: String { L("itinerary.day.route") }
            static var sameAsFinal: String { L("itinerary.day.sameAsFinal") }
            static func stay(_ a1: some CustomStringConvertible) -> String { L("itinerary.day.stay", a1) }
        }
        enum dayEditor {
            static subscript(_ key: String) -> String { L("itinerary.dayEditor.\(key)") }
            static var city: String { L("itinerary.dayEditor.city") }
            static var cityHint: String { L("itinerary.dayEditor.cityHint") }
            static var cityTooLong: String { L("itinerary.dayEditor.cityTooLong") }
            static var dayTitle: String { L("itinerary.dayEditor.dayTitle") }
            static var dayTitleHint: String { L("itinerary.dayEditor.dayTitleHint") }
            static var saved: String { L("itinerary.dayEditor.saved") }
            static func theirs(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itinerary.dayEditor.theirs", a1, a2) }
            static var title: String { L("itinerary.dayEditor.title") }
            static var titleTooLong: String { L("itinerary.dayEditor.titleTooLong") }
        }
        enum editor {
            static subscript(_ key: String) -> String { L("itinerary.editor.\(key)") }
            static var add: String { L("itinerary.editor.add") }
            static var added: String { L("itinerary.editor.added") }
            static var at: String { L("itinerary.editor.at") }
            static var delete: String { L("itinerary.editor.delete") }
            static var deleteAnyway: String { L("itinerary.editor.deleteAnyway") }
            static var deleted: String { L("itinerary.editor.deleted") }
            static var editTitle: String { L("itinerary.editor.editTitle") }
            static var end: String { L("itinerary.editor.end") }
            static var endRequired: String { L("itinerary.editor.endRequired") }
            static var highlight: String { L("itinerary.editor.highlight") }
            static var highlightHint: String { L("itinerary.editor.highlightHint") }
            static var moveAnyway: String { L("itinerary.editor.moveAnyway") }
            static var needsBooking: String { L("itinerary.editor.needsBooking") }
            static var needsBookingHint: String { L("itinerary.editor.needsBookingHint") }
            static var newTitle: String { L("itinerary.editor.newTitle") }
            static var noChange: String { L("itinerary.editor.noChange") }
            static var note: String { L("itinerary.editor.note") }
            static var noteTooLong: String { L("itinerary.editor.noteTooLong") }
            static var period: String { L("itinerary.editor.period") }
            static var periodHint: String { L("itinerary.editor.periodHint") }
            enum periodPresets {
                static subscript(_ key: String) -> String { L("itinerary.editor.periodPresets.\(key)") }
            }
            static var periodRequired: String { L("itinerary.editor.periodRequired") }
            static var periodTooLong: String { L("itinerary.editor.periodTooLong") }
            static var place: String { L("itinerary.editor.place") }
            static var placeAddress: String { L("itinerary.editor.placeAddress") }
            static var placeLink: String { L("itinerary.editor.placeLink") }
            static var placeLinkHint: String { L("itinerary.editor.placeLinkHint") }
            static var placeLinkInvalid: String { L("itinerary.editor.placeLinkInvalid") }
            static var placeName: String { L("itinerary.editor.placeName") }
            static var placeNameRequired: String { L("itinerary.editor.placeNameRequired") }
            static var placeNameTooLong: String { L("itinerary.editor.placeNameTooLong") }
            static var save: String { L("itinerary.editor.save") }
            static var saved: String { L("itinerary.editor.saved") }
            static var start: String { L("itinerary.editor.start") }
            static func theirs(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itinerary.editor.theirs", a1, a2) }
            static var time: String { L("itinerary.editor.time") }
            enum timeKinds {
                static subscript(_ key: String) -> String { L("itinerary.editor.timeKinds.\(key)") }
                static var exact: String { L("itinerary.editor.timeKinds.exact") }
                static var none: String { L("itinerary.editor.timeKinds.none") }
                static var period: String { L("itinerary.editor.timeKinds.period") }
                static var range: String { L("itinerary.editor.timeKinds.range") }
            }
            static var timeRequired: String { L("itinerary.editor.timeRequired") }
            static var title: String { L("itinerary.editor.title") }
            static var titleRequired: String { L("itinerary.editor.titleRequired") }
            static var titleTooLong: String { L("itinerary.editor.titleTooLong") }
            static var type: String { L("itinerary.editor.type") }
            static var who: String { L("itinerary.editor.who") }
            static var whoHint: String { L("itinerary.editor.whoHint") }
            static var whoRequired: String { L("itinerary.editor.whoRequired") }
        }
        static var empty: String { L("itinerary.empty") }
        static var hint: String { L("itinerary.hint") }
        enum move {
            static subscript(_ key: String) -> String { L("itinerary.move.\(key)") }
            static var down: String { L("itinerary.move.down") }
            static var go: String { L("itinerary.move.go") }
            static var heading: String { L("itinerary.move.heading") }
            static var moved: String { L("itinerary.move.moved") }
            static func movedTo(_ a1: some CustomStringConvertible) -> String { L("itinerary.move.movedTo", a1) }
            static var toDay: String { L("itinerary.move.toDay") }
            static var up: String { L("itinerary.move.up") }
        }
        static var nameSep: String { L("itinerary.nameSep") }
        static func periodEarlier(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("itinerary.periodEarlier", a1, a2) }
        enum tags {
            static subscript(_ key: String) -> String { L("itinerary.tags.\(key)") }
            static var booked: String { L("itinerary.tags.booked") }
            static var dropped: String { L("itinerary.tags.dropped") }
            static var highlight: String { L("itinerary.tags.highlight") }
            static var todo: String { L("itinerary.tags.todo") }
            static func todoBy(_ a1: some CustomStringConvertible) -> String { L("itinerary.tags.todoBy", a1) }
            static var todoMine: String { L("itinerary.tags.todoMine") }
            static var todoUnclaimed: String { L("itinerary.tags.todoUnclaimed") }
            static func who(_ a1: some CustomStringConvertible) -> String { L("itinerary.tags.who", a1) }
        }
        static func timelineLabel(_ a1: some CustomStringConvertible) -> String { L("itinerary.timelineLabel", a1) }
        static var title: String { L("itinerary.title") }
        enum types {
            static subscript(_ key: String) -> String { L("itinerary.types.\(key)") }
            static var food: String { L("itinerary.types.food") }
            static var other: String { L("itinerary.types.other") }
            static var shop: String { L("itinerary.types.shop") }
            static var sight: String { L("itinerary.types.sight") }
            static var stay: String { L("itinerary.types.stay") }
            static var transport: String { L("itinerary.types.transport") }
        }
        static var widePick: String { L("itinerary.widePick") }
    }
    enum join {
        static subscript(_ key: String) -> String { L("join.\(key)") }
        static var backHome: String { L("join.backHome") }
        enum claim {
            static subscript(_ key: String) -> String { L("join.claim.\(key)") }
            static func asNew(_ a1: some CustomStringConvertible) -> String { L("join.claim.asNew", a1) }
            static var asNewMeta: String { L("join.claim.asNewMeta") }
            static func enterAs(_ a1: some CustomStringConvertible) -> String { L("join.claim.enterAs", a1) }
            static func enterNew(_ a1: some CustomStringConvertible) -> String { L("join.claim.enterNew", a1) }
            static var entering: String { L("join.claim.entering") }
            static var footer: String { L("join.claim.footer") }
            static func hintClaim(_ a1: some CustomStringConvertible) -> String { L("join.claim.hintClaim", a1) }
            static func hintNew(_ a1: some CustomStringConvertible) -> String { L("join.claim.hintNew", a1) }
            static var hintNone: String { L("join.claim.hintNone") }
            static var joinFailed: String { L("join.claim.joinFailed") }
            static var joining: String { L("join.claim.joining") }
            static var lead: String { L("join.claim.lead") }
            static var listLabel: String { L("join.claim.listLabel") }
            static func loggedInAs(_ a1: some CustomStringConvertible) -> String { L("join.claim.loggedInAs", a1) }
            static var taken: String { L("join.claim.taken") }
            static var title: String { L("join.claim.title") }
            static var unclaimedMeta: String { L("join.claim.unclaimedMeta") }
        }
        enum closed {
            static subscript(_ key: String) -> String { L("join.closed.\(key)") }
            static var body: String { L("join.closed.body") }
            static var home: String { L("join.closed.home") }
            static var title: String { L("join.closed.title") }
        }
        static var enter: String { L("join.enter") }
        static func invitedBy(_ a1: some CustomStringConvertible) -> String { L("join.invitedBy", a1) }
        static var join: String { L("join.join") }
        static var joinedNote: String { L("join.joinedNote") }
        static var loginAndJoin: String { L("join.loginAndJoin") }
        static var loginNote: String { L("join.loginNote") }
    }
    enum ledger {
        static subscript(_ key: String) -> String { L("ledger.\(key)") }
        static var add: String { L("ledger.add") }
        enum budget {
            static subscript(_ key: String) -> String { L("ledger.budget.\(key)") }
            static var actual: String { L("ledger.budget.actual") }
            static var beforeTrip: String { L("ledger.budget.beforeTrip") }
            static var estimate: String { L("ledger.budget.estimate") }
            static var heading: String { L("ledger.budget.heading") }
            static var intro: String { L("ledger.budget.intro") }
            static var noEstimate: String { L("ledger.budget.noEstimate") }
            static func seeItems(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.budget.seeItems", a1, a2) }
            static var total: String { L("ledger.budget.total") }
            static var viewLabel: String { L("ledger.budget.viewLabel") }
            enum views {
                static subscript(_ key: String) -> String { L("ledger.budget.views.\(key)") }
                static var category: String { L("ledger.budget.views.category") }
                static var day: String { L("ledger.budget.views.day") }
                static var member: String { L("ledger.budget.views.member") }
            }
        }
        enum categories {
            static subscript(_ key: String) -> String { L("ledger.categories.\(key)") }
            static var food: String { L("ledger.categories.food") }
            static var other: String { L("ledger.categories.other") }
            static var shop: String { L("ledger.categories.shop") }
            static var sight: String { L("ledger.categories.sight") }
            static var stay: String { L("ledger.categories.stay") }
            static var transport: String { L("ledger.categories.transport") }
        }
        enum entry {
            static subscript(_ key: String) -> String { L("ledger.entry.\(key)") }
            static var adjust: String { L("ledger.entry.adjust") }
            static var fromBooking: String { L("ledger.entry.fromBooking") }
            static var fromBookingHint: String { L("ledger.entry.fromBookingHint") }
            static var fromItem: String { L("ledger.entry.fromItem") }
            static var paidRequired: String { L("ledger.entry.paidRequired") }
            static var recorded: String { L("ledger.entry.recorded") }
        }
        enum list {
            static subscript(_ key: String) -> String { L("ledger.list.\(key)") }
            static var allCategories: String { L("ledger.list.allCategories") }
            static var allDays: String { L("ledger.list.allDays") }
            static var allPeople: String { L("ledger.list.allPeople") }
            static var anyRefund: String { L("ledger.list.anyRefund") }
            static func approx(_ a1: some CustomStringConvertible) -> String { L("ledger.list.approx", a1) }
            static var cannotConvert: String { L("ledger.list.cannotConvert") }
            static var category: String { L("ledger.list.category") }
            static var clear: String { L("ledger.list.clear") }
            static func count(_ a1: some CustomStringConvertible) -> String { L("ledger.list.count", a1) }
            static func countShown(_ a1: some CustomStringConvertible) -> String { L("ledger.list.countShown", a1) }
            static var csv: String { L("ledger.list.csv") }
            static var csvBusy: String { L("ledger.list.csvBusy") }
            static var csvDone: String { L("ledger.list.csvDone") }
            static func csvFile(_ a1: some CustomStringConvertible) -> String { L("ledger.list.csvFile", a1) }
            static var day: String { L("ledger.list.day") }
            static var empty: String { L("ledger.list.empty") }
            static var emptyFiltered: String { L("ledger.list.emptyFiltered") }
            static var filters: String { L("ledger.list.filters") }
            static var heading: String { L("ledger.list.heading") }
            static var loadingMore: String { L("ledger.list.loadingMore") }
            static func memberTotal(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.list.memberTotal", a1, a2) }
            static var more: String { L("ledger.list.more") }
            static var noDescription: String { L("ledger.list.noDescription") }
            static func `open`(_ a1: some CustomStringConvertible) -> String { L("ledger.list.open", a1) }
            static func paidBy(_ a1: some CustomStringConvertible) -> String { L("ledger.list.paidBy", a1) }
            static func paidByTwo(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.list.paidByTwo", a1, a2) }
            static var person: String { L("ledger.list.person") }
            static var personal: String { L("ledger.list.personal") }
            static var refund: String { L("ledger.list.refund") }
            static var refundAny: String { L("ledger.list.refundAny") }
            static func share(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.list.share", a1, a2) }
            static func total(_ a1: some CustomStringConvertible) -> String { L("ledger.list.total", a1) }
        }
        enum members {
            static subscript(_ key: String) -> String { L("ledger.members.\(key)") }
            static var even: String { L("ledger.members.even") }
            static var heading: String { L("ledger.members.heading") }
            static func next(_ a1: some CustomStringConvertible) -> String { L("ledger.members.next", a1) }
            static var nextMe: String { L("ledger.members.nextMe") }
            static func paidOwed(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.members.paidOwed", a1, a2) }
            static var payable: String { L("ledger.members.payable") }
            static var receivable: String { L("ledger.members.receivable") }
        }
        enum rates {
            static subscript(_ key: String) -> String { L("ledger.rates.\(key)") }
            static func add(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.add", a1) }
            static func by(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.rates.by", a1, a2) }
            static func edit(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.edit", a1) }
            static var editShort: String { L("ledger.rates.editShort") }
            static func field(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.rates.field", a1, a2) }
            static var heading: String { L("ledger.rates.heading") }
            static var hint: String { L("ledger.rates.hint") }
            static func intro(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.intro", a1) }
            static var invalid: String { L("ledger.rates.invalid") }
            static func line(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ledger.rates.line", a1, a2, a3) }
            static func missing(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.missing", a1) }
            static var none: String { L("ledger.rates.none") }
            static var save: String { L("ledger.rates.save") }
            static func sheetTitle(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.sheetTitle", a1) }
            static func theirs(_ a1: some CustomStringConvertible) -> String { L("ledger.rates.theirs", a1) }
            static var toast: String { L("ledger.rates.toast") }
        }
        enum settle {
            static subscript(_ key: String) -> String { L("ledger.settle.\(key)") }
            static var cancelAnyway: String { L("ledger.settle.cancelAnyway") }
            static var cancelSent: String { L("ledger.settle.cancelSent") }
            static var confirm: String { L("ledger.settle.confirm") }
            static var confirmAnyway: String { L("ledger.settle.confirmAnyway") }
            static var confirmed: String { L("ledger.settle.confirmed") }
            static var heading: String { L("ledger.settle.heading") }
            static func line(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.settle.line", a1, a2) }
            static func markFor(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.markFor", a1) }
            static func markForHint(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.markForHint", a1) }
            static func markForLeftHint(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.markForLeftHint", a1) }
            static var markSent: String { L("ledger.settle.markSent") }
            static var marked: String { L("ledger.settle.marked") }
            static var none: String { L("ledger.settle.none") }
            static func oneStep(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.oneStep", a1) }
            static func oneStepLeft(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.oneStepLeft", a1) }
            static var sent: String { L("ledger.settle.sent") }
            static var settled: String { L("ledger.settle.settled") }
            static func theirs(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.theirs", a1) }
            enum toast {
                static subscript(_ key: String) -> String { L("ledger.settle.toast.\(key)") }
                static var cancel: String { L("ledger.settle.toast.cancel") }
                static var cancelForbidden: String { L("ledger.settle.toast.cancelForbidden") }
                static var confirm: String { L("ledger.settle.toast.confirm") }
                static var mark: String { L("ledger.settle.toast.mark") }
                static var markDone: String { L("ledger.settle.toast.markDone") }
                static func markFor(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.toast.markFor", a1) }
            }
            static func waitConfirm(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.waitConfirm", a1) }
            static func waitMark(_ a1: some CustomStringConvertible) -> String { L("ledger.settle.waitMark", a1) }
        }
        enum sheet {
            static subscript(_ key: String) -> String { L("ledger.sheet.\(key)") }
            static var add: String { L("ledger.sheet.add") }
            static var addTitle: String { L("ledger.sheet.addTitle") }
            static var adding: String { L("ledger.sheet.adding") }
            static var alreadySent: String { L("ledger.sheet.alreadySent") }
            static var amount: String { L("ledger.sheet.amount") }
            static func amountInvalid(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.amountInvalid", a1) }
            static var amountRequired: String { L("ledger.sheet.amountRequired") }
            static var category: String { L("ledger.sheet.category") }
            static var categoryNone: String { L("ledger.sheet.categoryNone") }
            static func charged(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.charged", a1) }
            static var chargedHint: String { L("ledger.sheet.chargedHint") }
            static var chargedInvalid: String { L("ledger.sheet.chargedInvalid") }
            static var currency: String { L("ledger.sheet.currency") }
            static var date: String { L("ledger.sheet.date") }
            static var dateRequired: String { L("ledger.sheet.dateRequired") }
            static var delete: String { L("ledger.sheet.delete") }
            static var deleteAnyway: String { L("ledger.sheet.deleteAnyway") }
            static var description: String { L("ledger.sheet.description") }
            static var descriptionHint: String { L("ledger.sheet.descriptionHint") }
            static var descriptionTooLong: String { L("ledger.sheet.descriptionTooLong") }
            static var editTitle: String { L("ledger.sheet.editTitle") }
            static func equalPreview(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.sheet.equalPreview", a1, a2) }
            static func equalPreviewUneven(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("ledger.sheet.equalPreviewUneven", a1, a2, a3) }
            static var estimate: String { L("ledger.sheet.estimate") }
            static func estimateHint(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.estimateHint", a1) }
            static var estimateInvalid: String { L("ledger.sheet.estimateInvalid") }
            static var exactEven: String { L("ledger.sheet.exactEven") }
            static var exactHint: String { L("ledger.sheet.exactHint") }
            static func exactLabel(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.exactLabel", a1) }
            static var exactMismatch: String { L("ledger.sheet.exactMismatch") }
            static func exactOver(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.exactOver", a1) }
            static func exactShort(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.exactShort", a1) }
            static func firstPays(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.sheet.firstPays", a1, a2) }
            static var less: String { L("ledger.sheet.less") }
            static var method: String { L("ledger.sheet.method") }
            static var methodHint: String { L("ledger.sheet.methodHint") }
            static var methodTooLong: String { L("ledger.sheet.methodTooLong") }
            enum modes {
                static subscript(_ key: String) -> String { L("ledger.sheet.modes.\(key)") }
                static var equal: String { L("ledger.sheet.modes.equal") }
                static var exact: String { L("ledger.sheet.modes.exact") }
                static var personal: String { L("ledger.sheet.modes.personal") }
                static var shares: String { L("ledger.sheet.modes.shares") }
                static var subset: String { L("ledger.sheet.modes.subset") }
            }
            static var more: String { L("ledger.sheet.more") }
            static var noChange: String { L("ledger.sheet.noChange") }
            static func noRate(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.noRate", a1) }
            static var passport: String { L("ledger.sheet.passport") }
            static var passportHint: String { L("ledger.sheet.passportHint") }
            static var payer: String { L("ledger.sheet.payer") }
            static func payerYou(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.payerYou", a1) }
            static var personalHint: String { L("ledger.sheet.personalHint") }
            static var personalPayer: String { L("ledger.sheet.personalPayer") }
            static var purchaseDate: String { L("ledger.sheet.purchaseDate") }
            enum quick {
                static subscript(_ key: String) -> String { L("ledger.sheet.quick.\(key)") }
                static var currencies: String { L("ledger.sheet.quick.currencies") }
                static var dateHint: String { L("ledger.sheet.quick.dateHint") }
                static func descriptionPlaceholder(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.quick.descriptionPlaceholder", a1) }
                static var descriptionPlaceholderNone: String { L("ledger.sheet.quick.descriptionPlaceholderNone") }
                static var fixErrors: String { L("ledger.sheet.quick.fixErrors") }
                static var lessLabel: String { L("ledger.sheet.quick.lessLabel") }
                static var linked: String { L("ledger.sheet.quick.linked") }
                static var more: String { L("ledger.sheet.quick.more") }
                static func moreDate(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.quick.moreDate", a1) }
                static var moreSummary: String { L("ledger.sheet.quick.moreSummary") }
                static var otherCurrency: String { L("ledger.sheet.quick.otherCurrency") }
                static var otherCurrencyNone: String { L("ledger.sheet.quick.otherCurrencyNone") }
                static var payers: String { L("ledger.sheet.quick.payers") }
                static var receipt: String { L("ledger.sheet.quick.receipt") }
                static func receiptPicked(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.quick.receiptPicked", a1) }
                static var receiptRemove: String { L("ledger.sheet.quick.receiptRemove") }
                static var receiptRetake: String { L("ledger.sheet.quick.receiptRetake") }
                static var receiptShort: String { L("ledger.sheet.quick.receiptShort") }
                static var sharers: String { L("ledger.sheet.quick.sharers") }
                static var sharersHint: String { L("ledger.sheet.quick.sharersHint") }
                static func splitElsewhere(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.quick.splitElsewhere", a1) }
                static var splitMode: String { L("ledger.sheet.quick.splitMode") }
            }
            static var readOnly: String { L("ledger.sheet.readOnly") }
            static var save: String { L("ledger.sheet.save") }
            enum saved {
                static subscript(_ key: String) -> String { L("ledger.sheet.saved.\(key)") }
                static var again: String { L("ledger.sheet.saved.again") }
                static var done: String { L("ledger.sheet.saved.done") }
                static func line(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.sheet.saved.line", a1, a2) }
                static var receiptDone: String { L("ledger.sheet.saved.receiptDone") }
                static func receiptFailed(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.saved.receiptFailed", a1) }
                static var receiptRetry: String { L("ledger.sheet.saved.receiptRetry") }
                static var receiptUploading: String { L("ledger.sheet.saved.receiptUploading") }
                static var title: String { L("ledger.sheet.saved.title") }
                static var undo: String { L("ledger.sheet.saved.undo") }
            }
            static var saving: String { L("ledger.sheet.saving") }
            static var secondAmount: String { L("ledger.sheet.secondAmount") }
            static var secondAmountInvalid: String { L("ledger.sheet.secondAmountInvalid") }
            static var secondPayer: String { L("ledger.sheet.secondPayer") }
            static var secondPayerNone: String { L("ledger.sheet.secondPayerNone") }
            static var secondPayerSame: String { L("ledger.sheet.secondPayerSame") }
            static var sharesHint: String { L("ledger.sheet.sharesHint") }
            static var sharesInvalid: String { L("ledger.sheet.sharesInvalid") }
            static func sharesLabel(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.sharesLabel", a1) }
            static func sharesPreview(_ a1: some CustomStringConvertible) -> String { L("ledger.sheet.sharesPreview", a1) }
            static var sharesRequired: String { L("ledger.sheet.sharesRequired") }
            static var split: String { L("ledger.sheet.split") }
            static var stillSending: String { L("ledger.sheet.stillSending") }
            static var store: String { L("ledger.sheet.store") }
            static var storeRequired: String { L("ledger.sheet.storeRequired") }
            static var storeTooLong: String { L("ledger.sheet.storeTooLong") }
            static var subsetHint: String { L("ledger.sheet.subsetHint") }
            static var subsetRequired: String { L("ledger.sheet.subsetRequired") }
            static var taxIncluded: String { L("ledger.sheet.taxIncluded") }
            static var taxIncludedRequired: String { L("ledger.sheet.taxIncludedRequired") }
            static var taxRate: String { L("ledger.sheet.taxRate") }
            enum taxRates {
                static subscript(_ key: String) -> String { L("ledger.sheet.taxRates.\(key)") }
                enum _0 {
                    static subscript(_ key: String) -> String { L("ledger.sheet.taxRates.0.\(key)") }
                }
            }
            static var taxRefund: String { L("ledger.sheet.taxRefund") }
            static var taxRefundHint: String { L("ledger.sheet.taxRefundHint") }
            static func theirs(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("ledger.sheet.theirs", a1, a2) }
            enum toast {
                static subscript(_ key: String) -> String { L("ledger.sheet.toast.\(key)") }
                static var create: String { L("ledger.sheet.toast.create") }
                static var delete: String { L("ledger.sheet.toast.delete") }
                static var edit: String { L("ledger.sheet.toast.edit") }
            }
            static var useComputed: String { L("ledger.sheet.useComputed") }
            static var viewTitle: String { L("ledger.sheet.viewTitle") }
            static var visibilityFixed: String { L("ledger.sheet.visibilityFixed") }
        }
        enum summary {
            static subscript(_ key: String) -> String { L("ledger.summary.\(key)") }
            static var empty: String { L("ledger.summary.empty") }
            static var even: String { L("ledger.summary.even") }
            static var fixRates: String { L("ledger.summary.fixRates") }
            static func iOwe(_ a1: some CustomStringConvertible) -> String { L("ledger.summary.iOwe", a1) }
            static var label: String { L("ledger.summary.label") }
            static func othersOweMe(_ a1: some CustomStringConvertible) -> String { L("ledger.summary.othersOweMe", a1) }
            static var payable: String { L("ledger.summary.payable") }
            static var receivable: String { L("ledger.summary.receivable") }
            static var settled: String { L("ledger.summary.settled") }
            static var settledBody: String { L("ledger.summary.settledBody") }
            static func spent(_ a1: some CustomStringConvertible) -> String { L("ledger.summary.spent", a1) }
            static func unconverted(_ a1: some CustomStringConvertible) -> String { L("ledger.summary.unconverted", a1) }
        }
        static var title: String { L("ledger.title") }
        static var toTaxRefunds: String { L("ledger.toTaxRefunds") }
    }
    enum loginErrorCopy {
        static subscript(_ key: String) -> String { L("loginErrorCopy.\(key)") }
        enum codes {
            static subscript(_ key: String) -> String { L("loginErrorCopy.codes.\(key)") }
            static var authorization_failed: String { L("loginErrorCopy.codes.authorization_failed") }
            static var server_error: String { L("loginErrorCopy.codes.server_error") }
            static var temporarily_unavailable: String { L("loginErrorCopy.codes.temporarily_unavailable") }
        }
        static var other: String { L("loginErrorCopy.other") }
    }
    enum nav {
        static subscript(_ key: String) -> String { L("nav.\(key)") }
        static var album: String { L("nav.album") }
        static var book: String { L("nav.book") }
        static var itinerary: String { L("nav.itinerary") }
        static var label: String { L("nav.label") }
        static var ledger: String { L("nav.ledger") }
        static var today: String { L("nav.today") }
    }
    enum newBook {
        static subscript(_ key: String) -> String { L("newBook.\(key)") }
        enum currencies {
            static subscript(_ key: String) -> String { L("newBook.currencies.\(key)") }
            static var CNY: String { L("newBook.currencies.CNY") }
            static var EUR: String { L("newBook.currencies.EUR") }
            static var GBP: String { L("newBook.currencies.GBP") }
            static var HKD: String { L("newBook.currencies.HKD") }
            static var JPY: String { L("newBook.currencies.JPY") }
            static var KRW: String { L("newBook.currencies.KRW") }
            static var SGD: String { L("newBook.currencies.SGD") }
            static var THB: String { L("newBook.currencies.THB") }
            static var TWD: String { L("newBook.currencies.TWD") }
            static var USD: String { L("newBook.currencies.USD") }
        }
        enum errors {
            static subscript(_ key: String) -> String { L("newBook.errors.\(key)") }
            static var endBeforeStart: String { L("newBook.errors.endBeforeStart") }
            static var endRequired: String { L("newBook.errors.endRequired") }
            static var nameDuplicate: String { L("newBook.errors.nameDuplicate") }
            static var nameRequired: String { L("newBook.errors.nameRequired") }
            static var nameTooLong: String { L("newBook.errors.nameTooLong") }
            static var startRequired: String { L("newBook.errors.startRequired") }
            static var titleRequired: String { L("newBook.errors.titleRequired") }
            static var titleTooLong: String { L("newBook.errors.titleTooLong") }
            static var tooLong: String { L("newBook.errors.tooLong") }
            static var tooMany: String { L("newBook.errors.tooMany") }
        }
        enum form {
            static subscript(_ key: String) -> String { L("newBook.form.\(key)") }
            static var addCompanion: String { L("newBook.form.addCompanion") }
            static func companionLabel(_ a1: some CustomStringConvertible) -> String { L("newBook.form.companionLabel", a1) }
            static var companionsEmpty: String { L("newBook.form.companionsEmpty") }
            static var companionsHeading: String { L("newBook.form.companionsHeading") }
            static var companionsHint: String { L("newBook.form.companionsHint") }
            static var datesLegend: String { L("newBook.form.datesLegend") }
            static var endLabel: String { L("newBook.form.endLabel") }
            static var heading: String { L("newBook.form.heading") }
            static var localHint: String { L("newBook.form.localHint") }
            static var localLabel: String { L("newBook.form.localLabel") }
            static var more: String { L("newBook.form.more") }
            static func removeCompanion(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("newBook.form.removeCompanion", a1, a2) }
            static var settleHint: String { L("newBook.form.settleHint") }
            static var settleLabel: String { L("newBook.form.settleLabel") }
            static var startLabel: String { L("newBook.form.startLabel") }
            static var submit: String { L("newBook.form.submit") }
            static var submitting: String { L("newBook.form.submitting") }
            static var timezoneHint: String { L("newBook.form.timezoneHint") }
            static var timezoneLabel: String { L("newBook.form.timezoneLabel") }
            static var titleLabel: String { L("newBook.form.titleLabel") }
            static var titlePlaceholder: String { L("newBook.form.titlePlaceholder") }
        }
        static var lead: String { L("newBook.lead") }
        static var login: String { L("newBook.login") }
        static var needLogin: String { L("newBook.needLogin") }
        enum next {
            static subscript(_ key: String) -> String { L("newBook.next.\(key)") }
            enum ai {
                static subscript(_ key: String) -> String { L("newBook.next.ai.\(key)") }
                static var body: String { L("newBook.next.ai.body") }
                static var copied: String { L("newBook.next.ai.copied") }
                static var copy: String { L("newBook.next.ai.copy") }
                static var copyFailed: String { L("newBook.next.ai.copyFailed") }
                static func prompt(_ a1: some CustomStringConvertible) -> String { L("newBook.next.ai.prompt", a1) }
                static var promptLabel: String { L("newBook.next.ai.promptLabel") }
                static var safety: String { L("newBook.next.ai.safety") }
                static var tag: String { L("newBook.next.ai.tag") }
                static var title: String { L("newBook.next.ai.title") }
            }
            static var empty: String { L("newBook.next.empty") }
            static var enter: String { L("newBook.next.enter") }
            static var eyebrow: String { L("newBook.next.eyebrow") }
            static var heading: String { L("newBook.next.heading") }
            enum manual {
                static subscript(_ key: String) -> String { L("newBook.next.manual.\(key)") }
                static func body(_ a1: some CustomStringConvertible) -> String { L("newBook.next.manual.body", a1) }
                static var `open`: String { L("newBook.next.manual.open") }
                static var title: String { L("newBook.next.manual.title") }
            }
            static var mix: String { L("newBook.next.mix") }
            static func summary(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("newBook.next.summary", a1, a2) }
        }
        enum timezones {
            static subscript(_ key: String) -> String { L("newBook.timezones.\(key)") }
        }
        static var title: String { L("newBook.title") }
    }
    enum offline {
        static subscript(_ key: String) -> String { L("offline.\(key)") }
        static var loggedOutPending: String { L("offline.loggedOutPending") }
        enum logout {
            static subscript(_ key: String) -> String { L("offline.logout.\(key)") }
            static var cancel: String { L("offline.logout.cancel") }
            static var confirm: String { L("offline.logout.confirm") }
            static func warn(_ a1: some CustomStringConvertible) -> String { L("offline.logout.warn", a1) }
        }
        static var needsNetwork: String { L("offline.needsNetwork") }
        static var notSaved: String { L("offline.notSaved") }
    }
    enum offlineMore {
        static subscript(_ key: String) -> String { L("offlineMore.\(key)") }
        enum outbox {
            static subscript(_ key: String) -> String { L("offlineMore.outbox.\(key)") }
            static var checkBody: String { L("offlineMore.outbox.checkBody") }
            static var close: String { L("offlineMore.outbox.close") }
            static var discard: String { L("offlineMore.outbox.discard") }
            static var discardReceipt: String { L("offlineMore.outbox.discardReceipt") }
            static var edit: String { L("offlineMore.outbox.edit") }
            static func failedBody(_ a1: some CustomStringConvertible) -> String { L("offlineMore.outbox.failedBody", a1) }
            static var heading: String { L("offlineMore.outbox.heading") }
            static func `open`(_ a1: some CustomStringConvertible) -> String { L("offlineMore.outbox.open", a1) }
            static var queuedBody: String { L("offlineMore.outbox.queuedBody") }
            static var queuedTitle: String { L("offlineMore.outbox.queuedTitle") }
            static func receiptFailed(_ a1: some CustomStringConvertible) -> String { L("offlineMore.outbox.receiptFailed", a1) }
            static var receiptQueued: String { L("offlineMore.outbox.receiptQueued") }
            static var receiptTooBig: String { L("offlineMore.outbox.receiptTooBig") }
            static var sendAnyway: String { L("offlineMore.outbox.sendAnyway") }
            static var sheetTitle: String { L("offlineMore.outbox.sheetTitle") }
            static func summaryEstimate(_ a1: some CustomStringConvertible) -> String { L("offlineMore.outbox.summaryEstimate", a1) }
            static func summaryNote(_ a1: some CustomStringConvertible) -> String { L("offlineMore.outbox.summaryNote", a1) }
            enum tag {
                static subscript(_ key: String) -> String { L("offlineMore.outbox.tag.\(key)") }
                static var check: String { L("offlineMore.outbox.tag.check") }
                static var failed: String { L("offlineMore.outbox.tag.failed") }
                static var sending: String { L("offlineMore.outbox.tag.sending") }
                static var waiting: String { L("offlineMore.outbox.tag.waiting") }
            }
            static var undo: String { L("offlineMore.outbox.undo") }
            static var waitingBody: String { L("offlineMore.outbox.waitingBody") }
        }
        enum status {
            static subscript(_ key: String) -> String { L("offlineMore.status.\(key)") }
            static var login: String { L("offlineMore.status.login") }
            static var needsLogin: String { L("offlineMore.status.needsLogin") }
            static var offline: String { L("offlineMore.status.offline") }
            static var offlineReading: String { L("offlineMore.status.offlineReading") }
            static func pending(_ a1: some CustomStringConvertible) -> String { L("offlineMore.status.pending", a1) }
            static var syncNow: String { L("offlineMore.status.syncNow") }
            static var syncing: String { L("offlineMore.status.syncing") }
        }
        enum unreachable {
            static subscript(_ key: String) -> String { L("offlineMore.unreachable.\(key)") }
            static var body: String { L("offlineMore.unreachable.body") }
            static var busy: String { L("offlineMore.unreachable.busy") }
            static var discard: String { L("offlineMore.unreachable.discard") }
            static func discardOf(_ a1: some CustomStringConvertible) -> String { L("offlineMore.unreachable.discardOf", a1) }
            static var discarded: String { L("offlineMore.unreachable.discarded") }
            static var heading: String { L("offlineMore.unreachable.heading") }
            static func line(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("offlineMore.unreachable.line", a1, a2) }
            static var someBook: String { L("offlineMore.unreachable.someBook") }
        }
        enum update {
            static subscript(_ key: String) -> String { L("offlineMore.update.\(key)") }
            static var reload: String { L("offlineMore.update.reload") }
            static var text: String { L("offlineMore.update.text") }
        }
        enum voucher {
            static subscript(_ key: String) -> String { L("offlineMore.voucher.\(key)") }
            static var notSaved: String { L("offlineMore.voucher.notSaved") }
            static var saved: String { L("offlineMore.voucher.saved") }
        }
    }
    enum peopleMore {
        static subscript(_ key: String) -> String { L("peopleMore.\(key)") }
        enum leftBook {
            static subscript(_ key: String) -> String { L("peopleMore.leftBook.\(key)") }
            static var body: String { L("peopleMore.leftBook.body") }
            static var gone: String { L("peopleMore.leftBook.gone") }
            static func heading(_ a1: some CustomStringConvertible) -> String { L("peopleMore.leftBook.heading", a1) }
            static func line(_ a1: some CustomStringConvertible) -> String { L("peopleMore.leftBook.line", a1) }
            static var someone: String { L("peopleMore.leftBook.someone") }
            static var waiting: String { L("peopleMore.leftBook.waiting") }
            static var withdraw: String { L("peopleMore.leftBook.withdraw") }
            static func withdrawFor(_ a1: some CustomStringConvertible) -> String { L("peopleMore.leftBook.withdrawFor", a1) }
            static var withdrawn: String { L("peopleMore.leftBook.withdrawn") }
            static var withdrawnToast: String { L("peopleMore.leftBook.withdrawnToast") }
        }
        enum members {
            static subscript(_ key: String) -> String { L("peopleMore.members.\(key)") }
            static var leaveLastBody: String { L("peopleMore.members.leaveLastBody") }
            static func leaveOpenMarks(_ a1: some CustomStringConvertible) -> String { L("peopleMore.members.leaveOpenMarks", a1) }
            static func leaveUnsent(_ a1: some CustomStringConvertible) -> String { L("peopleMore.members.leaveUnsent", a1) }
            static var leftDeletedToast: String { L("peopleMore.members.leftDeletedToast") }
            static var removeUnclaimedBody: String { L("peopleMore.members.removeUnclaimedBody") }
            static var removeUnclaimedConfirm: String { L("peopleMore.members.removeUnclaimedConfirm") }
            static func removedUnclaimed(_ a1: some CustomStringConvertible) -> String { L("peopleMore.members.removedUnclaimed", a1) }
        }
        static var nameInvalid: String { L("peopleMore.nameInvalid") }
        enum settle {
            static subscript(_ key: String) -> String { L("peopleMore.settle.\(key)") }
            static func alreadySent(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("peopleMore.settle.alreadySent", a1, a2) }
            static var alreadySentTitle: String { L("peopleMore.settle.alreadySentTitle") }
            static func cancelFor(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.cancelFor", a1) }
            static func cancelForHint(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.cancelForHint", a1) }
            static var cancelOneStepHint: String { L("peopleMore.settle.cancelOneStepHint") }
            static var cancelReceived: String { L("peopleMore.settle.cancelReceived") }
            static var cancelReceivedHint: String { L("peopleMore.settle.cancelReceivedHint") }
            static func confirmFor(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.confirmFor", a1) }
            static func confirmForHint(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.confirmForHint", a1) }
            static func confirmForUnclaimedHint(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.confirmForUnclaimedHint", a1) }
            static var dismiss: String { L("peopleMore.settle.dismiss") }
            static var received: String { L("peopleMore.settle.received") }
            static func receivedHint(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.receivedHint", a1) }
            static var seeAlreadySent: String { L("peopleMore.settle.seeAlreadySent") }
            static func toastCancelFor(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.toastCancelFor", a1) }
            static var toastCancelReceived: String { L("peopleMore.settle.toastCancelReceived") }
            static func toastConfirmFor(_ a1: some CustomStringConvertible) -> String { L("peopleMore.settle.toastConfirmFor", a1) }
            static var toastReceived: String { L("peopleMore.settle.toastReceived") }
            static var toastReceivedConfirmed: String { L("peopleMore.settle.toastReceivedConfirmed") }
        }
    }
    enum phase {
        static subscript(_ key: String) -> String { L("phase.\(key)") }
        static var after: String { L("phase.after") }
        static var before: String { L("phase.before") }
        static var during: String { L("phase.during") }
    }
    enum photos {
        static subscript(_ key: String) -> String { L("photos.\(key)") }
        static func all(_ a1: some CustomStringConvertible) -> String { L("photos.all", a1) }
        static var coverAbout: String { L("photos.coverAbout") }
        static func coverAlt(_ a1: some CustomStringConvertible) -> String { L("photos.coverAlt", a1) }
        static var coverManage: String { L("photos.coverManage") }
        enum coverWords {
            static subscript(_ key: String) -> String { L("photos.coverWords.\(key)") }
            static var add: String { L("photos.coverWords.add") }
            static var addMore: String { L("photos.coverWords.addMore") }
            static var remove: String { L("photos.coverWords.remove") }
        }
        static var creditRefused: String { L("photos.creditRefused") }
        static func dayAlt(_ a1: some CustomStringConvertible) -> String { L("photos.dayAlt", a1) }
        static func full(_ a1: some CustomStringConvertible) -> String { L("photos.full", a1) }
        static var heading: String { L("photos.heading") }
        static func itemAlt(_ a1: some CustomStringConvertible) -> String { L("photos.itemAlt", a1) }
        static var loadFailed: String { L("photos.loadFailed") }
        static var makePrimary: String { L("photos.makePrimary") }
        static func makePrimaryNamed(_ a1: some CustomStringConvertible) -> String { L("photos.makePrimaryNamed", a1) }
        static func nth(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("photos.nth", a1, a2) }
        enum origin {
            static subscript(_ key: String) -> String { L("photos.origin.\(key)") }
            static var ai_generated: String { L("photos.origin.ai_generated") }
            static var external: String { L("photos.origin.external") }
            static var own: String { L("photos.origin.own") }
        }
        enum photoWords {
            static subscript(_ key: String) -> String { L("photos.photoWords.\(key)") }
            static var add: String { L("photos.photoWords.add") }
            static var addMore: String { L("photos.photoWords.addMore") }
            static var remove: String { L("photos.photoWords.remove") }
        }
        static var primary: String { L("photos.primary") }
        static func removeNamed(_ a1: some CustomStringConvertible) -> String { L("photos.removeNamed", a1) }
        static var removeShort: String { L("photos.removeShort") }
        enum rule {
            static subscript(_ key: String) -> String { L("photos.rule.\(key)") }
            static var photo_limit: String { L("photos.rule.photo_limit") }
            static var photo_origin_restricted: String { L("photos.rule.photo_origin_restricted") }
        }
        enum sheet {
            static subscript(_ key: String) -> String { L("photos.sheet.\(key)") }
            static var aiNote: String { L("photos.sheet.aiNote") }
            static var aiOnPlace: String { L("photos.sheet.aiOnPlace") }
            static var externalNote: String { L("photos.sheet.externalNote") }
            static var file: String { L("photos.sheet.file") }
            static var fileHint: String { L("photos.sheet.fileHint") }
            static var fileRequired: String { L("photos.sheet.fileRequired") }
            static var origin: String { L("photos.sheet.origin") }
            static var save: String { L("photos.sheet.save") }
            static var sourceName: String { L("photos.sheet.sourceName") }
            enum sourceNameHint {
                static subscript(_ key: String) -> String { L("photos.sheet.sourceNameHint.\(key)") }
                static var ai_generated: String { L("photos.sheet.sourceNameHint.ai_generated") }
                static var external: String { L("photos.sheet.sourceNameHint.external") }
                static var own: String { L("photos.sheet.sourceNameHint.own") }
            }
            static var sourceNameRequired: String { L("photos.sheet.sourceNameRequired") }
            static var sourceUrl: String { L("photos.sheet.sourceUrl") }
            static var sourceUrlHint: String { L("photos.sheet.sourceUrlHint") }
            static var sourceUrlInvalid: String { L("photos.sheet.sourceUrlInvalid") }
            static var sourceUrlRequired: String { L("photos.sheet.sourceUrlRequired") }
            static var titleAdd: String { L("photos.sheet.titleAdd") }
            static var titleCover: String { L("photos.sheet.titleCover") }
            static var tooLong: String { L("photos.sheet.tooLong") }
        }
        static var theirs: String { L("photos.theirs") }
        enum toast {
            static subscript(_ key: String) -> String { L("photos.toast.\(key)") }
            static var added: String { L("photos.toast.added") }
            static var primary: String { L("photos.toast.primary") }
            static var removed: String { L("photos.toast.removed") }
        }
    }
    enum placeholder {
        static subscript(_ key: String) -> String { L("placeholder.\(key)") }
        enum notFound {
            static subscript(_ key: String) -> String { L("placeholder.notFound.\(key)") }
            static var body: String { L("placeholder.notFound.body") }
            static var home: String { L("placeholder.notFound.home") }
            static var restore: String { L("placeholder.notFound.restore") }
            static var title: String { L("placeholder.notFound.title") }
        }
    }
    enum route {
        static subscript(_ key: String) -> String { L("route.\(key)") }
        static var addLeg: String { L("route.addLeg") }
        static func addLegFor(_ a1: some CustomStringConvertible) -> String { L("route.addLegFor", a1) }
        static var back: String { L("route.back") }
        static var editLeg: String { L("route.editLeg") }
        static func editLegFor(_ a1: some CustomStringConvertible) -> String { L("route.editLegFor", a1) }
        static var empty: String { L("route.empty") }
        static var hint: String { L("route.hint") }
        static func legBetween(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.legBetween", a1, a2) }
        enum legEditor {
            static subscript(_ key: String) -> String { L("route.legEditor.\(key)") }
            static func cost(_ a1: some CustomStringConvertible) -> String { L("route.legEditor.cost", a1) }
            static var costInvalid: String { L("route.legEditor.costInvalid") }
            static var costScope: String { L("route.legEditor.costScope") }
            static var delete: String { L("route.legEditor.delete") }
            static var deleted: String { L("route.legEditor.deleted") }
            static var line: String { L("route.legEditor.line") }
            static var lineHint: String { L("route.legEditor.lineHint") }
            static var lineTooLong: String { L("route.legEditor.lineTooLong") }
            static var minutes: String { L("route.legEditor.minutes") }
            static var minutesInvalid: String { L("route.legEditor.minutesInvalid") }
            static var mode: String { L("route.legEditor.mode") }
            static var note: String { L("route.legEditor.note") }
            static var noteHint: String { L("route.legEditor.noteHint") }
            static var noteTooLong: String { L("route.legEditor.noteTooLong") }
            static var perPerson: String { L("route.legEditor.perPerson") }
            static var save: String { L("route.legEditor.save") }
            static var saved: String { L("route.legEditor.saved") }
            static func theirs(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.legEditor.theirs", a1, a2) }
            static var title: String { L("route.legEditor.title") }
            static var total: String { L("route.legEditor.total") }
        }
        static var navigate: String { L("route.navigate") }
        static func navigateTo(_ a1: some CustomStringConvertible) -> String { L("route.navigateTo", a1) }
        enum stay {
            static subscript(_ key: String) -> String { L("route.stay.\(key)") }
            static func checkIn(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.stay.checkIn", a1, a2) }
            static func checkOut(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.stay.checkOut", a1, a2) }
            static var label: String { L("route.stay.label") }
            static func room(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.stay.room", a1, a2) }
        }
        static var stayEnd: String { L("route.stayEnd") }
        static func stayName(_ a1: some CustomStringConvertible) -> String { L("route.stayName", a1) }
        static var stayStart: String { L("route.stayStart") }
        static func subtitle(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.subtitle", a1, a2) }
        enum ticket {
            static subscript(_ key: String) -> String { L("route.ticket.\(key)") }
            static func book(_ a1: some CustomStringConvertible) -> String { L("route.ticket.book", a1) }
            static var bookedToast: String { L("route.ticket.bookedToast") }
            static func by(_ a1: some CustomStringConvertible) -> String { L("route.ticket.by", a1) }
            static var farePerPerson: String { L("route.ticket.farePerPerson") }
            static func fillIn(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible, _ a5: some CustomStringConvertible) -> String { L("route.ticket.fillIn", a1, a2, a3, a4, a5) }
            static var label: String { L("route.ticket.label") }
            static var markAnyway: String { L("route.ticket.markAnyway") }
            static var markBooked: String { L("route.ticket.markBooked") }
            static func pax(_ a1: some CustomStringConvertible) -> String { L("route.ticket.pax", a1) }
            static func reservation(_ a1: some CustomStringConvertible) -> String { L("route.ticket.reservation", a1) }
            static func route(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.ticket.route", a1, a2) }
            static func seats(_ a1: some CustomStringConvertible) -> String { L("route.ticket.seats", a1) }
            static func service(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.ticket.service", a1, a2) }
            enum status {
                static subscript(_ key: String) -> String { L("route.ticket.status.\(key)") }
                static var booked: String { L("route.ticket.status.booked") }
                static var dropped: String { L("route.ticket.status.dropped") }
                static var none: String { L("route.ticket.status.none") }
                static var todo: String { L("route.ticket.status.todo") }
            }
            static func times(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("route.ticket.times", a1, a2) }
            static var unclaimed: String { L("route.ticket.unclaimed") }
        }
        static var title: String { L("route.title") }
        static var wholeDay: String { L("route.wholeDay") }
        static var wholeDayHint: String { L("route.wholeDayHint") }
    }
    enum ruleMessages {
        static subscript(_ key: String) -> String { L("ruleMessages.\(key)") }
        static var already_confirmed: String { L("ruleMessages.already_confirmed") }
        static var already_exists: String { L("ruleMessages.already_exists") }
        static var amount_out_of_range: String { L("ruleMessages.amount_out_of_range") }
        static var attachment_already_filed: String { L("ruleMessages.attachment_already_filed") }
        static var attachment_limit: String { L("ruleMessages.attachment_limit") }
        static var booking_already_claimed: String { L("ruleMessages.booking_already_claimed") }
        static var booking_payment_required: String { L("ruleMessages.booking_payment_required") }
        static var candidate_limit: String { L("ruleMessages.candidate_limit") }
        static var candidate_selected: String { L("ruleMessages.candidate_selected") }
        static var candidate_type: String { L("ruleMessages.candidate_type") }
        static var change_set_not_appendable: String { L("ruleMessages.change_set_not_appendable") }
        static var date_outside_book: String { L("ruleMessages.date_outside_book") }
        static var day_item_limit: String { L("ruleMessages.day_item_limit") }
        static var expense_visibility_fixed: String { L("ruleMessages.expense_visibility_fixed") }
        static var idempotency_key_reused: String { L("ruleMessages.idempotency_key_reused") }
        static var invalid_date_range: String { L("ruleMessages.invalid_date_range") }
        static var invalid_leg_endpoints: String { L("ruleMessages.invalid_leg_endpoints") }
        static var invalid_move_target: String { L("ruleMessages.invalid_move_target") }
        static var invalid_refund_transition: String { L("ruleMessages.invalid_refund_transition") }
        static var invalid_time_range: String { L("ruleMessages.invalid_time_range") }
        static var item_type_details_mismatch: String { L("ruleMessages.item_type_details_mismatch") }
        static var item_undecided: String { L("ruleMessages.item_undecided") }
        static var member_already_claimed: String { L("ruleMessages.member_already_claimed") }
        static var member_limit: String { L("ruleMessages.member_limit") }
        static var member_name_taken: String { L("ruleMessages.member_name_taken") }
        static var no_final: String { L("ruleMessages.no_final") }
        static var no_pending_request: String { L("ruleMessages.no_pending_request") }
        static var not_applied: String { L("ruleMessages.not_applied") }
        static var not_held: String { L("ruleMessages.not_held") }
        static var not_sent: String { L("ruleMessages.not_sent") }
        static var payers_total: String { L("ruleMessages.payers_total") }
        static var pending_request_exists: String { L("ruleMessages.pending_request_exists") }
        static var personal_is_mine: String { L("ruleMessages.personal_is_mine") }
        static var photo_limit: String { L("ruleMessages.photo_limit") }
        static var photo_origin_restricted: String { L("ruleMessages.photo_origin_restricted") }
        static var receipt_exceeds_balance: String { L("ruleMessages.receipt_exceeds_balance") }
        static var refunded_amount_required: String { L("ruleMessages.refunded_amount_required") }
        static var settle_currency_locked: String { L("ruleMessages.settle_currency_locked") }
        static var split_total: String { L("ruleMessages.split_total") }
        static var storage_quota_exceeded: String { L("ruleMessages.storage_quota_exceeded") }
        static var tax_included_exceeds_amount: String { L("ruleMessages.tax_included_exceeds_amount") }
        static var tax_refund_exceeds_included: String { L("ruleMessages.tax_refund_exceeds_included") }
    }
    enum settings {
        static subscript(_ key: String) -> String { L("settings.\(key)") }
        enum archive {
            static subscript(_ key: String) -> String { L("settings.archive.\(key)") }
            static var archive: String { L("settings.archive.archive") }
            static var archived: String { L("settings.archive.archived") }
            static var body: String { L("settings.archive.body") }
            static var heading: String { L("settings.archive.heading") }
            static var unarchive: String { L("settings.archive.unarchive") }
            static var unarchived: String { L("settings.archive.unarchived") }
        }
        static var back: String { L("settings.back") }
        enum deletion {
            static subscript(_ key: String) -> String { L("settings.deletion.\(key)") }
            static var approve: String { L("settings.deletion.approve") }
            static var body: String { L("settings.deletion.body") }
            static var bodyAlone: String { L("settings.deletion.bodyAlone") }
            static var cancel: String { L("settings.deletion.cancel") }
            static var cancelled: String { L("settings.deletion.cancelled") }
            static var confirm: String { L("settings.deletion.confirm") }
            static var confirmAlone: String { L("settings.deletion.confirmAlone") }
            static func confirmTitle(_ a1: some CustomStringConvertible) -> String { L("settings.deletion.confirmTitle", a1) }
            static var deleted: String { L("settings.deletion.deleted") }
            static var heading: String { L("settings.deletion.heading") }
            static func pending(_ a1: some CustomStringConvertible) -> String { L("settings.deletion.pending", a1) }
            static var pendingMine: String { L("settings.deletion.pendingMine") }
            static var request: String { L("settings.deletion.request") }
            static var requested: String { L("settings.deletion.requested") }
        }
        enum invite {
            static subscript(_ key: String) -> String { L("settings.invite.\(key)") }
            static var closed: String { L("settings.invite.closed") }
            static var heading: String { L("settings.invite.heading") }
            static var off: String { L("settings.invite.off") }
            static var on: String { L("settings.invite.on") }
            static var opened: String { L("settings.invite.opened") }
            static var rotate: String { L("settings.invite.rotate") }
            static var rotateHint: String { L("settings.invite.rotateHint") }
            static var rotated: String { L("settings.invite.rotated") }
            static var `switch`: String { L("settings.invite.switch") }
            static var url: String { L("settings.invite.url") }
        }
        enum members {
            static subscript(_ key: String) -> String { L("settings.members.\(key)") }
            static var add: String { L("settings.members.add") }
            static var addHint: String { L("settings.members.addHint") }
            static var addLabel: String { L("settings.members.addLabel") }
            static var added: String { L("settings.members.added") }
            static var approve: String { L("settings.members.approve") }
            static var approved: String { L("settings.members.approved") }
            static var cancel: String { L("settings.members.cancel") }
            static var cancelled: String { L("settings.members.cancelled") }
            static var gone: String { L("settings.members.gone") }
            static var heading: String { L("settings.members.heading") }
            static var intro: String { L("settings.members.intro") }
            static var leave: String { L("settings.members.leave") }
            static var leaveBody: String { L("settings.members.leaveBody") }
            static var leaveConfirm: String { L("settings.members.leaveConfirm") }
            static var leaveTitle: String { L("settings.members.leaveTitle") }
            static func leaveUnsettled(_ a1: some CustomStringConvertible) -> String { L("settings.members.leaveUnsettled", a1) }
            static var left: String { L("settings.members.left") }
            static var leftToast: String { L("settings.members.leftToast") }
            static var nameLabel: String { L("settings.members.nameLabel") }
            static var nameRequired: String { L("settings.members.nameRequired") }
            static var nameTooLong: String { L("settings.members.nameTooLong") }
            static var onlyTwo: String { L("settings.members.onlyTwo") }
            static func pending(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("settings.members.pending", a1, a2) }
            static func pendingAboutMe(_ a1: some CustomStringConvertible) -> String { L("settings.members.pendingAboutMe", a1) }
            static func pendingMine(_ a1: some CustomStringConvertible) -> String { L("settings.members.pendingMine", a1) }
            static var pendingTag: String { L("settings.members.pendingTag") }
            static var remove: String { L("settings.members.remove") }
            static var removeBody: String { L("settings.members.removeBody") }
            static var removeConfirm: String { L("settings.members.removeConfirm") }
            static func removeFor(_ a1: some CustomStringConvertible) -> String { L("settings.members.removeFor", a1) }
            static var removeRequested: String { L("settings.members.removeRequested") }
            static func removeTitle(_ a1: some CustomStringConvertible) -> String { L("settings.members.removeTitle", a1) }
            static var removed: String { L("settings.members.removed") }
            static var rename: String { L("settings.members.rename") }
            static func renameFor(_ a1: some CustomStringConvertible) -> String { L("settings.members.renameFor", a1) }
            static var renameTitle: String { L("settings.members.renameTitle") }
            static var renamed: String { L("settings.members.renamed") }
            static var unclaimed: String { L("settings.members.unclaimed") }
            static var you: String { L("settings.members.you") }
        }
        enum name {
            static subscript(_ key: String) -> String { L("settings.name.\(key)") }
            static var heading: String { L("settings.name.heading") }
            static var label: String { L("settings.name.label") }
            static var required: String { L("settings.name.required") }
            static var save: String { L("settings.name.save") }
            static var saved: String { L("settings.name.saved") }
            static var tooLong: String { L("settings.name.tooLong") }
        }
        static func theirsName(_ a1: some CustomStringConvertible) -> String { L("settings.theirsName", a1) }
        static var title: String { L("settings.title") }
    }
    enum taxRefunds {
        static subscript(_ key: String) -> String { L("taxRefunds.\(key)") }
        static var anyway: String { L("taxRefunds.anyway") }
        enum departure {
            static subscript(_ key: String) -> String { L("taxRefunds.departure.\(key)") }
            static func bring(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("taxRefunds.departure.bring", a1, a2) }
            static var expect: String { L("taxRefunds.departure.expect") }
            static var heading: String { L("taxRefunds.departure.heading") }
            static var ifQualifies: String { L("taxRefunds.departure.ifQualifies") }
            static var reminder: String { L("taxRefunds.departure.reminder") }
            static func today(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.departure.today", a1) }
            static func tomorrow(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.departure.tomorrow", a1) }
        }
        static var empty: String { L("taxRefunds.empty") }
        enum group {
            static subscript(_ key: String) -> String { L("taxRefunds.group.\(key)") }
            static func estimated(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.group.estimated", a1) }
            static func heading(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.group.heading", a1) }
            static func refunded(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.group.refunded", a1) }
        }
        enum hints {
            static subscript(_ key: String) -> String { L("taxRefunds.hints.\(key)") }
            static func below_threshold(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible) -> String { L("taxRefunds.hints.below_threshold", a1, a2, a3) }
            static var consumable: String { L("taxRefunds.hints.consumable") }
            static func leave_by(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.hints.leave_by", a1) }
        }
        static var intro: String { L("taxRefunds.intro") }
        enum received {
            static subscript(_ key: String) -> String { L("taxRefunds.received.\(key)") }
            static func field(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.received.field", a1) }
            static var hint: String { L("taxRefunds.received.hint") }
            static var invalid: String { L("taxRefunds.received.invalid") }
            static var required: String { L("taxRefunds.received.required") }
            static var save: String { L("taxRefunds.received.save") }
            static var title: String { L("taxRefunds.received.title") }
            static func tooMuch(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("taxRefunds.received.tooMuch", a1, a2) }
        }
        enum row {
            static subscript(_ key: String) -> String { L("taxRefunds.row.\(key)") }
            static func actionsFor(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.row.actionsFor", a1) }
            static func bought(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("taxRefunds.row.bought", a1, a2) }
            static var customs: String { L("taxRefunds.row.customs") }
            static func expect(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.row.expect", a1) }
            static func expectIfQualifies(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.row.expectIfQualifies", a1) }
            static var failed: String { L("taxRefunds.row.failed") }
            static func got(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.row.got", a1) }
            static func method(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.row.method", a1) }
            static var noDescription: String { L("taxRefunds.row.noDescription") }
            static var personal: String { L("taxRefunds.row.personal") }
            static var received: String { L("taxRefunds.row.received") }
            static func taxIncluded(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("taxRefunds.row.taxIncluded", a1, a2) }
        }
        enum rules {
            static subscript(_ key: String) -> String { L("taxRefunds.rules.\(key)") }
            static func checked(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.rules.checked", a1) }
            static var heading: String { L("taxRefunds.rules.heading") }
            enum links {
                static subscript(_ key: String) -> String { L("taxRefunds.rules.links.\(key)") }
                enum _0 {
                    static subscript(_ key: String) -> String { L("taxRefunds.rules.links.0.\(key)") }
                    static var label: String { L("taxRefunds.rules.links.0.label") }
                    static var url: String { L("taxRefunds.rules.links.0.url") }
                }
                enum _1 {
                    static subscript(_ key: String) -> String { L("taxRefunds.rules.links.1.\(key)") }
                    static var label: String { L("taxRefunds.rules.links.1.label") }
                    static var url: String { L("taxRefunds.rules.links.1.url") }
                }
            }
            static var sources: String { L("taxRefunds.rules.sources") }
        }
        enum status {
            static subscript(_ key: String) -> String { L("taxRefunds.status.\(key)") }
            static var customs_confirmed: String { L("taxRefunds.status.customs_confirmed") }
            static var failed: String { L("taxRefunds.status.failed") }
            static var pending_customs: String { L("taxRefunds.status.pending_customs") }
            static var refunded: String { L("taxRefunds.status.refunded") }
        }
        enum summary {
            static subscript(_ key: String) -> String { L("taxRefunds.summary.\(key)") }
            static var below: String { L("taxRefunds.summary.below") }
            static func count(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("taxRefunds.summary.count", a1, a2) }
            static var inTransit: String { L("taxRefunds.summary.inTransit") }
            static var label: String { L("taxRefunds.summary.label") }
            static var mine: String { L("taxRefunds.summary.mine") }
            static var overlap: String { L("taxRefunds.summary.overlap") }
            static var scope: String { L("taxRefunds.summary.scope") }
            static var shared: String { L("taxRefunds.summary.shared") }
        }
        static func theirs(_ a1: some CustomStringConvertible) -> String { L("taxRefunds.theirs", a1) }
        static var title: String { L("taxRefunds.title") }
        enum toast {
            static subscript(_ key: String) -> String { L("taxRefunds.toast.\(key)") }
            static var customs_confirmed: String { L("taxRefunds.toast.customs_confirmed") }
            static var failed: String { L("taxRefunds.toast.failed") }
            static var refunded: String { L("taxRefunds.toast.refunded") }
        }
        enum totals {
            static subscript(_ key: String) -> String { L("taxRefunds.totals.\(key)") }
            static var customs_confirmed: String { L("taxRefunds.totals.customs_confirmed") }
            static var label: String { L("taxRefunds.totals.label") }
            static var note: String { L("taxRefunds.totals.note") }
            static var pending_customs: String { L("taxRefunds.totals.pending_customs") }
            static var refunded: String { L("taxRefunds.totals.refunded") }
        }
    }
    enum today {
        static subscript(_ key: String) -> String { L("today.\(key)") }
        enum actions {
            static subscript(_ key: String) -> String { L("today.actions.\(key)") }
            static var expense: String { L("today.actions.expense") }
            static var label: String { L("today.actions.label") }
            static var photo: String { L("today.actions.photo") }
        }
        enum after {
            static subscript(_ key: String) -> String { L("today.after.\(key)") }
            static var allClear: String { L("today.after.allClear") }
            static var bookBody: String { L("today.after.bookBody") }
            static var bookHeading: String { L("today.after.bookHeading") }
            static var confirmInLedger: String { L("today.after.confirmInLedger") }
            static var heading: String { L("today.after.heading") }
            static func phaseLine(_ a1: some CustomStringConvertible) -> String { L("today.after.phaseLine", a1) }
            static var refundsHeading: String { L("today.after.refundsHeading") }
            static var settleHeading: String { L("today.after.settleHeading") }
            static var toBook: String { L("today.after.toBook") }
            static func toConfirm(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("today.after.toConfirm", a1, a2) }
            static var toLedger: String { L("today.after.toLedger") }
            static var toRefunds: String { L("today.after.toRefunds") }
        }
        static var allBooks: String { L("today.allBooks") }
        enum attention {
            static subscript(_ key: String) -> String { L("today.attention.\(key)") }
            static var failed: String { L("today.attention.failed") }
            static var heading: String { L("today.attention.heading") }
        }
        enum bookings {
            static subscript(_ key: String) -> String { L("today.bookings.\(key)") }
            static var booked: String { L("today.bookings.booked") }
            static func bookedBy(_ a1: some CustomStringConvertible) -> String { L("today.bookings.bookedBy", a1) }
            static var bookedToast: String { L("today.bookings.bookedToast") }
            static func by(_ a1: some CustomStringConvertible) -> String { L("today.bookings.by", a1) }
            static var claim: String { L("today.bookings.claim") }
            static var claimAnyway: String { L("today.bookings.claimAnyway") }
            static var claimedToast: String { L("today.bookings.claimedToast") }
            static func dueBy(_ a1: some CustomStringConvertible) -> String { L("today.bookings.dueBy", a1) }
            static var heading: String { L("today.bookings.heading") }
            static func left(_ a1: some CustomStringConvertible) -> String { L("today.bookings.left", a1) }
            static var markAnyway: String { L("today.bookings.markAnyway") }
            static var markBooked: String { L("today.bookings.markBooked") }
            static var mine: String { L("today.bookings.mine") }
            static var none: String { L("today.bookings.none") }
            static var recordHint: String { L("today.bookings.recordHint") }
            static func seeAll(_ a1: some CustomStringConvertible) -> String { L("today.bookings.seeAll", a1) }
            static var unclaimed: String { L("today.bookings.unclaimed") }
            static var undone: String { L("today.bookings.undone") }
        }
        enum compare {
            static subscript(_ key: String) -> String { L("today.compare.\(key)") }
            static var aiOnly: String { L("today.compare.aiOnly") }
            static func finalOn(_ a1: some CustomStringConvertible) -> String { L("today.compare.finalOn", a1) }
            static var heading: String { L("today.compare.heading") }
            static var history: String { L("today.compare.history") }
            static var noFinal: String { L("today.compare.noFinal") }
            static var noFinalBody: String { L("today.compare.noFinalBody") }
            static var same: String { L("today.compare.same") }
            static var view: String { L("today.compare.view") }
        }
        static func countdown(_ a1: some CustomStringConvertible) -> String { L("today.countdown", a1) }
        enum departure {
            static subscript(_ key: String) -> String { L("today.departure.\(key)") }
            enum checks {
                static subscript(_ key: String) -> String { L("today.departure.checks.\(key)") }
                static var late_return: String { L("today.departure.checks.late_return") }
                static func long_transit(_ a1: some CustomStringConvertible) -> String { L("today.departure.checks.long_transit", a1) }
                static func tight_connection(_ a1: some CustomStringConvertible) -> String { L("today.departure.checks.tight_connection", a1) }
            }
            static var empty: String { L("today.departure.empty") }
            static func heading(_ a1: some CustomStringConvertible) -> String { L("today.departure.heading", a1) }
            static func more(_ a1: some CustomStringConvertible) -> String { L("today.departure.more", a1) }
        }
        enum during {
            static subscript(_ key: String) -> String { L("today.during.\(key)") }
            static var allDone: String { L("today.during.allDone") }
            static var bookingsHeading: String { L("today.during.bookingsHeading") }
            static func checkIn(_ a1: some CustomStringConvertible) -> String { L("today.during.checkIn", a1) }
            static func checkOut(_ a1: some CustomStringConvertible) -> String { L("today.during.checkOut", a1) }
            static func confirmation(_ a1: some CustomStringConvertible) -> String { L("today.during.confirmation", a1) }
            static func dayTitle(_ a1: some CustomStringConvertible) -> String { L("today.during.dayTitle", a1) }
            static var empty: String { L("today.during.empty") }
            static var leg: String { L("today.during.leg") }
            static var navigate: String { L("today.during.navigate") }
            static func navigateTo(_ a1: some CustomStringConvertible) -> String { L("today.during.navigateTo", a1) }
            static var next: String { L("today.during.next") }
            static var nextHeading: String { L("today.during.nextHeading") }
            static var noBookings: String { L("today.during.noBookings") }
            static var noConfirmation: String { L("today.during.noConfirmation") }
            static var noLeg: String { L("today.during.noLeg") }
            static var noStay: String { L("today.during.noStay") }
            static var noTimeNext: String { L("today.during.noTimeNext") }
            static var notBooked: String { L("today.during.notBooked") }
            static var now: String { L("today.during.now") }
            static func phaseLine(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible) -> String { L("today.during.phaseLine", a1, a2) }
            static var route: String { L("today.during.route") }
            static var seeDay: String { L("today.during.seeDay") }
            static var stayHeading: String { L("today.during.stayHeading") }
            static var timeline: String { L("today.during.timeline") }
            static var undecided: String { L("today.during.undecided") }
        }
        enum inbox {
            static subscript(_ key: String) -> String { L("today.inbox.\(key)") }
            static var askAi: String { L("today.inbox.askAi") }
            static var body: String { L("today.inbox.body") }
            static var go: String { L("today.inbox.go") }
            static func title(_ a1: some CustomStringConvertible) -> String { L("today.inbox.title", a1) }
        }
        static var invite: String { L("today.invite") }
        enum inviteSheet {
            static subscript(_ key: String) -> String { L("today.inviteSheet.\(key)") }
            static var body: String { L("today.inviteSheet.body") }
            static var closed: String { L("today.inviteSheet.closed") }
            static var title: String { L("today.inviteSheet.title") }
        }
        static func nights(_ a1: some CustomStringConvertible) -> String { L("today.nights", a1) }
        static var noCity: String { L("today.noCity") }
        static var otherPhase: String { L("today.otherPhase") }
        static func phaseLine(_ a1: some CustomStringConvertible) -> String { L("today.phaseLine", a1) }
        static var settings: String { L("today.settings") }
        static var settingsLabel: String { L("today.settingsLabel") }
        static func summary(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible) -> String { L("today.summary", a1, a2, a3, a4) }
    }
    enum ui {
        static subscript(_ key: String) -> String { L("ui.\(key)") }
        enum appError {
            static subscript(_ key: String) -> String { L("ui.appError.\(key)") }
            static var body: String { L("ui.appError.body") }
            static var home: String { L("ui.appError.home") }
            static var reload: String { L("ui.appError.reload") }
            static var title: String { L("ui.appError.title") }
        }
        static func avatarLabelUnclaimed(_ a1: some CustomStringConvertible) -> String { L("ui.avatarLabelUnclaimed", a1) }
        static var dateEmpty: String { L("ui.dateEmpty") }
        static func dateFull(_ a1: some CustomStringConvertible, _ a2: some CustomStringConvertible, _ a3: some CustomStringConvertible, _ a4: some CustomStringConvertible) -> String { L("ui.dateFull", a1, a2, a3, a4) }
        static var dateStripLabel: String { L("ui.dateStripLabel") }
        enum diff {
            static subscript(_ key: String) -> String { L("ui.diff.\(key)") }
            static var add: String { L("ui.diff.add") }
            static var arrow: String { L("ui.diff.arrow") }
            static var colon: String { L("ui.diff.colon") }
            static var contextSeparator: String { L("ui.diff.contextSeparator") }
            static var modify: String { L("ui.diff.modify") }
            static var move: String { L("ui.diff.move") }
            static var remove: String { L("ui.diff.remove") }
            static var restore: String { L("ui.diff.restore") }
        }
        static var emptyDefault: String { L("ui.emptyDefault") }
        enum freshness {
            static subscript(_ key: String) -> String { L("ui.freshness.\(key)") }
            static func days(_ a1: some CustomStringConvertible) -> String { L("ui.freshness.days", a1) }
            static func hours(_ a1: some CustomStringConvertible) -> String { L("ui.freshness.hours", a1) }
            static var justNow: String { L("ui.freshness.justNow") }
            static func minutes(_ a1: some CustomStringConvertible) -> String { L("ui.freshness.minutes", a1) }
            static func offline(_ a1: some CustomStringConvertible) -> String { L("ui.freshness.offline", a1) }
            static func refreshing(_ a1: some CustomStringConvertible) -> String { L("ui.freshness.refreshing", a1) }
            static var retry: String { L("ui.freshness.retry") }
        }
        enum leg {
            static subscript(_ key: String) -> String { L("ui.leg.\(key)") }
            static func minutes(_ a1: some CustomStringConvertible) -> String { L("ui.leg.minutes", a1) }
            enum modes {
                static subscript(_ key: String) -> String { L("ui.leg.modes.\(key)") }
                static var bike: String { L("ui.leg.modes.bike") }
                static var bus: String { L("ui.leg.modes.bus") }
                static var car: String { L("ui.leg.modes.car") }
                static var ferry: String { L("ui.leg.modes.ferry") }
                static var flight: String { L("ui.leg.modes.flight") }
                static var high_speed_rail: String { L("ui.leg.modes.high_speed_rail") }
                static var metro: String { L("ui.leg.modes.metro") }
                static var other: String { L("ui.leg.modes.other") }
                static var taxi: String { L("ui.leg.modes.taxi") }
                static var train: String { L("ui.leg.modes.train") }
                static var tram: String { L("ui.leg.modes.tram") }
                static var walk: String { L("ui.leg.modes.walk") }
            }
            static var perPerson: String { L("ui.leg.perPerson") }
            static var view: String { L("ui.leg.view") }
        }
        static func moreMembers(_ a1: some CustomStringConvertible) -> String { L("ui.moreMembers", a1) }
        static var navigating: String { L("ui.navigating") }
        enum note {
            static subscript(_ key: String) -> String { L("ui.note.\(key)") }
            static var less: String { L("ui.note.less") }
            static var more: String { L("ui.note.more") }
        }
        enum pull {
            static subscript(_ key: String) -> String { L("ui.pull.\(key)") }
            static var pull: String { L("ui.pull.pull") }
            static var refreshing: String { L("ui.pull.refreshing") }
            static var release: String { L("ui.pull.release") }
        }
        static var retrying: String { L("ui.retrying") }
        enum shareLink {
            static subscript(_ key: String) -> String { L("ui.shareLink.\(key)") }
            static var copied: String { L("ui.shareLink.copied") }
            static var copy: String { L("ui.shareLink.copy") }
            static var failed: String { L("ui.shareLink.failed") }
            static var share: String { L("ui.shareLink.share") }
        }
        static var sheetClose: String { L("ui.sheetClose") }
        static var undoing: String { L("ui.undoing") }
    }
}

/// 网页里参数只用于判断或计算的文案函数，没有导出；App 用导出的其他文案自己拼。
enum CopyNotExported {
    static let keys: [String] = [
        "activity.phrase.many",
        "album.entry.book",
        "album.entry.here",
        "album.entry.thisDay",
        "album.select.count",
        "attachments.toast.uploadedInbox",
        "book.reader.route",
        "book.share.theirs",
        "candidates.choose",
        "formatBytes",
        "history.baseline.changed",
        "history.compare.summary",
        "history.outcome.restored",
        "inbox.attention",
        "itemDetail.photos.open",
        "join.alreadyIn",
        "join.span",
        "taxRefunds.rules.items",
        "taxRefunds.summary.missingRate",
        "taxRefunds.summary.unknownThreshold",
        "today.compare.changed",
        "today.compare.manual",
        "today.during.heading",
        "ui.avatarLabel",
        "ui.diff.by",
    ]
}
