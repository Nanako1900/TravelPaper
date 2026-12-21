import SwiftUI

/// 路段（ui.md §6，reference/components/leg-connector.md，网页 components/ui/LegConnector）：两条日程之间的虚线连接，
/// 写方式、线路、时长和花费（13/19 墨 2，金额加粗），可有备注（12/17 墨 3）；下面一行是「每人」（花费按人算时）
/// 和「改这一段」；右边「看这一段」（竖向居中）。
struct LegConnector: View {
    let modeLabel: String
    var line: String?
    var minutes: Int?
    /// 写好的金额（`MoneyFormat.format`）。
    var cost: String?
    /// 花费是每人的：下面一行写「每人」。
    var perPerson = false
    var note: String?
    var onView: (() -> Void)?
    var onEdit: (() -> Void)?
    /// 「改这一段」的读屏名字（「改这一段：A → B」）。
    var editLabel: String?

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            Rectangle()
                .fill(.clear)
                .frame(width: 2)
                .frame(minHeight: 40)
                .overlay {
                    Line().stroke(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 2, dash: [4, 4]))
                }
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 0) {
                Text(summary).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                if let note, !note.isEmpty {
                    Text(note).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                if marker || onEdit != nil {
                    HStack(spacing: 12) {
                        if marker {
                            Text(Copy.ui.leg.perPerson).tpFont(.label).foregroundStyle(.tp(.ink3))
                        }
                        if let onEdit {
                            Button(Copy.route.editLeg, action: onEdit)
                                .buttonStyle(.tp(.link))
                                .accessibilityLabel(editLabel ?? Copy.route.editLeg)
                        }
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let onView {
                Button(Copy.ui.leg.view, action: onView)
                    .tpFont(.secondary, .semibold)
                    .foregroundStyle(.tp(.accent))
                    .frame(minHeight: TPSpace.target)
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .contain)
    }

    private var marker: Bool { cost != nil && perPerson }

    /// 「巴士 · 3 号线 · 约 35 分钟 · **JP¥600**」
    private var summary: AttributedString {
        var parts = [modeLabel]
        if let line, !line.isEmpty { parts.append(line) }
        if let minutes { parts.append(Copy.ui.leg.minutes(minutes)) }
        var text = AttributedString(parts.joined(separator: " · "))
        if let cost {
            text.append(AttributedString(" · "))
            var amount = AttributedString(cost)
            amount.inlinePresentationIntent = .stronglyEmphasized
            text.append(amount)
        }
        return text
    }

    private struct Line: Shape {
        func path(in rect: CGRect) -> Path {
            var p = Path()
            p.move(to: CGPoint(x: rect.midX, y: rect.minY))
            p.addLine(to: CGPoint(x: rect.midX, y: rect.maxY))
            return p
        }
    }
}

extension LegConnector {
    /// 从一条路段画（花费按这本书的币种写）。
    init(leg: Leg, book: MoneyBook, onView: (() -> Void)? = nil, onEdit: (() -> Void)? = nil, editLabel: String? = nil) {
        self.init(modeLabel: Copy.ui.leg.modes[leg.mode.rawValue], line: leg.line, minutes: leg.minutes,
                  cost: leg.cost.map { MoneyFormat.format($0.value, book: book) }, perPerson: leg.costPerPerson,
                  note: leg.note, onView: onView, onEdit: onEdit, editLabel: editLabel)
    }
}

#Preview("路段") {
    VStack(alignment: .leading) {
        LegConnector(modeLabel: "步行", minutes: 10, onEdit: {})
        LegConnector(modeLabel: "步行", minutes: 15, note: "沿河往北", onView: {}, onEdit: {})
        LegConnector(modeLabel: "巴士", minutes: 35, cost: "JP¥600", perPerson: true, note: "星原站 2 号站台", onEdit: {})
    }
    .padding(20)
}
