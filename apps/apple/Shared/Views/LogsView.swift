import SwiftUI

struct LogsView: View {
    @Bindable var store: CoreStore
    @State private var showDebug = true
    @State private var showInfo = true
    @State private var showWarn = true
    @State private var showError = true
    @State private var kernelLogLevel = ""
    @State private var isPaused = false
    @State private var searchText = ""
    @State private var clearedAt: String?

    private var filteredLogs: [LogEntry] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return store.logs.filter { entry in
            let afterClear = clearedAt.map { entry.time > $0 } ?? true
            let levelMatch: Bool = switch entry.level.lowercased() {
            case "debug": showDebug
            case "error": showError
            case "warn", "warning": showWarn
            default: showInfo
            }
            let queryMatch = q.isEmpty || entry.message.lowercased().contains(q)
            return afterClear && levelMatch && queryMatch
        }
    }

    private var levelSummary: String {
        var selected: [String] = []
        if showDebug { selected.append("Debug") }
        if showInfo { selected.append("Info") }
        if showWarn { selected.append("Warn") }
        if showError { selected.append("Error") }
        switch selected.count {
        case 4: return "全部级别"
        case 0: return "未选级别"
        default: return selected.joined(separator: ", ")
        }
    }

    var body: some View {
        Group {
            if filteredLogs.isEmpty {
                ContentUnavailableView {
                    Label(searchText.isEmpty ? "暂无日志" : "没有匹配日志", image: searchText.isEmpty ? "lucide-file-text" : "lucide-search")
                } description: {
                    Text(searchText.isEmpty ? "连接或操作后的内核诊断日志会显示在这里" : "尝试修改搜索关键词或级别筛选")
                }
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        LazyVStack(spacing: 0) {
                            ForEach(filteredLogs) { entry in
                                logRow(entry)
                                if entry.id != filteredLogs.last?.id {
                                    Divider().opacity(0.4)
                                }
                            }
                            Color.clear.frame(height: 1).id("log-bottom")
                        }
                        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
                        )
                        .padding(20)
                    }
                    .onAppear {
                        proxy.scrollTo("log-bottom", anchor: .bottom)
                    }
                    .onChange(of: filteredLogs.count) { _, _ in
                        if !isPaused {
                            proxy.scrollTo("log-bottom", anchor: .bottom)
                        }
                    }
                    .onChange(of: filteredLogs.last?.id) { _, _ in
                        if !isPaused {
                            proxy.scrollTo("log-bottom", anchor: .bottom)
                        }
                    }
                }
            }
        }
        .navigationTitle("日志")
        .searchable(text: $searchText, prompt: "过滤日志")
        .toolbar {
            ToolbarItemGroup {
                if !kernelLogLevel.isEmpty {
                    Menu {
                        ForEach(["debug", "info", "warning", "error", "silent"], id: \.self) { level in
                            Button {
                                guard level != kernelLogLevel else { return }
                                Task {
                                    if let next = try? await store.apiApply(RtOverrides(log: level)) {
                                        kernelLogLevel = next.log.lowercased()
                                        store.showToast("日志等级已切换为 \(kernelLogLevel.capitalized)")
                                    }
                                }
                            } label: {
                                if level == kernelLogLevel {
                                    Label(level.capitalized, systemImage: "checkmark")
                                } else {
                                    Text(level.capitalized)
                                }
                            }
                        }
                    } label: {
                        Text("等级: \(kernelLogLevel.capitalized)")
                    }
                    .menuIndicator(.visible)
                    .help("切换内核输出日志等级")
                }

                Menu {
                    Toggle("Debug", isOn: $showDebug)
                    Toggle("Info", isOn: $showInfo)
                    Toggle("Warn", isOn: $showWarn)
                    Toggle("Error", isOn: $showError)
                } label: {
                    Text(levelSummary)
                }
                .menuIndicator(.visible)

                Button(isPaused ? "继续" : "暂停") {
                    isPaused.toggle()
                }

                Button("复制") {
                    let text = filteredLogs
                        .map { "[\($0.shortTime)] [\($0.level.uppercased())] \($0.message)" }
                        .joined(separator: "\n")
                    Clipboard.copy(text)
                    store.showToast("已复制 \(filteredLogs.count) 条日志")
                }
                .disabled(filteredLogs.isEmpty)

                Button("清空") {
                    clearedAt = store.logs.last?.time ?? ISO8601DateFormatter().string(from: Date())
                }
                .disabled(filteredLogs.isEmpty)
            }
        }
        .task(id: store.isConnected) {
            if let r = try? await store.apiInspect() {
                kernelLogLevel = r.log.lowercased()
            } else {
                kernelLogLevel = ""
            }
        }
        .task(id: "\(store.isMainWindowVisible)|\(isPaused)|\(store.daemonRunning)") {
            guard store.isMainWindowVisible && !isPaused else { return }
            await store.streamLogs()
        }
    }

    private func logRow(_ entry: LogEntry) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Text(entry.shortTime)
                .font(.caption.monospaced())
                .foregroundStyle(.secondary)

            Text(entry.level.uppercased())
                .font(.caption2.weight(.semibold))
                .foregroundStyle(levelColor(entry.level))
                .frame(width: 44, alignment: .leading)

            Text(entry.message)
                .font(.callout.monospaced())
                .foregroundStyle(.primary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 5)
    }

    private func levelColor(_ level: String) -> Color {
        switch level.lowercased() {
        case "error": .red
        case "warn", "warning": .orange
        case "debug": .secondary
        default: .accentColor
        }
    }
}
