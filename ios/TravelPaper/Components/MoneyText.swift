import SwiftUI

/// 金额（ui.md §6，reference/components/money.md）：带币种符号、千分位、等宽数字。
/// 应收蓝、应付橙，始终带正负号和文字，不单靠颜色（ui.md §3）。
struct MoneyText: View {
    enum Role: Sendable { case plain, receivable, payable }

    let value: MoneyValue
    let book: MoneyBook
    var signed = false
    var role: Role = .plain
    var style: TPTextStyle = .body
    var weight: TPWeight = .semibold

    var body: some View {
        Text(signed ? MoneyFormat.formatSigned(value, book: book) : MoneyFormat.format(value, book: book))
            .tpFont(style, weight, digits: true)
            .foregroundStyle(color)
            .lineLimit(1)
            .fixedSize()
    }

    private var color: Color {
        switch role {
        case .plain: .tp(.ink)
        case .receivable: .tp(.accent)
        case .payable: .tp(.payable)
        }
    }
}

#Preview("金额") {
    let book = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
    VStack(alignment: .leading, spacing: 8) {
        MoneyText(value: .init(amount: 194_258, currency: "CNY"), book: book, signed: true, role: .receivable,
                  style: .control)
        MoneyText(value: .init(amount: -114_202, currency: "CNY"), book: book, signed: true, role: .payable,
                  style: .control)
        MoneyText(value: .init(amount: 16_500, currency: "JPY"), book: book)
    }
    .padding(20)
}
