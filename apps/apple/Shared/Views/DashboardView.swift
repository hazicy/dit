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
                footerStatusBar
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
                                store.isConnected ? "断开" :
                                (store.nodes.isEmpty ? "导入订阅" : "连接")
                            )
                            .fontWeight(.semibold)
                        }
                        .frame(minWidth: 100, minHeight: 34)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(store.isConnected ? .red : .accentColor)
                    .disabled(store.busy)
                }

                if let group = store.groups.first, !group.now.isEmpty {
                    Button {
                        store.selectedTab = .proxies
                    } label: {
                        HStack(spacing: 8) {
                            Image(systemName: "point.topleft.down.to.point.bottomright.curvepath")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            Text("当前出口")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            Text(group.now)
                                .font(.callout.weight(.medium))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                            Spacer()
                            if let ms = store.delay(forProxy: group.now, in: group) {
                                DelayBadge(delay: ms)
                            }
                            Image(systemName: "chevron.right")
                                .font(.caption2)
                                .foregroundStyle(.tertiary)
                        }
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                    }
                    .buttonStyle(.plain)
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
                    VStack(alignment: .leading, spacing: 2) {
                        Text("系统代理")
                            .font(.body.weight(.semibold))
                        Text("127.0.0.1:\(store.mixedPort)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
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
                    VStack(alignment: .leading, spacing: 2) {
                        Text("TUN 模式")
                            .font(.body.weight(.semibold))
                        Text("全局流量接管")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    Toggle("TUN 模式", isOn: $store.tunEnabled)
                        .labelsHidden()
                        .toggleStyle(.switch)
                }
            }
        }
    }

    private var footerStatusBar: some View {
        HStack(spacing: 12) {
            Text("\(store.nodes.count) 个节点 · \(store.groups.count) 个策略分组")
                .font(.caption)
                .foregroundStyle(.secondary)

            Spacer()

            Button {
                Clipboard.copy(store.mixedProxyAddress)
                store.showToast("已复制 \(store.mixedProxyAddress)")
            } label: {
                Label(store.mixedProxyAddress, systemImage: "doc.on.doc")
                    .font(.caption.monospaced())
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 4)
        .padding(.top, 2)
    }
}
