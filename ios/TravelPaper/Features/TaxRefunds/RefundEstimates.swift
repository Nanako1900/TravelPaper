import SwiftUI

/// 退税大概能退多少：我的、共同的账各写在路上和没到门槛的，没算进来的几笔各说一句。账本、退税清单、回来后都用它。
struct RefundEstimates: View {
    let summary: Components.Schemas.RefundSummary
    let money: MoneyBook

    var body: some View {
        let list = RefundEstimate.list(summary)
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                ForEach(list) { part in
                    VStack(alignment: .leading, spacing: 0) {
                        Text(part.title).tpFont(.label).foregroundStyle(.tp(.ink3))
                        if let amounts = part.amounts(money) {
                            Text(amounts).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink2))
                        }
                        ForEach(part.notes, id: \.self) {
                            Text($0).tpFont(.secondary).foregroundStyle(.tp(.attention))
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityElement(children: .combine)
                    .accessibilityIdentifier(part.id == .mine ? "refunds.mine" : "refunds.shared")
                }
                if list.count > 1 {
                    Text(Copy.ios.refunds.overlap).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
            }
        }
    }
}
