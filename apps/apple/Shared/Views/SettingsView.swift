import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""

    @State private var managing = false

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
                            Text(store.daemonRunning ? "运行中" : (store.daemonInstalled ? "已安装" : "未安装（开启 TUN 时自动安装）"))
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

                Toggle(isOn: Binding(
                    get: { store.allowLAN },
                    set: { store.setAllowLAN($0) }
                )) {
                    HStack(spacing: 10) {
                        Image("lucide-network")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("允许局域网连接")
                            Text("允许同一局域网内的其他设备连接本地代理端口")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }

            #if os(iOS)
            Section("诊断与内核") {
                NavigationLink {
                    RulesView(store: store)
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-route")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("分流规则")
                    }
                }

                NavigationLink {
                    LogsView(store: store)
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-file-text")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("运行日志")
                    }
                }

                LabeledContent {
                    Button("清空 DNS") { store.flushDNS() }
                        .disabled(!store.isConnected && store.kernelMemory == 0)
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
            #else
            Section("内核") {
                LabeledContent {
                    Button("清空 DNS") { store.flushDNS() }
                        .disabled(!store.isConnected && store.kernelMemory == 0)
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
}
