import SwiftUI

/// 路段（ui.md §6，reference/components/leg-connector.md）：两条日程之间的虚线连接，
/// 写方式和时长（13/19 墨 2），可有备注（12/17 墨 3），右边「看这一段」，下面可有「改这一段」。
struct LegConnector: View {
    let modeLabel: String
    var minutes: Int?
    var note: String?
    var onView: (() -> Void)?
    var onEdit: (() -> Void)?

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Rectangle()
                .fill(.clear)
                .frame(width: 2)
                .overlay {
                    Line().stroke(Color.tp(.lineStrong), style: StrokeStyle(lineWidth: 2, dash: [4, 4]))
                }
            VStack(alignment: .leading, spacing: 0) {
                Text(summary).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                if let note, !note.isEmpty {
                    Text(note).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                if let onEdit {
                    Button(Copy.route.editLeg, action: onEdit)
                        .buttonStyle(.tp(.link))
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

    private var summary: String {
        guard let minutes else { return modeLabel }
        return "\(modeLabel) · \(Copy.ui.leg.minutes(minutes))"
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

#Preview("路段") {
    VStack(alignment: .leading) {
        LegConnector(modeLabel: "步行", minutes: 10, onEdit: {})
        LegConnector(modeLabel: "步行", minutes: 15, note: "沿河往北", onView: {}, onEdit: {})
    }
    .padding(20)
}
