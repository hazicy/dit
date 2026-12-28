import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""
    @State private var showingLogs = false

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
                        Image(systemName: "power")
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
                        Image(systemName: "arrow.left.arrow.right")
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
                        Image(systemName: "link")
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
                        Image(systemName: "doc.text.magnifyingglass")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        Text("运行日志")
                    }
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("设置")
        .onAppear { portInput = "\(store.mixedPort)" }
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
    }
}
