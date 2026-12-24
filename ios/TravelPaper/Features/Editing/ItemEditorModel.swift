import Foundation
import Observation

/// 编辑面板背后的那一份：打开时看到的这一项、填的东西、哪里没填对，和保存、「用对方的」「还是用我的」。
/// 界面在 `ItemEditorSheet`；单元测试和真后端的测试走的也是这里。
@MainActor
@Observable
final class ItemEditorModel {
    typealias Outcome = ItineraryEdits.Outcome

    /// 加一项时加在哪天；改的时候是打开时它在的那天。
    let date: String
    /// 打开时看到的这一项（版本也是它的）：保存时和它比、带它的版本，期间别人改了会是冲突，不会悄悄盖掉。
    /// 存好一步就换成服务端刚回来的。加一项时是 nil。
    private(set) var base: Item?
    var values: ItemFormValues {
        didSet {
            guard values != oldValue else { return }
            addKey = APIClient.idempotencyKey()
            if submitted { errors = ItemForm.validate(values, context) }
        }
    }
    private(set) var errors: [ItemField: String] = [:]
    /// 打开面板以来看到过的每一版（打开时的，存好一步之后服务端的，和发出去没等到回答的）：和它们都一样的才是我没动过的（`ItemForm.merged`）。
    @ObservationIgnored private var seen: [ItemFormValues] = []
    @ObservationIgnored private var submitted = false
    /// 加一项的幂等键：没加上、什么都没改再点「加上」时用同一个；改了什么就换一个新的。
    @ObservationIgnored private var addKey = APIClient.idempotencyKey()
    @ObservationIgnored private let edits: ItineraryEdits
    @ObservationIgnored private let activeIDs: [String]
    @ObservationIgnored private let book: Book?

    init(item: Item?, date: String, activeIDs: [String], book: Book?, edits: ItineraryEdits) {
        self.date = date
        self.activeIDs = activeIDs
        self.book = book
        self.edits = edits
        base = item
        values = ItemForm.values(item, activeIDs: activeIDs, currency: book?.localCurrency ?? "JPY", date: date)
        seen = [values]
    }

    private var currency: String { book?.localCurrency ?? "JPY" }
    private var context: ItemFormContext { .init(base: base, start: book?.startDate, end: book?.endDate) }

    private func values(of item: Item) -> ItemFormValues {
        ItemForm.values(item, activeIDs: activeIDs, currency: currency, date: date)
    }

    /// 校验（一次说出全部问题），通过了就加上或保存。`.done` 时面板收起。
    func submit(env: AppEnvironment) async -> Outcome {
        submitted = true
        errors = ItemForm.validate(values, context)
        guard errors.isEmpty else { return .failed }
        if let base {
            // 存好一步就换上服务端现在的这一项：第二步没成时，再点「保存」从这里接着存剩下的。
            let sent = values
            let outcome = await edits.save(base, sent, activeIDs: activeIDs, env: env) {
                self.base = $0
                self.seen.append(self.values(of: $0))
            }
            // 没等到回答的可能已经存上了：之后把哪一栏改回打开时的样子，也是我改的。冲突的、被拒收的确定没存上，不算。
            if outcome == .failed, edits.unanswered { seen.append(sent) }
            return outcome
        }
        // 住宿加在入住那天。
        let day = values.type == .stay ? values.stay.checkIn : date
        let body = ItemForm.createBody(values, activeIDs: activeIDs, date: day)
        return await edits.add(body, date: day, key: addKey, env: env) == nil ? .failed : .done
    }

    /// 还是用我的：我改过的合到对方的版本上（冲突出现以后又在面板里改过的也算我的），再存一次。要删、要挪的照样再做一次。
    func keepMine(env: AppEnvironment) async -> Outcome {
        guard case .save(let theirs) = edits.itemConflict, base != nil else { return await edits.useMineItem(env: env) }
        let (mine, seen) = ItemForm.merged(values, seen: seen, onto: theirs, activeIDs: activeIDs, currency: currency)
        // 我的又都改回去了：没有要写的，就是对方的。
        if ItemForm.nextStep(theirs, mine, activeIDs: activeIDs) == nil {
            useTheirs()
            return .failed
        }
        edits.itemConflict = nil
        base = theirs
        self.seen = seen
        values = mine
        return await submit(env: env)
    }

    func useTheirs() {
        guard let theirs = edits.useTheirsItem() else { return }
        base = theirs
        values = values(of: theirs)
        seen = [values]
        errors = submitted ? ItemForm.validate(values, context) : [:]
    }

    /// 上移、下移之后留在面板里，接着改的是挪过之后的这一项（版本变了）。已经不在这一天了返回 false。
    func moved() -> Bool {
        guard let now = latest else { return false }
        base = now
        return true
    }

    /// 我在面板里换了主图、删了配图（这一项的版本跟着变了）：接着改的是最新的这一项，填的不动。
    /// 重新读到的这一项里面板管的字段要是和打开时不一样，是别人这期间也改过：不换，保存时成为冲突由人选
    /// （换了的话，表单里还是打开时的值，会被当成我的改动发出去，悄悄盖掉别人的）。
    func rebase() {
        guard let base, let now = latest, ItemForm.sameFormFields(base, now, activeIDs: activeIDs) else { return }
        self.base = now
    }

    /// 这一天里最新的这一项。
    var latest: Item? {
        base.flatMap { b in edits.itinerary.day(b.date).value?.items.first { $0.id == b.id } }
    }

    /// 对方的版本：「17:30 老街和码头」，再列出和我的不同的每一栏。要删、要挪的，拿打开时看到的比。
    func theirsText(_ conflict: ItineraryEdits.ItemConflict, members: [Member]) -> String {
        let summary = ItemForm.theirs(conflict.theirs)
        guard let base, let book else { return summary }
        var mine = values(of: base)
        if case .save = conflict { mine = values }
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        return ConflictText.text(summary, ItemForm.differences(conflict.theirs, mine: mine, base: base, members: members, book: money))
    }
}
