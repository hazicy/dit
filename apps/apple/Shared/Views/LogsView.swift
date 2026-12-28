import SwiftUI

struct LogsView: View {
    @Bindable var store: CoreStore
    @State private var showInfo = true
    @State private var showWarn = true
    @State private var showError = true
    @State private var isPaused = false
    @State private var searchText = ""
    @State private var clearedAt: String?

    private var filteredLogs: [LogEntry] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return store.logs.filter { entry in
            let afterClear = clearedAt.map { entry.time > $0 } ?? true
            let levelMatch: Bool = switch entry.level.lowercased() {
            case "error": showError
            case "warn": showWarn
            default: showInfo
            }
            let queryMatch = q.isEmpty || entry.message.lowercased().contains(q)
            return afterClear && levelMatch && queryMatch
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            headerBar
                .padding(.horizontal, 24)
                .padding(.top, 20)
                .padding(.bottom, 14)

            if filteredLogs.isEmpty {
                VStack(spacing: 10) {
                    Spacer()
                    Image("lucide-file-text")
                        .font(.system(size: 32))
                        .foregroundStyle(.secondary)
                    Text("暂无日志")
                        .font(.headline)
                    Text("连接或操作后的内核诊断日志会显示在这里")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    LazyVStack(spacing: 0) {
                        ForEach(Array(filteredLogs.enumerated()), id: \.offset) { idx, entry in
                            logRow(entry)
                            if idx < filteredLogs.count - 1 {
                                Divider().opacity(0.4)
                            }
                        }
                    }
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
                    )
                    .padding(.horizontal, 24)
                    .padding(.bottom, 24)
                }
            }
        }
        .task {
            while !Task.isCancelled {
                if !isPaused {
                    store.reloadLogs()
                }
                try? await Task.sleep(for: .seconds(2))
            }
        }
    }

    private var levelSummary: String {
        var selected: [String] = []
        if showInfo { selected.append("Info") }
        if showWarn { selected.append("Warn") }
        if showError { selected.append("Error") }
        switch selected.count {
        case 3: return "全部级别"
        case 0: return "未选级别"
        default: return selected.joined(separator: ", ")
        }
    }

    private var headerBar: some View {
        HStack(spacing: 10) {
            Text("日志")
                .font(.title.bold())

            HStack(spacing: 6) {
                Image("lucide-search")
                    .foregroundStyle(.secondary)
                    .font(.caption)
                TextField("过滤日志", text: $searchText)
                    .textFieldStyle(.plain)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
            )
            .frame(maxWidth: 200)

            Menu {
                Toggle("Info", isOn: $showInfo)
                Toggle("Warn", isOn: $showWarn)
                Toggle("Error", isOn: $showError)
            } label: {
                Text(levelSummary)
            }
            .menuIndicator(.visible)

            Spacer()

            Button(isPaused ? "继续" : "暂停") {
                isPaused.toggle()
                if !isPaused { store.reloadLogs() }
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
                clearedAt = store.logs.first?.time ?? ISO8601DateFormatter().string(from: Date())
            }
            .disabled(filteredLogs.isEmpty)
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
        case "warn": .orange
        default: .accentColor
        }
    }
}
