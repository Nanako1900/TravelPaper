import SwiftUI

/// 传不上去的照片和文件：我没传完的里，记在我现在打不开的书里的（退出了、被移出、书删了）。书打不开，那里的「重试」「不传了」
/// 也就看不到，所以列在我的旅书里：可以先存到别处，再不要它（账在 `UnreachableOutbox`）。
struct UnreachableUploads: View {
    let books: [BookListEntry]
    let openable: Set<String>
    @Environment(AppEnvironment.self) private var env

    private struct Row: Identifiable {
        let id: String
        let name: String
        let bookID: String
        /// 存在手机上的原件。
        let file: URL?
        let discard: @MainActor () -> Void
    }

    private var rows: [Row] {
        let files = env.attachments.mine.filter { !openable.contains($0.bookID) }.map { item in
            Row(id: item.id, name: item.file.name, bookID: item.bookID,
                file: item.file.path.isEmpty ? nil : env.attachments.store.url(item.file.path),
                discard: { env.attachments.dismiss(item.id) })
        }
        guard let me = env.session.account?.id else { return files }
        return files + env.uploads.unsent(owner: me).filter { !openable.contains($0.bookID) }.map { item in
            Row(id: item.key, name: item.name, bookID: item.bookID, file: item.file.map(env.uploads.store.url),
                discard: { Task { await env.uploads.remove(item.key) } })
        }
    }

    var body: some View {
        let t = Copy.ios.uploads.self
        let rows = rows
        if !rows.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text(t.unreachableHeading).tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Text(t.unreachableBody).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                Card.list {
                    ForEach(rows) { row in
                        AdaptiveStack {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(row.name).tpFont(.body, .semibold).foregroundStyle(.tp(.ink))
                                    .lineLimit(1).truncationMode(.middle)
                                Text(books.first { $0.id == row.bookID }?.title ?? Copy.offlineMore.unreachable.someBook)
                                    .tpFont(.secondary).foregroundStyle(.tp(.ink3))
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            if let file = row.file {
                                ShareLink(item: file) { Text(t.keepElsewhere) }.buttonStyle(.tp(.secondary))
                                    .accessibilityLabel(t.keepElsewhereNamed(row.name))
                            }
                            Button(t.discard, action: row.discard)
                                .buttonStyle(.tp(.secondary))
                                .foregroundStyle(.tp(.removed))
                                .accessibilityLabel(t.discardNamed(row.name))
                        }
                        .padding(.vertical, 12)
                        .padding(.horizontal, 16)
                        if row.id != rows.last?.id { TPDivider() }
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("home.unreachableUploads")
        }
    }
}
