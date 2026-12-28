import SwiftUI

struct SubscriptionsView: View {
    @Bindable var store: CoreStore
    @State private var showingEditor = false
    @State private var editingExisting = false
    @State private var feedName = ""
    @State private var feedInput = ""
    @State private var pendingDelete: String?

    var body: some View {
        Group {
            if store.subscriptions.isEmpty {
                ContentUnavailableView {
                    Label("暂无订阅", systemImage: "link")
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
                ScrollView {
                    LazyVStack(spacing: 12) {
                        if store.busy {
                            ProgressView()
                                .progressViewStyle(.linear)
                        }
                        ForEach(store.subscriptions, id: \.self) { id in
                            subscriptionCard(id)
                        }
                    }
                    .padding(20)
                }
            }
        }
        .navigationTitle("订阅")
        .toolbar {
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
                            systemImage: "clock.arrow.2.circlepath"
                        )
                    }

                    Button {
                        Task { await store.refreshAllFeeds() }
                    } label: {
                        Label("全部更新", systemImage: "arrow.clockwise")
                    }
                    .disabled(store.busy || store.isConnected)

                    Button {
                        openEditor(id: "", source: "", editing: false)
                    } label: {
                        Label("添加订阅", systemImage: "plus")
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

    private func subscriptionCard(_ id: String) -> some View {
        let count = store.nodeCount(for: id)
        let detail = store.subscriptionDetails[id]
        let isRemote = detail?.isRemote ?? false

        return DitCard(padding: EdgeInsets(top: 16, leading: 20, bottom: 16, trailing: 20)) {
            HStack(spacing: 12) {
                Image(systemName: "link")
                    .foregroundStyle(.secondary)
                    .frame(width: 20)

                VStack(alignment: .leading, spacing: 4) {
                    Text(id)
                        .font(.body.weight(.semibold))
                        .lineLimit(1)
                    Text("\(count) 个节点" + (isRemote ? " · 远程订阅" : " · 本地导入"))
                        .font(.caption)
                        .foregroundStyle(.secondary)

                    if let usage = detail?.usageText {
                        Text(usage)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .padding(.top, 2)
                    }
                    if let progress = detail?.usageProgress {
                        ProgressView(value: progress)
                            .progressViewStyle(.linear)
                            .padding(.top, 2)
                            .padding(.trailing, 12)
                    }
                }

                Spacer()

                Button("更新") {
                    Task { await store.refreshFeed(id) }
                }
                .disabled(store.busy || store.isConnected || !isRemote)

                Menu {
                    Button("编辑订阅") {
                        openEditor(id: id, source: detail?.source ?? "", editing: true)
                    }
                    .disabled(store.busy || store.isConnected)

                    Button("复制订阅地址") {
                        if let src = detail?.source, !src.isEmpty {
                            Clipboard.copy(src)
                            store.showToast("已复制订阅地址")
                        }
                    }
                    .disabled(!isRemote)

                    Divider()

                    Button("删除订阅", role: .destructive) {
                        pendingDelete = id
                    }
                    .disabled(store.busy || store.isConnected)
                } label: {
                    Image(systemName: "ellipsis")
                        .frame(width: 24, height: 24)
                }
                .menuStyle(.borderlessButton)
                .frame(width: 28)
            }
        }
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
                    .frame(minHeight: 100)
                    .padding(6)
                    .overlay(
                        RoundedRectangle(cornerRadius: 6)
                            .strokeBorder(Color.primary.opacity(0.15), lineWidth: 1)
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
        .frame(minWidth: 420)
    }

    private func openEditor(id: String, source: String, editing: Bool) {
        feedName = id
        feedInput = source
        editingExisting = editing
        showingEditor = true
    }
}
