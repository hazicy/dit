import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""
    @State private var showingLogs = false
    @State private var showingRules = false
    @State private var ruleSearch = ""

    private var isPortDirty: Bool {
        Int(portInput.trimmingCharacters(in: .whitespaces)) != store.mixedPort
    }

    var body: some View {
        Form {
            #if os(macOS)
            Section("常规") {
                Toggle(isOn: Binding(
                    get: { store.launchAtLogin },
                    set: { store.setLaunchAtLogin($0) }
                )) {
                    HStack(spacing: 10) {
                        Image("lucide-power")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("开机自启")
                            Text("登录 macOS 时自动启动 dit")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }
            #endif

            Section("网络") {
                LabeledContent {
                    HStack(spacing: 8) {
                        TextField("", text: $portInput, prompt: Text("2080"))
                            .labelsHidden()
                            .textFieldStyle(.roundedBorder)
                            .monospacedDigit()
                            .frame(width: 80)
                            .multilineTextAlignment(.trailing)
                        Button("保存") {
                            if let port = Int(portInput.trimmingCharacters(in: .whitespaces)) {
                                store.setMixedPort(port)
                            } else {
                                store.errorMessage = "请输入有效端口号（1024–65535）"
                            }
                        }
                        .disabled(!isPortDirty)
                    }
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-arrow-left-right")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("混合监听端口")
                            Text("同时提供 HTTP 与 SOCKS5 代理服务")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }

                LabeledContent {
                    HStack(spacing: 8) {
                        Text(store.mixedProxyAddress)
                            .font(.callout.monospaced())
                            .foregroundStyle(.secondary)
                            .textSelection(.enabled)
                        Button("复制") {
                            Clipboard.copy(store.mixedProxyAddress)
                            store.showToast("已复制 \(store.mixedProxyAddress)")
                        }
                    }
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-link")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("代理地址")
                    }
                }
            }

            Section("诊断") {
                LabeledContent {
                    Button("查看") { showingLogs = true }
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-file-search")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("运行日志")
                    }
                }

                LabeledContent {
                    Button("查看") {
                        store.reloadRules()
                        showingRules = true
                    }
                    .disabled(!store.isConnected && store.kernelMemory == 0)
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-route")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("分流规则")
                    }
                }

                LabeledContent {
                    HStack(spacing: 8) {
                        Button("清空 DNS") { store.flushDNS() }
                            .disabled(!store.isConnected && store.kernelMemory == 0)
                        Button("更新 Provider") { store.updateProviders() }
                            .disabled(store.busy || (!store.isConnected && store.kernelMemory == 0))
                    }
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-activity")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("内核维护")
                            Text(store.kernelMemory > 0
                                 ? "内核内存占用：\(TrafficMonitor.formatBytes(Double(store.kernelMemory)))"
                                 : "内核未运行")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("设置")
        .onAppear {
            portInput = "\(store.mixedPort)"
            store.reloadKernelMemory()
        }
        .onChange(of: store.mixedPort) { _, newValue in portInput = "\(newValue)" }
        .sheet(isPresented: $showingLogs) {
            VStack(spacing: 0) {
                LogsView(store: store)
                Divider()
                HStack {
                    Spacer()
                    Button("关闭") { showingLogs = false }
                        .keyboardShortcut(.cancelAction)
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 12)
            }
            .frame(minWidth: 640, minHeight: 440)
        }
        .sheet(isPresented: $showingRules) {
            rulesSheet
        }
    }

    private var filteredRules: [RuleItem] {
        let q = ruleSearch.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let list = q.isEmpty ? store.rules : store.rules.filter {
            $0.type.lowercased().contains(q)
                || $0.payload.lowercased().contains(q)
                || $0.proxy.lowercased().contains(q)
        }
        return Array(list.prefix(300))
    }

    private var rulesSheet: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text("分流规则（共 \(store.rules.count) 条）")
                    .font(.headline)
                Spacer()
                TextField("搜索类型、域名或策略", text: $ruleSearch)
                    .textFieldStyle(.roundedBorder)
                    .frame(maxWidth: 240)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 14)

            Divider()

            List(filteredRules) { rule in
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
                    Text(rule.proxy)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(.tint)
                }
            }

            Divider()
            HStack {
                Spacer()
                Button("关闭") { showingRules = false }
                    .keyboardShortcut(.cancelAction)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 12)
        }
        .frame(minWidth: 600, minHeight: 440)
    }
}
