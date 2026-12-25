import SwiftUI

/// 预订清单（网页 pages/bookings/BookingsPage，产品设计 §5.2）：从今天、日程详情推入。分三组：轮到你、别人在订、
/// 订好了和不用了。每一行「我来订」「标为已订」（填实付金额和确认号）、凭证；成功后可撤回，被别人抢先改过时让人选。
/// 加一项、改一行（第 5 段）是这一页自己的面板。预订清单存在手机上，离线也能看。
struct BookingsPage: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router
    @State private var sheet: Sheet?
    /// 这一页上刚操作过的行留在原来那一组；离开这一页（返回）就不再钉着（网页 BookingsPage 的 pinned）。
    @State private var pinned: [String: BookingGroup] = [:]

    enum Sheet: Identifiable {
        case mark(Booking)
        case vouchers(Booking)
        /// 加一项（第 5 段）。
        case add
        /// 一行的「改」（第 5 段）。
        case edit(String)

        var id: String {
            switch self {
            case .mark(let b): "mark-\(b.id)"
            case .vouchers(let b): "vouchers-\(b.id)"
            case .add: "add"
            case .edit(let id): "edit-\(id)"
            }
        }
    }

    var body: some View {
        let list = bookStore.bookings.list
        let overview = bookStore.overview
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(title: Copy.bookings.title)
                StaleNote(resources: [overview, list]).padding(.horizontal, TPSpace.page).padding(.top, 8)
                if let value = overview.value, let bookings = list.value {
                    BookingsContent(overview: value, bookings: bookings.items, pinned: pinned, pin: pin) { sheet = $0 }
                } else if let failed = overview.value == nil ? overview.error : list.error {
                    if failed.isNoAccess {
                        Color.clear.frame(height: 1).onAppear { router.leaveBook(because: failed) }
                    } else {
                        ErrorState(error: failed, offline: !env.network.isOnline) {
                            Task { await load() }
                        }
                        .padding(.horizontal, TPSpace.page)
                        .padding(.top, 16)
                    }
                } else {
                    BookingsSkeleton()
                }
            }
            .padding(.bottom, 28)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let book = bookStore.book, !book.archived {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(Copy.bookings.add) { sheet = .add }
                        .tpFont(.control, .semibold)
                        .accessibilityIdentifier("bookings.add")
                }
            }
        }
        .pageRefresh { await load() }
        .task { await load() }
        .turnSheet(item: $sheet) { sheet, turn in
            switch sheet {
            case .mark(let booking):
                MarkBookedSheet(booking: booking, pin: pin, close: turn.close)
                    .presentationDetents([.medium, .large])
            case .vouchers(let booking):
                BookingVoucherSheet(booking: booking)
                    .presentationDetents([.medium, .large])
            case .add:
                AddBookingSheet(close: turn.close)
            case .edit(let id):
                EditBookingSheet(bookingID: id, pin: pin, close: turn.close)
            }
        }
        .accessibilityIdentifier("bookings.page")
    }

    private func pin(_ booking: Booking) {
        guard let me = bookStore.book?.me else { return }
        BookingsLogic.pin(booking, me: me, in: &pinned)
    }

    private func load() async {
        async let o: Void = bookStore.overview.load()
        async let b: Void = bookStore.bookings.list.load()
        _ = await (o, b)
    }
}

/// 三组，或者还没有要订的东西。
private struct BookingsContent: View {
    let overview: BookOverview
    let bookings: [Booking]
    let pinned: [String: BookingGroup]
    let pin: (Booking) -> Void
    let open: (BookingsPage.Sheet) -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let book = overview.book
        let groups = BookingsLogic.grouped(bookings, me: book.me, pinned: pinned)
        let today = DateText.today(in: book.timezone, now: env.clock.now())
        if bookings.isEmpty {
            EmptyState(message: Copy.bookings.emptyBody,
                       onAskAI: book.archived ? nil : { router.follow(.connectAI) },
                       onAdd: book.archived ? nil : { open(.add) })
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 20)
        }
        ForEach(BookingGroup.allCases, id: \.self) { key in
            if let rows = groups[key], !rows.isEmpty {
                VStack(alignment: .leading, spacing: 12) {
                    SectionHeader(title: key.title, aside: Copy.bookings.groupCount(rows.count))
                    Card.list {
                        ForEach(Array(rows.enumerated()), id: \.element.id) { i, b in
                            BookingListRow(booking: b, book: book, members: overview.members, today: today,
                                           pin: pin, open: open)
                            if i < rows.count - 1 { TPDivider() }
                        }
                    }
                }
                .padding(.horizontal, TPSpace.page)
                .padding(.top, 24)
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("bookings.group.\(key.rawValue)")
            }
        }
    }
}

/// 一行（网页 BookingListRow）：要订什么、谁负责、截止（快到了用琥珀色说出来）、实付和确认号、备注、状态；
/// 下面「我来订」或「标为已订」，右边凭证和「改」。
private struct BookingListRow: View {
    let booking: Booking
    let book: Book
    let members: [Member]
    let today: String
    let pin: (Booking) -> Void
    let open: (BookingsPage.Sheet) -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(AppRouter.self) private var router

    var body: some View {
        let b = booking
        let store = bookStore.bookings
        let pending = store.pending[b.id]
        let money = MoneyBook(localCurrency: book.localCurrency, settleCurrency: book.settleCurrency)
        VStack(alignment: .leading, spacing: 10) {
            AdaptiveStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(b.title).tpFont(.body, .semibold).foregroundStyle(.tp(b.status == .dropped ? .ink3 : .ink))
                    Text(BookingsLogic.ownerLine(b, me: book.me, members: members))
                        .tpFont(.label).foregroundStyle(.tp(.ink3))
                    ForEach(BookingsLogic.deadlines(b, today: today), id: \.kind) { line in
                        Text(line.text)
                            .tpFont(.label, line.urgent ? .semibold : .regular, digits: true)
                            .foregroundStyle(.tp(line.urgent ? .attention : .ink3))
                    }
                    if let paid = BookingsLogic.paidLine(b, book: money) {
                        Text(paid).tpFont(.label, digits: true).foregroundStyle(.tp(.ink3))
                    }
                    if let note = b.note, !note.isEmpty {
                        Text(note).tpFont(.label).foregroundStyle(.tp(.ink3))
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityElement(children: .combine)
                StatusTag(text: Copy.bookings.status[b.status.rawValue], tone: Self.tone(b.status))
            }
            if !book.archived { actions(b, pending: pending) }
            if let conflict = store.conflict, conflict.bookingID == b.id {
                let theirs = conflict.theirs
                ConflictNotice(
                    by: BookingsLogic.memberName(theirs.updatedByMemberId, me: book.me, members: members),
                    theirs: BookingsLogic.conflictText(
                        BookingsLogic.conflictSummary(theirs, me: book.me, members: members), theirs, mine: b,
                        write: conflict.write, book: money),
                    keepMineTitle: Copy.bookings.anyway[conflict.write.kind.rawValue],
                    useTheirs: { store.useTheirs() },
                    keepMine: { Task { await store.useMine(env: env, overview: bookStore.overview) } }
                )
                .disabled(pending != nil)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("bookings.row.\(b.title)")
    }

    @ViewBuilder private func actions(_ b: Booking, pending: BookingsStore.Kind?) -> some View {
        let count = b.attachmentIds?.count ?? 0
        // 辅助功能字号时上下排，按钮不截字。
        AdaptiveStack(spacing: 8) {
            if b.status == .todo, b.assigneeMemberId == nil {
                spinning(Copy.bookings.actions.claim, kind: .accentOutline, busy: pending != nil, spin: pending == .claim) {
                    pin(b)
                    Task { await bookStore.bookings.run(b, .claim, env: env, overview: bookStore.overview) }
                }
            } else if b.status == .todo, b.assigneeMemberId == book.me {
                spinning(Copy.bookings.actions.markBooked, kind: .secondary, busy: pending != nil,
                         spin: pending == .markBooked) {
                    open(.mark(b))
                }
            }
            Spacer(minLength: 0)
            // 文字链接的可点范围左右各多 8，至少 44 宽（网页 px-2）。
            Button { open(.vouchers(b)) } label: {
                Text(count > 0 ? Copy.bookings.voucher.count(count) : Copy.bookings.voucher.add)
                    .padding(.horizontal, 8).frame(minWidth: TPSpace.target)
            }
            .buttonStyle(.tp(.link))
            .accessibilityLabel(Copy.bookings.voucher.label(b.title))
            Button { open(.edit(b.id)) } label: {
                Text(Copy.bookings.actions.moreShort).padding(.horizontal, 8).frame(minWidth: TPSpace.target)
            }
            .buttonStyle(.tp(.link))
            .accessibilityLabel(Copy.bookings.actions.more(b.title))
        }
    }

    private func spinning(_ title: String, kind: TPButtonKind, busy: Bool, spin: Bool,
                          action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title).opacity(spin ? 0 : 1)
                .overlay { if spin { ProgressView().controlSize(.small) } }
        }
        .buttonStyle(.tp(kind))
        .disabled(busy)
    }

    static func tone(_ status: Components.Schemas.BookingStatus) -> StatusTag.Tone {
        switch status {
        case .todo: .attention
        case .booked: .done
        case .dropped, .unknownValue: .neutral
        }
    }
}

/// 照页面的样子画的骨架（网页 BookingsSkeleton）：两组，各一个小标题和一大块。
private struct BookingsSkeleton: View {
    var body: some View {
        SkeletonPage {
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 64, height: 24)
                SkeletonBlock(height: 360, radius: TPRadius.card)
            }
            .padding(.top, 24)
            VStack(alignment: .leading, spacing: 12) {
                SkeletonBlock(width: 80, height: 24)
                SkeletonBlock(height: 240, radius: TPRadius.card)
            }
            .padding(.top, 24)
        }
        .padding(.horizontal, TPSpace.page)
        .accessibilityIdentifier("bookings.loading")
    }
}
