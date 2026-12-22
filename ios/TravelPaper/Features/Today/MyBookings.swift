import SwiftUI

/// 预订清单里轮到你订的：认领、标为已订，每次都有撤回和冲突处理（网页 MyBookings、BookingRow）。
struct MyBookings: View {
    let overview: BookOverview
    @Environment(TodayStore.self) private var store
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let book = overview.book
        let rows = store.bookings.value.map { TodayLogic.myTurn($0.items, me: book.me, keep: store.touched) } ?? []
        let left = rows.filter { $0.status == .todo }.count
        TodaySection(title: Copy.today.bookings.heading, top: 28, identifier: "today.bookings") {
            if store.bookings.value != nil {
                Text(TodayCopy.bookingsLeft(left)).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            }
        } content: {
            if store.bookings.value == nil {
                if let error = store.bookings.error {
                    ErrorState(error: error, offline: !env.network.isOnline) { Task { await store.bookings.load() } }
                } else {
                    SkeletonBlock(height: 148)
                }
            } else if rows.isEmpty {
                NoteCard(text: Copy.today.bookings.none)
            } else {
                Card.list {
                    DividedRows(data: rows) { booking in
                        BookingRow(booking: booking, book: book, members: overview.members)
                    }
                }
            }
            RowLink(title: Copy.today.bookings.seeAll(overview.counts.bookingsTotal), weight: .medium) {
                router.follow(.bookings)
            }
        }
        .task { await store.bookings.load() }
    }
}

/// 一行预订：标题、谁负责 · 最晚哪天订 · 备注；右边「我来订」或「标为已订」，订好的是「已订」。
struct BookingRow: View {
    let booking: Booking
    let book: Book
    let members: [Member]
    @Environment(TodayStore.self) private var todayStore
    @Environment(BookStore.self) private var bookStore
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let b = booking
        let store = bookStore.bookings
        let pending = store.pending[b.id]
        let busy = pending != nil
        let mine = b.assigneeMemberId == book.me
        VStack(alignment: .leading, spacing: 10) {
            AdaptiveStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text(b.title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    Text(Self.metaLine(b, me: book.me, members: members)).tpFont(.label).foregroundStyle(.tp(.ink3))
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityElement(children: .combine)
                if b.status == .booked {
                    StatusTag(text: Copy.today.bookings.booked, tone: .done)
                } else if !book.archived, b.status == .todo, b.assigneeMemberId == nil {
                    actionButton(Copy.today.bookings.claim, kind: .accentOutline, write: .claim, busy: busy,
                                 spinning: pending == .claim)
                } else if !book.archived, b.status == .todo, mine {
                    actionButton(Copy.today.bookings.markBooked, kind: .secondary, write: .markBooked(nil), busy: busy,
                                 spinning: pending == .markBooked)
                }
            }
            if let conflict = store.conflict, conflict.bookingID == b.id {
                ConflictNotice(
                    by: TodayLogic.name(of: conflict.theirs.assigneeMemberId, me: book.me, members: members),
                    theirs: BookingsLogic.conflictText(
                        Self.metaLine(conflict.theirs, me: book.me, members: members), conflict.theirs, mine: b,
                        write: conflict.write,
                        book: MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)),
                    keepMineTitle: conflict.write == .claim ? Copy.today.bookings.claimAnyway
                        : Copy.today.bookings.markAnyway,
                    useTheirs: { store.useTheirs() },
                    keepMine: { Task { await store.useMine(env: env, overview: bookStore.overview) } }
                )
                .disabled(busy)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.booking.\(b.title)")
    }

    private func actionButton(_ title: String, kind: TPButtonKind, write: BookingsStore.Write, busy: Bool,
                              spinning: Bool) -> some View {
        Button {
            todayStore.touch(booking.id)
            Task { await bookStore.bookings.run(booking, write, env: env, overview: bookStore.overview) }
        } label: {
            Text(title).opacity(spinning ? 0 : 1)
                .overlay { if spinning { ProgressView().controlSize(.small) } }
        }
        .buttonStyle(.tp(kind))
        .disabled(busy)
    }

    /// 「还没人认领 · 最晚 12/4 订 · 备注」，订好的是「小禾订好了 · 可以顺手记到账本」（网页 metaLine）。
    nonisolated static func metaLine(_ b: Booking, me: String, members: [Member]) -> String {
        let name = TodayLogic.name(of: b.assigneeMemberId, me: me, members: members)
        let t = Copy.today.bookings.self
        if b.status == .booked { return "\(t.bookedBy(name ?? "")) · \(t.recordHint)" }
        let owner = b.assigneeMemberId == nil ? t.unclaimed : b.assigneeMemberId == me ? t.mine : t.by(name ?? "")
        let parts = [owner, b.dueDate.map { t.dueBy(DateText.monthDay($0)) }, b.note]
        return parts.compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}
