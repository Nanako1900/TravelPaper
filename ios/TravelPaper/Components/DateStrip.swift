import SwiftUI

/// 日期条（ui.md §6，reference/components/date-strip.md）：一排日期，当前那天墨底白字。
/// 每天 60 高，圆角 12，上面一个字的星期（11/14），下面日（17/24 粗、等宽数字），天与天之间 6。
/// 一周以内的天数平分整行（网页 flex-1）；更长的行程每天至少 48 宽，横滑，选中的那天保持在视野里。
struct DateStrip: View {
    struct Day: Identifiable, Hashable, Sendable {
        let date: String   // YYYY-MM-DD
        var id: String { date }
    }

    let days: [Day]
    @Binding var selected: String
    /// 拖到某一天上放下（行程：把一项拖到另一天）。拖着的文字和那一天；收下了返回 true。nil 是不收。
    var onDrop: ((_ payload: String, _ date: String) -> Bool)?
    @State private var width: CGFloat = 0

    /// 每天多宽：平分可用的宽度，最少 48。
    static func dayWidth(available: CGFloat, count: Int) -> CGFloat {
        guard count > 0, available > 0 else { return 65 }
        let n = CGFloat(count)
        return max(48, (available - 2 * TPSpace.page - 6 * (n - 1)) / n)
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(days) { day in
                        DateStripDay(date: day.date, selected: day.date == selected,
                                     width: Self.dayWidth(available: width, count: days.count), onDrop: onDrop) {
                            selected = day.date
                            Haptics.light()
                        }
                        .id(day.date)
                    }
                }
                .padding(.horizontal, TPSpace.page)
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
            .onAppear { proxy.scrollTo(selected, anchor: .center) }
            .onChange(of: selected) { _, new in
                withAnimation(.easeOut(duration: 0.2)) { proxy.scrollTo(new, anchor: .center) }
            }
        }
        .accessibilityLabel(Copy.ui.dateStripLabel)
    }
}

struct DateStripDay: View {
    let date: String
    let selected: Bool
    var width: CGFloat = 65
    var onDrop: ((_ payload: String, _ date: String) -> Bool)?
    let action: () -> Void
    @State private var targeted = false

    var body: some View {
        if let onDrop {
            day
                .dropDestination(for: String.self) { payloads, _ in
                    payloads.first.map { onDrop($0, date) } ?? false
                } isTargeted: { targeted = $0 }
        } else {
            day
        }
    }

    private var day: some View {
        Button(action: action) {
            VStack(spacing: 2) {
                Text(DateText.weekdayShort(date)).tpFont(.nav)
                Text(DateText.dayOfMonth(date)).tpFont(.section, .bold, digits: true)
            }
            .foregroundStyle(selected ? .tp(.white) : .tp(.ink))
            .padding(.vertical, 6)
            .frame(width: width)
            .frame(minHeight: 60)
            .background(selected ? Color.tp(.ink) : Color.tp(.surface),
                        in: RoundedRectangle(cornerRadius: TPRadius.dateDay, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.dateDay, style: .continuous)
                    .strokeBorder(targeted ? Color.tp(.accent) : selected ? Color.tp(.ink) : Color.tp(.lineStrong),
                                  lineWidth: targeted ? 2 : 1)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(DateText.full(date))
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

#Preview("日期条") {
    @Previewable @State var selected = "2026-12-10"
    DateStrip(days: ["2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13", "2026-12-14"].map(DateStrip.Day.init),
              selected: $selected)
        .padding(.vertical, 20)
        .background(Color.tp(.ground))
}
