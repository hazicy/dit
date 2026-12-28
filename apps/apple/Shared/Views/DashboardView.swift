import SwiftUI

struct DashboardView: View {
    @Bindable var store: CoreStore

    var body: some View {
        Form {
            Section {
                heroSection
            }

            Section {
                Picker("分流策略", selection: Binding(
                    get: { store.routingMode },
                    set: { store.setRoutingMode($0) }
                )) {
                    ForEach(RoutingMode.allCases) { mode in
                        Text(mode.title).tag(mode)
                    }
                }
                .pickerStyle(.segmented)
                .disabled(store.busy)
            } header: {
                Text("分流模式")
            } footer: {
                Text(store.routingMode.hint)
            }

            Section("流量接管") {
                Toggle(isOn: Binding(
                    get: { store.systemProxyEnabled },
                    set: { store.setSystemProxy($0) }
                )) {
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("系统代理")
                            Button {
                                Clipboard.copy(store.mixedProxyAddress)
                                store.showToast("已复制 \(store.mixedProxyAddress)")
                            } label: {
                                Text("127.0.0.1:\(String(store.mixedPort))")
                                    .font(.caption.monospaced())
                                    .foregroundStyle(.secondary)
                            }
                            .buttonStyle(.plain)
                            .help("点击复制代理地址")
                        }
                    } icon: {
                        Image(systemName: "network")
                            .foregroundStyle(.secondary)
                    }
                }

                Toggle(isOn: $store.tunEnabled) {
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("TUN 模式")
                            Text("通过 Network Extension 接管全局流量")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    } icon: {
                        Image(systemName: "shield.lefthalf.filled")
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("概览")
    }

    private var heroSection: some View {
        VStack(spacing: 14) {
            HStack(spacing: 16) {
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 8) {
                        StatusDot(isConnected: store.isConnected)
                        Text(store.statusText)
                            .font(.title2.weight(.semibold))
                    }
                    Text(store.connectionHint)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                Spacer()

                Button {
                    if !store.isConnected && store.nodes.isEmpty {
                        store.selectedTab = .subscriptions
                    } else {
                        Task { await store.toggleConnection() }
                    }
                } label: {
                    HStack(spacing: 6) {
                        if store.isTransitioning {
                            ProgressView().controlSize(.small)
                        }
                        Text(
                            store.isTransitioning ? "连接中…" :
                            store.isConnected ? "断开连接" :
                            (store.nodes.isEmpty ? "导入订阅" : "立即连接")
                        )
                    }
                    .padding(.horizontal, 6)
                }
                .controlSize(.large)
                .ditProminentButton(tint: store.isConnected ? .red : .accentColor)
                .disabled(store.busy)
            }

            if store.isConnected {
                Divider()
                HStack(spacing: 24) {
                    trafficMetric(
                        label: "↓ 下载",
                        speed: store.traffic.downloadSpeed,
                        samples: store.traffic.downloadHistory,
                        color: .accentColor
                    )
                    trafficMetric(
                        label: "↑ 上传",
                        speed: store.traffic.uploadSpeed,
                        samples: store.traffic.uploadHistory,
                        color: .green
                    )
                }
            }
        }
        .padding(.vertical, 4)
    }

    private func trafficMetric(label: String, speed: String, samples: [Double], color: Color) -> some View {
        HStack(alignment: .bottom, spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Text(label)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text(speed)
                    .font(.title3.weight(.semibold))
                    .monospacedDigit()
                    .lineLimit(1)
            }
            .frame(minWidth: 92, alignment: .leading)

            TrafficSparkline(samples: samples, color: color)
        }
        .frame(maxWidth: .infinity)
    }
}
