import SwiftUI

struct SubscriptionsView: View {
    @Bindable var store: CoreStore
    @State private var showDetails = false
    @State private var showingEditor = false
    @State private var editingExisting = false
    @State private var feedName = ""
    @State private var feedInput = ""
    @State private var pendingDelete: String?

    var body: some View {
        Group {
            if store.subscriptions.isEmpty {
                ContentUnavailableView {
                    Label("暂无订阅", image: "lucide-link")
                } description: {
                    Text("支持订阅链接、Clash YAML 和节点链接")
                } actions: {
                    Button("添加订阅") {
                        openEditor(id: "", source: "", editing: false)
                    }
                    .ditProminentButton()
                    .disabled(store.busy || store.isConnected)
                }
            } else {
                Form {
                    if store.busy {
                        Section {
                            ProgressView()
                                .progressViewStyle(.linear)
                        }
                    }
                    Section("生效配置档案") {
                        Picker("配置档案", selection: Binding(
                            get: { store.activeProfile },
                            set: { id in Task { await store.selectProfile(id) } }
                        )) {
                            Text("自动（兼容）").tag("")
                            ForEach(store.profiles, id: \.id) { profile in
                                Text(profile.name).tag(profile.id)
                            }
                        }
                        .disabled(store.busy || store.isTransitioning)
                    }
                    Section {
                        ForEach(store.subscriptions, id: \.self) { id in
                            subscriptionRow(id)
                        }
                    }
                }
                .formStyle(.grouped)
            }
        }
        .navigationTitle("订阅")
        .sheet(isPresented: $showDetails) { ProvidersSheetView(store: store) }
        .toolbar {
            ToolbarItem { Button("提供者") { showDetails = true } }
            if !store.subscriptions.isEmpty {
                ToolbarItemGroup {
                    Menu {
                        Picker("自动更新", selection: Binding(
                            get: { store.autoUpdateHours },
                            set: { store.setAutoUpdateHours($0) }
                        )) {
                            Text("关闭").tag(0)
                            Text("每 6 小时").tag(6)
                            Text("每 12 小时").tag(12)
                            Text("每 24 小时").tag(24)
                        }
                    } label: {
                        Label(
                            store.autoUpdateHours > 0 ? "每 \(store.autoUpdateHours)h" : "自动更新",
                            image: "lucide-history"
                        )
                    }

                    Button {
                        Task {
                            await store.refreshAllFeeds()
                            if store.isConnected || store.kernelMemory > 0 {
                                store.updateProviders()
                            }
                        }
                    } label: {
                        Label("全部更新", image: "lucide-refresh-cw")
                    }
                    .disabled(store.busy || store.isConnected)

                    Button {
                        openEditor(id: "", source: "", editing: false)
                    } label: {
                        Label("添加订阅", image: "lucide-plus")
                    }
                    .disabled(store.busy || store.isConnected)
                }
            }
        }
        .sheet(isPresented: $showingEditor) {
            editorSheet
        }
        .alert(
            "删除订阅「\(pendingDelete ?? "")」？",
            isPresented: Binding(
                get: { pendingDelete != nil },
                set: { if !$0 { pendingDelete = nil } }
            )
        ) {
            Button("取消", role: .cancel) { pendingDelete = nil }
            Button("删除", role: .destructive) {
                if let id = pendingDelete {
                    pendingDelete = nil
                    Task { await store.removeFeed(id) }
                }
            }
        } message: {
            Text("此订阅下的所有节点也将被删除。")
        }
    }

    private func subscriptionRow(_ id: String) -> some View {
        let count = store.nodeCount(for: id)
        let detail = store.subscriptionDetails[id]
        let isRemote = detail?.isRemote ?? false

        return VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 12) {
                HStack(spacing: 10) {
                    Image(isRemote ? "lucide-link" : "lucide-file-text")
                        .foregroundStyle(.secondary)
                        .frame(width: 18)
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(id)
                                .font(.body.weight(.semibold))
                                .lineLimit(1)
                            Text(isRemote ? "远程" : "本地")
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 5)
                                .padding(.vertical, 1)
                                .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
                        }

                        Text("\(count) 个节点" + (detail?.usageText.map { " · \($0)" } ?? ""))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }

                Spacer()

                if isRemote {
                    Button("更新") {
                        Task { await store.refreshFeed(id) }
                    }
                    .disabled(store.busy || store.isConnected)
                }

                Menu {
                    Button("编辑订阅") {
                        openEditor(id: id, source: detail?.source ?? "", editing: true)
                    }
                    .disabled(store.busy || store.isConnected)

                    if isRemote {
                        Button("复制订阅地址") {
                            if let src = detail?.source, !src.isEmpty {
                                Clipboard.copy(src)
                                store.showToast("已复制订阅地址")
                            }
                        }
                    }

                    Divider()

                    Button("删除订阅", role: .destructive) {
                        pendingDelete = id
                    }
                    .disabled(store.busy || store.isConnected)
                } label: {
                    Image("lucide-ellipsis")
                        .foregroundStyle(.secondary)
                }
                .menuStyle(.borderlessButton)
                .menuIndicator(.hidden)
                .fixedSize()
            }

            if let progress = detail?.usageProgress {
                ProgressView(value: progress)
                    .progressViewStyle(.linear)
                    .tint(progress > 0.85 ? .red : (progress > 0.65 ? .orange : .accentColor))
            }
        }
        .padding(.vertical, 2)
    }

    private var editorSheet: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(editingExisting ? "编辑订阅" : "添加订阅")
                .font(.title3.weight(.semibold))

            VStack(alignment: .leading, spacing: 6) {
                Text("订阅名称")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                TextField("例如：home", text: $feedName)
                    .textFieldStyle(.roundedBorder)
                    .disabled(editingExisting)
            }

            VStack(alignment: .leading, spacing: 6) {
                Text("订阅链接或节点内容")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                TextEditor(text: $feedInput)
                    .font(.body.monospaced())
                    .frame(minHeight: 110)
                    .padding(6)
                    .overlay(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .strokeBorder(.separator, lineWidth: 1)
                    )
            }

            HStack {
                Spacer()
                Button("取消") { showingEditor = false }
                    .keyboardShortcut(.cancelAction)
                Button(editingExisting ? "保存" : "添加") {
                    let id = feedName.trimmingCharacters(in: .whitespacesAndNewlines)
                    let body = feedInput
                    Task {
                        if await store.addFeed(id: id, input: body) {
                            showingEditor = false
                        }
                    }
                }
                .ditProminentButton()
                .keyboardShortcut(.defaultAction)
                .disabled(
                    store.busy
                        || feedName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        || feedInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                )
            }
        }
        .padding(22)
        .frame(minWidth: 440)
    }

    private func openEditor(id: String, source: String, editing: Bool) {
        feedName = id
        feedInput = source
        editingExisting = editing
        showingEditor = true
    }
}
