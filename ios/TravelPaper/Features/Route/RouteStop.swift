import SwiftUI

/// 一站（网页 RouteStop）：时间、名字、地点、备注和「导航」；长途交通有一张票的卡片；住宿写入住和退房。
struct RouteStop: View {
    let book: Book
    let money: MoneyBook
    let item: Item
    let members: [Member]
    /// 外层 nil：预订清单还在读（还不说待订、不出「标为已订」）；里层 nil：这一项没有预订。
    let booking: Booking??
    @Environment(\.openURL) private var openURL

    var body: some View {
        Card {
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .top, spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        if !time.isEmpty {
                            Text(time).tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                        }
                        Text(item.title).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                            .accessibilityAddTraits(.isHeader)
                        if let place = item.place {
                            Text(place.name).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                        }
                        if let note = item.note, !note.isEmpty {
                            Text(note).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    if let place = item.place, let url = Maps.navigateURL(RouteLogic.like(place)) {
                        Button(Copy.route.navigate) { openURL(url) }
                            .buttonStyle(.tp(.pillAccentOutline))
                            .accessibilityLabel(Copy.route.navigateTo(place.name))
                            .accessibilityAddTraits(.isLink)
                    }
                }
                if let transport = item.transport {
                    TransportCard(book: book, money: money, item: item, transport: transport, members: members,
                                  booking: booking)
                }
                if let stay = item.stay { StayInfo(stay: stay) }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("route.stop.\(item.title)")
    }

    /// 「14:30」，时段写「14:30–16:00」，按时段写的是时段的名字。
    private var time: String {
        let f = item.time.formatted
        return f.secondary.map { "\(f.primary)–\($0)" } ?? f.primary
    }
}

/// 住处：入住、退房、房型和人数（中性底的小块）。
private struct StayInfo: View {
    let stay: Components.Schemas.Stay

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(Copy.route.stay.label).tpFont(.label).foregroundStyle(.tp(.ink3))
            Text(RouteCopy.checkIn(DateText.monthDay(stay.checkInDate), time: stay.checkInTime.map(DateText.clockText)))
                .tpFont(.secondary, digits: true)
            Text(RouteCopy.checkOut(DateText.monthDay(stay.checkOutDate), time: stay.checkOutTime.map(DateText.clockText)))
                .tpFont(.secondary, digits: true)
            if let room = RouteCopy.room(stay.room, guests: stay.guests) {
                Text(room).tpFont(.secondary)
            }
        }
        .foregroundStyle(.tp(.ink2))
        .padding(.vertical, 8)
        .padding(.horizontal, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .accessibilityElement(children: .combine)
    }
}

/// 长途票（网页 TransportCard，产品设计 §5.6）：路线、班次、时刻、人数、座席、票价、谁负责、预约号、座位，
/// 「去 … 订票」（只在知道官方网站时）和「标为已订」；被别人抢先改过时让人选用哪个版本。
private struct TransportCard: View {
    let book: Book
    let money: MoneyBook
    let item: Item
    let transport: Components.Schemas.Transport
    let members: [Member]
    let booking: Booking??
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.openURL) private var openURL

    var body: some View {
        let t = Copy.route.ticket.self
        let tr = transport
        let loading = booking == nil
        let booking = self.booking ?? nil
        let site = RouteLogic.bookingSite(tr.bookingRule)
        let store = bookStore.bookings
        let conflict = booking.flatMap { b in store.conflict.flatMap { $0.bookingID == b.id ? $0 : nil } }
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .top, spacing: 8) {
                VStack(alignment: .leading, spacing: 0) {
                    Text(t.label).tpFont(.label).foregroundStyle(.tp(.ink3))
                    Text(t.route(tr.from, tr.to)).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                    Text(RouteCopy.service(tr.service, number: tr.number)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if !loading, let tag = Self.status(booking, item: item) { tag }
            }
            FlowRow(spacing: 8, lineSpacing: 0) {
                if let times = RouteCopy.times(depart: tr.departTime.map(DateText.clockText),
                                               arrive: tr.arriveTime.map(DateText.clockText)) {
                    Text(times).tpFont(.secondary, digits: true)
                }
                Text(t.pax(tr.pax)).tpFont(.secondary)
                if let seat = tr.seatClass, !seat.isEmpty { Text(seat).tpFont(.secondary) }
                if let fare = tr.fare {
                    Text(fareText(fare.value)).tpFont(.secondary, digits: true)
                }
            }
            .foregroundStyle(.tp(.ink2))
            ForEach(lines(booking, loading: loading, site: site), id: \.self) { line in
                Text(line).tpFont(.label).foregroundStyle(.tp(.ink3))
            }
            if !book.archived, !loading, site != nil || booking?.status == .todo {
                FlowRow(spacing: 8) {
                    if let site, booking?.status != .booked {
                        Button(t.book(site.name)) { openURL(site.url) }
                            .buttonStyle(.tp(.accentOutline))
                            .accessibilityAddTraits(.isLink)
                    }
                    if let booking, booking.status == .todo, conflict == nil {
                        let busy = store.pending[booking.id] != nil
                        Button {
                            Task { await markBooked(booking) }
                        } label: {
                            Text(t.markBooked).opacity(busy ? 0 : 1)
                                .overlay { if busy { ProgressView().controlSize(.small) } }
                        }
                        .buttonStyle(.tp(.secondary))
                        .disabled(busy)
                    }
                }
            }
            if let conflict {
                let theirs = conflict.theirs
                ConflictNotice(
                    by: BookingsLogic.memberName(theirs.assigneeMemberId, me: book.me, members: members),
                    theirs: Self.theirsLine(theirs, me: book.me, members: members),
                    keepMineTitle: t.markAnyway,
                    useTheirs: { store.useTheirs() },
                    keepMine: { Task { await markBooked(theirs) } }
                )
                .disabled(store.pending[theirs.id] != nil)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("route.ticket")
    }

    /// 「每人 **JP¥4,800**」
    private func fareText(_ fare: MoneyValue) -> AttributedString {
        var text = AttributedString("\(Copy.route.ticket.farePerPerson) ")
        var amount = AttributedString(MoneyFormat.format(fare, book: money))
        amount.inlinePresentationIntent = .stronglyEmphasized
        text.append(amount)
        return text
    }

    private func markBooked(_ b: Booking) async {
        await bookStore.bookings.run(b, .markBooked(nil), env: env, overview: bookStore.overview,
                                     message: Copy.route.ticket.bookedToast)
    }

    /// 谁负责、预约号、座位、照着填（还没订、知道官方网站时）。
    private func lines(_ booking: Booking?, loading: Bool, site: RouteLogic.BookingSite?) -> [String] {
        let t = Copy.route.ticket.self
        var out: [String] = []
        if let b = booking, b.status == .todo {
            if let id = b.assigneeMemberId {
                out.append(t.by(BookingsLogic.memberName(id, me: book.me, members: members) ?? ""))
            } else {
                out.append(t.unclaimed)
            }
        }
        if let no = transport.reservationNo, !no.isEmpty { out.append(t.reservation(no)) }
        if let seats = transport.seats, !seats.isEmpty { out.append(t.seats(seats)) }
        if !loading, site != nil, booking?.status != .booked {
            out.append(RouteCopy.fillIn(date: DateText.monthDay(item.date), from: transport.from, to: transport.to,
                                        pax: transport.pax, seat: transport.seatClass))
        }
        return out
    }

    /// 已订（绿）、不用订了（中性）、待订（琥珀：有预订或标了要预订）。
    static func status(_ booking: Booking?, item: Item) -> StatusTag? {
        let t = Copy.route.ticket.status.self
        switch booking?.status {
        case .booked: return StatusTag(text: t.booked, tone: .done)
        case .dropped: return StatusTag(text: t.dropped, tone: .neutral)
        default: return booking != nil || item.needsBooking ? StatusTag(text: t.todo, tone: .attention) : nil
        }
    }

    /// 对方的版本，用话说出来：「待订 · 小禾 负责」。
    static func theirsLine(_ b: Booking, me: String, members: [Member]) -> String {
        let status = Copy.route.ticket.status[b.status.rawValue]
        guard let who = BookingsLogic.memberName(b.assigneeMemberId, me: me, members: members) else { return status }
        return "\(status) · \(Copy.route.ticket.by(who))"
    }
}
