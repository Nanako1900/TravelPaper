import SwiftUI

/// 谁带哪几样去海关、预计退多少（网页 features/ledger/taxRefund/DepartureBlockView）：回程当天和前一天，
/// 钉在今天页（`TaxRefundPin`）和退税清单的顶上。
struct DepartureBlock: View {
    let overview: BookOverview
    let data: TaxRefundOverview
    let today: String
    /// 叫得出名字的人（含已经离开的）；不给就用书的概览里的。
    var members: [Member]?

    var body: some View {
        let book = overview.book
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        let carry = TodayLogic.whoBrings(data)
        let t = Copy.taxRefunds.departure.self
        if let when = TodayLogic.departureCountdown(today: today, departure: data.departureDate), !carry.isEmpty {
            let date = DateText.dayLabel(data.departureDate)
            VStack(alignment: .leading, spacing: 12) {
                Text(t.heading).tpFont(.section, .bold).accessibilityAddTraits(.isHeader)
                Text(when == 0 ? t.today(date) : t.tomorrow(date)).tpFont(.secondary)
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(carry, id: \.passportMemberID) { c in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(t.bring(TodayLogic.nameOrSomeone(c.passportMemberID, me: book.me,
                                                                  members: members ?? overview.members), c.expenses.count))
                                .tpFont(.body, .semibold)
                            Text(c.expenses.map { $0.description ?? $0.taxRefund?.store ?? "" }
                                .joined(separator: Copy.itinerary.nameSep))
                                .tpFont(.secondary).foregroundStyle(.tp(.ink2))
                            if c.expected > 0 {
                                Text(Self.expect(t.expect, MoneyFormat.format(MoneyValue(amount: c.expected,
                                                                                         currency: c.currency),
                                                                              book: money)))
                                    .tpFont(.secondary, digits: true)
                            }
                            if c.conditional > 0 {
                                Text(t.ifQualifies + MoneyFormat.format(MoneyValue(amount: c.conditional,
                                                                                   currency: c.currency), book: money))
                                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                            }
                        }
                        .foregroundStyle(.tp(.ink))
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control,
                                                                              style: .continuous))
                    }
                }
                Text(t.reminder).tpFont(.secondary)
            }
            .foregroundStyle(.tp(.attention))
            .padding(TPSpace.card)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.tp(.attentionSoft), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
            .padding(.horizontal, TPSpace.page)
            .padding(.top, 16)
            .accessibilityElement(children: .contain)
        }
    }

    /// 「预计退 」加粗的金额。
    private static func expect(_ lead: String, _ amount: String) -> AttributedString {
        var bold = AttributedString(amount)
        bold.inlinePresentationIntent = .stronglyEmphasized
        return AttributedString(lead) + bold
    }
}
