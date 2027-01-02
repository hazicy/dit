import SwiftUI

struct ProxiesView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @AppStorage("proxy_sort") private var sortModeRaw: Int = ProxySortMode.default.rawValue
    @State private var expandedGroups: Set<String> = []
    @State private var initializedExpansion = false

    private var sortMode: ProxySortMode {
        get { ProxySortMode(rawValue: sortModeRaw) ?? .default }
        nonmutating set { sortModeRaw = newValue.rawValue }
    }

    private let gridColumns = [
        GridItem(.adaptive(minimum: 205), spacing: 10)
    ]

    private var filteredGroups: [(group: ProxyGroup, proxies: [String])] {
        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return store.groups.compactMap { group in
            let matchesGroup = query.isEmpty || group.name.lowercased().contains(query)
            var proxies = matchesGroup
                ? group.proxies
                : group.proxies.filter { $0.lowercased().contains(query) }
            guard !proxies.isEmpty || matchesGroup else { return nil }

            switch sortMode {
            case .default:
                break
            case .delay:
                proxies.sort { a, b in
                    let da = store.delay(forProxy: a, in: group) ?? Int64.max
                    let db = store.delay(forProxy: b, in: group) ?? Int64.max
                    let va = da > 0 ? da : Int64.max - 1
                    let vb = db > 0 ? db : Int64.max - 1
                    return va < vb
                }
            case .name:
                proxies.sort { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
            }
            return (group, proxies)
        }
    }

    private var filteredStandaloneNodes: [Node] {
        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        var list = query.isEmpty
            ? store.nodes
            : store.nodes.filter {
                $0.name.lowercased().contains(query) || $0.protocolName.lowercased().contains(query)
            }
        switch sortMode {
        case .default:
            break
        case .delay:
            list.sort { a, b in
                let da = store.delays[a.id] ?? Int64.max
                let db = store.delays[b.id] ?? Int64.max
                let va = da > 0 ? da : Int64.max - 1
                let vb = db > 0 ? db : Int64.max - 1
                return va < vb
            }
        case .name:
            list.sort { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        }
        return list
    }

    private var allExpanded: Bool {
        !filteredGroups.isEmpty && filteredGroups.allSatisfy { expandedGroups.contains($0.group.name) }
    }

    var body: some View {
        Group {
            if !store.groups.isEmpty {
                if filteredGroups.isEmpty {
                    searchEmptyState
                } else {
                    ScrollView {
                        VStack(spacing: 12) {
                            ForEach(filteredGroups, id: \.group.id) { item in
                                groupCard(item.group, proxies: item.proxies)
                            }
                        }
                        .padding(20)
                    }
                }
            } else if !store.nodes.isEmpty {
                if filteredStandaloneNodes.isEmpty {
                    searchEmptyState
                } else {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 12) {
                            HStack {
                                Text("全部节点")
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundStyle(.secondary)
                                Spacer()
                                Text("共 \(filteredStandaloneNodes.count) 个")
                                    .font(.caption)
                                    .foregroundStyle(.tertiary)
                            }
                            LazyVGrid(columns: gridColumns, spacing: 10) {
                                ForEach(filteredStandaloneNodes) { node in
                                    ProxyNodeCard(
                                        store: store,
                                        name: node.name,
                                        typeLabel: node.protocolName.uppercased(),
                                        isSelected: store.selectedNodeID == node.id,
                                        delay: store.delays[node.id],
                                        isTesting: store.testingNodes.contains(node.id),
                                        onSelect: { store.selectedNodeID = node.id },
                                        onTestDelay: { Task { await store.testDelay(for: node.id) } }
                                    )
                                }
                            }
                        }
                        .padding(20)
                    }
                }
            } else {
                emptyState
            }
        }
        .navigationTitle("代理")
        .searchable(text: $searchText, prompt: "搜索节点")
        .toolbar {
            if !store.groups.isEmpty || !store.nodes.isEmpty {
                ToolbarItemGroup {
                    Button {
                        sortMode = sortMode.next
                    } label: {
                        Label(sortMode.title, image: sortMode.icon)
                    }
                    .help("切换排序方式（默认 / 按延迟 / 按名称）")

                    Button {
                        Task { await store.testAllDelays() }
                    } label: {
                        if store.isTestingAll {
                            ProgressView().controlSize(.small)
                        } else {
                            Label("全部测速", image: "lucide-zap")
                        }
                    }
                    .disabled(store.isTestingAll)

                    if !store.groups.isEmpty {
                        Button {
                            if allExpanded {
                                expandedGroups.removeAll()
                            } else {
                                expandedGroups = Set(filteredGroups.map(\.group.name))
                            }
                        } label: {
                            Label(allExpanded ? "折叠全部" : "展开全部", image: allExpanded ? "lucide-chevron-up" : "lucide-chevron-down")
                        }
                    }
                }
            }
        }
        .onAppear {
            expandFirstGroupIfNeeded()
        }
        .onChange(of: store.groups.first?.name) { _, _ in
            expandFirstGroupIfNeeded()
        }
    }

    private func expandFirstGroupIfNeeded() {
        guard !initializedExpansion, let first = store.groups.first?.name else { return }
        expandedGroups.insert(first)
        initializedExpansion = true
    }

    private var emptyState: some View {
        ContentUnavailableView {
            Label("暂无可用节点", image: "lucide-globe")
        } description: {
            Text("导入订阅后即可在此选择和测速节点")
        } actions: {
            Button("添加订阅") {
                store.selectedTab = .subscriptions
            }
            .ditProminentButton()
        }
    }

    private var searchEmptyState: some View {
        ContentUnavailableView {
            Label("没有匹配结果", image: "lucide-search")
        } description: {
            Text("尝试修改搜索关键词")
        }
    }

    private func groupCard(_ group: ProxyGroup, proxies: [String]) -> some View {
        let isExpanded = Binding(
            get: { expandedGroups.contains(group.name) },
            set: { expanded in
                if expanded { expandedGroups.insert(group.name) }
                else { expandedGroups.remove(group.name) }
            }
        )
        let isTesting = store.testingGroups.contains(group.name)

        return GroupBox {
            VStack(spacing: 12) {
                HStack(spacing: 10) {
                    Button {
                        withAnimation(.snappy(duration: 0.2)) {
                            isExpanded.wrappedValue.toggle()
                        }
                    } label: {
                        HStack(spacing: 8) {
                            Image(isExpanded.wrappedValue ? "lucide-chevron-down" : "lucide-chevron-right")
                                .foregroundStyle(.secondary)
                                .frame(width: 14)
                            if let icon = group.icon, let url = URL(string: icon), !icon.isEmpty {
                                CachedIconView(url: url)
                            }
                            Text(group.name)
                                .font(.body.weight(.semibold))
                                .lineLimit(1)
                            Text(group.metaLabel)
                                .font(.caption2.weight(.medium))
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))

                            Spacer()
                        }
                        .contentShape(.rect)
                    }
                    .buttonStyle(StaticButtonStyle())

                    Button {
                        Task { await store.testGroupDelays(group) }
                    } label: {
                        Group {
                            if isTesting {
                                ProgressView().controlSize(.small)
                            } else {
                                Image("lucide-zap")
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .frame(width: 18, height: 18)
                    }
                    .buttonStyle(.borderless)
                    .disabled(isTesting)
                    .help("测试该组延迟")

                    if group.isFixed {
                        Button("恢复自动") {
                            store.unfixGroupProxy(group.name)
                        }
                        .font(.caption)
                        .buttonStyle(.borderless)
                        .foregroundStyle(.secondary)
                        .help("解除临时固定，恢复自动选择")
                    }

                    if !group.now.isEmpty {
                        Text(group.nowDisplay)
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.tint)
                            .lineLimit(1)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(.tint.opacity(0.12), in: .rect(cornerRadius: 5))
                    }
                }

                if isExpanded.wrappedValue {
                    LazyVGrid(columns: gridColumns, spacing: 10) {
                        ForEach(proxies, id: \.self) { name in
                            let node = store.node(named: name)
                            let rawType = group.memberTypes?[name] ?? node?.protocolName ?? (name == "DIRECT" ? "直连" : name == "REJECT" ? "拒绝" : "")
                            let typeLabel = rawType.isEmpty ? "策略" : rawType
                            let delay = store.delay(forProxy: name, in: group)
                            ProxyNodeCard(
                                store: store,
                                name: name,
                                typeLabel: typeLabel,
                                isSelected: group.now == name,
                                delay: delay,
                                isTesting: node.map { store.testingNodes.contains($0.id) } ?? false,
                                onSelect: group.isSelectable ? { store.selectGroupProxy(group.name, name: name) } : nil,
                                onTestDelay: node.map { n in { Task { await store.testDelay(for: n.id) } } }
                            )
                        }
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 4)
        }
    }
}

private struct ProxyNodeCard: View {
    let store: CoreStore
    let name: String
    let typeLabel: String
    let isSelected: Bool
    let delay: Int64?
    var isTesting: Bool = false
    let onSelect: (() -> Void)?
    let onTestDelay: (() -> Void)?

    @State private var isHovered = false
    @State private var showHistory = false

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            HStack(spacing: 6) {
                Text(name)
                    .font(.callout.weight(.medium))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                Spacer(minLength: 0)
                if isSelected {
                    Image("lucide-circle-check")
                        .foregroundStyle(Color.accentColor)
                }
            }

            HStack(spacing: 6) {
                Text(typeLabel)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                Spacer()
                if let onTestDelay {
                    DelayBadge(delay: delay, isTesting: isTesting, action: onTestDelay)
                } else if let delay {
                    DelayBadge(delay: delay)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(
                    isSelected
                        ? AnyShapeStyle(.tint.opacity(0.12))
                        : (isHovered ? AnyShapeStyle(.quaternary.opacity(0.6)) : AnyShapeStyle(.quinary.opacity(0.6)))
                )
        )
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(
                    isSelected ? AnyShapeStyle(.tint.opacity(0.45)) : AnyShapeStyle(.separator),
                    lineWidth: 0.5
                )
        )
        .contentShape(.rect(cornerRadius: 8))
        .onTapGesture { onSelect?() }
        .onHover { isHovered = onSelect != nil && $0 }
        .contextMenu {
            if let onTestDelay {
                Button("测速") { onTestDelay() }
                Button("测速历史") { showHistory = true }
            }
            Button("复制名称") {
                Clipboard.copy(name)
                store.showToast("已复制 \(name)")
            }
        }
        .popover(isPresented: $showHistory) {
            NodeHealthPopover(store: store, nodeName: name)
        }
    }
}

private struct NodeHealthPopover: View {
    let store: CoreStore
    let nodeName: String
    @State private var health: RtHealth?
    @State private var isLoading = true
    @State private var error: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 6) {
                if let health {
                    Circle()
                        .fill(health.samples.isEmpty ? Color.secondary : (health.alive ? Color.green : Color.red))
                        .frame(width: 8, height: 8)
                }
                Text(nodeName)
                    .font(.headline)
                    .lineLimit(1)
                Spacer(minLength: 12)
                if let health {
                    Text(health.samples.isEmpty ? "未测速" : (health.alive ? "可用" : "不可用"))
                        .font(.caption)
                        .foregroundStyle(health.samples.isEmpty ? Color.secondary : (health.alive ? Color.green : Color.red))
                }
            }

            Divider()

            if isLoading {
                ProgressView()
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
            } else if let error {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(.red)
            } else if let samples = health?.samples, !samples.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(Array(samples.reversed().enumerated()), id: \.offset) { _, s in
                        HStack {
                            Text(Date(timeIntervalSince1970: TimeInterval(s.at)).formatted(date: .omitted, time: .standard))
                                .font(.caption.monospacedDigit())
                                .foregroundStyle(.secondary)
                            Spacer()
                            DelayBadge(delay: Int64(s.delay))
                        }
                    }
                }
            } else {
                Text("暂无测速历史")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.vertical, 8)
            }
        }
        .padding(14)
        .frame(width: 240)
        .task {
            do {
                let all = try await store.apiHealth()
                health = all.first { $0.name == nodeName || $0.name.hasSuffix(" / \(nodeName)") }
            } catch {
                self.error = error.localizedDescription
            }
            isLoading = false
        }
    }
}

private struct StaticButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
    }
}

#if os(macOS)
private typealias PlatformImage = NSImage
#else
private typealias PlatformImage = UIImage
#endif

@MainActor
private enum GroupIconCache {
    static let shared = NSCache<NSURL, PlatformImage>()
}

private struct CachedIconView: View {
    let url: URL
    @State private var image: PlatformImage?

    init(url: URL) {
        self.url = url
        _image = State(initialValue: GroupIconCache.shared.object(forKey: url as NSURL))
    }

    var body: some View {
        ZStack {
            if let image {
                #if os(macOS)
                Image(nsImage: image)
                    .resizable()
                    .scaledToFit()
                #else
                Image(uiImage: image)
                    .resizable()
                    .scaledToFit()
                #endif
            }
        }
        .frame(width: 20, height: 20)
        .clipShape(.rect(cornerRadius: 4))
        .task(id: url) {
            if let cached = GroupIconCache.shared.object(forKey: url as NSURL) {
                image = cached
                return
            }
            guard let (data, _) = try? await URLSession.shared.data(from: url),
                  let decoded = PlatformImage(data: data) else { return }
            GroupIconCache.shared.setObject(decoded, forKey: url as NSURL)
            image = decoded
        }
    }
}
