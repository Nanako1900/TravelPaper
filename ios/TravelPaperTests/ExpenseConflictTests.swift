import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 两个人同时改一笔账（NNK-51）：「还是用我的」只带我改过的栏，对方改的留着；晚到的回答不落到后来打开的面板上。
@Suite(.timeLimit(.minutes(1))) @MainActor struct ExpenseConflictTests {
    let t = FakeTransport()

    static func refund(_ change: (String, String)...) -> String {
        change.reduce(LedgerSample.refund()) { $0.replacingOccurrences(of: $1.0, with: $1.1) }
    }

    static func json(_ refund: String, version: Int) -> String {
        LedgerSample.expenseJSON("e1", amount: 4620, currency: "JPY", payers: #"[{"member_id":"a","amount":4620}]"#,
                                 refund: refund, description: "药妆", version: version)
    }

    func model(_ request: ExpenseSheetRequest) throws -> ExpenseSheetModel {
        ExpenseSheetModel(request: request, book: try SettingsSample.book(), members: try LedgerSample.four(),
                          today: "2026-12-11")
    }

    func editing() throws -> ExpenseSheetModel { try model(.edit(try decodeSchema(Self.json(LedgerSample.refund(), version: 1)))) }

    /// 每次 PATCH 的 `tax_refund`，和请求体里都有哪些键。
    func patches() throws -> [[String: JSONValue]] {
        try t.requests.filter { $0.0.method == .patch }.map {
            guard case .object(let o) = try JSONDecoder().decode(JSONValue.self, from: Data(try #require($0.1).utf8)) else { return [:] }
            return o
        }
    }

    /// 甲改了 `mine`，乙先存成 `theirs`；甲选「还是用我的」。返回两次请求体。
    func useMine(_ mine: (inout ExpenseForm.Values) -> Void, over theirs: String) async throws -> [[String: JSONValue]] {
        let env = LedgerSafetyTests().env(t), ledger = LedgerStore(bookID: "b", env: env), model = try editing()
        mine(&model.values)
        t.reply("patchExpense", .init(status: 409, body: SettingsSample.conflict(Self.json(theirs, version: 2))))
        await model.submit(ledger: ledger, env: env) {}
        #expect(model.conflict?.theirs.version == 2)
        t.reply("patchExpense", .init(status: 200, body: Self.json(theirs, version: 3)))
        await model.useMine(ledger: ledger, env: env) {}
        #expect(model.error == nil && model.conflict == nil)
        return try patches()
    }

    /// 情况 1：乙标了「海关已确认」，甲改店名。带着旧的状态发，服务端回 422 invalid_refund_transition，一直存不上。
    @Test func theirRefundStatusIsNotSentBack() async throws {
        let sent = try await useMine({ $0.trStore = "星原药妆" }, over: Self.refund(("pending_customs", "customs_confirmed")))
        let mine: [String: JSONValue] = ["tax_refund": .object(["store": .string("星原药妆")])]
        #expect(sent == [mine, mine])
    }

    /// 情况 2：两个人改的不是同一栏，都留着。税率、含税金额、预计退税是一栏。
    @Test func eachRefundFieldIsItsOwn() async throws {
        let theirs = Self.refund((#""refund_method":null"#, #""refund_method":"信用卡""#), ("雾川药妆", "雾川药妆二店"))
        let sent = try await useMine({ $0.trIncluded = "4400"; $0.trEstimate = "400"; $0.trPassport = "b" }, over: theirs)
        #expect(sent.last == ["tax_refund": .object([
            "passport_member_id": .string("b"), "tax_rate": .string("0.10"),
            "tax_included": .object(["amount": .int(4400), "currency": .string("JPY")]),
            "estimated_refund": .object(["amount": .int(400), "currency": .string("JPY")]),
        ])])
    }

    /// 乙把退税整个去掉了，甲改的店名没有地方合：整份写回去（服务端要全部字段）。
    @Test func aRefundTheyRemovedIsWrittenWhole() async throws {
        let sent = try await useMine({ $0.trStore = "星原药妆" }, over: "null")
        #expect(sent.first == ["tax_refund": .object(["store": .string("星原药妆")])])
        guard case .object(let whole)? = sent.last?["tax_refund"] else { Issue.record("没有退税"); return }
        #expect(whole["store"] == .string("星原药妆") && whole["status"] == .string("pending_customs"))
        #expect(whole["tax_included"] != nil && whole["purchase_date"] != nil && whole["passport_member_id"] != nil)
    }

    /// 甲去掉退税：照样整个清掉。
    @Test func removingTheRefundStillClearsIt() async throws {
        let sent = try await useMine({ $0.taxRefund = false }, over: Self.refund(("雾川药妆", "雾川药妆二店")))
        #expect(sent.last == ["tax_refund": .null])
    }

    // MARK: - 晚到的回答（AC-5）

    /// 从待整理的一张图记账，还没等到回答就关掉、换一张再记：先到的那笔账挂上它自己的图，不是后一张。
    @Test func aLateExpenseTakesItsOwnPictureNotTheNextOne() async throws {
        let env = LedgerSafetyTests().env(t), ledger = LedgerStore(bookID: "b", env: env), gate = Gate()
        t.reply("createExpense", OutboxLiveTests.created("e1", amount: 1200))
        t.onRequest = { op in if op == "createExpense" { await gate.pass() } }
        var filed: [String] = []
        func present(_ id: String) throws -> ExpenseSheetModel {
            let a: Components.Schemas.Attachment = try decodeSchema(EditBSample.attachment(id))
            ledger.presentFromAttachment(a) { e, _ in filed.append("\(id) → \(e.id)") }
            return try model(.fromAttachment(a))
        }
        let first = try present("a1")
        first.values.amount = "1200"
        let saving = Task { await first.submit(ledger: ledger, env: env) {} }
        await gate.arrived()
        ledger.expenseSheet = nil
        _ = try present("a2")
        await gate.release()
        await saving.value
        #expect(filed == ["a1 → e1"])
    }
}
