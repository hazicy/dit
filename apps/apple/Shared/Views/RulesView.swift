import SwiftUI

struct RulesView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""

    private var filteredRules: [RuleItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let list = q.isEmpty ? store.rules : store.rules.filter {
            $0.type.lowercased().contains(q)
                || $0.payload.lowercased().contains(q)
                || $0.proxy.lowercased().contains(q)
        }
        return Array(list.prefix(300))
    }

    var body: some View {
        Group {
            if filteredRules.isEmpty {
                ContentUnavailableView {
                    Label(searchText.isEmpty ? "暂无分流规则" : "没有匹配规则", image: searchText.isEmpty ? "lucide-route" : "lucide-search")
                } description: {
                    Text(searchText.isEmpty ? "连接代理后即可查看生效规则" : "尝试修改搜索关键词")
                }
            } else {
                Form {
                    Section("生效规则（共 \(store.rules.count) 条）") {
                        ForEach(filteredRules) { rule in
                            HStack(spacing: 8) {
                                Text(rule.type)
                                    .font(.caption.monospaced().weight(.semibold))
                                    .foregroundStyle(.secondary)
                                if !rule.payload.isEmpty {
                                    Text(rule.payload)
                                        .font(.callout.monospaced())
                                        .lineLimit(1)
                                }
                                Spacer()
                                if let size = rule.size, size > 0 {
                                    Text("\(size) 条")
                                        .font(.caption2.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                }
                                Button(rule.disabled ? "启用" : "禁用") { store.toggleRule(rule) }
                                    .buttonStyle(.bordered)
                                Text(rule.proxy)
                                    .font(.caption.weight(.medium))
                                    .foregroundStyle(.tint)
                            }
                        }
                    }
                }
                .formStyle(.grouped)
            }
        }
        .navigationTitle("规则")
        .searchable(text: $searchText, prompt: "搜索类型、域名或策略")
        .toolbar {
            ToolbarItem {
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
}
