import SwiftUI

/// 旅行日期（iOS 03 第二部分 B）：出发、回来。有内容落在新的日期之外时服务端整个不改，这里列出是哪几天，
/// 点一天去看它；不替人删。
struct TripDatesSection: View {
    let book: Book
    let members: [Member]
    @Environment(BookStore.self) private var bookStore
    @State private var start = ""
    @State private var end = ""
    @State private var error: String?
    @State private var held = HeldEdit<Book>()

    var body: some View {
        let t = Copy.ios.dates.self
        let store = bookStore.settings
        VStack(alignment: .leading, spacing: 12) {
            SettingsHeading(title: t.heading)
            Card {
                VStack(alignment: .leading, spacing: 12) {
                    if book.archived {
                        Text("\(DateText.dayLabel(book.startDate)) – \(DateText.dayLabel(book.endDate))")
                            .tpFont(.body).foregroundStyle(.tp(.ink))
                    } else {
                        SheetDateField(label: Copy.newBook.form.startLabel, date: $start, identifier: "settings.start")
                        SheetDateField(label: Copy.newBook.form.endLabel, date: $end, error: error, identifier: "settings.end")
                        BusyButton(title: t.save, busy: store.pendingKey == Self.key, action: save)
                            .accessibilityIdentifier("settings.saveDates")
                    }
                    if let c = store.conflict, c.key == Self.key {
                        SettingsConflictNotice(conflict: c, book: book, members: members) { reset() }
                    }
                    if let outside = store.outside { OutsideTripNotice(outside: outside) }
                }
            }
        }
        .padding(.horizontal, TPSpace.page)
        .onAppear { sync() }
        .onChange(of: Self.text(book)) { sync() }
        .onChange(of: [start, end]) { error = nil }
    }

    static let key = "book-dates"
    private static func text(_ b: Book) -> String { "\(b.startDate)/\(b.endDate)" }

    /// 服务端的日期变了就换上；人正在改的不动，保存时带开始改时看着的那一版（和书名一样，`HeldEdit`）。
    private func sync() {
        let parts = held.sync("\(start)/\(end)", server: Self.text(book), source: book).split(separator: "/").map(String.init)
        guard parts.count == 2 else { return }
        (start, end) = (parts[0], parts[1])
    }

    private func reset() {
        let now = bookStore.book ?? book
        held = HeldEdit()
        (start, end) = (now.startDate, now.endDate)
        sync()
    }

    private func save() {
        error = SettingsLogic.datesError(start, end)
        guard error == nil else { return Haptics.warning() }
        let base = held.target(server: Self.text(book), source: book)
        guard let write = SettingsWrite.dates(base, start: start, end: end) else { return }
        Task { await bookStore.settings.run(write, key: Self.key, done: Copy.ios.dates.saved, undoable: true) }
    }
}

/// 没改成：哪几天还有什么在新的日期之外。
private struct OutsideTripNotice: View {
    let outside: OutsideTrip
    @Environment(AppRouter.self) private var router

    var body: some View {
        let t = Copy.ios.dates.self
        VStack(alignment: .leading, spacing: 8) {
            Text(outside.headline).tpFont(.secondary).accessibilityIdentifier("settings.outside")
            ForEach(outside.days) { day in
                Button { router.follow(.day(day.date)) } label: {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(DateText.dayLabel(day.date)).tpFont(.control, .semibold)
                            Text(day.what.joined(separator: Copy.activity.phrase.fieldSeparator)).tpFont(.secondary)
                        }
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        Text(verbatim: "›").accessibilityHidden(true)
                    }
                    .frame(minHeight: TPSpace.target)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityHint(t.openDay(DateText.dayLabel(day.date)))
                .accessibilityIdentifier("settings.outside.\(day.date)")
            }
            if outside.partly { Text(t.outsidePartly).tpFont(.secondary).accessibilityIdentifier("settings.outside.partly") }
            if outside.hidden, !outside.days.isEmpty { Text(t.outsideMore).tpFont(.secondary) }
        }
        .foregroundStyle(.tp(.attention))
        .padding(.vertical, 10)
        .padding(.horizontal, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.attentionFaint), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .onAppear { UIAccessibility.post(notification: .announcement, argument: outside.headline) }
    }
}
