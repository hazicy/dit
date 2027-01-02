import SwiftUI
#if os(macOS)
import AppKit
#endif

struct LogsView: View {
    @Bindable var store: CoreStore
    @State private var showDebug = true
    @State private var showInfo = true
    @State private var showWarn = true
    @State private var showError = true
    @State private var isPaused = false
    @State private var searchText = ""
    @State private var clearedAt: String?

    private var trimmedQuery: String {
        searchText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var filteredLogs: [LogEntry] {
        let q = trimmedQuery.lowercased()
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
                    Label(trimmedQuery.isEmpty ? "暂无日志" : "没有匹配日志", image: trimmedQuery.isEmpty ? "lucide-file-text" : "lucide-search")
                } description: {
                    Text(trimmedQuery.isEmpty ? "连接或操作后的内核诊断日志会显示在这里" : "尝试修改搜索关键词或级别筛选")
                }
            } else {
                #if os(macOS)
                MacLogTextView(entries: filteredLogs, isPaused: isPaused)
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
                    )
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .padding(20)
                #else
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
                #endif
            }
        }
        .navigationTitle("日志")
        .searchable(text: $searchText, prompt: "搜索日志")
        .toolbar {
            ToolbarItemGroup {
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

                #if !os(macOS)
                Button("复制") {
                    let text = filteredLogs
                        .map { "[\($0.shortTime)] [\($0.level.uppercased())] \($0.message)" }
                        .joined(separator: "\n")
                    Clipboard.copy(text)
                    store.showToast("已复制 \(filteredLogs.count) 条日志")
                }
                .disabled(filteredLogs.isEmpty)
                #endif

                Button("清空") {
                    clearedAt = store.logs.last?.time ?? ISO8601DateFormatter().string(from: Date())
                }
                .disabled(filteredLogs.isEmpty)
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

#if os(macOS)
private struct MacLogTextView: NSViewRepresentable {
    let entries: [LogEntry]
    let isPaused: Bool

    final class Coordinator {
        var lastEntries: [LogEntry] = []
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> NSScrollView {
        let scroll = NSScrollView()
        scroll.hasVerticalScroller = true
        scroll.hasHorizontalScroller = false
        scroll.drawsBackground = false
        scroll.autohidesScrollers = true

        let textView = NSTextView()
        textView.isEditable = false
        textView.isSelectable = true
        textView.drawsBackground = false
        textView.isRichText = true
        textView.usesFindBar = true
        textView.isIncrementalSearchingEnabled = true
        textView.textContainerInset = NSSize(width: 12, height: 10)
        textView.autoresizingMask = [.width]
        textView.isVerticallyResizable = true
        textView.isHorizontallyResizable = false
        textView.textContainer?.widthTracksTextView = true
        textView.textContainer?.containerSize = NSSize(width: 0, height: CGFloat.greatestFiniteMagnitude)

        scroll.documentView = textView
        return scroll
    }

    func updateNSView(_ scroll: NSScrollView, context: Context) {
        guard let textView = scroll.documentView as? NSTextView,
              let storage = textView.textStorage else { return }
        let prev = context.coordinator.lastEntries
        guard entries != prev else { return }

        let wasEmpty = prev.isEmpty
        let wasAtBottom: Bool = {
            guard !wasEmpty else { return true }
            let visible = scroll.contentView.documentVisibleRect
            let docHeight = textView.bounds.height
            return docHeight - visible.maxY < 40
        }()
        let hasSelection = textView.selectedRange().length > 0

        if !prev.isEmpty && entries.count > prev.count && entries.starts(with: prev) {
            let added = entries[prev.count...]
            storage.beginEditing()
            for entry in added {
                storage.append(Self.format(entry, needsLeadingNewline: storage.length > 0))
            }
            storage.endEditing()
        } else {
            let full = NSMutableAttributedString()
            for (idx, entry) in entries.enumerated() {
                full.append(Self.format(entry, needsLeadingNewline: idx > 0))
            }
            let savedSelection = textView.selectedRange()
            storage.beginEditing()
            storage.setAttributedString(full)
            storage.endEditing()
            if savedSelection.length > 0 && NSMaxRange(savedSelection) <= storage.length {
                textView.setSelectedRange(savedSelection)
            }
        }
        context.coordinator.lastEntries = entries

        if !isPaused && !hasSelection && (wasEmpty || wasAtBottom) {
            textView.scrollToEndOfDocument(nil)
        }
    }

    private static let monoFont = NSFont.monospacedSystemFont(ofSize: 12, weight: .regular)
    private static let levelFont = NSFont.monospacedSystemFont(ofSize: 11, weight: .semibold)
    private static let paragraphStyle: NSParagraphStyle = {
        let p = NSMutableParagraphStyle()
        p.lineSpacing = 4
        return p
    }()

    private static func format(_ entry: LogEntry, needsLeadingNewline: Bool) -> NSAttributedString {
        let result = NSMutableAttributedString()
        if needsLeadingNewline {
            result.append(NSAttributedString(string: "\n", attributes: [.font: monoFont, .paragraphStyle: paragraphStyle]))
        }
        result.append(NSAttributedString(
            string: "\(entry.shortTime)  ",
            attributes: [.font: monoFont, .foregroundColor: NSColor.secondaryLabelColor, .paragraphStyle: paragraphStyle]
        ))
        let lvl = entry.level.uppercased().padding(toLength: 5, withPad: " ", startingAt: 0)
        result.append(NSAttributedString(
            string: "\(lvl)  ",
            attributes: [.font: levelFont, .foregroundColor: nsLevelColor(entry.level), .paragraphStyle: paragraphStyle]
        ))
        result.append(NSAttributedString(
            string: entry.message,
            attributes: [.font: monoFont, .foregroundColor: NSColor.labelColor, .paragraphStyle: paragraphStyle]
        ))
        return result
    }

    private static func nsLevelColor(_ level: String) -> NSColor {
        switch level.lowercased() {
        case "error": .systemRed
        case "warn", "warning": .systemOrange
        case "debug": .secondaryLabelColor
        default: .controlAccentColor
        }
    }
}
#endif
