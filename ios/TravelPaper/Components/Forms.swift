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
struct ChoiceChip: View {
    let title: String
    let selected: Bool
    var weight: TPWeight = .semibold
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .tpFont(.control, weight)
                .foregroundStyle(selected ? .tp(.white) : .tp(.ink))
                .padding(.horizontal, 12)
                .frame(minHeight: TPSpace.target)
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

/// 分段切换（reference/components/segmented.md）：中性底 4 像素内边距，选中的一段白底。
struct TPSegmented<Value: Hashable>: View {
    let options: [(Value, String)]
    @Binding var selection: Value

    var body: some View {
        HStack(spacing: 0) {
            ForEach(options, id: \.0) { value, title in
                let selected = value == selection
                Button { selection = value } label: {
                    Text(title)
                        .tpFont(.control, selected ? .semibold : .regular)
                        .foregroundStyle(selected ? .tp(.ink) : .tp(.ink2))
                        .frame(maxWidth: .infinity, minHeight: TPSpace.target)
                        .background(selected ? Color.tp(.surface) : .clear,
                                    in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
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
        TPSegmented(options: [(0, "按天"), (1, "按景点")], selection: $seg)
        HStack { FilterPill(title: "全部", selected: true) {}; FilterPill(title: "第1天 12/10", selected: false) {} }
    }
    .padding(20)
    .background(Color.tp(.ground))
}
