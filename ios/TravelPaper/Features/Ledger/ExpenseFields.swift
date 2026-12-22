import Foundation

/// 一笔账里人写的字段（网页 api/expenses.ts 的 `ExpenseFields`）：记一笔发出去的、改一笔比较的、离线队列存的都是它。
/// 编码成 JSON 时没有的值写成 `null`（合并补丁要用 null 清掉一个字段），分摊的一份只写有的键（和网页一样）。
struct ExpenseFields: Codable, Equatable, Sendable {
    struct Payer: Codable, Equatable, Sendable {
        var memberID: String
        var amount: Int

        enum CodingKeys: String, CodingKey {
            case memberID = "member_id"
            case amount
        }
    }

    struct Part: Codable, Equatable, Sendable {
        var memberID: String
        var shares: Int?
        var amount: Int?

        init(memberID: String, shares: Int? = nil, amount: Int? = nil) {
            self.memberID = memberID
            self.shares = shares
            self.amount = amount
        }

        enum CodingKeys: String, CodingKey {
            case memberID = "member_id"
            case shares
            case amount
        }
    }

    struct Split: Codable, Equatable, Sendable {
        var mode: SplitMode
        var parts: [Part]
    }

    /// 退税（没有服务端算的 `hints`）。
    struct TaxRefund: Codable, Equatable, Sendable {
        var status: String
        var passportMemberID: String
        var store: String
        var purchaseDate: String
        var taxRate: String
        var taxIncluded: MoneyValue
        var estimatedRefund: MoneyValue
        var refunded: MoneyValue?
        var refundMethod: String?

        enum CodingKeys: String, CodingKey {
            case status
            case passportMemberID = "passport_member_id"
            case store
            case purchaseDate = "purchase_date"
            case taxRate = "tax_rate"
            case taxIncluded = "tax_included"
            case estimatedRefund = "estimated_refund"
            case refunded
            case refundMethod = "refund_method"
        }

        func encode(to encoder: Encoder) throws {
            var c = encoder.container(keyedBy: CodingKeys.self)
            try c.encode(status, forKey: .status)
            try c.encode(passportMemberID, forKey: .passportMemberID)
            try c.encode(store, forKey: .store)
            try c.encode(purchaseDate, forKey: .purchaseDate)
            try c.encode(taxRate, forKey: .taxRate)
            try c.encode(taxIncluded, forKey: .taxIncluded)
            try c.encode(estimatedRefund, forKey: .estimatedRefund)
            try c.encode(refunded, forKey: .refunded)
            try c.encode(refundMethod, forKey: .refundMethod)
        }
    }

    var date: String
    var description: String?
    var category: String
    var amount: MoneyValue
    var charged: MoneyValue?
    var payers: [Payer]
    var split: Split
    var itemID: String?
    var bookingID: String?
    var taxRefund: TaxRefund?

    enum CodingKeys: String, CodingKey {
        case date
        case description
        case category
        case amount
        case charged
        case payers
        case split
        case itemID = "item_id"
        case bookingID = "booking_id"
        case taxRefund = "tax_refund"
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(date, forKey: .date)
        try c.encode(description, forKey: .description)
        try c.encode(category, forKey: .category)
        try c.encode(amount, forKey: .amount)
        try c.encode(charged, forKey: .charged)
        try c.encode(payers, forKey: .payers)
        try c.encode(split, forKey: .split)
        try c.encode(itemID, forKey: .itemID)
        try c.encode(bookingID, forKey: .bookingID)
        try c.encode(taxRefund, forKey: .taxRefund)
    }

    /// JSON 的样子（比较、做补丁用）。
    var json: [String: JSONValue] {
        guard case .object(let o) = JSONValue(encoding: self) else { return [:] }
        return o
    }
}

/// 分摊的五种方式（契约 `Split.mode`）。
enum SplitMode: String, Codable, Sendable, CaseIterable {
    case equal, subset, shares, exact, personal
}

// MARK: - 和契约类型之间

extension ExpenseFields {
    /// 存着的一笔账里人写的字段（不含服务端算的），用来和改过的比（网页 storedFields）。
    init(stored e: Expense) {
        let tr = e.taxRefund
        self.init(
            date: e.date, description: e.description, category: e.category.rawValue, amount: e.amount.value,
            charged: e.charged?.value,
            payers: e.payers.map { Payer(memberID: $0.memberId, amount: $0.amount) },
            split: Split(mode: SplitMode(rawValue: e.split.mode.rawValue) ?? .equal,
                         parts: e.split.parts.map { Part(memberID: $0.memberId, shares: $0.shares, amount: $0.amount) }),
            itemID: e.itemId, bookingID: e.bookingId,
            taxRefund: tr.map {
                TaxRefund(status: $0.status.rawValue, passportMemberID: $0.passportMemberId, store: $0.store,
                          purchaseDate: $0.purchaseDate, taxRate: $0.taxRate.rawValue, taxIncluded: $0.taxIncluded.value,
                          estimatedRefund: $0.estimatedRefund.value, refunded: $0.refunded?.value,
                          refundMethod: $0.refundMethod)
            })
    }

    /// `POST /books/{id}/expenses` 的请求体。同样的字段每次编出同样的 JSON（离线队列重发时服务端按幂等键比对）。
    var newExpense: Components.Schemas.NewExpense {
        Components.Schemas.NewExpense(
            date: date, description: description,
            category: Components.Schemas.ItemType(rawValue: category) ?? .other,
            amount: .init(amount: amount.amount, currency: amount.currency),
            charged: charged.map { .init(amount: $0.amount, currency: $0.currency) },
            payers: contractPayers, split: contractSplit, itemId: itemID, bookingId: bookingID,
            taxRefund: taxRefund.map { tr in
                Components.Schemas.TaxRefundInput(
                    status: .init(rawValue: tr.status) ?? .pendingCustoms, passportMemberId: tr.passportMemberID,
                    store: tr.store, purchaseDate: tr.purchaseDate, taxRate: .init(rawValue: tr.taxRate) ?? ._0_10,
                    taxIncluded: .init(amount: tr.taxIncluded.amount, currency: tr.taxIncluded.currency),
                    estimatedRefund: .init(amount: tr.estimatedRefund.amount, currency: tr.estimatedRefund.currency),
                    refunded: tr.refunded.map { .init(amount: $0.amount, currency: $0.currency) },
                    refundMethod: tr.refundMethod)
            })
    }

    var contractPayers: [Components.Schemas.Payer] {
        payers.map { .init(memberId: $0.memberID, amount: $0.amount) }
    }

    var contractSplit: Components.Schemas.Split {
        .init(mode: .init(rawValue: split.mode.rawValue) ?? .equal,
              parts: split.parts.map { .init(memberId: $0.memberID, shares: $0.shares, amount: $0.amount) })
    }
}

// MARK: - JSON 的值

/// 一个 JSON 值。比较两份字段（和键的次序无关）、拼合并补丁（能写 null）用。
enum JSONValue: Equatable, Sendable, Codable {
    case null
    case bool(Bool)
    case int(Int)
    case double(Double)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() {
            self = .null
        } else if let b = try? c.decode(Bool.self) {
            self = .bool(b)
        } else if let i = try? c.decode(Int.self) {
            self = .int(i)
        } else if let d = try? c.decode(Double.self) {
            self = .double(d)
        } else if let s = try? c.decode(String.self) {
            self = .string(s)
        } else if let a = try? c.decode([JSONValue].self) {
            self = .array(a)
        } else {
            self = .object(try c.decode([String: JSONValue].self))
        }
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case .null: try c.encodeNil()
        case .bool(let b): try c.encode(b)
        case .int(let i): try c.encode(i)
        case .double(let d): try c.encode(d)
        case .string(let s): try c.encode(s)
        case .array(let a): try c.encode(a)
        case .object(let o): try c.encode(o)
        }
    }

    /// 任何可编码的值 → JSON 值（编不出来时是 null）。
    init<T: Encodable>(encoding value: T) {
        // 比较和拼补丁用：不认识的值照样留着（编不出来会整条变成 null，补丁就把没改的字段都带上了）。
        // 发出去之前由 `TolerantValue.assertSendable` 拦。
        let encoder = JSONEncoder()
        encoder.userInfo[.keepsUnknownValues] = true
        guard let data = try? encoder.encode(value),
              let v = try? JSONDecoder().decode(JSONValue.self, from: data) else {
            self = .null
            return
        }
        self = v
    }

    /// 键排好序的 JSON 文字。
    static func data(_ object: [String: JSONValue]) -> Data {
        let e = JSONEncoder()
        e.outputFormatting = .sortedKeys
        return (try? e.encode(object)) ?? Data("{}".utf8)
    }
}
