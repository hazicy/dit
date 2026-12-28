import SwiftUI

struct DashboardView: View {
    @Bindable var store: CoreStore

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("概览")
                    .font(.title.bold())

                heroCard
                routingModeCard
                quickTogglesRow

                Text("配置概况")
                    .font(.headline)
                    .padding(.top, 4)

                overviewCardsRow
            }
            .padding(24)
        }
    }

    private var heroCard: some View {
        DitCard(cornerRadius: 16, padding: EdgeInsets(top: 18, leading: 20, bottom: 18, trailing: 20)) {
            VStack(spacing: 16) {
                HStack(spacing: 16) {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 8) {
                            StatusDot(isConnected: store.isConnected, size: 11)
                            Text(store.statusText)
                                .font(.title2.weight(.semibold))
                        }
                        Text(store.connectionHint)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button {
                        Task { await store.toggleConnection() }
                    } label: {
                        Text(store.isConnected ? "断开" : "连接")
                            .fontWeight(.semibold)
                            .frame(minWidth: 100, minHeight: 34)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(store.isConnected ? .red : .accentColor)
                    .disabled(store.busy || (!store.isConnected && store.nodes.isEmpty))
                }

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
            .frame(minWidth: 96, alignment: .leading)

            TrafficSparkline(samples: samples, color: color)
        }
        .frame(maxWidth: .infinity)
    }

    private var routingModeCard: some View {
        DitCard {
            HStack(spacing: 12) {
                Image(systemName: "arrow.triangle.branch")
                    .font(.body)
                    .foregroundStyle(Color.accentColor)
                    .frame(width: 22)

                VStack(alignment: .leading, spacing: 2) {
                    Text("分流模式")
                        .font(.body.weight(.semibold))
                    Text(store.routingMode.hint)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                Spacer()

                Picker("分流模式", selection: Binding(
                    get: { store.routingMode },
                    set: { store.setRoutingMode($0) }
                )) {
                    ForEach(RoutingMode.allCases) { mode in
                        Text(mode.title).tag(mode)
                    }
                }
                .labelsHidden()
                .pickerStyle(.segmented)
                .frame(maxWidth: 200)
                .disabled(store.busy)
            }
        }
    }

    private var quickTogglesRow: some View {
        HStack(spacing: 12) {
            DitCard {
                HStack(spacing: 10) {
                    Image(systemName: "globe")
                        .foregroundStyle(Color.accentColor)
                    Text("系统代理")
                        .font(.body.weight(.semibold))
                    Spacer()
                    Toggle("系统代理", isOn: Binding(
                        get: { store.systemProxyEnabled },
                        set: { store.setSystemProxy($0) }
                    ))
                        .labelsHidden()
                        .toggleStyle(.switch)
                }
            }

            DitCard {
                HStack(spacing: 10) {
                    Image(systemName: "shield.lefthalf.filled")
                        .foregroundStyle(Color.accentColor)
                    Text("TUN 模式")
                        .font(.body.weight(.semibold))
                    Spacer()
                    Toggle("TUN 模式", isOn: $store.tunEnabled)
                        .labelsHidden()
                        .toggleStyle(.switch)
                }
            }
        }
    }

    private var overviewCardsRow: some View {
        HStack(spacing: 12) {
            statCard(title: "节点", value: "\(store.nodes.count)", icon: "chevron.right") {
                store.selectedTab = .proxies
            }
            statCard(title: "策略分组", value: "\(store.groups.count)", icon: "chevron.right") {
                store.selectedTab = .proxies
            }
            statCard(title: "监听端口", value: "\(CoreStore.listenPort)", icon: "doc.on.doc") {
                Clipboard.copy(CoreStore.mixedProxyAddress)
                store.showToast("已复制 \(CoreStore.mixedProxyAddress)")
            }
        }
    }

    private func statCard(title: String, value: String, icon: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            DitCard {
                VStack(alignment: .leading, spacing: 6) {
                    HStack {
                        Text(title)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Spacer()
                        Image(systemName: icon)
                            .font(.caption2)
                            .foregroundStyle(.tertiary)
                    }
                    Text(value)
                        .font(.title2.weight(.semibold))
                        .monospacedDigit()
                        .foregroundStyle(.primary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .buttonStyle(.plain)
    }
}
