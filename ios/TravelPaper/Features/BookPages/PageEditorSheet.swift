import SwiftUI

/// 加一页、改这一页（网页 PageEditorSheet）：标题、Markdown 正文（可以预览排出来的样子）、挂到哪一天。
/// 存好了，或者撞上别人刚改过（冲突在列表那一行上让人选）就收起；没存成写在按钮上面，填的不丢。
struct PageEditorSheet: View {
    /// 打开时看到的那一页（版本也是它的）；nil 是新的一页。
    let page: Page?
    let dates: [String]
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var values: PageForm.Values
    @State private var errors: [PageForm.Field: String] = [:]
    @State private var submitted = false
    @State private var failure: String?
    @State private var preview = false

    /// `draft`：上次没写完的，接着写（版本也是那时看到的，撞上别人改过会问）。
    init(page: Page?, draft: EditorDrafts.PageDraft?, dates: [String], close: @escaping () -> Void) {
        let page = draft?.page ?? page
        self.page = page
        self.dates = dates
        self.close = close
        _values = State(initialValue: draft?.values ?? PageForm.Values(page))
    }

    var body: some View {
        let e = Copy.book.pages.editor.self
        let busy = bookStore.pages.busy
        SheetContainer(title: page == nil ? e.newTitle : e.editTitle, revealTop: errors[.title] != nil) {
            TPField(label: e.title, error: errors[.title]) {
                TextField("", text: $values.title).submitLabel(.done).accessibilityIdentifier("page.title")
            }
            TPField(label: e.body, error: errors[.body], hint: e.bodyHint) {
                TextField("", text: $values.body, axis: .vertical)
                    .tpFont(.control, mono: true)
                    .lineLimit(10, reservesSpace: true)
                    .padding(.vertical, 10)
                    .accessibilityIdentifier("page.body")
            }
            TPSelect(label: e.pinned, options: dayOptions, selection: $values.pinnedDate, identifier: "page.pinned")
            Button(e.preview) { preview.toggle() }
                .buttonStyle(.tp(.secondary))
                .accessibilityAddTraits(preview ? .isSelected : [])
                .accessibilityIdentifier("page.preview")
            if preview { previewBox }
        } footer: {
            EditorFooter(error: failure) {
                Button { Task { await submit() } } label: {
                    HStack(spacing: 6) {
                        if busy { ProgressView().tint(.tp(.white)) }
                        Text(page == nil ? e.add : e.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .accessibilityIdentifier("page.submit")
            }
        }
        .presentationDetents([.large])
        // 写了东西时不让一下子拉掉（长的正文），右上的关闭照样能用。
        .interactiveDismissDisabled(busy || values != PageForm.Values(page))
        .onChange(of: values) {
            bookStore.pages.keep(values, of: page)
            if submitted { errors = PageForm.validate(values) }
        }
    }

    private var dayOptions: [(value: String, title: String)] {
        var options = [(value: "", title: Copy.book.pages.notPinned)]
        for (i, d) in dates.enumerated() {
            options.append((d, "\(Copy.book.reader.dayNumber(i + 1)) · \(DateText.dayLabel(d))"))
        }
        return options
    }

    private var previewBox: some View {
        let empty = values.body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return Group {
            if empty {
                Text(Copy.book.pages.editor.previewEmpty).tpFont(.body).foregroundStyle(.tp(.ink3))
            } else {
                // 链接交给系统浏览器（网页在新标签页打开）：在 App 里跳走会把没保存的正文一起收掉。
                MarkdownView(source: Markdown.repairTableRules(values.body), style: .note)
                    .environment(\.openURL, OpenURLAction { _ in .systemAction })
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.ground), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous).strokeBorder(Color.tp(.line), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("page.previewBox")
    }

    private func submit() async {
        // 连点两下：第二下不发（按钮要等下一帧才变灰）。
        guard !bookStore.pages.busy else { return }
        submitted = true
        errors = PageForm.validate(values)
        guard errors.isEmpty else {
            Haptics.warning()
            if let first = errors[.title] ?? errors[.body] {
                UIAccessibility.post(notification: .announcement, argument: first)
            }
            return
        }
        let write: BookPagesStore.Write
        if let page {
            let patch = PageForm.patch(page, values)
            // 什么都没改：收起，不发。
            guard !patch.isEmpty else { return close() }
            write = .edit(page, patch: patch)
        } else {
            write = .create(PageForm.newBody(values))
        }
        failure = nil
        switch await bookStore.pages.run(write) {
        case .done: close()
        case .conflict:
            if !turn.isOpen { env.toasts.show(Copy.errorCopy.conflictLate) }
            close()
        case .failed(let why): turn.tell(why, env: env) { failure = $0 }
        case .busy: break
        }
    }
}
