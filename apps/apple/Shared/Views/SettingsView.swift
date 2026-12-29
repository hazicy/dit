import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""

    private var parsedPort: Int? {
        guard let port = Int(portInput.trimmingCharacters(in: .whitespaces)),
              (1024...65535).contains(port) else { return nil }
        return port
    }

    private var isPortDirty: Bool {
        Int(portInput.trimmingCharacters(in: .whitespaces)) != store.mixedPort
    }

    private func savePort() {
        if let port = parsedPort {
            store.setMixedPort(port)
        } else {
            store.errorMessage = "请输入有效端口号（1024–65535）"
        }
    }

    var body: some View {
        Form {
            #if os(macOS)
            Section("常规") {
                Toggle(isOn: Binding(
                    get: { store.launchAtLogin },
                    set: { store.setLaunchAtLogin($0) }
                )) {
                    SettingRowLabel(
                        icon: "lucide-power",
                        title: "开机自启",
                        subtitle: "登录 macOS 时自动启动 dit"
                    )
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
                            .onSubmit {
                                if isPortDirty { savePort() }
                            }
                        Button("保存") { savePort() }
                            .disabled(!isPortDirty)
                    }
                } label: {
                    SettingRowLabel(
                        icon: "lucide-arrow-left-right",
                        title: "混合监听端口",
                        subtitle: "同时提供 HTTP 与 SOCKS5 代理服务"
                    )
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
                    SettingRowLabel(icon: "lucide-link", title: "代理地址")
                }

                Toggle(isOn: Binding(
                    get: { store.allowLAN },
                    set: { store.setAllowLAN($0) }
                )) {
                    SettingRowLabel(
                        icon: "lucide-network",
                        title: "允许局域网连接",
                        subtitle: "允许同一局域网内的其他设备连接本地代理端口"
                    )
                }
            }

            #if os(iOS)
            Section("诊断与内核") {
                NavigationLink {
                    RulesView(store: store)
                } label: {
                    SettingRowLabel(icon: "lucide-route", title: "分流规则")
                }

                NavigationLink {
                    LogsView(store: store)
                } label: {
                    SettingRowLabel(icon: "lucide-file-text", title: "运行日志")
                }

                kernelMaintenanceRow
            }
            #else
            Section("内核") {
                LabeledContent {
                    if store.daemonInstalled {
                        Button("卸载", role: .destructive) {
                            store.uninstallTUNDaemon()
                        }
                        .disabled(store.busy)
                    } else {
                        Button("安装") {
                            store.installTUNDaemon()
                        }
                        .disabled(store.busy)
                    }
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-shield")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("TUN 后台服务")
                            HStack(spacing: 5) {
                                Circle()
                                    .fill(store.daemonRunning ? .green : (store.daemonInstalled ? .orange : .secondary.opacity(0.45)))
                                    .frame(width: 6, height: 6)
                                Text(store.daemonRunning ? "运行中" : (store.daemonInstalled ? "已安装" : "未安装（开启 TUN 时自动安装）"))
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                }

                kernelMaintenanceRow
            }
            #endif
            RuntimeSettingsSections(store: store)
        }
        .formStyle(.grouped)
        .navigationTitle("设置")
        .onAppear {
            portInput = "\(store.mixedPort)"
            store.reloadKernelMemory()
        }
        .onChange(of: store.mixedPort) { _, newValue in portInput = "\(newValue)" }
    }

    private var kernelMaintenanceRow: some View {
        LabeledContent {
            Button("清空 DNS") { store.flushDNS() }
                .disabled(!store.isConnected && store.kernelMemory == 0)
        } label: {
            SettingRowLabel(
                icon: "lucide-activity",
                title: "内核维护",
                subtitle: store.kernelMemory > 0
                    ? "内核内存占用：\(TrafficMonitor.formatBytes(Double(store.kernelMemory)))"
                    : "内核未运行"
            )
        }
    }
}

private struct SettingRowLabel: View {
    let icon: String
    let title: String
    var subtitle: String? = nil

    var body: some View {
        HStack(spacing: 10) {
            Image(icon)
                .foregroundStyle(.secondary)
                .frame(width: 18)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                if let subtitle {
                    Text(subtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
    }
}
