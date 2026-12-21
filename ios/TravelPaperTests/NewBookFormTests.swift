import Foundation
import Testing
@testable import TravelPaper

/// 对照网页 pages/new-book/formSchema.test.ts。
@Suite struct NewBookFormTests {
    func date(_ s: String) -> Date { DateText.utcDate(s)! }

    @Test func requiresTitleAndDates() {
        let e = NewBookForm().validate()
        #expect(e.title == Copy.newBook.errors.titleRequired)
        #expect(e.start == Copy.newBook.errors.startRequired)
        #expect(e.end == Copy.newBook.errors.endRequired)
    }

    @Test func endBeforeStartAndTooLong() {
        var f = NewBookForm(title: "示例之旅", start: date("2026-12-10"), end: date("2026-12-09"))
        #expect(f.validate().end == Copy.newBook.errors.endBeforeStart)
        // 和网页一样不限天数（服务端判断）。
        f.end = date("2027-06-30")
        #expect(f.validate().isEmpty)
    }

    @Test func titleLength() {
        var f = NewBookForm(title: String(repeating: "书", count: 81), start: date("2026-12-10"), end: date("2026-12-10"))
        #expect(f.validate().title == Copy.newBook.errors.titleTooLong)
        f.title = String(repeating: "书", count: 80)
        #expect(f.validate().title == nil)
    }

    @Test func companions() {
        var f = NewBookForm(title: "示例之旅", start: date("2026-12-10"), end: date("2026-12-14"))
        f.companions = ["小禾", " 小禾 ", "", "团\n团"]
        let e = f.validate()
        let ids = f.companions.map(\.id)
        #expect(e.companions[ids[0]] == nil)
        #expect(e.companions[ids[1]] == Copy.newBook.errors.nameDuplicate)
        #expect(e.companions[ids[2]] == Copy.newBook.errors.nameRequired)
        #expect(e.companions[ids[3]] == Copy.peopleMore.nameInvalid)
        // 删掉一行后，其余行的错误还跟着自己那一行。
        f.companions.remove(at: 0)
        let after = f.validate()
        #expect(after.companions[ids[1]] == nil)
        #expect(after.companions[ids[2]] == Copy.newBook.errors.nameRequired)
        f.companions = (0..<12).map { .init(stringLiteral: "人\($0)") }
        #expect(f.validate().tooMany == Copy.newBook.errors.tooMany)
    }

    @Test func buildsTheRequest() throws {
        var f = NewBookForm(title: " 示例之旅 ", start: date("2026-12-10"), end: date("2026-12-14"))
        f.settleCurrency = "CNY"
        f.companions = [" 小禾 "]
        let input = try #require(f.input)
        #expect(input.title == "示例之旅")
        #expect(input.startDate == "2026-12-10")
        #expect(input.endDate == "2026-12-14")
        #expect(input.settleCurrency == "CNY")
        #expect(input.localCurrency == "JPY")
        #expect(input.timezone == "Asia/Tokyo")
        #expect(input.memberNames == ["小禾"])
    }
}
