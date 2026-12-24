import Foundation

/// 记一笔面板背后的表单（逐条对照网页 features/ledger/expenseForm.ts）：默认值、校验（一次说出全部问题，中文）、
/// 变成契约的字段、改一笔时只发改了的（合并补丁）。单元测试照 expenseForm.test.ts（`ExpenseFormTests`）。
enum ExpenseForm {
    static let taxRates = ["0.10", "0.08"]

    /// 这本书和看的人（网页 FormContext）。
    struct Context: Equatable {
        let me: String
        /// 在书里的人按加入次序；改一笔时，已经退出但还在这笔分摊或付款人里的也在（他的那份留着，B10）。
        let people: [String]
        let localCurrency: String
        let settleCurrency: String
        /// 目的地的今天。
        let today: String
    }

    /// 表单里的值，都是人打的文字（网页 ExpenseFormValues）。
    struct Values: Equatable {
        var amount = ""
        var currency: String
        /// 这本书的结算货币，跟着走，实际扣款按它读。
        var settle: String
        var description = ""
        var payer: String
        var date: String
        var category = ""
        var mode: SplitMode = .equal
        var subset: [String]
        var shares: [String: String]
        var exact: [String: String]
        var secondPayer = ""
        var secondAmount = ""
        var charged = ""
        var taxRefund = false
        var trPassport: String
        var trStore = ""
        var trDate: String
        var trRate = "0.10"
        var trIncluded = ""
        var trEstimate = ""
        var trMethod = ""
    }

    /// 一个问题：哪一格（`amount`、`shares.<id>`…）和一句中文。
    struct Issue: Equatable {
        let path: String
        let message: String
    }

    /// 在「更多」里的格子：有一格出错就打开「更多」（网页 MORE_FIELDS）。
    static let moreFields: Set<String> = ["shares", "exact", "secondPayer", "secondAmount", "charged", "date",
                                          "trPassport", "trStore", "trDate", "trIncluded", "trEstimate", "trMethod"]

    // MARK: - 默认值

    /// 新的一笔：当地货币、我付的、大家平分、今天（产品设计 §6.1）。
    static func blank(_ ctx: Context, prefill: ExpensePrefill = ExpensePrefill()) -> Values {
        let who = (prefill.participants ?? []).filter { ctx.people.contains($0) }
        let partial = !who.isEmpty && who.count < ctx.people.count
        let amount = prefill.amount
        return Values(
            amount: text(amount), currency: amount?.currency ?? ctx.localCurrency, settle: ctx.settleCurrency,
            description: prefill.description ?? "", payer: ctx.me, date: ctx.today, category: prefill.category ?? "",
            mode: partial ? .subset : .equal, subset: partial ? who : ctx.people,
            shares: Dictionary(uniqueKeysWithValues: ctx.people.map { ($0, "1") }),
            exact: Dictionary(uniqueKeysWithValues: ctx.people.map { ($0, "") }),
            taxRefund: prefill.taxRefund, trPassport: ctx.me, trDate: ctx.today)
    }

    /// 存着的一笔账 → 表单（网页 expenseValues）。
    static func values(_ e: ExpenseFields, ctx: Context) -> Values {
        var v = blank(ctx)
        let first = e.payers.first, second = e.payers.dropFirst().first
        let cur = e.amount.currency
        v.amount = text(e.amount)
        v.currency = cur
        v.description = e.description ?? ""
        v.payer = first?.memberID ?? ctx.me
        v.date = e.date
        v.category = e.category
        v.mode = e.split.mode
        v.subset = e.split.mode == .equal ? ctx.people : e.split.parts.map(\.memberID)
        var shares = Dictionary(uniqueKeysWithValues: ctx.people.map { ($0, e.split.mode == .shares ? "0" : "1") })
        for p in e.split.parts { shares[p.memberID] = String(p.shares ?? 1) }
        v.shares = shares
        for p in e.split.parts { v.exact[p.memberID] = p.amount.map { MoneyFormat.decimalString($0, cur) } ?? "" }
        v.secondPayer = second?.memberID ?? ""
        v.secondAmount = second.map { MoneyFormat.decimalString($0.amount, cur) } ?? ""
        v.charged = text(e.charged)
        let tr = e.taxRefund
        v.taxRefund = tr != nil
        v.trPassport = tr?.passportMemberID ?? first?.memberID ?? ctx.me
        v.trStore = tr?.store ?? ""
        v.trDate = tr?.purchaseDate ?? e.date
        v.trRate = tr?.taxRate ?? "0.10" // 不认识的税率照原样留着：换成 10% 会在改别的格子时悄悄写回去
        v.trIncluded = text(tr?.taxIncluded)
        v.trEstimate = text(tr?.estimatedRefund)
        v.trMethod = tr?.refundMethod ?? ""
        return v
    }

    /// 再记一笔：金额和说明清掉；谁付的、谁分、类别、币种、日期留着（网页 nextValues）。
    static func next(after v: Values, ctx: Context) -> Values {
        var n = blank(ctx)
        n.currency = v.currency
        n.payer = v.payer
        n.date = v.date
        n.category = v.category
        n.mode = v.mode
        n.subset = v.subset
        n.shares = v.shares
        return n
    }

    /// 用到「更多」里的东西了吗？用到了面板打开时「更多」就展开（网页 usesMore）。
    static func usesMore(_ v: Values) -> Bool {
        v.mode == .shares || v.mode == .exact || v.mode == .personal || !v.secondPayer.isEmpty
            || !trimmed(v.charged).isEmpty || v.taxRefund
    }

    /// 动过「算谁的」吗？和打开时比（网页 splitTouched）。没动过时改一笔不发分摊（退出的人的那份留着）。
    static func splitTouched(_ initial: Values, _ now: Values) -> Bool {
        initial.mode != now.mode || initial.subset != now.subset || initial.shares != now.shares
            || initial.exact != now.exact
    }

    // MARK: - 校验

    /// 全部问题一次说出来（网页 formIssues）。
    static func issues(_ v: Values) -> [Issue] {
        var out: [Issue] = []
        let total = parse(v.amount, v.currency)
        if trimmed(v.amount).isEmpty {
            out.append(Issue(path: "amount", message: Copy.ledger.sheet.amountRequired))
        } else if (total ?? 0) == 0 {
            out.append(Issue(path: "amount", message: amountInvalid(v.currency)))
        }
        if trimmed(v.description).count > 200 {
            out.append(Issue(path: "description", message: Copy.ledger.sheet.descriptionTooLong))
        }
        if v.date.isEmpty { out.append(Issue(path: "date", message: Copy.ledger.sheet.dateRequired)) }
        return out + splitIssues(v) + moreIssues(v, total: total) + taxIssues(v)
    }

    /// 「写一个整数，比如 3300」或「写一个金额，最多 2 位小数」（网页 amountInvalid 的两个分支）。
    static func amountInvalid(_ currency: String) -> String {
        let digits = MoneyFormat.decimals(currency)
        return digits == 0 ? Copy.ios.ledger.amountWhole : Copy.ledger.sheet.amountInvalid(digits)
    }

    /// 按金额分时，写的几份和总额差多少：正的是还差（网页 exactGap）。
    static func exactGap(_ v: Values) -> Int? {
        guard let total = parse(v.amount, v.currency) else { return nil }
        var sum = 0
        for text in v.exact.values where !trimmed(text).isEmpty {
            guard let n = MoneyFormat.parse(text, currency: v.currency) else { return nil }
            sum += n
        }
        return total - sum
    }

    private static func splitIssues(_ v: Values) -> [Issue] {
        let t = Copy.ledger.sheet.self
        var out: [Issue] = []
        if v.mode == .subset && v.subset.isEmpty { out.append(Issue(path: "subset", message: t.subsetRequired)) }
        if v.mode == .shares {
            let entries = v.shares.filter { !trimmed($0.value).isEmpty }.sorted { $0.key < $1.key }
            for (id, s) in entries where !isShareNumber(trimmed(s)) {
                out.append(Issue(path: "shares.\(id)", message: t.sharesInvalid))
            }
            if !entries.contains(where: { (Int(trimmed($0.value)) ?? 0) > 0 }) {
                out.append(Issue(path: "shares", message: t.sharesRequired))
            }
        }
        if v.mode == .exact {
            for (id, s) in v.exact.sorted(by: { $0.key < $1.key })
            where !trimmed(s).isEmpty && MoneyFormat.parse(s, currency: v.currency) == nil {
                out.append(Issue(path: "exact.\(id)", message: amountInvalid(v.currency)))
            }
            if let gap = exactGap(v), gap != 0 { out.append(Issue(path: "exact", message: t.exactMismatch)) }
        }
        return out
    }

    private static func moreIssues(_ v: Values, total: Int?) -> [Issue] {
        let t = Copy.ledger.sheet.self
        var out: [Issue] = []
        if v.mode != .personal && !v.secondPayer.isEmpty {
            let second = parse(v.secondAmount, v.currency)
            if v.secondPayer == v.payer { out.append(Issue(path: "secondPayer", message: t.secondPayerSame)) }
            if second == nil || second! <= 0 || (total != nil && second! >= total!) {
                out.append(Issue(path: "secondAmount", message: t.secondAmountInvalid))
            }
        }
        if v.currency != v.settle && !trimmed(v.charged).isEmpty && (parse(v.charged, v.settle) ?? 0) == 0 {
            out.append(Issue(path: "charged", message: t.chargedInvalid))
        }
        return out
    }

    private static func taxIssues(_ v: Values) -> [Issue] {
        guard v.taxRefund else { return [] }
        let t = Copy.ledger.sheet.self
        var out: [Issue] = []
        if trimmed(v.trStore).isEmpty { out.append(Issue(path: "trStore", message: t.storeRequired)) }
        if trimmed(v.trStore).count > 80 { out.append(Issue(path: "trStore", message: t.storeTooLong)) }
        if v.trDate.isEmpty { out.append(Issue(path: "trDate", message: t.dateRequired)) }
        if trimmed(v.trIncluded).isEmpty {
            out.append(Issue(path: "trIncluded", message: t.taxIncludedRequired))
        } else if (parse(v.trIncluded, v.currency) ?? 0) == 0 {
            out.append(Issue(path: "trIncluded", message: amountInvalid(v.currency)))
        }
        if !trimmed(v.trEstimate).isEmpty && parse(v.trEstimate, v.currency) == nil {
            out.append(Issue(path: "trEstimate", message: t.estimateInvalid))
        }
        if v.trMethod.count > 80 { out.append(Issue(path: "trMethod", message: t.methodTooLong)) }
        return out
    }

    // MARK: - 变成契约的字段

    /// 含税价按税率能退多少；含税价还不是一个数时为 nil。
    static func computedRefund(_ v: Values) -> MoneyValue? {
        guard let included = parse(v.trIncluded, v.currency), included > 0 else { return nil }
        return LedgerMath.estimateRefund(MoneyValue(amount: included, currency: v.currency), rate: v.trRate)
    }

    /// 校验过的表单 → 一笔账的字段（网页 toFields）。只是我自己的：我一个人付。实际扣款只在不是结算货币时有。
    static func fields(_ v: Values, ctx: Context, itemID: String?, bookingID: String?,
                       previous: ExpenseFields.TaxRefund? = nil) -> ExpenseFields {
        let total = parse(v.amount, v.currency) ?? 0
        let charged = v.currency != ctx.settleCurrency ? parse(v.charged, ctx.settleCurrency) : nil
        let description = trimmed(v.description)
        return ExpenseFields(
            date: v.date, description: description.isEmpty ? nil : description,
            category: v.category.isEmpty ? "other" : v.category,
            amount: MoneyValue(amount: total, currency: v.currency),
            charged: (charged ?? 0) > 0 ? MoneyValue(amount: charged!, currency: ctx.settleCurrency) : nil,
            payers: payers(v, ctx: ctx, total: total), split: split(v, ctx: ctx),
            itemID: itemID, bookingID: bookingID, taxRefund: taxRefund(v, previous: previous))
    }

    private static func split(_ v: Values, ctx: Context) -> ExpenseFields.Split {
        switch v.mode {
        case .equal:
            return .init(mode: .equal, parts: ctx.people.map { .init(memberID: $0) })
        case .subset:
            return .init(mode: .subset, parts: ctx.people.filter { v.subset.contains($0) }.map { .init(memberID: $0) })
        case .shares:
            return .init(mode: .shares, parts: ctx.people.compactMap { id in
                let n = Int(trimmed(v.shares[id] ?? "")) ?? 0
                return n > 0 ? .init(memberID: id, shares: n) : nil
            })
        case .exact:
            return .init(mode: .exact, parts: ctx.people.compactMap { id in
                let n = parse(v.exact[id] ?? "", v.currency) ?? 0
                return n > 0 ? .init(memberID: id, amount: n) : nil
            })
        case .personal:
            return .init(mode: .personal, parts: [.init(memberID: ctx.me)])
        }
    }

    private static func payers(_ v: Values, ctx: Context, total: Int) -> [ExpenseFields.Payer] {
        if v.mode == .personal { return [.init(memberID: ctx.me, amount: total)] }
        let second = v.secondPayer.isEmpty ? 0 : (parse(v.secondAmount, v.currency) ?? 0)
        if second == 0 { return [.init(memberID: v.payer, amount: total)] }
        return [.init(memberID: v.payer, amount: total - second), .init(memberID: v.secondPayer, amount: second)]
    }

    private static func taxRefund(_ v: Values, previous: ExpenseFields.TaxRefund?) -> ExpenseFields.TaxRefund? {
        guard v.taxRefund else { return nil }
        let included = MoneyValue(amount: parse(v.trIncluded, v.currency) ?? 0, currency: v.currency)
        let typed = parse(v.trEstimate, v.currency)
        let estimated = typed.map { MoneyValue(amount: $0, currency: v.currency) } ?? computedRefund(v)
        let method = trimmed(v.trMethod)
        return ExpenseFields.TaxRefund(
            status: previous?.status ?? "pending_customs", passportMemberID: v.trPassport, store: trimmed(v.trStore),
            purchaseDate: v.trDate, taxRate: v.trRate, taxIncluded: included,
            estimatedRefund: estimated ?? previous?.estimatedRefund ?? MoneyValue(amount: 0, currency: v.currency),
            refunded: previous?.refunded, refundMethod: method.isEmpty ? nil : method)
    }

    // MARK: - 改一笔：只发改了的

    /// 和存着的比，只留改了的（JSON 合并补丁，按值比、不看键的次序）。没动「算谁的」时分摊照存着的不发
    /// （退出的人的那份留着）。金额和付款人一起发，服务端一起查；按金额分时金额变了分摊也一起发（网页 editPatch）。
    /// `on`：要写在哪一版上（「还是用我的」时是对方的那一版），不写就是 `stored`。
    static func editPatch(_ stored: ExpenseFields, _ next: ExpenseFields, keepSplit: Bool = false,
                          on: ExpenseFields? = nil) -> [String: JSONValue] {
        let old = stored.json
        var fields = next
        if keepSplit { fields.split = stored.split }
        let new = fields.json
        var patch: [String: JSONValue] = [:]
        for (key, value) in new where value != (old[key] ?? .null) { patch[key] = value }
        let nextJSON = next.json
        if patch["amount"] != nil || patch["payers"] != nil {
            patch["amount"] = nextJSON["amount"]
            patch["payers"] = nextJSON["payers"]
        }
        if patch["amount"] != nil && fields.split.mode == .exact { patch["split"] = new["split"] }
        if let refund = patch["tax_refund"] {
            patch["tax_refund"] = withoutUnknown(refundPatch(old["tax_refund"], refund, on: (on ?? stored).taxRefund))
        }
        return patch
    }

    /// 退税里哪些栏算一栏：预计退多少是从含税价和税率算出来的，三样一起。
    private static let refundFields = [["passport_member_id"], ["store"], ["purchase_date"],
                                       ["tax_rate", "tax_included", "estimated_refund"], ["refund_method"]]

    /// 退税里我改过的几栏（网页 refundPatch）。状态和实际到账不在表单上，带着旧的发回去会把对方标的「海关已确认」改回来，
    /// 服务端不收（422 invalid_refund_transition）。那一版上没有退税时没有地方合，整份发。
    private static func refundPatch(_ seen: JSONValue?, _ next: JSONValue, on: ExpenseFields.TaxRefund?) -> JSONValue {
        guard case .object(let mine) = next, on != nil else { return next }
        var old: [String: JSONValue] = [:]
        if case .object(let o)? = seen { old = o }
        let keys = refundFields.filter { $0.contains { mine[$0] != old[$0] } }.flatMap { $0 }
        return .object(mine.filter { keys.contains($0.key) })
    }

    /// 退税里没动过、这一版不认识的状态或税率不写进补丁：合并补丁里不写就是不变。
    private static func withoutUnknown(_ refund: JSONValue) -> JSONValue {
        guard case .object(let fields) = refund else { return refund }
        return .object(fields.filter { $0.value != .string(TolerantValue.unknownRaw) })
    }

    // MARK: - 小工具

    static func text(_ m: MoneyValue?) -> String { MoneyFormat.inputText(m) }

    static func trimmed(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// 空着是 nil（网页 parse）。
    static func parse(_ text: String, _ currency: String) -> Int? {
        trimmed(text).isEmpty ? nil : MoneyFormat.parse(text, currency: currency)
    }

    /// 份数：1 到 4 位数字。
    private static func isShareNumber(_ s: String) -> Bool {
        (1...4).contains(s.count) && s.allSatisfy { $0.isASCII && $0.isNumber }
    }
}

/// 别的页面可以先填好的（网页 ExpensePrefill，产品设计 §6.1「记这一项的花费」）。
struct ExpensePrefill: Hashable, Sendable {
    var description: String?
    /// 空的或者全部人 = 大家平分。
    var participants: [String]?
    var category: String?
    var itemID: String?
    var bookingID: String?
    var amount: MoneyValue?
    /// 从退税清单来：「退税」已经打开。
    var taxRefund = false

    /// 什么也没填：普通的记一笔（记下之后留在面板里，「再记一笔」）。
    var isEmpty: Bool { self == ExpensePrefill() }
}

extension ExpensePrefill {
    /// 「记这一项的花费」（网页 detailFacts 的 expensePrefill）：说明是这一项的名字，类别跟着它，参加的人来分，
    /// 记在这一项（和它的预订）上。日期照常是目的地的今天。
    init(item: Item) {
        self.init(description: item.title, participants: item.participantIds,
                  category: item._type == .unknownValue ? nil : item._type.rawValue,
                  itemID: item.id, bookingID: item.bookingId)
    }
}
