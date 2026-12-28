import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore
    @State private var portInput: String = ""

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                Text("设置")
                    .font(.title.bold())

                VStack(alignment: .leading, spacing: 10) {
                    Text("流量接管")
                        .font(.headline)

                    settingCard(
                        icon: "globe",
                        title: "系统代理",
                        subtitle: "127.0.0.1:\(store.mixedPort)"
                    ) {
                        Toggle("系统代理", isOn: Binding(
                            get: { store.systemProxyEnabled },
                            set: { store.setSystemProxy($0) }
                        ))
                            .labelsHidden()
                            .toggleStyle(.switch)
                    }

                    settingCard(
                        icon: "shield.lefthalf.filled",
                        title: "TUN 模式",
                        subtitle: "通过 Network Extension 接管全局流量"
                    ) {
                        Toggle("TUN 模式", isOn: $store.tunEnabled)
                            .labelsHidden()
                            .toggleStyle(.switch)
                    }
                }

                VStack(alignment: .leading, spacing: 10) {
                    Text("常规")
                        .font(.headline)

                    #if os(macOS)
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
                    #endif

                    settingCard(
                        icon: "arrow.clockwise",
                        title: "订阅自动更新",
                        subtitle: store.autoUpdateHours > 0 ? "每 \(store.autoUpdateHours) 小时后台更新远程订阅" : "仅手动更新订阅"
                    ) {
                        Picker("订阅自动更新", selection: Binding(
                            get: { store.autoUpdateHours },
                            set: { store.setAutoUpdateHours($0) }
                        )) {
                            Text("关闭").tag(0)
                            Text("6 小时").tag(6)
                            Text("12 小时").tag(12)
                            Text("24 小时").tag(24)
                        }
                        .labelsHidden()
                        .frame(width: 110)
                    }
                }

                VStack(alignment: .leading, spacing: 10) {
                    Text("网络")
                        .font(.headline)

                    settingCard(
                        icon: "network",
                        title: "混合监听地址",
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
            }
            .padding(24)
        }
        .onAppear { portInput = "\(store.mixedPort)" }
        .onChange(of: store.mixedPort) { _, newValue in portInput = "\(newValue)" }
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
