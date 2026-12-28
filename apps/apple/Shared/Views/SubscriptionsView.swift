import SwiftUI

struct SubscriptionsView: View {
    @Bindable var store: CoreStore
    @State private var showingAddSheet = false
    @State private var feedName = ""
    @State private var feedInput = ""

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
        .sheet(isPresented: $showingAddSheet) {
            addSheet
        }
    }

    private var headerBar: some View {
        HStack {
            Text("订阅")
                .font(.title.bold())
            Spacer()
            Button("全部更新") {
                Task { await store.refreshAllFeeds() }
            }
            .disabled(store.busy || store.isConnected || store.subscriptions.isEmpty)

            Button("添加订阅") {
                feedName = ""
                feedInput = ""
                showingAddSheet = true
            }
            .buttonStyle(.borderedProminent)
            .disabled(store.busy || store.isConnected)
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
                feedName = ""
                feedInput = ""
                showingAddSheet = true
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
        return DitCard(padding: EdgeInsets(top: 16, leading: 20, bottom: 16, trailing: 20)) {
            HStack(spacing: 12) {
                Image(systemName: "link")
                    .foregroundStyle(.secondary)
                    .frame(width: 20)

                VStack(alignment: .leading, spacing: 3) {
                    Text(id)
                        .font(.body.weight(.semibold))
                        .lineLimit(1)
                    Text("\(count) 个节点")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                Spacer()

                Button("更新") {
                    Task { await store.refreshFeed(id) }
                }
                .disabled(store.busy || store.isConnected)

                Menu {
                    Button("删除订阅", role: .destructive) {
                        Task { await store.removeFeed(id) }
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

    private var addSheet: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text("添加订阅")
                .font(.title3.weight(.semibold))

            VStack(alignment: .leading, spacing: 6) {
                Text("订阅名称")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                TextField("例如：home", text: $feedName)
                    .textFieldStyle(.roundedBorder)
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
                Button("取消") { showingAddSheet = false }
                    .keyboardShortcut(.cancelAction)
                Button("添加") {
                    let id = feedName.trimmingCharacters(in: .whitespacesAndNewlines)
                    let body = feedInput
                    Task {
                        if await store.addFeed(id: id, input: body) {
                            showingAddSheet = false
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
}
