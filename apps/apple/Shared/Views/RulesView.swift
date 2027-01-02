import SwiftUI

struct RulesView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @State private var sortByHits = false
    @State private var matchTarget = ""
    @State private var match: MatchState = .idle

    private enum MatchState {
        case idle
        case loading(String)
        case success(RtRouteMatch)
        case failure(String)

        var pendingTarget: String? {
            if case .loading(let target) = self { return target }
            return nil
        }
    }

    private var trimmedQuery: String {
        searchText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var filteredRules: [RtRule] {
        let q = trimmedQuery.lowercased()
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

    #if os(macOS)
    @State private var selection: Int?
    #endif

    var body: some View {
        let rules = filteredRules
        VStack(spacing: 0) {
            routeTester
            Divider()
            ruleContent(rules)
        }
        #if os(macOS)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            ruleCount(rules.count)
        }
        #endif
        .navigationTitle("规则")
        .searchable(text: $searchText, prompt: "搜索规则")
        .toolbar {
            ToolbarItemGroup {
                #if os(macOS)
                Picker("排序", selection: $sortByHits) {
                    Text("默认顺序").tag(false)
                    Text("按命中次数").tag(true)
                }
                .pickerStyle(.menu)
                #else
                Button {
                    sortByHits.toggle()
                } label: {
                    Text(sortByHits ? "按命中" : "默认顺序")
                }
                .help("切换规则排序方式")
                #endif
            }
        }
        .task(id: SnapshotKey(revision: store.rulesRevision, connected: store.isConnected)) {
            match = .idle
            await store.reloadRules()
        }
        #if os(macOS)
        .onChange(of: store.rules.first?.generation) { selection = nil }
        #endif
        .onChange(of: store.routingMode) { match = .idle }
        .task(id: match.pendingTarget) {
            await performMatch()
        }
    }

    private var routeTester: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                #if os(macOS)
                Image("lucide-route")
                    .foregroundStyle(.secondary)
                TextField("路由测试：输入域名或 IP:端口（如 openai.com）", text: targetBinding)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit { runMatch() }
                #else
                TextField("路由模拟测试：输入域名或 IP:端口（如 openai.com）", text: targetBinding)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit { runMatch() }
                #endif
                Button {
                    runMatch()
                } label: {
                    if match.pendingTarget != nil {
                        ProgressView()
                            .controlSize(.small)
                            .frame(minWidth: 28)
                    } else {
                        Text("测试")
                    }
                }
                .disabled(match.pendingTarget != nil || matchTarget.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            matchResultRow
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }

    @ViewBuilder
    private var matchResultRow: some View {
        if case .success(let m) = match {
            let route = m.resolved.isEmpty || m.resolved == m.proxy ? m.proxy : "\(m.proxy) → \(m.resolved)"
            HStack(spacing: 6) {
                Image(systemName: "checkmark.circle.fill")
                    .font(.caption)
                    .foregroundStyle(.green)
                ruleTypeBadge(m.ruleType)
                if !m.rulePayload.isEmpty {
                    Text(m.rulePayload)
                        .font(.caption.monospaced())
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Text("→")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text(route)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(proxyColor(m.proxy))
                    .lineLimit(1)
                Spacer(minLength: 4)
                Button {
                    match = .idle
                } label: {
                    Image("lucide-x")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.borderless)
                .help("清除测试结果")
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 5)
            .background(.quaternary.opacity(0.45), in: .rect(cornerRadius: 6))
        } else if case .failure(let message) = match {
            HStack(spacing: 6) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.caption)
                    .foregroundStyle(.red)
                Text(message)
                    .font(.caption)
                    .foregroundStyle(.red)
                    .lineLimit(1)
                    .help(message)
                Spacer(minLength: 4)
                Button {
                    match = .idle
                } label: {
                    Image("lucide-x")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.borderless)
                .help("清除")
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 5)
            .background(.red.opacity(0.08), in: .rect(cornerRadius: 6))
        }
    }

    private func ruleTypeBadge(_ type: String) -> some View {
        Text(type)
            .font(.caption.monospaced().weight(.medium))
            .foregroundStyle(.secondary)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
            .lineLimit(1)
    }

    @ViewBuilder
    private func ruleContent(_ rules: [RtRule]) -> some View {
        if rules.isEmpty {
            ContentUnavailableView {
                Label(trimmedQuery.isEmpty ? "暂无分流规则" : "没有匹配规则", image: trimmedQuery.isEmpty ? "lucide-route" : "lucide-search")
            } description: {
                Text(trimmedQuery.isEmpty ? "连接代理后即可查看生效规则" : "尝试修改搜索关键词")
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            #if os(macOS)
            ScrollViewReader { reader in
                rulesTable(rules)
                    .onChange(of: match.pendingTarget) {
                        guard case .success(let result) = match,
                              let index = result.index, let generation = result.generation,
                              rules.contains(where: { $0.index == index && $0.generation == generation })
                        else { return }
                        selection = index
                        reader.scrollTo(index, anchor: .center)
                    }
            }
            #else
            mobileRules(rules)
            #endif
        }
    }

    #if os(macOS)
    private func ruleCount(_ count: Int) -> some View {
        let disabledCount = store.rules.filter(\.disabled).count
        let totalHits = store.rules.reduce(UInt64(0)) { $0 + $1.hits }
        var parts: [String] = []
        if trimmedQuery.isEmpty {
            parts.append("共 \(count) 条规则")
        } else {
            parts.append("匹配 \(count) / \(store.rules.count) 条规则")
        }
        if disabledCount > 0 {
            parts.append("已禁用 \(disabledCount)")
        }
        if totalHits > 0 {
            parts.append("总命中 \(totalHits.formatted())")
        }
        return Text(parts.joined(separator: " · "))
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 6)
            .background(.bar)
    }
    #else
    private func mobileRules(_ rules: [RtRule]) -> some View {
        List {
            Section(trimmedQuery.isEmpty ? "生效规则（共 \(store.rules.count) 条）" : "匹配规则（\(rules.count) / \(store.rules.count)）") {
                ForEach(rules) { rule in
                    mobileRow(rule)
                }
            }
        }
        .listStyle(.inset)
    }

    private func mobileRow(_ rule: RtRule) -> some View {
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
        .contextMenu { ruleMenu(rule) }
    }
    #endif

    private func performMatch() async {
        guard let target = match.pendingTarget else { return }
        do {
            let result = try await store.apiMatchRule(target)
            guard !Task.isCancelled, match.pendingTarget == target else { return }
            match = .success(result)
        } catch {
            guard !Task.isCancelled, match.pendingTarget == target else { return }
            match = .failure(error.localizedDescription)
        }
    }

    private struct SnapshotKey: Equatable {
        let revision: Int
        let connected: Bool
    }

    @ViewBuilder
    private func ruleMenu(_ rule: RtRule) -> some View {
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

    #if os(macOS)
    private func rulesTable(_ rules: [RtRule]) -> some View {
        Table(rules, selection: $selection) {
            TableColumn("#") { rule in
                Text("\(rule.index + 1)")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.tertiary)
                    .frame(maxWidth: .infinity, alignment: .trailing)
                    .opacity(rule.disabled ? 0.45 : 1)
            }
            .width(34)
            TableColumn("类型") { rule in
                ruleTypeBadge(rule.type)
                    .help(rule.type)
                    .opacity(rule.disabled ? 0.45 : 1)
            }
            .width(min: 92, ideal: 110)
            TableColumn("规则内容") { rule in
                HStack(spacing: 6) {
                    Text(rule.payload)
                        .font(.callout.monospaced())
                        .truncationMode(.middle)
                        .help(rule.payload)
                    if let size = rule.size, size > 0 {
                        Text("\(size) 条")
                            .font(.caption2.monospacedDigit())
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1)
                            .background(.quaternary.opacity(0.6), in: .capsule)
                    }
                }
                .opacity(rule.disabled ? 0.45 : 1)
            }
            .width(min: 140, ideal: 300)
            TableColumn("命中") { rule in
                Text(rule.hits == 0 ? "–" : rule.hits.formatted())
                    .monospacedDigit()
                    .foregroundStyle(rule.hits == 0 ? .tertiary : .primary)
                    .frame(maxWidth: .infinity, alignment: .trailing)
                    .opacity(rule.disabled ? 0.45 : 1)
            }
            .width(56)
            TableColumn("策略") { rule in
                Text(rule.proxy)
                    .foregroundStyle(proxyColor(rule.proxy))
                    .help(rule.proxy)
                    .opacity(rule.disabled ? 0.45 : 1)
            }
            .width(min: 80, ideal: 116)
            TableColumn("启用") { rule in
                Toggle("启用规则 \(rule.payload)", isOn: Binding(
                    get: { !rule.disabled },
                    set: { _ in store.toggleRule(rule) }
                ))
                .labelsHidden()
                .toggleStyle(.checkbox)
                .frame(maxWidth: .infinity, alignment: .center)
            }
            .width(40)
        }
        .contextMenu(forSelectionType: Int.self) { ids in
            if let rule = rules.first(where: { ids.contains($0.id) }) {
                ruleMenu(rule)
            }
        }
    }
    #endif

    private func proxyColor(_ proxy: String) -> Color {
        switch proxy.uppercased() {
        case "DIRECT": .green
        case "REJECT", "REJECT-DROP": .red
        #if os(macOS)
        default: .primary
        #else
        default: .accentColor
        #endif
        }
    }

    private var targetBinding: Binding<String> {
        Binding(get: { matchTarget }, set: { value in
            matchTarget = value
            match = .idle
        })
    }

    private func runMatch() {
        let target = matchTarget.trimmingCharacters(in: .whitespaces)
        guard !target.isEmpty, match.pendingTarget != target else { return }
        match = .loading(target)
    }
}
