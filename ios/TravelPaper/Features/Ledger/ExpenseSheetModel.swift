import Foundation
import Observation

/// 记一笔 / 改这笔账面板的状态和动作（网页 features/ledger/sheet/ExpenseSheet.tsx 的逻辑部分）。
/// 新的一笔打开时金额框有焦点；默认值（我付的、大家平分、今天、上一次的类别）不用点；其余收在「更多」里。
/// 普通的记一笔记下后留在面板里（已记下 · 撤回 · 再记一笔）；从别处开的（日程项、预订、退税、待同步的一笔）记下就收起。
@MainActor
@Observable
final class ExpenseSheetModel {
    enum Upload: Equatable {
        case none, uploading, done
        case failed(String)
    }

    /// 刚记上的一笔（面板里显示「已记下」）。
    struct Saved {
        let expense: Expense
        let changeSetID: String?
        /// 这一笔的幂等键：小票重试也用它。
        let key: String
        let values: ExpenseForm.Values
        let receipt: ReceiptFile?
    }

    /// 刚存进发件箱的一笔（「已记下 · 待同步」）。
    struct Queued {
        let key: String
        let body: ExpenseFields
        let values: ExpenseForm.Values
        let receipt: ReceiptFile?
        /// 小票也存在手机上了。
        let receiptKept: Bool
    }

    enum ConflictKind { case edit, delete }

    let request: ExpenseSheetRequest
    let book: Book
    /// 叫得出名字的所有人（在书里的，加上已经离开的）。
    let members: [Member]
    let today: String
    /// 打开面板那一刻明细里有哪些账：之后后台读到的，人还没看到。
    let seen: Set<String>

    var values: ExpenseForm.Values
    private(set) var initial: ExpenseForm.Values
    /// 在改的那一笔（冲突时「用对方的」换成对方的版本）。
    private(set) var expense: Expense?
    /// 点过「记下」：从这以后边改边查。
    private(set) var submitted = false
    var more: Bool
    var estimateTouched: Bool
    private(set) var noChange = false
    private(set) var invalid = false
    var receipt: ReceiptFile?
    var receiptProblem: String?
    private(set) var upload: Upload = .none
    private(set) var saved: Saved?
    private(set) var queued: Queued?
    private(set) var busy = false
    private(set) var error: String?
    private(set) var conflict: (theirs: Expense, kind: ConflictKind)?
    /// 金额框要拿到焦点（打开、再记一笔、撤回之后）。视图看到它变就把焦点放过去。
    private(set) var focusAmount = 0
    /// 面板还开着吗。关掉以后才到的回答没有地方画，改用提示说，也不动后来打开的那一笔。
    @ObservationIgnored var isOpen: () -> Bool = { true }

    init(request: ExpenseSheetRequest, book: Book, members: [Member], today: String, seen: Set<String> = []) {
        self.seen = seen
        self.request = request
        self.book = book
        self.members = members
        self.today = today
        var editing: Expense?
        if case .edit(let e) = request { editing = e }
        expense = editing
        let ctx = Self.context(book: book, members: members, expense: editing, today: today)
        let start: ExpenseForm.Values
        switch request {
        case .edit(let e): start = ExpenseForm.values(ExpenseFields(stored: e), ctx: ctx)
        case .queued(_, let body): start = ExpenseForm.values(body, ctx: ctx)
        case .create(let prefill):
            var p = prefill
            if p.category == nil { p.category = LastCategory.read(book.id) }
            start = ExpenseForm.blank(ctx, prefill: p)
        case .fromAttachment:
            var p = ExpensePrefill()
            p.category = LastCategory.read(book.id)
            start = ExpenseForm.blank(ctx, prefill: p)
        }
        values = start
        initial = start
        var prefilledTaxRefund = false
        if case .create(let p) = request { prefilledTaxRefund = p.taxRefund }
        more = ExpenseForm.usesMore(start) || prefilledTaxRefund
        if editing != nil, !start.trEstimate.isEmpty {
            let computed = ExpenseForm.computedRefund(start)
            estimateTouched = computed.map { MoneyFormat.decimalString($0.amount, $0.currency) } != start.trEstimate
        } else {
            estimateTouched = false
        }
    }

    // MARK: - 看

    var ctx: ExpenseForm.Context { Self.context(book: book, members: members, expense: expense, today: today) }

    /// 面板里能选的人：在书里的按加入次序，改一笔时加上还在这笔里的已经离开的人。
    var people: [Member] {
        let ids = ctx.people
        return ids.compactMap { id in members.first { $0.id == id } }
    }

    var readOnly: Bool { book.archived }
    /// 从待整理的这一张图记（图放在表单上面，不另拍小票）。
    var fromAttachment: Attachment? {
        if case .fromAttachment(let a) = request { return a }
        return nil
    }
    var creating: Bool { expense == nil }
    var done: Bool { saved != nil || queued != nil }

    var title: String {
        let t = Copy.ledger.sheet.self
        return readOnly ? t.viewTitle : expense != nil ? t.editTitle : t.addTitle
    }

    /// 每一格的第一个问题（点过「记下」之后才说）。
    var issues: [String: String] {
        guard submitted else { return [:] }
        var out: [String: String] = [:]
        for i in ExpenseForm.issues(values) where out[i.path] == nil { out[i.path] = i.message }
        return out
    }

    /// 这笔账连着一项日程或预订。
    var link: (itemID: String?, bookingID: String?) {
        if let expense { return (expense.itemId, expense.bookingId) }
        switch request {
        case .create(let p): return (p.itemID, p.bookingID)
        case .queued(_, let body): return (body.itemID, body.bookingID)
        case .edit, .fromAttachment: return (nil, nil)
        }
    }

    /// 普通的记一笔记下后留着（已记下、撤回、再记一笔）；从别处开的记下就收起。
    var staysOpen: Bool {
        if case .create(let p) = request { return p.isEmpty }
        return false
    }

    /// 已经记好的一笔「只是我自己的」还是分摊的：服务端不让换（`expense_visibility_fixed`）。
    var visibility: SplitMode? {
        guard let expense else { return nil }
        return expense.split.mode == .personal ? .personal : .equal
    }

    /// 这笔的分法这一版不认识：不画成平分，也不让在这里换（会盖掉原来的分法）。
    var unknownSplit: Bool { expense?.split.mode == .unknownValue }

    static func context(book: Book, members: [Member], expense: Expense?, today: String) -> ExpenseForm.Context {
        let active = LedgerLogic.activeInOrder(members)
        var past: [Member] = []
        if let expense {
            let ids = Set(expense.split.parts.map(\.memberId) + expense.payers.map(\.memberId))
            past = members.filter { $0.status != .active && ids.contains($0.id) }.sorted { $0.order < $1.order }
        }
        return ExpenseForm.Context(me: book.me, people: (active + past).map(\.id), localCurrency: book.localCurrency,
                                   settleCurrency: book.settleCurrency, today: today)
    }

    // MARK: - 改表单

    /// 谁分：点一个头像，全部点上是平分，少了人就是只算一部分人。
    func toggleSharer(_ id: String) {
        let everyone = people.map(\.id)
        let chosen = values.mode == .equal ? everyone : values.subset
        let next = chosen.contains(id) ? chosen.filter { $0 != id } : chosen + [id]
        values.mode = everyone.allSatisfy(next.contains) ? .equal : .subset
        values.subset = everyone.filter(next.contains)
    }

    /// 「更多」里的怎么分。回到平分时又是所有人。
    func pickMode(_ mode: SplitMode) {
        let current: SplitMode = values.mode == .subset ? .equal : values.mode
        guard mode != current else { return }
        if mode == .equal { values.subset = people.map(\.id) }
        values.mode = mode
    }

    /// 打开退税时从已经写的开始：价钱、日期、付款人的护照。
    func setTaxRefund(_ on: Bool) {
        values.taxRefund = on
        guard on, ExpenseForm.trimmed(values.trIncluded).isEmpty else { return }
        values.trIncluded = values.amount
        values.trDate = values.date
        values.trPassport = values.mode == .personal ? book.me : values.payer
        if let est = ExpenseForm.computedRefund(values) { values.trEstimate = MoneyFormat.decimalString(est.amount, est.currency) }
    }

    /// 含税价或税率变了：预计退税跟着算，直到人自己改过它。
    func followEstimate() {
        guard !estimateTouched else { return }
        values.trEstimate = ExpenseForm.computedRefund(values).map { MoneyFormat.decimalString($0.amount, $0.currency) } ?? ""
    }

    func useComputedEstimate() {
        estimateTouched = false
        followEstimate()
    }

    // MARK: - 写

    /// 记下 / 保存。改一笔时带我开始改的那一版；`base`：人看过对方的版本、选了「用我的」，这一次写在它上面。
    /// 写成功之前「我看着改的」（`expense`）不换：断网失败后再保存，服务端还会说冲突，不会没看见就盖掉别人的。
    func submit(on base: Expense? = nil, ledger: LedgerStore, env: AppEnvironment,
                close: @escaping () -> Void) async {
        submitted = true
        noChange = false
        invalid = false
        error = nil
        let problems = ExpenseForm.issues(values)
        guard problems.isEmpty else {
            invalid = true
            if problems.contains(where: { ExpenseForm.moreFields.contains(String($0.path.split(separator: ".")[0])) }) {
                more = true
            }
            return
        }
        guard !busy, upload != .uploading else { return }
        let fields = ExpenseForm.fields(values, ctx: ctx, itemID: link.itemID, bookingID: link.bookingID,
                                        previous: expense.flatMap { ExpenseFields(stored: $0).taxRefund })
        guard let expense else {
            await create(fields, ledger: ledger, env: env, close: close)
            return
        }
        // 没动「算谁的」：分摊照存着的，不发（退出的人的那份留着，B10）。
        let patch = ExpenseForm.editPatch(ExpenseFields(stored: expense), fields,
                                          keepSplit: !ExpenseForm.splitTouched(initial, values),
                                          on: base.map(ExpenseFields.init(stored:)))
        if patch.isEmpty {
            noChange = true
            return
        }
        await edit(base ?? expense, patch: patch, ledger: ledger, env: env, close: close)
    }

    private func create(_ fields: ExpenseFields, ledger: LedgerStore, env: AppEnvironment,
                        close: @escaping () -> Void) async {
        busy = true
        // 记上以后要做的事（把那张图挂上去）是这一次的：等回答的时候可能换成了后来打开的那一张的。
        let file = receipt, me = env.outbox.owner(), after = fromAttachment == nil ? nil : ledger.afterCreate
        let outcome = await ledger.createExpense(fields, receipt: file, seen: seen, env: env)
        busy = false
        switch outcome {
        case .created(let e, let cs, let key):
            Haptics.success()
            LastCategory.remember(book.id, values.category)
            replaceQueued(env)
            var receiptOK = true
            if let file {
                upload = .uploading
                if let problem = await ledger.uploadReceipt(file, key: key, expenseID: e.id, changeSetID: cs, env: env) {
                    upload = .failed(problem)
                    receiptOK = false
                } else {
                    upload = .done
                }
            }
            guard env.outbox.owner() == me else { return }
            if staysOpen || !receiptOK, isOpen() {
                saved = Saved(expense: e, changeSetID: cs, key: key, values: values, receipt: file)
                return
            }
            env.toasts.show(Copy.ledger.sheet.toast.create, undo: ledger.undo(cs, env: env))
            if isOpen() { ledger.afterCreate = nil }
            close()
            await after?(e, cs)
        case .queued(let key):
            Haptics.success()
            LastCategory.remember(book.id, values.category)
            replaceQueued(env)
            if !isOpen() {
                env.toasts.show(Copy.offlineMore.outbox.queuedTitle)
            } else if staysOpen {
                queued = Queued(key: key, body: fields, values: values, receipt: file,
                                receiptKept: env.outbox.keepsReceipt(key))
            } else {
                close()
            }
        case .failed(let text):
            fail(text, env: env)
        case .saved, .conflict, .ownerChanged:
            break
        }
    }

    private func fail(_ text: String, env: AppEnvironment) {
        if isOpen() { error = text } else { env.toasts.show(text) }
    }

    private func edit(_ e: Expense, patch: [String: JSONValue], ledger: LedgerStore, env: AppEnvironment,
                      close: @escaping () -> Void) async {
        busy = true
        let outcome = await ledger.editExpense(e, patch: patch, env: env)
        busy = false
        settle(outcome, kind: .edit, ledger: ledger, env: env, close: close)
    }

    /// 删除（进回收站，撤回提示里能撤回）。
    func delete(on base: Expense? = nil, ledger: LedgerStore, env: AppEnvironment,
                close: @escaping () -> Void) async {
        guard let expense, !busy else { return }
        error = nil
        busy = true
        let outcome = await ledger.deleteExpense(base ?? expense, env: env)
        busy = false
        settle(outcome, kind: .delete, ledger: ledger, env: env, close: close)
    }

    private func settle(_ outcome: LedgerStore.ExpenseOutcome, kind: ConflictKind, ledger: LedgerStore,
                        env: AppEnvironment, close: () -> Void) {
        let toast = Copy.ledger.sheet.toast.self
        switch outcome {
        case .saved(_, let cs):
            Haptics.success()
            conflict = nil
            env.toasts.show(kind == .delete ? toast.delete : toast.edit, undo: ledger.undo(cs, env: env))
            close()
        case .conflict(let theirs):
            if isOpen() { conflict = (theirs, kind) } else { env.toasts.show(Copy.errorCopy.conflictLate) }
        case .failed(let text):
            fail(text, env: env)
        case .created, .queued, .ownerChanged:
            break
        }
    }

    /// 冲突时「用对方的」：面板从此显示对方的版本。
    func useTheirs() {
        guard let theirs = conflict?.theirs else { return }
        conflict = nil
        expense = theirs
        let v = ExpenseForm.values(ExpenseFields(stored: theirs), ctx: ctx)
        values = v
        initial = v
    }

    /// 冲突时「用我的」/「还是删除」：在对方的版本上再写一次我的改动。
    func useMine(ledger: LedgerStore, env: AppEnvironment, close: @escaping () -> Void) async {
        guard let c = conflict else { return }
        if c.kind == .delete {
            await delete(on: c.theirs, ledger: ledger, env: env, close: close)
        } else {
            // 只发我改了的（和我开始改的那一版比），对方改的别的字段留着。
            await submit(on: c.theirs, ledger: ledger, env: env, close: close)
        }
    }

    /// 「改一改」一笔待同步的：记下（发出或者又存起来）之后原来那笔丢掉。
    private func replaceQueued(_ env: AppEnvironment) {
        if case .queued(let key, _) = request { env.outbox.discard(key) }
    }

    // MARK: - 记下之后

    /// 再记一笔：金额和说明清掉，谁付的、谁分、类别、币种、日期留着。
    func again() {
        guard let last = saved?.values ?? queued?.values else { return }
        values = ExpenseForm.next(after: last, ctx: ctx)
        initial = values
        reset()
    }

    /// 撤回刚记下的：整组撤回，填过的放回来。
    func undo(ledger: LedgerStore, env: AppEnvironment) async {
        guard let saved else { return }
        values = saved.values
        receipt = saved.receipt
        env.outbox.dropReceipt(saved.key)
        let undo = ledger.undo(saved.changeSetID, env: env)
        self.saved = nil
        upload = .none
        focusAmount += 1
        await undo?()
    }

    /// 撤回这笔（还在手机上的）：从发件箱拿出来，填过的放回来。正在发的那一笔拿不回来。
    /// 这时已经到了的，撤回那一组改动。
    func undoQueued(ledger: LedgerStore, env: AppEnvironment) async {
        guard let queued else { return }
        var undo: (@MainActor () async -> Void)?
        switch env.outbox.withdraw(queued.key) {
        case .busy:
            env.toasts.show(Copy.offlineMore.unreachable.busy)
            return
        case .arrived(let changeSetID):
            env.outbox.dropReceipt(queued.key)
            undo = ledger.undo(changeSetID, env: env)
        case .removed: break
        }
        values = queued.values
        receipt = queued.receipt
        self.queued = nil
        focusAmount += 1
        await undo?()
    }

    /// 小票没传上：再传一次。
    func retryReceipt(ledger: LedgerStore, env: AppEnvironment) async {
        guard let saved, let file = saved.receipt else { return }
        upload = .uploading
        if let problem = await ledger.uploadReceipt(file, key: saved.key, expenseID: saved.expense.id,
                                                    changeSetID: saved.changeSetID, env: env) {
            upload = .failed(problem)
        } else {
            upload = .done
        }
    }

    /// 完成：刚记下的那笔给一个能撤回的提示。
    func finish(ledger: LedgerStore, env: AppEnvironment, close: () -> Void) {
        if let saved {
            var undo: (@MainActor () async -> Void)?
            if let revert = ledger.undo(saved.changeSetID, env: env) {
                // 没传上的小票还在手机上、之后接着传：撤回这笔时不要它了。
                undo = {
                    env.outbox.dropReceipt(saved.key)
                    await revert()
                }
            }
            env.toasts.show(Copy.ledger.sheet.toast.create, undo: undo)
        }
        close()
    }

    private func reset() {
        receipt = nil
        receiptProblem = nil
        upload = .none
        saved = nil
        queued = nil
        submitted = false
        invalid = false
        error = nil
        focusAmount += 1
    }
}

/// 我上一次记一笔用的类别，每本书一个，只存在这台手机上（网页 sheet/lastCategory.ts，产品设计 §6.1）。
enum LastCategory {
    static func key(_ bookID: String) -> String { "travelpaper.ledger.lastCategory.\(bookID)" }

    static func read(_ bookID: String, defaults: UserDefaults = .standard) -> String? {
        let v = defaults.string(forKey: key(bookID))
        return LedgerLogic.categories.map(\.rawValue).first { $0 == v }
    }

    static func remember(_ bookID: String, _ category: String, defaults: UserDefaults = .standard) {
        guard LedgerLogic.categories.contains(where: { $0.rawValue == category }) else { return }
        defaults.set(category, forKey: key(bookID))
    }
}
