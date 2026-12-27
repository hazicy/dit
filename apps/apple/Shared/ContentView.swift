import SwiftUI

struct ContentView: View {
    @Bindable var store: CoreStore
    @State private var feedName = ""
    @State private var feedInput = ""

    var body: some View {
        TabView {
            dashboardView
                .tabItem { Label("概览", systemImage: "bolt.shield") }
            nodesView
                .tabItem { Label("节点", systemImage: "network") }
            subscriptionsView
                .tabItem { Label("订阅", systemImage: "tray.full") }
            #if os(macOS)
            macSettingsView
                .tabItem { Label("设置", systemImage: "gearshape") }
            #endif
        }
        .alert("错误", isPresented: Binding(
            get: { store.errorMessage != nil },
            set: { if !$0 { store.errorMessage = nil } }
        )) {
            Button("确定", role: .cancel) {}
        } message: {
            Text(store.errorMessage ?? "")
        }
    }

    private var dashboardView: some View {
        NavigationStack {
            Form {
                Section("连接状态") {
                    LabeledContent("状态") {
                        Text(statusText)
                            .foregroundStyle(store.isConnected ? .green : .secondary)
                    }
                    Picker("当前节点", selection: $store.selectedNodeID) {
                        ForEach(store.nodes) { node in
                            Text("\(node.name) (\(node.protocolName.uppercased()))")
                                .tag(Optional(node.id))
                        }
                    }
                    .disabled(store.isConnected || store.busy)

                    Picker("分流模式", selection: Binding(
                        get: { store.routingMode },
                        set: { store.setRoutingMode($0) }
                    )) {
                        Text("规则").tag("rule")
                        Text("全局").tag("global")
                        Text("直连").tag("direct")
                    }
                    .pickerStyle(.segmented)
                    .disabled(store.busy)

                    Button {
                        Task { await store.toggleConnection() }
                    } label: {
                        Text(store.isConnected ? "断开连接" : "连接")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(store.isConnected ? .red : .accentColor)
                    .disabled(store.busy || (!store.isConnected && store.nodes.isEmpty))
                }
            }
            .navigationTitle("dit")
        }
    }

    private var nodesView: some View {
        NavigationStack {
            VStack(spacing: 0) {
                if !store.groups.isEmpty {
                    Picker("策略组", selection: $store.activeGroup) {
                        ForEach(store.groups) { g in
                            Text(g.name).tag(g.name)
                        }
                    }
                    .pickerStyle(.segmented)
                    .padding(.horizontal)
                    .padding(.vertical, 8)
                }
                let grp = store.groups.first(where: { $0.name == store.activeGroup })
                List(grp?.proxies ?? [], id: \.self) { name in
                    let node = store.nodes.first(where: { $0.name == name })
                    HStack {
                        VStack(alignment: .leading) {
                            Text(name).font(.headline)
                            Text(node.map { "\($0.protocolName.uppercased()) · \($0.subscription)" } ?? "策略组")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                        if let id = node?.id, let ms = store.delays[id] {
                            Text(ms > 0 ? "\(ms) ms" : "超时")
                                .font(.caption)
                                .foregroundStyle(ms > 0 && ms < 150 ? .green : ms > 0 && ms < 400 ? .orange : .secondary)
                        }
                        if grp?.now == name {
                            Image(systemName: "checkmark").foregroundStyle(.tint)
                        }
                    }
                    .contentShape(Rectangle())
                    .onTapGesture {
                        if let g = grp?.name { store.selectGroupProxy(g, name: name) }
                    }
                }
            }
            .toolbar {
                ToolbarItem {
                    Button("⚡ 测速") { Task { await store.testAllDelays() } }
                }
            }
            .navigationTitle("策略组")
        }
    }

    private var subscriptionsView: some View {
        NavigationStack {
            Form {
                Section("添加或导入") {
                    TextField("订阅名称 (如 home)", text: $feedName)
                    TextField("HTTPS 订阅链接或节点 URI", text: $feedInput)
                    Button("添加") {
                        let id = feedName.trimmingCharacters(in: .whitespacesAndNewlines)
                        let body = feedInput
                        Task {
                            await store.addFeed(id: id, input: body)
                            if store.errorMessage == nil {
                                feedName = ""
                                feedInput = ""
                            }
                        }
                    }
                    .disabled(store.busy || store.isConnected || feedName.isEmpty || feedInput.isEmpty)
                }

                Section("已有订阅") {
                    ForEach(store.subscriptions, id: \.self) { id in
                        HStack {
                            Text(id)
                            Spacer()
                            Button("更新") { Task { await store.refreshFeed(id) } }
                                .disabled(store.busy || store.isConnected)
                            Button("删除", role: .destructive) { Task { await store.removeFeed(id) } }
                                .disabled(store.busy || store.isConnected)
                        }
                    }
                }
            }
            .navigationTitle("订阅")
        }
    }

    #if os(macOS)
    private var macSettingsView: some View {
        NavigationStack {
            Form {
                Section("流量接管（可独立或同时开启）") {
                    Toggle("TUN 模式（Network Extension）", isOn: $store.tunEnabled)
                    Toggle("系统代理（127.0.0.1:2080）", isOn: $store.systemProxyEnabled)
                }
            }
            .navigationTitle("设置")
        }
    }
    #endif

    private var statusText: String {
        switch store.vpnStatus {
        case .connected: return "已连接"
        case .connecting: return "正在连接…"
        case .disconnecting: return "正在断开…"
        case .reasserting: return "正在重连…"
        default: return "未连接"
        }
    }
}
