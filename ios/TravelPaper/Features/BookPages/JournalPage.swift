import SwiftUI

/// 手记（网页 pages/book/JournalPage，产品设计 §7.4）：这一天每个人写的，只能写自己的，别人的只能看。
/// 看哪一天由 `router.journalDate` 带进来（网页地址里的日期）；没有时是今天，不在旅行里就是最近的一天。
/// 归档的书只看。日期不在旅行里时回到旅书。
struct JournalPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss
    /// 正在看的一天（前一天、后一天在这一页里换）。
    @State private var date: String?
    /// 最近显示的是哪一天。
    @State private var shown: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                BookGate { overview in
                    let latest = date ?? initialDate(overview.book)
                    let day = heldDay(latest)
                    if day < overview.book.startDate || day > overview.book.endDate {
                        Color.clear.frame(height: 1).onAppear { dismiss() }
                    } else {
                        JournalDay(date: day, overview: overview) { show($0) }
                            .id(day)
                            .onChange(of: latest, initial: true) {
                                // 写到一半过了零点：留在写着的那一天。
                                if day == latest { shown = latest } else { date = day }
                            }
                    }
                }
            }
            .padding(.bottom, 28)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh {
            async let o: Void = bookStore.overview.load()
            if let day = date ?? bookStore.book.map(initialDate) { await bookStore.journal.day(day).load() }
            await o
        }
        .onAppear { if date == nil { date = router.journalDate } }
        // 手记里写着指向另一天手记的链接：路径没变，还是这一页，换成那一天。
        .onChange(of: router.journalDate) { _, new in if let new { date = new } }
        .opensBookLinks()
        .accessibilityIdentifier("journal.page")
    }

    private func initialDate(_ book: Book) -> String {
        if let d = router.journalDate { return d }
        let today = DateText.today(in: book.timezone, now: env.clock.now())
        return min(max(today, book.startDate), book.endDate)
    }

    /// 没选过日期时显示的是今天，过了零点会换成新的一天；写着的字还没保存就不换。
    private func heldDay(_ latest: String) -> String {
        guard date == nil, router.journalDate == nil, let shown, shown != latest,
              bookStore.journal.isDirty(shown) else { return latest }
        return shown
    }

    private func show(_ day: String) {
        date = day
        router.journalDate = day
    }
}

/// 一天的手记：我的（写），同行人写的（看），前一天和后一天。
private struct JournalDay: View {
    let date: String
    let overview: BookOverview
    let show: (String) -> Void
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let j = Copy.book.journal.self
        let day = bookStore.journal.day(date)
        VStack(alignment: .leading, spacing: 16) {
            PageTitle(title: j.title(DateText.dayLabel(date)))
            VStack(alignment: .leading, spacing: 16) {
                Text(j.intro).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                StaleNote(resource: day)
                ResourceView(resource: day, scope: .part) {
                    BookPagesSkeleton(heights: [160, 96])
                } content: { value in
                    let book = overview.book
                    MyJournalCard(date: date, book: book, mine: value.entries.first { $0.memberId == book.me })
                    others(value.entries.filter { $0.memberId != book.me })
                    dayLinks(book)
                }
            }
            .padding(.horizontal, TPSpace.page)
        }
        .task { await load() }
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let d: Void = bookStore.journal.day(date).load()
        async let m: Void = bookStore.ledger.members.load()
        _ = await (o, d, m)
    }

    private func others(_ entries: [Journal]) -> some View {
        let j = Copy.book.journal.self
        // 已经退出的人写的也叫得出名字（书的概览里只有在书里的人）。
        let members = bookStore.ledger.named(overview.members)
        return VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: j.others)
            if entries.isEmpty { Text(j.nobody).tpFont(.secondary).foregroundStyle(.tp(.ink3)) }
            ForEach(entries, id: \.id) { entry in
                let member = members.first { $0.id == entry.memberId }
                let name = member?.name ?? Copy.book.reader.untitledMember
                Card {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 8) {
                            if let member {
                                MemberAvatar(name: member.name, color: member.color, claimed: member.claimed, size: 24)
                                    .accessibilityHidden(true)
                            }
                            Text(name).tpFont(.control, .semibold).foregroundStyle(.tp(.ink))
                        }
                        MarkdownView(source: entry.bodyMd, style: .note, ground: .surface)
                    }
                }
                .accessibilityElement(children: .contain)
                .accessibilityLabel(Copy.book.reader.journalOf(name))
                .accessibilityIdentifier("journal.entry.\(name)")
            }
        }
    }

    private func dayLinks(_ book: Book) -> some View {
        let j = Copy.book.journal.self
        let previous = DateText.addDays(date, -1), next = DateText.addDays(date, 1)
        return HStack {
            if previous >= book.startDate { link(j.prev, previous, "journal.previous") }
            Spacer(minLength: 0)
            if next <= book.endDate { link(j.next, next, "journal.next") }
        }
    }

    private func link(_ title: String, _ day: String, _ identifier: String) -> some View {
        Button { show(day) } label: {
            Text(title).tpFont(.control).foregroundStyle(.tp(.accent))
                .frame(minWidth: TPSpace.target, minHeight: TPSpace.target)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(identifier)
    }
}

/// 我的手记（网页 JournalEditor）：明确的「保存」，旁边总有一句话说框里的存了没有。
private struct MyJournalCard: View {
    let date: String
    let book: Book
    let mine: Journal?
    @Environment(BookStore.self) private var bookStore

    var body: some View {
        let j = Copy.book.journal.self
        let store = bookStore.journal
        Card {
            VStack(alignment: .leading, spacing: 12) {
                if book.archived {
                    if let mine {
                        MarkdownView(source: mine.bodyMd, style: .note, ground: .surface)
                    } else {
                        Text(j.nothingYet).tpFont(.body).foregroundStyle(.tp(.ink3))
                    }
                } else {
                    if let theirs = store.conflicts[date] {
                        ConflictNotice(by: Copy.common.you,
                                       theirs: String(Markdown.plainText(theirs.bodyMd).prefix(120)),
                                       useTheirs: { store.useTheirs(date) },
                                       keepMine: { Task { await store.useMine(date, me: book.me) } })
                            .disabled(store.saving != nil)
                            .accessibilityIdentifier("journal.conflict")
                    }
                    editor
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(j.mine)
    }

    private var editor: some View {
        let j = Copy.book.journal.self
        let store = bookStore.journal
        let text = Binding(get: { store.text(date, me: book.me) }, set: { store.edit(date, text: $0, me: book.me) })
        let dirty = store.isDirty(date), saving = store.saving == date
        let tooLong = JournalStore.tooLong(text.wrappedValue)
        return VStack(alignment: .leading, spacing: 8) {
            TPField(label: j.mineLabel, error: tooLong ? j.tooLong : nil, hint: j.mineHint) {
                TextField("", text: text, axis: .vertical)
                    .lineLimit(6...12)
                    .lineSpacing(8)
                    .tpFont(.body)
                    .padding(.vertical, 10)
                    .frame(minHeight: 188, alignment: .topLeading)
                    .accessibilityIdentifier("journal.text")
            }
            AdaptiveStack {
                Text(status(dirty: dirty, saving: saving)).tpFont(.secondary)
                    .foregroundStyle(.tp(dirty ? .attention : .ink3))
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("journal.status")
                BusyButton(title: j.save, kind: .primary, busy: saving) {
                    guard !tooLong else { return Haptics.warning() }
                    Task { await store.save(date, me: book.me) }
                }
                .disabled(!dirty || store.saving != nil)
                .accessibilityIdentifier("journal.save")
            }
        }
    }

    private func status(dirty: Bool, saving: Bool) -> String {
        let j = Copy.book.journal.self
        if saving { return j.saving }
        if dirty { return j.unsaved }
        return mine.map { j.savedAt(DateText.timestamp($0.updatedAt, timeZone: book.timezone)) } ?? j.nothingYet
    }
}
