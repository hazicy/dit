import SwiftUI

struct RulesView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @State private var sortByHits = false
    @State private var matchTarget = ""
    @State private var matchResult: RtRouteMatch?
    @State private var matchError = ""
    @State private var matching = false

    private var filteredRules: [RuleItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        var list = q.isEmpty ? store.rules : store.rules.filter {
            $0.type.lowercased().contains(q)
                || $0.payload.lowercased().contains(q)
                || $0.proxy.lowercased().contains(q)
        }
        if sortByHits {
            list.sort { a, b in
                if a.hits != b.hits { return a.hits > b.hits }
                return a.index < b.index
            }
        }
        return list
    }

    var body: some View {
        VStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    TextField("路由模拟测试：输入域名或 IP:端口（如 openai.com）", text: $matchTarget)
                        .textFieldStyle(.roundedBorder)
                        .onSubmit { runMatch() }
                    Button("测试") { runMatch() }
                        .disabled(matching || matchTarget.trimmingCharacters(in: .whitespaces).isEmpty)
                }
                if let m = matchResult {
                    HStack(spacing: 6) {
                        Text(m.ruleType)
                            .font(.caption.monospaced().weight(.semibold))
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(.quaternary, in: .rect(cornerRadius: 4))
                        if !m.rulePayload.isEmpty {
                            Text(m.rulePayload).font(.caption.monospaced())
                        }
                        Text("→").font(.caption).foregroundStyle(.secondary)
                        Text(m.resolved.isEmpty || m.resolved == m.proxy ? m.proxy : "\(m.proxy) → \(m.resolved)")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(proxyColor(m.proxy))
                    }
                } else if !matchError.isEmpty {
                    Text(matchError).font(.caption).foregroundStyle(.red)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 10)

            Divider()

            if filteredRules.isEmpty {
                ContentUnavailableView {
                    Label(searchText.isEmpty ? "暂无分流规则" : "没有匹配规则", image: searchText.isEmpty ? "lucide-route" : "lucide-search")
                } description: {
                    Text(searchText.isEmpty ? "连接代理后即可查看生效规则" : "尝试修改搜索关键词")
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                List {
                    Section(searchText.isEmpty ? "生效规则（共 \(store.rules.count) 条）" : "匹配规则（\(filteredRules.count) / \(store.rules.count)）") {
                        ForEach(filteredRules) { rule in
                            HStack(spacing: 10) {
                                Text(rule.type)
                                    .font(.caption.monospaced().weight(.medium))
                                    .foregroundStyle(.secondary)
                                    .frame(width: 96, alignment: .leading)
                                    .lineLimit(1)
                                if !rule.payload.isEmpty {
                                    Text(rule.payload)
                                        .font(.callout.monospaced())
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                }
                                Spacer()
                                if rule.hits > 0 {
                                    Text("命中 \(rule.hits)")
                                        .font(.caption2.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
                                }
                                if let size = rule.size, size > 0 {
                                    Text("\(size) 条")
                                        .font(.caption2.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                }
                                Text(rule.proxy)
                                    .font(.caption.weight(.medium))
                                    .foregroundStyle(proxyColor(rule.proxy))
                                Toggle("", isOn: Binding(
                                    get: { !rule.disabled },
                                    set: { _ in store.toggleRule(rule) }
                                ))
                                .labelsHidden()
                                .toggleStyle(.switch)
                                .controlSize(.mini)
                                .help(rule.disabled ? "启用此规则" : "禁用此规则")
                            }
                            .padding(.vertical, 2)
                            .opacity(rule.disabled ? 0.45 : 1)
                            .contextMenu {
                                if !rule.payload.isEmpty {
                                    Button("复制内容") {
                                        Clipboard.copy(rule.payload)
                                        store.showToast("已复制 \(rule.payload)")
                                    }
                                    Button("模拟测试") {
                                        matchTarget = rule.payload
                                        runMatch()
                                    }
                                }
                                Button(rule.disabled ? "启用规则" : "禁用规则") {
                                    store.toggleRule(rule)
                                }
                            }
                        }
                    }
                }
                .listStyle(.inset)
            }
        }
        .navigationTitle("规则")
        .searchable(text: $searchText, prompt: "搜索类型、域名或策略")
        .toolbar {
            ToolbarItemGroup {
                Button {
                    sortByHits.toggle()
                } label: {
                    Text(sortByHits ? "按命中" : "默认顺序")
                }
                .help("切换规则排序方式")

                Button {
                    store.reloadRules()
                } label: {
                    Label("刷新", image: "lucide-refresh-cw")
                }
            }
        }
        .onAppear {
            store.reloadRules()
        }
    }

    private func proxyColor(_ proxy: String) -> Color {
        switch proxy.uppercased() {
        case "DIRECT": .green
        case "REJECT", "REJECT-DROP": .red
        default: .accentColor
        }
    }

    private func runMatch() {
        let target = matchTarget.trimmingCharacters(in: .whitespaces)
        guard !target.isEmpty else { return }
        matching = true
        matchError = ""
        Task {
            defer { matching = false }
            do {
                matchResult = try await store.apiMatchRule(target)
            } catch {
                matchResult = nil
                matchError = error.localizedDescription
            }
        }
    }
}
