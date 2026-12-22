import SwiftUI

/// 还在选的一项的备选（网页 ItemCandidates，契约 Candidate）：并排、左右滑着比，每个带「定下这家」。
/// 定下之后读起来就是那一个；其余收在「看另外 N 个备选」后面，那里可以改选；「撤回决定」回到待定。
/// 每次写入先画出来，服务端不同意就放回；版本冲突时换上最新的这一项，并说是谁刚改过。
struct ItemCandidates: View {
    let item: Item
    let book: Book
    let members: [Member]
    /// 书所在地的今天，判断截止日期是否已过。
    let today: String
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @State private var showOthers = false

    var body: some View {
        let list = item.candidates ?? []
        let t = Copy.candidates.self
        let store = bookStore.itinerary
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                if item.undecided == true {
                    Text(t.heading(list.count))
                        .tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                    if let by = item.decideBy {
                        let passed = by < today
                        Text(passed ? t.deadlinePassed(DateText.monthDay(by)) : t.deadline(DateText.monthDay(by)))
                            .tpFont(.secondary)
                            .foregroundStyle(.tp(passed ? .payable : .attention))
                    }
                    notice(store)
                    carousel(list, all: list, label: ItineraryCopy.choose(item._type))
                    if list.count > 1 {
                        Text(t.compareHint).tpFont(.label).foregroundStyle(.tp(.ink3))
                    }
                } else {
                    let others = list.filter { $0.id != item.chosenCandidateId }
                    Text(t.chosenHeading(list.count))
                        .tpFont(.label, .semibold).foregroundStyle(.tp(.ink3)).accessibilityAddTraits(.isHeader)
                    notice(store)
                    FlowRow(spacing: 16) {
                        if !others.isEmpty {
                            Button(showOthers ? t.hideOthers : t.showOthers(others.count)) { showOthers.toggle() }
                                .buttonStyle(.tp(.link))
                                .accessibilityValue(showOthers ? t.hideOthers : "")
                        }
                        if !book.archived {
                            Button(t.withdraw) { send(nil) }
                                .buttonStyle(.tp(.link))
                                .disabled(store.pending[item.id] != nil)
                                .overlay { if store.pending[item.id] == ItineraryStore.withdraw { ProgressView() } }
                        }
                    }
                    if showOthers {
                        carousel(others, all: list, label: t.change)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    @ViewBuilder private func notice(_ store: ItineraryStore) -> some View {
        if let notice = store.notices[item.id] {
            Text(notice)
                .tpFont(.secondary)
                .foregroundStyle(.tp(.attention))
                .padding(.vertical, 10)
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .accessibilityAddTraits(.updatesFrequently)
        }
    }

    /// 横着排、左右滑，一张一张停住；卡片一样高，「定下」都在底边。
    private func carousel(_ shown: [Candidate], all: [Candidate], label: String) -> some View {
        ScrollView(.horizontal) {
            HStack(alignment: .top, spacing: 12) {
                ForEach(shown, id: \.id) { c in
                    CandidateCard(
                        candidate: c,
                        n: (all.firstIndex { $0.id == c.id } ?? 0) + 1,
                        total: all.count,
                        chosen: c.id == item.chosenCandidateId,
                        book: book,
                        action: book.archived ? nil : .init(label: label, primary: item.undecided == true,
                                                            busy: bookStore.itinerary.pending[item.id] == c.id,
                                                            disabled: bookStore.itinerary.pending[item.id] != nil) {
                            send(c)
                        }
                    )
                    .containerRelativeFrame(.horizontal) { width, _ in min(320, (width - 2 * TPSpace.page) * 0.78) }
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            .scrollTargetLayout()
            .padding(.horizontal, TPSpace.page)
            .padding(.vertical, 4)
        }
        .scrollIndicators(.hidden)
        .scrollTargetBehavior(.viewAligned)
        .padding(.horizontal, -TPSpace.page)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Copy.candidates.listLabel)
    }

    private func send(_ candidate: Candidate?) {
        Task {
            if await bookStore.itinerary.choose(item, candidate, env: env, overview: bookStore.overview) {
                showOthers = false
            }
        }
    }
}

/// 一个备选（网页 CandidateCard）：配图和来源、名字、估价、地址、链接、备注，按同样的顺序排，方便对着比。
struct CandidateCard: View {
    struct Action {
        let label: String
        let primary: Bool
        let busy: Bool
        let disabled: Bool
        let run: () -> Void
    }

    let candidate: Candidate
    let n: Int
    let total: Int
    let chosen: Bool
    let book: Book
    let action: Action?
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let c = candidate
        let t = Copy.candidates.self
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        VStack(alignment: .leading, spacing: 10) {
            if let photoID = c.photoIds.first { photo(photoID) }
            Text(c.name).tpFont(.body, .bold).foregroundStyle(.tp(.ink)).fixedSize(horizontal: false, vertical: true)
            VStack(alignment: .leading, spacing: 8) {
                fact(t.estimate) {
                    if let e = c.estimate {
                        Text(MoneyFormat.formatRange(min: e.min, max: e.max, currency: e.currency, book: money)
                             + (c.estimatePerPerson ? " \(t.perPerson)" : ""))
                            .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink))
                    } else {
                        Text(t.noEstimate).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                }
                fact(t.address) {
                    if let address = c.place?.address, !address.isEmpty {
                        Text(address).tpFont(.secondary).foregroundStyle(.tp(.ink)).selectableText()
                    } else {
                        Text(c.place?.name ?? t.noAddress).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    }
                }
                let links = DetailFacts.links(c.links)
                if !links.isEmpty {
                    fact(t.links) {
                        ForEach(links, id: \.url) { l in
                            InlineLink(title: l.label, url: l.url, style: .secondary, stacked: links.count > 1)
                        }
                    }
                }
                if let note = c.note?.trimmingCharacters(in: .whitespacesAndNewlines), !note.isEmpty {
                    fact(t.note) { Text(note).tpFont(.secondary).foregroundStyle(.tp(.ink)) }
                }
            }
            Spacer(minLength: 0)
            if let action {
                Button(action: action.run) {
                    HStack(spacing: 6) {
                        if action.busy { ProgressView().tint(action.primary ? .tp(.white) : .tp(.ink)) }
                        Text(action.label)
                    }
                }
                .buttonStyle(.tp(action.primary ? .primary : .secondary, fullWidth: true))
                .disabled(action.disabled)
                .accessibilityLabel(t.named(action.label, c.name))
                .padding(.top, 4)
            }
        }
        .padding(12)
        .frame(maxHeight: .infinity, alignment: .top)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous)
                .strokeBorder(Color.tp(chosen ? .accent : .line), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(t.option(n, total, c.name))
    }

    private func fact<V: View>(_ label: String, @ViewBuilder value: () -> V) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(label).tpFont(.label).foregroundStyle(.tp(.ink3))
            value()
        }
        // 卡片一样高时，矮的那张会先把字压成一行（只剩「…」），再把空出来的留在下面。
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// 第一张图（缩略图，4:3）和它的来源。
    private func photo(_ id: String) -> some View {
        let resource = bookStore.itinerary.attachment(id)
        return VStack(alignment: .leading, spacing: 4) {
            Color.clear
                .aspectRatio(4.0 / 3.0, contentMode: .fit)
                .overlay { RemoteImage(path: resource.value?.urls.thumb) }
                .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                .accessibilityElement()
                .accessibilityLabel(Copy.candidates.photoAlt(candidate.name))
                .accessibilityAddTraits(.isImage)
            if let credit = resource.value?.photo { PhotoCredit(credit) }
        }
        .task(id: id) { await resource.load() }
    }
}
