import SwiftUI

struct ProxiesView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @State private var sortMode: ProxySortMode = .default
    @State private var expandedGroups: Set<String> = []
    @State private var initializedExpansion = false

    private let gridColumns = [
        GridItem(.adaptive(minimum: 200), spacing: 12)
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

    private var allExpanded: Bool {
        !filteredGroups.isEmpty && filteredGroups.allSatisfy { expandedGroups.contains($0.group.name) }
    }

    var body: some View {
        VStack(spacing: 0) {
            headerBar
                .padding(.horizontal, 24)
                .padding(.top, 20)
                .padding(.bottom, 14)

            if filteredGroups.isEmpty {
                emptyState
            } else {
                ScrollView {
                    LazyVStack(spacing: 10) {
                        ForEach(filteredGroups, id: \.group.id) { item in
                            groupCard(item.group, proxies: item.proxies)
                        }
                    }
                    .padding(.horizontal, 24)
                    .padding(.bottom, 24)
                }
            }
        }
        .onAppear {
            if !initializedExpansion, let first = store.groups.first?.name {
                expandedGroups.insert(first)
                initializedExpansion = true
            }
        }
    }

    private var headerBar: some View {
        HStack(spacing: 10) {
            Text("代理")
                .font(.title.bold())

            if !store.groups.isEmpty {
                HStack(spacing: 6) {
                    Image(systemName: "magnifyingglass")
                        .foregroundStyle(.secondary)
                        .font(.caption)
                    TextField("搜索分组或节点", text: $searchText)
                        .textFieldStyle(.plain)
                    if !searchText.isEmpty {
                        Button { searchText = "" } label: {
                            Image(systemName: "xmark.circle.fill")
                                .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
                )
                .frame(maxWidth: 220)

                Spacer()

                Button {
                    sortMode = sortMode.next
                } label: {
                    Label(sortMode.title, systemImage: sortMode.icon)
                        .font(.callout)
                }
                .help("切换排序方式（默认 / 按延迟 / 按名称）")

                Button {
                    Task { await store.testAllDelays() }
                } label: {
                    if store.isTestingAll {
                        ProgressView().controlSize(.small)
                    } else {
                        Text("全部测速")
                    }
                }
                .disabled(store.isTestingAll)

                Button {
                    if allExpanded {
                        expandedGroups.removeAll()
                    } else {
                        expandedGroups = Set(filteredGroups.map(\.group.name))
                    }
                } label: {
                    Image(systemName: allExpanded ? "chevron.up" : "chevron.down")
                }
                .help(allExpanded ? "折叠全部" : "展开全部")
            } else {
                Spacer()
            }
        }
    }

    private var emptyState: some View {
        VStack(spacing: 10) {
            Spacer()
            Image(systemName: "globe")
                .font(.system(size: 32))
                .foregroundStyle(.secondary)
            Text(searchText.isEmpty ? "暂无代理分组" : "没有匹配的分组或节点")
                .font(.headline)
            Text(searchText.isEmpty ? "导入订阅后即可在此选择和测速节点" : "尝试修改搜索关键词")
                .font(.caption)
                .foregroundStyle(.secondary)
            if store.groups.isEmpty {
                Button("添加订阅") {
                    store.selectedTab = .subscriptions
                }
                .buttonStyle(.borderedProminent)
                .padding(.top, 6)
            }
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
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

        return DitCard(padding: EdgeInsets(top: 12, leading: 16, bottom: 12, trailing: 16)) {
            VStack(spacing: 12) {
                HStack(spacing: 10) {
                    Button {
                        withAnimation(.easeInOut(duration: 0.16)) {
                            isExpanded.wrappedValue.toggle()
                        }
                    } label: {
                        HStack(spacing: 8) {
                            Image(systemName: isExpanded.wrappedValue ? "chevron.down" : "chevron.right")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 12)
                            Text(group.name)
                                .font(.body.weight(.semibold))
                                .lineLimit(1)
                            Text(group.metaLabel)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 2)
                                .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 5))
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)

                    Spacer()

                    Button {
                        Task { await store.testGroupDelays(group) }
                    } label: {
                        if isTesting {
                            ProgressView().controlSize(.small)
                        } else {
                            Image(systemName: "bolt")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                    .buttonStyle(.plain)
                    .disabled(isTesting)
                    .help("测试该组延迟")

                    if !group.now.isEmpty {
                        Text(group.now)
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(Color.accentColor)
                            .lineLimit(1)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Color.accentColor.opacity(0.12), in: RoundedRectangle(cornerRadius: 6))
                    }
                }

                if isExpanded.wrappedValue {
                    LazyVGrid(columns: gridColumns, spacing: 10) {
                        ForEach(proxies, id: \.self) { name in
                            nodeCard(name: name, in: group)
                        }
                    }
                }
            }
        }
    }

    private func nodeCard(name: String, in group: ProxyGroup) -> some View {
        let isSelected = group.now == name
        let node = store.node(named: name)
        let typeLabel = node?.protocolName.uppercased() ?? group.memberTypes?[name] ?? "策略"
        let delay = store.delay(forProxy: name, in: group)

        return Button {
            store.selectGroupProxy(group.name, name: name)
        } label: {
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 6) {
                    Text(name)
                        .font(.callout.weight(.medium))
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                    Spacer(minLength: 0)
                    if isSelected {
                        Image(systemName: "checkmark")
                            .font(.caption.weight(.bold))
                            .foregroundStyle(Color.accentColor)
                    }
                }

                HStack {
                    Text(typeLabel)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer()
                    if let id = node?.id {
                        DelayBadge(delay: delay) {
                            Task { await store.testDelay(for: id) }
                        }
                    } else if let delay {
                        DelayBadge(delay: delay)
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 11)
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(isSelected ? Color.accentColor.opacity(0.10) : Color.primary.opacity(0.03))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .strokeBorder(
                        isSelected ? Color.accentColor.opacity(0.55) : Color.primary.opacity(0.08),
                        lineWidth: 1
                    )
            )
        }
        .buttonStyle(.plain)
    }
}
