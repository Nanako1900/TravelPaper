import SwiftUI

/// 开关（ui.md §6，reference/components/switch.md）：左边标签（14/21 中）和说明（12/17 墨 3），
/// 右边 52×30 的开关，关是强边线色、开是蓝。用系统的 Toggle，读屏和键盘都由系统处理。
struct TPSwitch: View {
    let title: String
    var hint: String?
    @Binding var isOn: Bool

    var body: some View {
        Toggle(isOn: $isOn) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title).tpFont(.control, .medium).foregroundStyle(.tp(.ink))
                if let hint { Text(hint).tpFont(.label).foregroundStyle(.tp(.ink3)) }
            }
        }
        .toggleStyle(TPToggleStyle())
    }
}

struct TPToggleStyle: ToggleStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        HStack(alignment: .center, spacing: 12) {
            configuration.label.frame(maxWidth: .infinity, alignment: .leading)
            Capsule()
                .fill(Color.tp(configuration.isOn ? .accent : .lineStrong))
                .frame(width: 52, height: 30)
                .overlay(alignment: configuration.isOn ? .trailing : .leading) {
                    Circle().fill(Color.tp(.surface)).frame(width: 24, height: 24).padding(3)
                }
                .frame(minHeight: TPSpace.target)
                .opacity(isEnabled ? 1 : 0.5)
                .tpAnimation(0.12, value: configuration.isOn)
        }
        .contentShape(Rectangle())
        .onTapGesture { if isEnabled { configuration.isOn.toggle(); Haptics.light() } }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isToggle)
        .accessibilityValue(configuration.isOn ? "1" : "0")
        .accessibilityAction { configuration.isOn.toggle() }
    }
}

/// 带标签的输入框（ui.md §6、§8，reference/components/input.md）：标签 13/19 中 墨 2，框高 44、
/// 内边距 12、强边线、圆角 10；出错时边线变应付橙，下面一句说明（13/19 橙），并且读屏把说明和输入框连在一起。
struct TPField<Input: View>: View {
    let label: String
    var error: String?
    var hint: String?
    @ViewBuilder var input: Input

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            // 输入框自己带着这个名字，读屏不重复念。
            Text(label).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
            input
                .tpFont(.emphasis)
                .padding(.horizontal, 12)
                .frame(minHeight: TPSpace.target)
                .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(error == nil ? .lineStrong : .payable), lineWidth: 1)
                }
                .accessibilityLabel(label)
                .accessibilityHint(error ?? hint ?? "")
            if let error {
                Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable))
            } else if let hint {
                Text(hint).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
        }
    }
}

/// 选项（ui.md §6 Choice，reference/components/choice.md）：选中墨底白字，未选中白底强边线；14/21 半粗，高 44。
/// `radio`：单选的一组前面带一个 16 点的圆（账本「怎么看」：按天、按类别、按人，网页是原生的单选框）。
/// `checkbox`：多选的一组前面带一个 16 点的方框（编辑日程项的「谁去」，网页是原生的复选框）。
struct ChoiceChip: View {
    let title: String
    let selected: Bool
    var weight: TPWeight = .semibold
    var radio = false
    var checkbox = false
    /// 占满一行（网页独占一行的 Choice，例如连接 AI 的「能替我开新书」）。
    var fullWidth = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                if radio { RadioDot(selected: selected) }
                if checkbox { CheckBox(selected: selected) }
                Text(title)
                    .tpFont(.control, weight)
                    .foregroundStyle(selected ? .tp(.white) : .tp(.ink))
            }
            .padding(.horizontal, 12)
            .frame(maxWidth: fullWidth ? .infinity : nil, minHeight: TPSpace.target, alignment: .leading)
            .background(selected ? Color.tp(.ink) : Color.tp(.surface),
                        in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                    .strokeBorder(Color.tp(selected ? .ink : .lineStrong), lineWidth: 1)
            }
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

/// 单选的圆：没选中是一圈墨 3，选中是白底里一个墨 3 的点。
private struct RadioDot: View {
    let selected: Bool

    var body: some View {
        ZStack {
            if selected {
                Circle().fill(Color.tp(.surface))
                Circle().fill(Color.tp(.ink3)).frame(width: 6, height: 6)
            } else {
                Circle().strokeBorder(Color.tp(.ink3), lineWidth: 1.5)
            }
        }
        .frame(width: 16, height: 16)
        .accessibilityHidden(true)
    }
}

/// 复选的方框：没选中是一圈墨 3 的圆角方框，选中是白底里一个墨色的勾。
private struct CheckBox: View {
    let selected: Bool

    var body: some View {
        ZStack {
            if selected {
                RoundedRectangle(cornerRadius: 3, style: .continuous).fill(Color.tp(.surface))
                Image(systemName: "checkmark").font(.system(size: 10, weight: .bold)).foregroundStyle(.tp(.ink))
            } else {
                RoundedRectangle(cornerRadius: 3, style: .continuous).strokeBorder(Color.tp(.ink3), lineWidth: 1.5)
            }
        }
        .frame(width: 16, height: 16)
        .accessibilityHidden(true)
    }
}

/// 选择框（ui.md §6，reference/components/choice.md 3、input.md 5）：标签 13/19 中 墨 2，框高 44、
/// 左 12 右 12、强边线、圆角 10，16/21 的字，右边一个向下的箭头。点开是系统的菜单，选中的打勾。
struct TPSelect: View {
    let label: String
    let options: [(value: String, title: String)]
    @Binding var selection: String
    /// 界面测试找这个选择框用（加在按钮本身上，不加在标签上）。
    var identifier: String?
    var error: String?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let current = options.first { $0.value == selection }?.title ?? ""
        VStack(alignment: .leading, spacing: 6) {
            Text(label).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2)).accessibilityHidden(true)
            Menu {
                Picker(label, selection: $selection) {
                    ForEach(options, id: \.value) { Text($0.title).tag($0.value) }
                }
            } label: {
                HStack(spacing: 8) {
                    Text(current).tpFont(.emphasis).foregroundStyle(.tp(.ink))
                        .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1).multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.down").font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.tp(.ink2))
                }
                .padding(.horizontal, 12)
                .frame(minHeight: TPSpace.target)
                .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                        .strokeBorder(Color.tp(error == nil ? .lineStrong : .payable), lineWidth: 1)
                }
                .contentShape(Rectangle())
            }
            .accessibilityLabel(label)
            .accessibilityValue(current)
            .accessibilityHint(error ?? "")
            .accessibilityIdentifier(identifier ?? "")
            if let error { Text(error).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
        }
    }
}

/// 分段切换（reference/components/segmented.md）：中性底 4 像素内边距、两段之间 4，选中的一段白底加一圈强边线。
struct TPSegmented<Value: Hashable>: View {
    let options: [(Value, String)]
    @Binding var selection: Value

    var body: some View {
        HStack(spacing: 4) {
            ForEach(options, id: \.0) { value, title in
                let selected = value == selection
                Button { selection = value } label: {
                    Text(title)
                        .tpFont(.control, selected ? .semibold : .regular)
                        .foregroundStyle(selected ? .tp(.ink) : .tp(.ink2))
                        .padding(.horizontal, 12)
                        .frame(maxWidth: .infinity, minHeight: TPSpace.target)
                        .background(selected ? Color.tp(.surface) : .clear,
                                    in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        // 选中的一段外面一圈强边线（segmented.md 2 的 0 0 0 1px 阴影）。
                        .overlay {
                            if selected {
                                RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                                    .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                            }
                        }
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(selected ? .isSelected : [])
            }
        }
        .padding(4)
        .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
    }
}

/// 筛选胶囊（reference/components/segmented.md 2、3）：选中墨底白字，未选中白底强边线，圆角 22。
struct FilterPill: View {
    let title: String
    let selected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .tpFont(.control)
                .foregroundStyle(selected ? .tp(.white) : .tp(.ink))
                .padding(.horizontal, 14)
                .frame(minHeight: TPSpace.target)
                .background(selected ? Color.tp(.ink) : Color.tp(.surface), in: Capsule())
                .overlay { Capsule().strokeBorder(Color.tp(selected ? .ink : .lineStrong), lineWidth: 1) }
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

#Preview("表单") {
    @Previewable @State var on = false
    @Previewable @State var text = ""
    @Previewable @State var seg = 0
    VStack(alignment: .leading, spacing: 16) {
        TPSwitch(title: "改动先等我确认", hint: "关着时它的改动直接生效，任何人都能撤回。", isOn: $on)
        TPField(label: "标题") { TextField("例如：示例之旅", text: $text) }
        TPField(label: "标题", error: "写一个标题") { TextField("", text: $text) }
        HStack { ChoiceChip(title: "JPY", selected: true) {}; ChoiceChip(title: "CNY", selected: false) {} }
        HStack {
            ChoiceChip(title: "按天", selected: true, weight: .regular, radio: true) {}
            ChoiceChip(title: "按类别", selected: false, weight: .regular, radio: true) {}
        }
        TPSelect(label: "日期", options: [("", "所有日子"), ("2026-12-10", "12/10 周四")], selection: .constant(""))
        TPSegmented(options: [(0, "按天"), (1, "按景点")], selection: $seg)
        HStack { FilterPill(title: "全部", selected: true) {}; FilterPill(title: "第1天 12/10", selected: false) {} }
    }
    .padding(20)
    .background(Color.tp(.ground))
}
