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

    private var filteredRules: [RtRule] {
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
        .searchable(text: $searchText, prompt: "搜索类型、域名或策略")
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
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                #if os(macOS)
                Text("路由测试").foregroundStyle(.secondary)
                TextField("输入域名或 IP:端口", text: targetBinding)
                    .onSubmit { runMatch() }
                if case .success(let m) = match {
                    let route = m.resolved.isEmpty || m.resolved == m.proxy ? m.proxy : "\(m.proxy) → \(m.resolved)"
                    let summary = "\(m.ruleType) \(m.rulePayload) → \(route)"
                    Label(summary, systemImage: "checkmark.circle")
                        .font(.callout)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .frame(maxWidth: 300, alignment: .leading)
                        .help(summary)
                } else if case .failure(let message) = match {
                    Text(message).foregroundStyle(.red).lineLimit(1).help(message)
                }
                #else
                TextField("路由模拟测试：输入域名或 IP:端口（如 openai.com）", text: targetBinding)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit { runMatch() }
                #endif
                Button("测试") { runMatch() }
                    .disabled(match.pendingTarget != nil || matchTarget.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            #if !os(macOS)
            if case .success(let m) = match {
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
            } else if case .failure(let message) = match {
                Text(message).font(.caption).foregroundStyle(.red)
            }
            #endif
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }

    @ViewBuilder
    private func ruleContent(_ rules: [RtRule]) -> some View {
        if rules.isEmpty {
            ContentUnavailableView {
                Label(searchText.isEmpty ? "暂无分流规则" : "没有匹配规则", image: searchText.isEmpty ? "lucide-route" : "lucide-search")
            } description: {
                Text(searchText.isEmpty ? "连接代理后即可查看生效规则" : "尝试修改搜索关键词")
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
        Group {
            if searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text("共 \(count) 条规则")
            } else {
                Text("匹配 \(count) 条，共 \(store.rules.count) 条规则")
            }
        }
        .font(.caption.monospacedDigit())
        .foregroundStyle(.secondary)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 6)
        .background(.bar)
    }
    #else
    private func mobileRules(_ rules: [RtRule]) -> some View {
        List {
            Section(searchText.isEmpty ? "生效规则（共 \(store.rules.count) 条）" : "匹配规则（\(rules.count) / \(store.rules.count)）") {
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
            TableColumn("类型") { rule in
                Text(rule.type).foregroundStyle(.secondary).help(rule.type)
            }
            .width(min: 86, ideal: 100)
            TableColumn("规则内容") { rule in
                HStack {
                    Text(rule.payload)
                        .font(.callout.monospaced())
                        .truncationMode(.middle)
                        .help(rule.payload)
                    if let size = rule.size, size > 0 {
                        Text("\(size) 条").font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
            .width(min: 140, ideal: 300)
            TableColumn("命中") { rule in
                Text(rule.hits == 0 ? "" : rule.hits.formatted())
                    .monospacedDigit()
            }
            .width(64)
            TableColumn("策略") { rule in
                Text(rule.proxy)
                    .foregroundStyle(proxyColor(rule.proxy))
                    .help(rule.proxy)
            }
            .width(min: 80, ideal: 116)
            TableColumn("启用") { rule in
                Toggle("启用规则 \(rule.payload)", isOn: Binding(
                    get: { !rule.disabled },
                    set: { _ in store.toggleRule(rule) }
                ))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.mini)
            }
            .width(44)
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
