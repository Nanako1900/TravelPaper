import SwiftUI

/// 开一本（ui.md §1 `/new`，reference/foundation/new-book--*）：只填三样，标题、日期、结算货币；
/// 「更多」里是目的地时区和当地货币；可以先写下同行人的名字。开好之后问「怎么把内容放进来」。
/// 原生里是弹出的表单（设计文档 §4）。校验逐条对照网页 pages/new-book/formSchema.ts。
struct NewBookSheet: View {
    @Environment(AppEnvironment.self) private var env
    @Environment(AppRouter.self) private var router
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var form = NewBookForm()
    @State private var errors: NewBookForm.Errors = .init()
    @State private var showMore = false
    @State private var busy = false
    @State private var submitError: String?
    @State private var created: Book?
    /// 同一份表单重试时用同一个幂等键：上一次其实已经开好了的话，服务端不会再开一本。改了表单就换新的。
    @State private var idempotencyKey = APIClient.idempotencyKey()

    var body: some View {
        NavigationStack {
            Group {
                if let created {
                    NewBookNextSteps(book: created) {
                        dismiss()
                        router.open(book: created.id)
                    } openItinerary: {
                        dismiss()
                        router.open(book: created.id, tab: .itinerary)
                    }
                } else {
                    formView
                }
            }
            .background(Color.tp(.ground))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(Copy.common.close) { dismiss() }.disabled(busy)
                }
            }
        }
        .interactiveDismissDisabled(busy)
        .onChange(of: form) { idempotencyKey = APIClient.idempotencyKey() }
    }

    private var formView: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 8) {
                    PageTitle(title: Copy.newBook.title).padding(.horizontal, -TPSpace.page)
                    Text(Copy.newBook.lead).tpFont(.body).foregroundStyle(.tp(.ink2))
                }
                Card {
                    VStack(alignment: .leading, spacing: 16) {
                        TPField(label: Copy.newBook.form.titleLabel, error: errors.title) {
                            TextField(Copy.newBook.form.titlePlaceholder, text: $form.title)
                                .accessibilityIdentifier("newBook.title")
                        }
                        VStack(alignment: .leading, spacing: 6) {
                            Text(Copy.newBook.form.datesLegend).tpFont(.secondary, .semibold).foregroundStyle(.tp(.ink2))
                            AdaptiveStack(alignment: .top) {
                                DateField(label: Copy.newBook.form.startLabel, date: $form.start, error: errors.start)
                                DateField(label: Copy.newBook.form.endLabel, date: $form.end, error: errors.end,
                                          suggested: form.start)
                            }
                        }
                        TPField(label: Copy.newBook.form.settleLabel, hint: Copy.newBook.form.settleHint) {
                            CurrencyPicker(selection: $form.settleCurrency)
                        }
                    }
                }
                moreCard
                companions
                if let submitError {
                    Text(submitError).tpFont(.secondary).foregroundStyle(.tp(.payable))
                }
                Button(busy ? Copy.newBook.form.submitting : Copy.newBook.form.submit, action: submit)
                    .buttonStyle(.tp(.primary, fullWidth: true))
                    .disabled(busy)
                    .accessibilityIdentifier("newBook.submit")
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.bottom, 28)
        }
        .scrollDismissesKeyboard(.interactively)
    }

    /// 收起时写着现在选的时区和货币。最大的字时一样一行，不从「（东京时间）」中间接着排货币。
    @ViewBuilder private var defaults: some View {
        let zone = Copy.newBook.timezones[form.timezone], currency = NewBookForm.currencyLabel(form.localCurrency)
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 0) {
                Text(zone)
                Text(currency)
            }
        } else {
            Text("\(zone) · \(currency)")
        }
    }

    private var moreCard: some View {
        Card.list {
            Button { showMore.toggle() } label: {
                HStack {
                    // 最大的字时上下排，说明占整行：和标题挤在一行只剩三个字宽。
                    AdaptiveStack(spacing: 8, verticalSpacing: 4) {
                        Text(Copy.newBook.form.more).tpFont(.control, .semibold).foregroundStyle(.tp(.ink))
                            .frame(maxWidth: .infinity, alignment: .leading)
                        defaults.tpFont(.secondary).foregroundStyle(.tp(.ink3)).multilineTextAlignment(.leading)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    Image(systemName: showMore ? "chevron.up" : "chevron.down").foregroundStyle(.tp(.ink3))
                        .accessibilityHidden(true)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .frame(minHeight: TPSpace.target)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("newBook.more")
            if showMore {
                TPDivider()
                VStack(alignment: .leading, spacing: 16) {
                    TPField(label: Copy.newBook.form.timezoneLabel, hint: Copy.newBook.form.timezoneHint) {
                        Picker(Copy.newBook.form.timezoneLabel, selection: $form.timezone) {
                            ForEach(NewBookForm.timezones, id: \.self) { Text(Copy.newBook.timezones[$0]).tag($0) }
                        }
                        .pickerStyle(.menu)
                        .tint(.tp(.ink))
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    TPField(label: Copy.newBook.form.localLabel, hint: Copy.newBook.form.localHint) {
                        CurrencyPicker(selection: $form.localCurrency)
                    }
                }
                .padding(16)
            }
        }
    }

    private var companions: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: Copy.newBook.form.companionsHeading)
            Text(Copy.newBook.form.companionsHint).tpFont(.secondary).foregroundStyle(.tp(.ink3))
            if form.companions.isEmpty {
                Text(Copy.newBook.form.companionsEmpty).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            }
            // 按每一行自己的 id 排，删掉一行时输入框和错误不会错位。
            ForEach(Array($form.companions.enumerated()), id: \.element.id) { i, $companion in
                HStack(alignment: .bottom, spacing: 8) {
                    TPField(label: Copy.newBook.form.companionLabel(i + 1), error: errors.companions[companion.id]) {
                        TextField("", text: $companion.name)
                    }
                    Button {
                        errors.companions[companion.id] = nil
                        form.companions.removeAll { $0.id == companion.id }
                    } label: {
                        Image(systemName: "xmark").frame(width: 44, height: 44).contentShape(Rectangle())
                    }
                    .foregroundStyle(.tp(.ink2))
                    .accessibilityLabel(Copy.newBook.form.removeCompanion(i + 1, Names.trim(companion.name))
                        .trimmingCharacters(in: CharacterSet(charactersIn: "：")))
                }
            }
            if let tooMany = errors.tooMany {
                Text(tooMany).tpFont(.secondary).foregroundStyle(.tp(.payable))
            }
            if form.companions.count < NewBookForm.maxCompanions {
                Button(Copy.newBook.form.addCompanion) { form.companions.append(.init()) }
                    .buttonStyle(.tp(.secondary))
            }
        }
    }

    private func submit() {
        errors = form.validate()
        guard errors.isEmpty, let input = form.input else {
            if let first = errors.first { UIAccessibility.post(notification: .announcement, argument: first) }
            return
        }
        let key = idempotencyKey
        busy = true
        submitError = nil
        Task {
            defer { busy = false }
            guard let api = env.api else { return }
            do {
                let book = try await api.call {
                    try await $0.createBook(headers: .init(idempotencyKey: key),
                                            body: .json(input)).created.body.json
                }
                Haptics.success()
                created = book
                router.booksChanged += 1
            } catch {
                submitError = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
        }
    }
}

/// 日期输入（reference/components/input.md 4）：选了之前显示「选日期」。
private struct DateField: View {
    let label: String
    @Binding var date: Date?
    var error: String?
    /// 还没选时点一下先填哪天：回来默认跟出发同一天。
    var suggested: Date?
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        TPField(label: label, error: error) {
            HStack {
                if let date {
                    DatePicker(label, selection: Binding(get: { date }, set: { self.date = $0 }),
                               displayedComponents: .date)
                        .labelsHidden()
                        .fitsDatePicker()
                        .accessibilityIdentifier("date.\(label)")
                        .environment(\.locale, Locale(identifier: "zh_CN"))
                        .environment(\.timeZone, TimeZone(identifier: "UTC")!)
                } else {
                    Button {
                        date = suggested ?? NewBookForm.todayUTC(now: env.clock.now())
                    } label: {
                        Text(Copy.ui.dateEmpty).frame(maxWidth: .infinity, minHeight: 36, alignment: .leading)
                            .contentShape(Rectangle())
                    }
                    .foregroundStyle(.tp(.ink3))
                    .accessibilityIdentifier("date.\(label).empty")
                        .accessibilityLabel(label)
                        .accessibilityValue(Copy.ui.dateEmpty)
                }
                Spacer(minLength: 0)
            }
        }
    }
}

private struct CurrencyPicker: View {
    @Binding var selection: String

    var body: some View {
        Picker("", selection: $selection) {
            ForEach(NewBookForm.currencies, id: \.self) { Text(NewBookForm.currencyLabel($0)).tag($0) }
        }
        .pickerStyle(.menu)
        .tint(.tp(.ink))
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 表单的值和校验（网页 formSchema.ts）。
struct NewBookForm: Equatable {
    static let currencies = ["JPY", "CNY", "HKD", "TWD", "KRW", "USD", "EUR", "GBP", "SGD", "THB"]
    static let timezones = ["Asia/Tokyo", "Asia/Shanghai", "Asia/Hong_Kong", "Asia/Taipei", "Asia/Seoul",
                            "Asia/Singapore", "Asia/Bangkok", "Europe/London", "Europe/Paris",
                            "America/New_York", "America/Los_Angeles"]
    /// 一本书最多 12 人，其中一位是开书的人。
    static let maxCompanions = 11
    static let maxTitlePoints = 80

    var title = ""
    var start: Date?
    var end: Date?
    var settleCurrency = "JPY"
    var localCurrency = "JPY"
    var timezone = "Asia/Tokyo"
    var companions: [Companion] = []

    /// 一行同行人。字面量写名字（测试里方便）。
    struct Companion: Identifiable, Equatable, ExpressibleByStringLiteral {
        let id = UUID()
        var name = ""
        init() {}
        init(stringLiteral value: String) { name = value }
    }

    struct Errors: Equatable {
        var title: String?
        var start: String?
        var end: String?
        var companions: [UUID: String] = [:]
        var tooMany: String?
        var isEmpty: Bool { title == nil && start == nil && end == nil && companions.isEmpty && tooMany == nil }
        /// 第一条错误，给读屏念。
        var first: String? { title ?? start ?? end ?? tooMany ?? companions.values.first }
    }

    static func currencyLabel(_ code: String) -> String {
        let label = Copy.newBook.currencies[code]
        return label.isEmpty ? code : label
    }

    /// 今天（按东京算）在日期选择器里的那一天：选择器按 UTC 显示，所以存的是 UTC 零点。
    static func todayUTC(now: Date) -> Date {
        DateText.utcDate(DateText.today(in: "Asia/Tokyo", now: now)) ?? now
    }

    var startString: String? { start.map(DateText.string(fromUTC:)) }
    var endString: String? { end.map(DateText.string(fromUTC:)) }

    func validate() -> Errors {
        let t = Copy.newBook.errors.self
        var e = Errors()
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { e.title = t.titleRequired } else if Names.pointCount(trimmed) > Self.maxTitlePoints {
            e.title = t.titleTooLong
        }
        if startString == nil { e.start = t.startRequired }
        if endString == nil { e.end = t.endRequired }
        if let s = startString, let en = endString {
            let days = DateText.daysBetween(s, en)
            // 和网页 formSchema.ts 一样只查先后；最长多少天由服务端判断。
            if days < 0 { e.end = t.endBeforeStart }
        }
        if companions.count > Self.maxCompanions { e.tooMany = t.tooMany }
        var seen = Set<String>()
        for companion in companions {
            let id = companion.id
            switch Names.problem(companion.name) {
            case .required: e.companions[id] = t.nameRequired
            case .tooLong: e.companions[id] = t.nameTooLong
            case .invalid: e.companions[id] = Copy.peopleMore.nameInvalid
            case nil:
                let name = Names.trim(companion.name)
                if seen.contains(name) { e.companions[id] = t.nameDuplicate } else { seen.insert(name) }
            }
        }
        return e
    }

    var input: Components.Schemas.CreateBookInput? {
        guard let s = startString, let en = endString else { return nil }
        return .init(title: title.trimmingCharacters(in: .whitespacesAndNewlines), startDate: s, endDate: en,
                     timezone: timezone, localCurrency: localCurrency, settleCurrency: settleCurrency,
                     memberNames: companions.map { Names.trim($0.name) })
    }
}

/// 开好之后（reference/foundation/new-book--created）：让你的 AI 来建（突出），或者自己手动建。
struct NewBookNextSteps: View {
    let book: Book
    let enter: () -> Void
    let openItinerary: () -> Void
    @Environment(AppRouter.self) private var router
    @State private var copied = false

    var body: some View {
        let t = Copy.newBook.next.self
        let days = DateText.daysBetween(book.startDate, book.endDate) + 1
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                PageTitle(eyebrow: t.eyebrow, title: book.title).padding(.horizontal, -TPSpace.page)
                VStack(alignment: .leading, spacing: 4) {
                    Text(t.summary(DateText.span(book.startDate, book.endDate),
                                   NewBookForm.currencyLabel(book.settleCurrency)))
                        .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                    Text(t.empty).tpFont(.body).foregroundStyle(.tp(.ink2))
                }
                .padding(.top, 4)
                SectionHeader(title: t.heading).padding(.top, 8)
                aiCard
                Card {
                    Text(t.manual.title).tpFont(.section, .bold)
                    Text(t.manual.body(days)).tpFont(.secondary).foregroundStyle(.tp(.ink2)).padding(.top, 12)
                    Button(t.manual.open, action: openItinerary).buttonStyle(.tp(.secondary)).padding(.top, 12)
                }
                Text(t.mix).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                Button(t.enter, action: enter)
                    .tpFont(.body, .semibold).foregroundStyle(.tp(.accent))
                    .buttonStyle(.tapTarget)
                    .accessibilityIdentifier("newBook.enter")
            }
            .padding(.horizontal, TPSpace.page)
            .padding(.bottom, 28)
        }
    }

    private var aiCard: some View {
        let t = Copy.newBook.next.ai.self
        let prompt = t.prompt(book.title)
        return VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text(t.title).tpFont(.section, .bold)
                StatusTag(text: t.tag, tone: .accent)
            }
            Text(t.body).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            VStack(alignment: .leading, spacing: 4) {
                Text(t.promptLabel).tpFont(.label).foregroundStyle(.tp(.ink3))
                Text(prompt).tpFont(.body).foregroundStyle(.tp(.ink))
                    .textSelection(.enabled)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.tp(.accentSoft), in: RoundedRectangle(cornerRadius: TPRadius.control))
            }
            Button(copied ? t.copied : t.copy) {
                UIPasteboard.general.string = prompt
                copied = true
                Haptics.success()
            }
            .buttonStyle(AccentFillButtonStyle())
            // 我的 AI 和这本书的关系（还没连、碰不到这本、已经能改），点了收起面板去连接 AI。
            ConnectAILine(bookID: book.id) {
                router.showNewBook = false
                router.homePath.append(HomeRoute.connectAI)
            }
            Text(t.safety).tpFont(.label).foregroundStyle(.tp(.ink3))
        }
        .padding(TPSpace.card + 1)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous).strokeBorder(Color.tp(.accent), lineWidth: 2)
        }
    }
}

/// 蓝底白字的主要按钮（ui.md §5「墨底白字或蓝底白字」），整行宽。
struct AccentFillButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .tpFont(.control, .semibold)
            .foregroundStyle(.tp(.white))
            .frame(maxWidth: .infinity, minHeight: TPSpace.target)
            .background(Color.tp(.accent), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
            .opacity(configuration.isPressed ? 0.8 : 1)
    }
}
