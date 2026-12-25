import SwiftUI
import UIKit

/// 连接 AI（网页 pages/connect-ai/ConnectAiPage，产品设计 §9.2）：一句说明、我的连接（每条一张卡片），
/// 再连一个 / 三步连上（MCP 地址和复制、加到客户端、登录选范围）。从我的旅书推入，书里的「连接 AI」推在当前标签里。
/// 只有本人能看、能改（§9.5）：这一页只用本人的登录，没有给 AI 的路。
struct ConnectAIPage: View {
    @Environment(AppEnvironment.self) private var env
    @State private var store: AIConnectionsStore?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                PageTitle(title: Copy.ai.title)
                Text(Copy.ai.intro).tpFont(.secondary).foregroundStyle(.tp(.ink3))
                    .padding(.horizontal, TPSpace.page).padding(.top, 8)
                if let store {
                    ConnectionList(store: store)
                        .padding(.horizontal, TPSpace.page).padding(.top, 24)
                    // 列表还在读时当作已经有一条（常见的情况），三步那一块的标题不跳。
                    ConnectSteps(more: !store.items.isEmpty || store.connections.value == nil && store.connections.error == nil,
                                 address: AILogic.mcpAddress(server: env.api?.serverURL))
                        .padding(.horizontal, TPSpace.page).padding(.top, 24)
                }
            }
            .padding(.bottom, 40)
        }
        .background(Color.tp(.ground))
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .pageRefresh { await store?.load() }
        .task {
            if store == nil { store = AIConnectionsStore(env: env) }
            await store?.load()
        }
        .sheet(item: Binding(get: { store?.sheet }, set: { store?.sheet = $0 })) { sheet in
            if let store {
                // 晚到的回答不收起后来打开的面板。
                let isOpen = { store.sheet?.id == sheet.id }
                let done = { if isOpen() { store.sheet = nil } }
                switch sheet.kind {
                case .scope: ScopeSheet(store: store, conn: sheet.conn, isOpen: isOpen, done: done)
                case .disconnect: DisconnectSheet(store: store, conn: sheet.conn, done: done)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ai.page")
    }
}

/// 卡片上打开的面板：改范围、断开。
struct AISheet: Identifiable {
    enum Kind { case scope, disconnect }

    let id = UUID()
    let kind: Kind
    let conn: AIConnection
}

/// 我的连接：标题和件数、加载骨架、出错重试、空、卡片。
private struct ConnectionList: View {
    let store: AIConnectionsStore
    @Environment(AppEnvironment.self) private var env

    var body: some View {
        let t = Copy.ai.list.self
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center) {
                Text(t.heading).tpFont(.section, .bold).foregroundStyle(.tp(.ink)).accessibilityAddTraits(.isHeader)
                Spacer(minLength: 8)
                if !store.items.isEmpty { StatusTag(text: t.count(store.items.count), tone: .neutral) }
            }
            if store.connections.value != nil {
                if store.items.isEmpty {
                    EmptyState(message: t.empty)
                } else {
                    ForEach(store.items, id: \.id) { conn in
                        ConnectionCard(store: store, conn: conn)
                    }
                }
            } else if let error = store.connections.error {
                ErrorState(title: t.loadFailed, error: error, offline: !env.network.isOnline) {
                    Task { await store.connections.load() }
                }
            } else {
                SkeletonBlock(height: 230, radius: TPRadius.card)
                SkeletonBlock(height: 230, radius: TPRadius.card)
            }
        }
    }
}

/// 一条连接（网页 ConnectionCard）：客户端、只读还是可以改、什么时候连的和上次用、能碰哪几本书、能不能开新书、
/// 「改动先等我确认」、冲突、改范围、断开。
private struct ConnectionCard: View {
    let store: AIConnectionsStore
    let conn: AIConnection

    var body: some View {
        let t = Copy.ai.card.self
        let busy = store.busy.contains(conn.id)
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text(conn.clientName).tpFont(.section, .bold).foregroundStyle(.tp(.ink))
                    .accessibilityAddTraits(.isHeader)
                StatusTag(text: AILogic.accessText(conn.access), tone: conn.access == .write ? .accent : .neutral)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(AILogic.whenLine(conn, timeZone: TimeZone.current.identifier))
                    .tpFont(.secondary, digits: true).foregroundStyle(.tp(.ink3))
                Text(AILogic.booksLine(conn.bookIds, titles: store.titles)).tpFont(.secondary).foregroundStyle(.tp(.ink2))
                if conn.canCreateBooks { Text(t.canCreate).tpFont(.secondary).foregroundStyle(.tp(.ink2)) }
            }
            TPSwitch(title: t.hold, hint: AILogic.holdHint(conn), isOn: Binding(
                get: { conn.holdChanges },
                set: { on in Task { await store.setHold(conn, on: on) } }))
                .disabled(busy || conn.access == .read)
                .accessibilityIdentifier("ai.hold.\(conn.clientName)")
            if let c = store.conflicts[conn.id] {
                ConflictNotice(by: nil, theirs: AILogic.theirs(c.current, titles: store.titles),
                               useTheirs: { Task { await store.useTheirs(conn) } },
                               keepMine: { Task { await store.keepMine(conn) } })
                    .disabled(busy)
            }
            HStack(spacing: 8) {
                Button(t.editScope) { store.sheet = AISheet(kind: .scope, conn: conn) }
                    .buttonStyle(.tp(.secondary))
                    .accessibilityIdentifier("ai.scope.\(conn.clientName)")
                Button(t.disconnect) { store.sheet = AISheet(kind: .disconnect, conn: conn) }
                    .buttonStyle(.tp(.destructiveLink))
                    .accessibilityIdentifier("ai.disconnect.\(conn.clientName)")
            }
        }
        .padding(TPSpace.card)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: TPRadius.card, style: .continuous).strokeBorder(Color.tp(.line), lineWidth: 1)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ai.card.\(conn.clientName)")
    }
}

/// 三步（网页 ConnectSteps，产品设计 §9.2）：复制 MCP 地址、加到客户端、登录选范围。
/// 地址不是秘密（谁都能看到站点的地址）；复制只在这台手机上（不经「通用剪贴板」传到别的设备）。
struct ConnectSteps: View {
    let more: Bool
    let address: String
    @State private var copied = false

    var body: some View {
        let t = Copy.ai.steps.self
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: more ? t.headingMore : t.heading)
            Card {
                VStack(alignment: .leading, spacing: 8) {
                    stepTitle(1, t.copyTitle)
                    Text(t.addressLabel).tpFont(.label).foregroundStyle(.tp(.ink3))
                    Text(address)
                        .tpFont(.control, mono: true)
                        .foregroundStyle(.tp(.ink))
                        .textSelection(.enabled)
                        .padding(.vertical, 10).padding(.horizontal, 12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.tp(.muted), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        .accessibilityLabel(t.addressLabel)
                        .accessibilityValue(address)
                        .accessibilityIdentifier("ai.address")
                    Button(copied ? t.copied : t.copy) { copy() }
                        .buttonStyle(.tp(more ? .secondary : .accent))
                        .accessibilityIdentifier("ai.copyAddress")
                }
                step(2, t.addTitle, t.addBody).padding(.top, 16)
                step(3, t.consentTitle, t.consentBody).padding(.top, 16)
            }
        }
    }

    private func copy() {
        UIPasteboard.general.setItems([[UIPasteboard.typeAutomatic: address]], options: [.localOnly: true])
        copied = true
        Haptics.success()
        UIAccessibility.post(notification: .announcement, argument: Copy.ai.steps.copied)
    }

    private func stepTitle(_ n: Int, _ title: String) -> some View {
        (Text("\(n) ").foregroundStyle(.tp(.ink3)) + Text(title).foregroundStyle(.tp(.ink)))
            .tpFont(.body, .semibold, digits: true)
            .accessibilityAddTraits(.isHeader)
    }

    private func step(_ n: Int, _ title: String, _ body: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            TPDivider().padding(.bottom, 12)
            stepTitle(n, title)
            Text(body).tpFont(.secondary).foregroundStyle(.tp(.ink2)).fixedSize(horizontal: false, vertical: true)
        }
    }
}
