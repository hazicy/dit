import SwiftUI

struct SettingsView: View {
    @AppStorage("closeToTray") private var closeToTray = true
    @Bindable var store: CoreStore
    @State private var portInput: String = ""

    @State private var copiedAddress: String?
    @State private var lanAddresses: [String] = []

    private var parsedPort: Int? {
        guard let port = Int(portInput), (1024...65535).contains(port) else { return nil }
        return port
    }

    private func savePort() {
        guard let port = parsedPort, port != store.mixedPort else { return }
        store.setMixedPort(port)
    }

    var body: some View {
        Form {
            #if os(macOS)
            Section("常规") {
                SettingsToggle(icon: "lucide-power", title: "登录时启动", isOn: Binding(get: { store.launchAtLogin }, set: store.setLaunchAtLogin))
                SettingsToggle(icon: "lucide-power", title: "关闭最后一个窗口后在菜单栏继续运行", isOn: $closeToTray)
            }
            #endif

            Section("本地代理") {
                addressRow("代理地址", store.mixedProxyAddress)
                SettingsRow(icon: "lucide-arrow-left-right", title: "混合端口",
                                    subtitle: parsedPort == nil ? "请输入 1024–65535 之间的端口" : "同时支持 HTTP 和 SOCKS5") {
                    HStack {
                        TextField("混合端口", text: $portInput)
                            .labelsHidden()
                            .textFieldStyle(.roundedBorder)
                            .monospacedDigit()
                            .frame(width: 80)
                            .multilineTextAlignment(.trailing)
                            .onSubmit(savePort)
                            #if os(macOS)
                            .onExitCommand { portInput = String(store.mixedPort) }
                            #endif
                        if parsedPort != store.mixedPort {
                            Button("保存", action: savePort).disabled(parsedPort == nil)
                        }
                    }
                }

                SettingsToggle(icon: "lucide-network", title: "允许局域网连接",
                                    subtitle: "允许同一网络中的设备使用此代理", isOn: Binding(get: { store.allowLAN }, set: store.setAllowLAN))
                if store.allowLAN {
                    ForEach(lanAddresses, id: \.self) { ip in
                        addressRow("局域网地址", "http://\(ip):\(store.mixedPort)")
                    }
                }
            }
            #if os(macOS)
            ProxyBypassSection(store: store)
            #endif
            #if os(iOS)
            Section("诊断") {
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

            }
            #endif
            RuntimeSettingsSections(store: store)
        }
        .formStyle(.grouped)
        .navigationTitle("设置")
        .onAppear {
            portInput = String(store.mixedPort)
            lanAddresses = store.allowLAN ? LocalNetwork.addresses() : []
            store.reloadKernelMemory()
        }
        .onChange(of: store.allowLAN) { _, enabled in
            lanAddresses = enabled ? LocalNetwork.addresses() : []
        }
        .onChange(of: store.mixedPort) { _, port in portInput = String(port) }
        .task(id: copiedAddress) {
            guard copiedAddress != nil else { return }
            try? await Task.sleep(for: .seconds(1.4))
            if !Task.isCancelled { copiedAddress = nil }
        }
    }

    private func addressRow(_ title: String, _ address: String) -> some View {
        SettingsRow(icon: "lucide-link", title: title) {
            HStack {
                Text(address).font(.callout.monospaced()).foregroundStyle(.secondary).textSelection(.enabled)
                Button {
                    Clipboard.copy(address)
                    copiedAddress = address
                } label: {
                    Image(systemName: copiedAddress == address ? "checkmark" : "doc.on.doc")
                        .frame(width: 20, height: 20)
                }
                .buttonStyle(.borderless)
                .help("复制地址")
                .accessibilityLabel("复制" + title)
            }
        }
    }
}
