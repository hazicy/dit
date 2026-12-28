import SwiftUI

struct SubscriptionsView: View {
    @Bindable var store: CoreStore
    @State private var showingEditor = false
    @State private var editingExisting = false
    @State private var feedName = ""
    @State private var feedInput = ""
    @State private var pendingDelete: String?

    var body: some View {
        VStack(spacing: 0) {
            headerBar
                .padding(.horizontal, 24)
                .padding(.top, 20)
                .padding(.bottom, 14)

            if store.busy {
                ProgressView()
                    .progressViewStyle(.linear)
                    .padding(.horizontal, 24)
                    .padding(.bottom, 8)
            }

            if store.subscriptions.isEmpty {
                emptyState
            } else {
                ScrollView {
                    LazyVStack(spacing: 12) {
                        ForEach(store.subscriptions, id: \.self) { id in
                            subscriptionCard(id)
                        }
                    }
                    .padding(.horizontal, 24)
                    .padding(.bottom, 24)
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

    private var headerBar: some View {
        HStack(spacing: 10) {
            Text("订阅")
                .font(.title.bold())
            Spacer()
            if !store.subscriptions.isEmpty {
                Picker("自动更新", selection: Binding(
                    get: { store.autoUpdateHours },
                    set: { store.setAutoUpdateHours($0) }
                )) {
                    Text("自动更新：关").tag(0)
                    Text("每 6 小时").tag(6)
                    Text("每 12 小时").tag(12)
                    Text("每 24 小时").tag(24)
                }
                .labelsHidden()
                .frame(width: 124)

                Button("全部更新") {
                    Task { await store.refreshAllFeeds() }
                }
                .disabled(store.busy || store.isConnected)

                Button("添加订阅") {
                    openEditor(id: "", source: "", editing: false)
                }
                .buttonStyle(.borderedProminent)
                .disabled(store.busy || store.isConnected)
            }
        }
    }

    private var emptyState: some View {
        VStack(spacing: 10) {
            Spacer()
            Image(systemName: "link")
                .font(.system(size: 32))
                .foregroundStyle(.secondary)
            Text("暂无订阅")
                .font(.headline)
            Text("支持订阅链接、Clash YAML 和节点链接")
                .font(.caption)
                .foregroundStyle(.secondary)
            Button("添加订阅") {
                openEditor(id: "", source: "", editing: false)
            }
            .buttonStyle(.borderedProminent)
            .padding(.top, 6)
            .disabled(store.busy || store.isConnected)
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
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
                .buttonStyle(.borderedProminent)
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
