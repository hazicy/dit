import SwiftUI

struct SubscriptionsView: View {
    @Bindable var store: CoreStore
    @State private var showDetails = false
    @State private var showingEditor = false
    @State private var editingExisting = false
    @State private var feedName = ""
    @State private var feedInput = ""
    @State private var pendingDelete: String?
    @State private var refreshingIDs: Set<String> = []
    @State private var submitting = false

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
                    .disabled(store.busy)
                }
            } else {
                Form {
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
            if !store.subscriptions.isEmpty {
                ToolbarItemGroup {
                    Button {
                        showDetails = true
                    } label: {
                        Label("外部提供者", image: "lucide-layers")
                    }

                    Button {
                        Task {
                            let remotes = store.subscriptions.filter { store.subscriptionDetails[$0]?.isRemote == true }
                            refreshingIDs.formUnion(remotes)
                            defer { refreshingIDs.subtract(remotes) }
                            await store.refreshAllFeeds()
                            if store.isConnected || store.kernelMemory > 0 {
                                store.updateProviders()
                            }
                        }
                    } label: {
                        Label("全部更新", image: "lucide-refresh-cw")
                    }
                    .disabled(store.busy || !refreshingIDs.isEmpty)

                    Button {
                        openEditor(id: "", source: "", editing: false)
                    } label: {
                        Label("添加订阅", image: "lucide-plus")
                    }
                    .disabled(store.busy)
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
        let isRefreshing = refreshingIDs.contains(id)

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
                            Text("\(count) 节点")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            if let hours = detail?.updateHours, hours > 0 {
                                Text("每 \(hours)h")
                                    .font(.caption2)
                                    .foregroundStyle(.tint)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(.tint.opacity(0.12), in: .rect(cornerRadius: 4))
                            }
                        }

                        if let usage = detail?.usageText {
                            Text(usage)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                    }
                }

                Spacer()

                if isRemote {
                    Button {
                        Task {
                            refreshingIDs.insert(id)
                            defer { refreshingIDs.remove(id) }
                            await store.refreshFeed(id)
                        }
                    } label: {
                        if isRefreshing {
                            ProgressView().controlSize(.small)
                        } else {
                            Text("更新")
                        }
                    }
                    .disabled(store.busy || isRefreshing)
                }

                Menu {
                    Button("编辑订阅") {
                        openEditor(id: id, source: detail?.source ?? "", editing: true)
                    }
                    .disabled(store.busy)

                    if isRemote {
                        Picker("自动更新", selection: Binding(
                            get: { detail?.updateHours ?? 0 },
                            set: { store.setSubscriptionUpdateHours(id, hours: $0) }
                        )) {
                            Text("关闭").tag(0)
                            Text("每 6 小时").tag(6)
                            Text("每 12 小时").tag(12)
                            Text("每 24 小时").tag(24)
                        }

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
                    .disabled(store.busy)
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
                HStack {
                    Text("订阅链接或节点内容")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                    #if os(macOS)
                    Button("粘贴") {
                        if let text = NSPasteboard.general.string(forType: .string) {
                            feedInput = text.trimmingCharacters(in: .whitespacesAndNewlines)
                        }
                    }
                    .font(.caption)
                    .buttonStyle(.borderless)
                    #endif
                }
                TextEditor(text: $feedInput)
                    .font(.body.monospaced())
                    .frame(minHeight: 110)
                    .padding(6)
                    .overlay(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .strokeBorder(.separator, lineWidth: 1)
                    )
            }

            VStack(alignment: .leading, spacing: 6) {
                Text(editingExisting ? "订阅名称" : "订阅名称（可选，留空自动生成）")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                TextField("仅支持小写字母、数字、- 和 _", text: $feedName)
                    .textFieldStyle(.roundedBorder)
                    .disabled(editingExisting)
            }

            HStack {
                Spacer()
                Button("取消") { showingEditor = false }
                    .keyboardShortcut(.cancelAction)
                    .disabled(submitting)
                Button {
                    let body = feedInput.trimmingCharacters(in: .whitespacesAndNewlines)
                    let id = resolvedFeedID(rawName: feedName, input: body)
                    submitting = true
                    Task {
                        defer { submitting = false }
                        if await store.addFeed(id: id, input: body) {
                            showingEditor = false
                        }
                    }
                } label: {
                    if submitting {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text(editingExisting ? "保存中…" : "导入中…")
                        }
                    } else {
                        Text(editingExisting ? "保存" : "添加")
                    }
                }
                .ditProminentButton()
                .keyboardShortcut(.defaultAction)
                .disabled(
                    submitting
                        || store.busy
                        || feedInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                )
            }
        }
        .padding(22)
        .frame(minWidth: 440)
    }

    private func openEditor(id: String, source: String, editing: Bool) {
        feedName = id
        editingExisting = editing
        if !editing && source.isEmpty {
            #if os(macOS)
            let clip = NSPasteboard.general.string(forType: .string)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let looksLikeFeed = clip.hasPrefix("https://") || clip.hasPrefix("http://")
                || clip.hasPrefix("ss://") || clip.hasPrefix("trojan://") || clip.hasPrefix("vless://")
            feedInput = looksLikeFeed ? clip : ""
            #else
            feedInput = ""
            #endif
        } else {
            feedInput = source
        }
        showingEditor = true
    }

    private func resolvedFeedID(rawName: String, input: String) -> String {
        let sanitized = sanitizeID(rawName)
        if !sanitized.isEmpty { return sanitized }
        if let url = URL(string: input), let host = url.host {
            let parts = host.split(separator: ".").map(String.init)
            let candidate = parts.count >= 2 ? parts[parts.count - 2] : (parts.first ?? "")
            let base = sanitizeID(candidate)
            if !base.isEmpty { return uniqueID(base) }
        }
        return uniqueID("sub")
    }

    private func sanitizeID(_ raw: String) -> String {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let allowed = lower.unicodeScalars.filter {
            ("a"..."z").contains($0) || ("0"..."9").contains($0) || $0 == "-" || $0 == "_"
        }
        return String(String.UnicodeScalarView(allowed).prefix(64))
    }

    private func uniqueID(_ base: String) -> String {
        if !store.subscriptions.contains(base) { return base }
        var idx = 2
        while store.subscriptions.contains("\(base)-\(idx)") { idx += 1 }
        return "\(base)-\(idx)"
    }
}
