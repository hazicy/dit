import SwiftUI

struct SettingsListEditor: View {
    private struct Entry: Identifiable {
        let id = UUID()
        var text: String
    }

    let title: String
    let hint: String
    let original: [String]
    var defaults: [String]? = nil
    var caseInsensitive = false
    let validate: ([String]) -> String?
    let save: ([String]) async throws -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var rows: [Entry] = []
    @State private var busy = false
    @State private var failure: String?
    @FocusState private var focus: UUID?

    private var values: [String] {
        var seen = Set<String>()
        return rows.map { $0.text.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { seen.insert(caseInsensitive ? $0.lowercased() : $0).inserted }
    }

    var body: some View {
        let entries = values
        let issue = entries.contains("") ? "请填写地址或移除空行" : validate(entries)
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.headline)
            Text(hint).font(.callout).foregroundStyle(.secondary)
            List {
                ForEach($rows) { $row in
                    HStack {
                        TextField("输入地址", text: $row.text)
                            .textFieldStyle(.roundedBorder)
                            .focused($focus, equals: row.id)
                            .onChange(of: row.text) { _, text in splitPaste(text, id: row.id) }
                        Button {
                            let id = row.id
                            rows.removeAll { $0.id == id }
                        } label: {
                            Image(systemName: "minus.circle")
                        }
                        .buttonStyle(.borderless).accessibilityLabel("移除" + row.text)
                    }
                }
                .onMove { rows.move(fromOffsets: $0, toOffset: $1) }
            }
            .listStyle(.plain)
            .frame(height: 200)
            .onChange(of: rows.map(\.text)) { failure = nil }
            HStack {
                Button {
                    let row = Entry(text: "")
                    rows.append(row)
                    focus = row.id
                } label: {
                    Label("添加地址", systemImage: "plus")
                }
                Spacer()
                if let defaults {
                    Button("恢复默认") { reset(defaults) }
                }
            }
            if let message = issue ?? failure {
                Text(message).font(.callout).foregroundStyle(.red).textSelection(.enabled)
            } else if entries.count < rows.count {
                Text("保存时会合并重复地址").font(.callout).foregroundStyle(.secondary)
            }
            HStack {
                if busy { ProgressView().controlSize(.small) }
                Spacer()
                Button("取消") { dismiss() }.keyboardShortcut(.cancelAction)
                Button("保存") {
                    busy = true
                    Task {
                        defer { busy = false }
                        do {
                            try await save(entries)
                            dismiss()
                        } catch { failure = error.localizedDescription }
                    }
                }
                .keyboardShortcut(.defaultAction)
                .disabled(issue != nil || entries == original)
            }
        }
        .padding(24)
        #if os(macOS)
        .frame(width: 480)
        #endif
        .onAppear { reset(original) }
        .disabled(busy)
        .interactiveDismissDisabled(busy)
    }

    private func reset(_ values: [String]) {
        rows = values.map { Entry(text: $0) }
    }

    private func splitPaste(_ text: String, id: UUID) {
        let parts = text.split { $0 == "," || $0 == "，" || $0.isWhitespace }
        guard parts.count > 1, let index = rows.firstIndex(where: { $0.id == id }) else { return }
        rows[index].text = String(parts[0])
        rows.insert(contentsOf: parts.dropFirst().map { Entry(text: String($0)) }, at: index + 1)
    }
}
