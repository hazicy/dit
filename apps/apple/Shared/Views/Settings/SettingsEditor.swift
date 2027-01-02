import SwiftUI
import Network

struct SettingsEditor: View {
    enum Kind: String, Identifiable {
        case speed = "测速地址", servers = "上游服务器", lookup = "DNS 查询与反查"
        var id: Self { self }
    }

    let kind: Kind
    let store: CoreStore
    let runtime: RtRuntime
    let saved: (RtRuntime) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var input = ""
    @State private var result = ""
    @State private var failure = ""
    @State private var busy = false

    private var value: String { input.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var validation: String? {
        guard kind == .speed else { return nil }
        guard let url = URL(string: value), ["http", "https"].contains(url.scheme?.lowercased() ?? ""),
              url.host?.isEmpty == false else { return "请输入完整的 HTTP 或 HTTPS 地址" }
        return nil
    }

    private var canSubmit: Bool {
        guard !busy, validation == nil else { return false }
        return kind == .speed ? value != runtime.testURL : !value.isEmpty
    }

    var body: some View {
        if kind == .servers {
            SettingsListEditor(
                title: kind.rawValue,
                hint: "支持粘贴多个上游 DNS 地址，用逗号或换行分隔。",
                original: runtime.upstreams,
                validate: { $0.isEmpty ? "请至少保留一个服务器" : nil }
            ) { entries in
                saved(try await store.applyOverrides(RtOverrides(servers: entries)))
            }
        } else {
            singleField
        }
    }

    private var singleField: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(kind.rawValue).font(.headline)
            TextField(kind == .speed ? "https://example.com" : "输入域名或 Fake-IP 地址", text: $input)
                .textFieldStyle(.roundedBorder)
                .onSubmit(submit)
                .onChange(of: input) { result = ""; failure = "" }
                .disabled(busy)
            if !result.isEmpty {
                ScrollView {
                    Text(result).font(.callout.monospaced()).textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }.frame(height: 130)
            }
            if let message = validation ?? (failure.isEmpty ? nil : failure) {
                Text(message).font(.callout).foregroundStyle(.red).textSelection(.enabled)
            }
            HStack {
                if busy { ProgressView().controlSize(.small) }
                Spacer()
                Button(kind == .lookup ? "关闭" : "取消") { dismiss() }.keyboardShortcut(.cancelAction)
                Button(kind == .lookup ? "查询" : "保存", action: submit)
                    .keyboardShortcut(.defaultAction).disabled(!canSubmit)
            }
            .disabled(busy)
        }
        .padding(24)
        #if os(macOS)
        .frame(width: 480)
        #endif
        .interactiveDismissDisabled(busy)
        .onAppear {
            if kind == .speed { input = runtime.testURL }
        }
    }

    private func submit() {
        guard canSubmit else { return }
        busy = true
        failure = ""
        result = ""
        Task {
            defer { busy = false }
            do {
                if kind == .lookup {
                    if IPv4Address(value) != nil || IPv6Address(value) != nil {
                        result = try await store.apiReverse(value)
                    } else {
                        let answers = try await store.apiResolve(value)
                        result = answers.map { "\($0.kind)  \($0.result) · \($0.millis) ms" }.joined(separator: "\n")
                    }
                    if result.isEmpty { result = "未找到记录" }
                } else {
                    let patch = RtOverrides(testURL: value)
                    saved(try await store.applyOverrides(patch))
                    dismiss()
                }
            } catch {
                failure = error.localizedDescription
            }
        }
    }
}
