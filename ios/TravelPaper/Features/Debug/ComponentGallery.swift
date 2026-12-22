#if DEBUG
import SwiftUI

/// 组件总览（只在调试版里有）：ui.md §6 的每个组件，用示例之旅的假数据各摆一遍。
/// 从我的旅书底部的「组件总览」进来；每个组件文件里也有自己的预览。
struct ComponentGallery: View {
    @State private var on = true
    @State private var seg = "all"
    @State private var day = "2026-12-11"
    @State private var chip = 1
    @State private var text = ""
    @Environment(ToastCenter.self) private var toasts

    private let book = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")
    private let people: [MemberAvatarStack.Person] = [
        .init(id: "1", name: "阿树", color: 0, claimed: true),
        .init(id: "2", name: "小禾", color: 1, claimed: true),
        .init(id: "3", name: "团团", color: 2, claimed: false),
    ]

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                group("Page header") {
                    PageTitle(eyebrow: "示例之旅", title: "行程") {
                        Button("记一笔") {}.buttonStyle(.tp(.pillPrimary))
                    }
                    .padding(.horizontal, -TPSpace.page)
                }
                group("Banner") { ArchivedBanner().padding(.horizontal, -TPSpace.page) }
                group("Button") {
                    Button("开一本") {}.buttonStyle(.tp(.primary, fullWidth: true))
                    HStack {
                        Button("加一位") {}.buttonStyle(.tp(.secondary))
                        Button("复制") {}.buttonStyle(.tp(.accentOutline))
                        Button("记一笔") {}.buttonStyle(.tp(.pillPrimary))
                    }
                    HStack {
                        Button("全部") {}.buttonStyle(.tp(.pill))
                        Button("进入这本书") {}.buttonStyle(.tp(.link))
                        Button("删掉") {}.buttonStyle(.tp(.destructiveLink))
                    }
                }
                group("Card") {
                    Card { Text("示例之旅").tpFont(.section, .bold) }
                    Card(dashed: true) { Text("还没有安排").tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
                }
                group("Status tag") {
                    FlowRow(spacing: 6) {
                        StatusTag(text: "待订", tone: .attention)
                        StatusTag(text: "已订", tone: .done)
                        StatusTag(text: "修改", tone: .accent)
                        StatusTag(text: "已删除", tone: .removed)
                        StatusTag(text: "出发前", tone: .neutral)
                    }
                }
                group("Choice / Segmented / Switch") {
                    HStack {
                        ChoiceChip(title: "平分", selected: chip == 1) { chip = 1 }
                        ChoiceChip(title: "按比例", selected: chip == 2) { chip = 2 }
                    }
                    TPSegmented(options: [("all", "全部"), ("mine", "我的")], selection: $seg)
                    TPSwitch(title: "只看和我有关的", hint: "其他人的花费先收起来", isOn: $on)
                }
                group("Input") {
                    TPField(label: "标题") { TextField("例如：示例之旅", text: $text) }
                    TPField(label: "标题", error: "写一个标题") { TextField("", text: $text) }
                }
                group("Date strip") {
                    DateStrip(days: DateText.range("2026-12-10", "2026-12-14").map { .init(date: $0) }, selected: $day)
                        .padding(.horizontal, -TPSpace.page)
                }
                group("Timeline row / Leg connector") {
                    Card.list {
                        TimelineRow(time: .clock("09:30"), title: "雾川站集合", note: "北口的钟楼下",
                                    tags: [StatusTag(text: "待订", tone: .attention)]) { EmptyView() }
                        LegConnector(modeLabel: "步行", minutes: 12)
                        TimelineRow(time: .period("下午"), title: "星原美术馆") { EmptyView() }
                    }
                }
                group("Money") {
                    HStack(spacing: 16) {
                        MoneyText(value: .init(amount: 13200, currency: "JPY"), book: book)
                        MoneyText(value: .init(amount: 194_258, currency: "CNY"), book: book, role: .receivable)
                        MoneyText(value: .init(amount: -114_202, currency: "CNY"), book: book, role: .payable)
                    }
                }
                group("Member avatar") {
                    HStack(spacing: 16) {
                        MemberAvatar(name: "阿树", color: 0)
                        MemberAvatar(name: "团团", color: 2, claimed: false)
                        MemberAvatarStack(people: people)
                    }
                }
                group("Empty / Error / Skeleton") {
                    EmptyState(message: "这一天还没有安排。", onAskAI: {}, onAdd: {})
                    ErrorState(error: APIError.network) {}
                    SkeletonBlock(height: 60, radius: TPRadius.card)
                }
                group("Conflict notice / Diff row") {
                    ConflictNotice(by: "小禾", theirs: "10:30 出发", useTheirs: {}, keepMine: {})
                    Card.list {
                        DiffRow(kind: .add, title: "星原美术馆", byline: "阿树 · 10:02")
                        DiffRow(kind: .modify, title: "雾川站集合", fields: ["时间：9:30 → 10:00"])
                    }
                }
                group("Undo toast / On the road") {
                    Button("显示撤回提示") { toasts.show("删掉了「星原美术馆」") { } }
                        .buttonStyle(.tp(.secondary))
                    OnTheRoadBar(onCapture: {}, onAddExpense: {})
                }
                group("Photo credit") {
                    PhotoCredit(origin: .external, sourceName: "Wikimedia Commons", sourceURL: nil)
                    PhotoCredit(origin: .aiGenerated, sourceName: "示例", sourceURL: nil)
                }
                group("Bottom sheet") {
                    SheetContainer(title: "记一笔") { Text("面板内容").tpFont(.body) }
                        .frame(height: 160)
                        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card))
                }
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.bottom, 40)
        }
        .background(Color.tp(.ground))
        .navigationTitle("组件总览")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func group(_ name: String, @ViewBuilder _ content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(name).tpFont(.label, .semibold).foregroundStyle(.tp(.ink3))
            content()
        }
    }
}

#Preview {
    NavigationStack { ComponentGallery() }
        .environment(ToastCenter())
}
#endif
