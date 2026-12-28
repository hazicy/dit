import SwiftUI

struct SettingsView: View {
    @Bindable var store: CoreStore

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
                        subtitle: "127.0.0.1:\(CoreStore.listenPort)"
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
                    Text("网络")
                        .font(.headline)

                    settingCard(
                        icon: "network",
                        title: "混合监听地址",
                        subtitle: CoreStore.mixedProxyAddress
                    ) {
                        Button("复制") {
                            Clipboard.copy(CoreStore.mixedProxyAddress)
                            store.showToast("已复制 \(CoreStore.mixedProxyAddress)")
                        }
                    }
                }
            }
            .padding(24)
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
