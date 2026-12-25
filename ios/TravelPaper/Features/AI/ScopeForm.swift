import Foundation
import Observation

/// 「改范围」打开着的时候：表单，和拿来比的那一份（网页 pages/connect-ai/scopeForm.ts，规则见网页 PR #79）。
/// 发的永远只有我改过的几样：别人（或者另一台设备）刚改的另外几样留着，不会悄悄把收回的权限又放开。
struct ScopeForm: Equatable {
    /// 能选的三样。书排好次序：勾上又取消不算改动。
    struct Fields: Equatable {
        var bookIDs: [String]
        var access: AIConnection.AccessPayload
        /// 勾没勾。和「可以改」一起才算数（`mayCreate`）。
        var canCreate: Bool

        init(_ c: AIConnection) {
            bookIDs = c.bookIds.sorted()
            access = c.access
            canCreate = c.canCreateBooks
        }
    }

    private(set) var fields: Fields
    /// 从哪一份开始改的。保存带它的版本；冲突时我没动过的几样跟着对方。
    private(set) var base: AIConnection
    /// 要在对方的和我的之间选的时候：现在存着的那一份。
    private(set) var theirs: AIConnection?

    init(_ conn: AIConnection) {
        fields = Fields(conn)
        base = conn
    }

    mutating func toggle(book id: String) {
        fields.bookIDs = fields.bookIDs.contains(id) ? fields.bookIDs.filter { $0 != id } : (fields.bookIDs + [id]).sorted()
    }

    mutating func pick(_ access: AIConnection.AccessPayload) { fields.access = access }
    mutating func toggleCanCreate() { fields.canCreate.toggle() }

    /// 开新书是写入：只读的连接存不了「能替我开新书」。
    var mayCreate: Bool { fields.access == .write && fields.canCreate }

    /// 别人先存了。我没动过的换成对方的，所以表单上看到的就是「还是用我的」会存下的。
    /// 我改的：和开始时不同，或者和上一次冲突给我看的不同。
    func withConflict(_ theirs: AIConnection) -> ScopeForm {
        let now = Fields(theirs), start = Fields(base), last = Fields(self.theirs ?? base)
        func mine<T: Equatable>(_ key: KeyPath<Fields, T>) -> Bool {
            fields[keyPath: key] != start[keyPath: key] || fields[keyPath: key] != last[keyPath: key]
        }
        var next = self
        if !mine(\.bookIDs) { (next.fields.bookIDs, next.base.bookIds) = (now.bookIDs, theirs.bookIds) }
        if !mine(\.access) { (next.fields.access, next.base.access) = (now.access, theirs.access) }
        if !mine(\.canCreate) { (next.fields.canCreate, next.base.canCreateBooks) = (now.canCreate, theirs.canCreateBooks) }
        next.theirs = theirs
        return next
    }

    /// 只有和存着的不同的几样；没写的不变。
    var patch: AIConnectionPatch {
        let on = theirs ?? base
        return AIConnectionPatch(
            bookIds: fields.bookIDs == Fields(on).bookIDs ? nil : fields.bookIDs,
            access: fields.access == on.access ? nil : .init(rawValue: fields.access.rawValue),
            canCreateBooks: mayCreate == on.canCreateBooks ? nil : mayCreate)
    }

    /// 我只勾了「能替我开新书」，而对方改成了只读：「可以改」要我自己选，不替我放开。
    var needsWrite: Bool { theirs != nil && base.access == .read && !mayCreate && fields.canCreate }

    /// 从现在存着的那一份重新开始，勾过的留着。
    mutating func startFromTheirs() {
        guard let theirs else { return }
        (base, self.theirs) = (theirs, nil)
    }
}

extension AIConnectionPatch {
    var changesNothing: Bool { self == AIConnectionPatch() }
    /// 只收回权限：书没动，也没放开哪一样。这样的不用先看到书的列表。
    var onlyTakesBack: Bool { bookIds == nil && access != .write && canCreateBooks != true }
}

/// 改范围面板背后的动作（网页 ScopeSheet）。
@MainActor
@Observable
final class ScopeEditor {
    let conn: AIConnection
    private(set) var form: ScopeForm
    /// 正在存：表单锁着。这时改的不在发出去的里面，却会跟着提示「范围已保存」。
    private(set) var busy = false

    @ObservationIgnored private let store: AIConnectionsStore
    /// 面板还开着吗。关掉以后才到的回答只说一句，不收起后来打开的面板。
    @ObservationIgnored private let isOpen: () -> Bool
    /// 在这里又读过一遍的书；正在读、没读到时是 nil。
    @ObservationIgnored private var reread: [BookListEntry]?
    @ObservationIgnored private var reads = 0

    init(_ conn: AIConnection, store: AIConnectionsStore, isOpen: @escaping () -> Bool) {
        self.conn = conn
        self.store = store
        self.isOpen = isOpen
        form = ScopeForm(conn)
    }

    /// 表单里列得出来的书。
    var books: [BookListEntry] { AILogic.scopeBooks(store.books.value?.items ?? []) }

    func change(_ edit: (inout ScopeForm) -> Void) {
        guard !busy else { return }
        edit(&form)
    }

    /// 用对方的：表单换成现在存着的。
    func useTheirs() {
        guard !busy, let theirs = form.theirs else { return }
        form = ScopeForm(theirs)
    }

    /// 保存：按我看到的那一版写。
    func save() async -> Bool { await save(on: form.base) }
    /// 还是用我的：按现在存着的那一版写。
    func useMine() async -> Bool { await save(on: form.theirs ?? form.base) }

    /// true：面板可以收起了。
    private func save(on: AIConnection) async -> Bool {
        guard !busy else { return false }
        let patch = form.patch
        guard !patch.changesNothing else {
            if form.needsWrite {
                form.startFromTheirs()
                return false
            }
            store.say(Copy.itinerary.editor.noChange)
            return true
        }
        busy = true
        defer { busy = false }
        // 放开权限、改书之前：范围里的每一本都要在表单上。只收回的不用等。
        if !patch.onlyTakesBack, await !allSeen() { return false }
        // 收回以后点「撤回」会重新放开：范围里有没见过的书时不给「撤回」。
        let undoable = seesAll(on)
        switch await store.write(on, patch: patch) {
        case .saved(let next):
            store.saidSaved(next, back: undoable ? AILogic.previous(of: on, patch: patch) : nil)
            return isOpen()
        case .conflict(let current):
            await conflicted(current)
        case .failed(let text):
            store.say(text)
        case .notSent:
            break
        }
        return false
    }

    private func conflicted(_ current: AIConnection) async {
        let next = form.withConflict(current)
        if isOpen() {
            let reading = Task { await readAgain() }
            // 表单列得出对方范围里的每一本，才问选谁的；只收回的可以先选。没列出来时下一次「保存」会再撞上。
            let ready = next.patch.onlyTakesBack ? true : await reading.value != nil
            if isOpen() {
                if ready { form = next } else { store.say(Copy.ai.scope.booksUnread) }
                return
            }
        }
        store.say(Copy.errorCopy.conflictLate)
    }

    /// 范围里可能有列表上还没有的书（在别的设备上、或者 AI 刚开的）：没见过就不放开。返回 false 时没有存，
    /// 表单从现在起列着它。再读一遍还没有的，是我已经不在的书，AI 也碰不到。
    private func allSeen() async -> Bool {
        let unseen = form.fields.bookIDs.filter { id in !books.contains { $0.id == id } }
        if unseen.isEmpty { return true }
        let fresh = await readAgain()
        if let fresh, !AILogic.scopeBooks(fresh).contains(where: { unseen.contains($0.id) }) { return true }
        store.say(fresh == nil ? Copy.ai.scope.booksUnread : Copy.ai.scope.booksUpdated)
        return false
    }

    /// 范围里的每一本都在表单上，或者是我已经不在的（又读过一遍也没有它）。
    private func seesAll(_ scope: AIConnection) -> Bool {
        let again = reread.map(AILogic.scopeBooks), books = books
        return scope.bookIds.allSatisfy { id in
            books.contains { $0.id == id } || again.map { !$0.contains { $0.id == id } } ?? false
        }
    }

    private func readAgain() async -> [BookListEntry]? {
        // 更早的那一次晚到的，说明不了现在的范围。
        reads += 1
        let mine = reads
        reread = nil
        let fresh = await store.readBooksAgain()
        if mine == reads { reread = fresh }
        return fresh
    }
}
