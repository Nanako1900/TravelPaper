import SwiftUI

/// 可以空着的日期（网页 `<input type="date">`，例如「最晚哪天订」「免费取消到哪天」）：空着时一个「选日期」，
/// 点了先填 `fallback`（没有就今天）再可以改；有日期时系统的日期选择器，右边一个「清除」。按 UTC 读写（`SheetDateField`）。
struct OptionalDateField: View {
    let label: String
    @Binding var date: String
    /// 点「选日期」时先填的一天（例如旅行的第一天）。
    var fallback: String?
    var error: String?
    var identifier = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
            HStack(spacing: 8) {
                if date.isEmpty {
                    Button {
                        date = fallback ?? SheetDateField.format(Date())
                    } label: {
                        Text(Copy.ui.dateEmpty).tpFont(.emphasis).foregroundStyle(.tp(.ink3))
                            .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(label)
                    .accessibilityValue(Copy.ui.dateEmpty)
                    .accessibilityIdentifier(identifier)
                } else {
                    DatePicker(label, selection: Binding(get: { SheetDateField.parse(date) ?? Date() },
                                                         set: { date = SheetDateField.format($0) }),
                               displayedComponents: .date)
                        .labelsHidden()
                        .fitsDatePicker()
                        .environment(\.locale, Locale(identifier: "zh_CN"))
                        .environment(\.timeZone, SheetDateField.utc)
                        .accessibilityIdentifier(identifier)
                    Spacer(minLength: 0)
                    Button { date = "" } label: {
                        Image(systemName: "xmark.circle.fill").font(.system(size: 17)).foregroundStyle(.tp(.ink3))
                            .frame(width: TPSpace.target, height: TPSpace.target).contentShape(Rectangle())
                    }
                    .accessibilityLabel(Copy.ios.form.clearDate(label))
                    .accessibilityIdentifier("\(identifier).clear")
                }
            }
            .padding(.leading, 12)
            .frame(minHeight: TPSpace.target)
            .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                    .strokeBorder(Color.tp(error == nil ? .lineStrong : .payable), lineWidth: 1)
            }
            if let error { Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
        }
    }
}

extension View {
    /// 系统的日期选择器不换行：字开到最大时「2026年12月8日」比屏幕还宽，会把整个面板撑出去。停在 AX2。
    func fitsDatePicker() -> some View { dynamicTypeSize(...DynamicTypeSize.accessibility2) }
}
