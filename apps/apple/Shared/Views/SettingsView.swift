import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""
    @State private var showingLogs = false

    var body: some View {
        Form {
            #if os(macOS)
            Section("常规") {
                Toggle("开机自启", isOn: Binding(
                    get: { store.launchAtLogin },
                    set: { store.setLaunchAtLogin($0) }
                ))
            }
            #endif

            Section("网络") {
                LabeledContent("混合监听端口") {
                    HStack(spacing: 8) {
                        TextField("2080", text: $portInput)
                            .textFieldStyle(.roundedBorder)
                            .frame(width: 76)
                            .multilineTextAlignment(.trailing)
                        Button("保存") {
                            if let port = Int(portInput.trimmingCharacters(in: .whitespaces)) {
                                store.setMixedPort(port)
                            } else {
                                store.errorMessage = "请输入有效端口号（1024–65535）"
                            }
                        }
                        .disabled(Int(portInput.trimmingCharacters(in: .whitespaces)) == store.mixedPort)
                    }
                }

                LabeledContent("代理地址") {
                    HStack(spacing: 8) {
                        Text(store.mixedProxyAddress)
                            .font(.callout.monospaced())
                            .foregroundStyle(.secondary)
                        Button("复制") {
                            Clipboard.copy(store.mixedProxyAddress)
                            store.showToast("已复制 \(store.mixedProxyAddress)")
                        }
                    }
                }
            }

            Section("诊断") {
                LabeledContent("运行日志") {
                    Button("查看") { showingLogs = true }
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
