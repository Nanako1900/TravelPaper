import SwiftUI

/// 开好之后「让你的 AI 来建」卡片里的一行（网页 features/ai/ConnectAiLine）：我的 AI 和这本书的关系，
/// 和去连接 AI 的链接。还在读、读不到时照没连接说（「还没连接 AI。去连接」）。
struct ConnectAILine: View {
    let bookID: String
    let open: () -> Void
    @Environment(AppEnvironment.self) private var env
    @State private var connections: Resource<AIConnectionList>?

    var body: some View {
        let line = AILogic.reachLine(AILogic.reach(connections?.value?.items ?? [], bookID: bookID))
        FlowRow(spacing: 8, centered: true) {
            Text(line.text).tpFont(.secondary).foregroundStyle(.tp(.ink2))
            Button(line.link, action: open)
                .tpFont(.secondary, .semibold)
                .foregroundStyle(.tp(.accent))
                .frame(minHeight: TPSpace.target)
                .accessibilityIdentifier("newBook.connectAI")
        }
        .task {
            if connections == nil { connections = AIConnectionsStore.list(env: env) }
            await connections?.load()
        }
    }
}
