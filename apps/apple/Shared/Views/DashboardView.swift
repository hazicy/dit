import SwiftUI

struct DashboardView: View {
    @Bindable var store: CoreStore

    var body: some View {
        Form {
            Section {
                heroHeader
                #if os(macOS)
                DashboardTrafficRow(traffic: store.traffic, isConnected: store.isConnected)
                #else
                NavigationLink {
                    TrafficAnalyticsView(store: store)
                } label: {
                    DashboardTrafficRow(traffic: store.traffic, isConnected: store.isConnected)
                }
                #endif
            }

            Section("代理控制") {
                LabeledContent {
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
                    .disabled(store.busy)
                } label: {
                    HStack(spacing: 10) {
                        Image("lucide-route")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("分流模式")
                            Text(store.routingMode.hint)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }

                Toggle(isOn: Binding(
                    get: { store.systemProxyEnabled },
                    set: { store.setSystemProxy($0) }
                )) {
                    HStack(spacing: 10) {
                        Image("lucide-network")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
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
                    }
                }

                Toggle(isOn: Binding(
                    get: { store.tunEnabled },
                    set: { store.setTUNEnabled($0) }
                )) {
                    HStack(spacing: 10) {
                        Image("lucide-shield")
                            .foregroundStyle(.secondary)
                            .frame(width: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("TUN 模式")
                            #if os(macOS)
                            Text("通过虚拟网卡接管全局流量")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            #else
                            Text("通过 Network Extension 接管全局流量")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            #endif
                        }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("概览")
        .onAppear { store.setTrafficSamplingActive(true) }
        .onDisappear { store.setTrafficSamplingActive(false) }
    }

    private var heroHeader: some View {
        HStack(spacing: 16) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    StatusDot(isConnected: store.isConnected)
                    Text(store.statusText)
                        .font(.title2.weight(.semibold))
                }
                DashboardHintText(
                    traffic: store.traffic,
                    isConnected: store.isConnected,
                    nodeCount: store.nodes.count,
                    modeTitle: store.routingMode.title
                )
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
        .padding(.vertical, 4)
    }
}

private struct DashboardHintText: View {
    let traffic: TrafficMonitor
    let isConnected: Bool
    let nodeCount: Int
    let modeTitle: String

    var body: some View {
        Text(text)
            .font(.callout)
            .foregroundStyle(.secondary)
    }

    private var text: String {
        if isConnected {
            return "已运行 \(traffic.duration) · 累计 \(traffic.totalTraffic)"
        }
        if nodeCount == 0 {
            return "请先在「订阅」页添加订阅"
        }
        return "共 \(nodeCount) 个节点 · \(modeTitle)模式"
    }
}

private struct DashboardTrafficRow: View {
    let traffic: TrafficMonitor
    let isConnected: Bool

    var body: some View {
        HStack(spacing: 24) {
            trafficMetric(
                label: "↓ 下载",
                speed: isConnected ? traffic.downloadSpeed : "0 B/s",
                samples: isConnected ? traffic.downloadHistory : [],
                color: .accentColor
            )
            trafficMetric(
                label: "↑ 上传",
                speed: isConnected ? traffic.uploadSpeed : "0 B/s",
                samples: isConnected ? traffic.uploadHistory : [],
                color: .green
            )
        }
        .opacity(isConnected ? 1 : 0.45)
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
