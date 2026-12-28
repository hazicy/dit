import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""
    @State private var showingLogs = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                Text("设置")
                    .font(.title.bold())

                #if os(macOS)
                VStack(alignment: .leading, spacing: 10) {
                    Text("常规")
                        .font(.headline)

                    settingCard(
                        icon: "power",
                        title: "开机自启",
                        subtitle: "登录 macOS 时自动启动 dit"
                    ) {
                        Toggle("开机自启", isOn: Binding(
                            get: { store.launchAtLogin },
                            set: { store.setLaunchAtLogin($0) }
                        ))
                        .labelsHidden()
                        .toggleStyle(.switch)
                    }
                }
                #endif

                VStack(alignment: .leading, spacing: 10) {
                    Text("网络")
                        .font(.headline)

                    settingCard(
                        icon: "network",
                        title: "混合监听端口",
                        subtitle: store.mixedProxyAddress
                    ) {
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
                            Button("复制") {
                                Clipboard.copy(store.mixedProxyAddress)
                                store.showToast("已复制 \(store.mixedProxyAddress)")
                            }
                        }
                    }
                }

                VStack(alignment: .leading, spacing: 10) {
                    Text("诊断")
                        .font(.headline)

                    settingCard(
                        icon: "doc.text",
                        title: "运行日志",
                        subtitle: "查看内核连接与订阅更新诊断日志"
                    ) {
                        Button("查看") { showingLogs = true }
                    }
                }
            }
            .padding(24)
        }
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

    private func settingCard<Trailing: View>(
        icon: String,
        title: String,
        subtitle: String,
        @ViewBuilder trailing: () -> Trailing
    ) -> some View {
        DitCard {
            HStack(spacing: 12) {
                Image(systemName: icon)
                    .foregroundStyle(Color.accentColor)
                    .frame(width: 22)

                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.body.weight(.semibold))
                    Text(subtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                Spacer()

                trailing()
            }
        }
    }
}
