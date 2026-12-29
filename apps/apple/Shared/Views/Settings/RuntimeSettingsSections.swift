import SwiftUI

struct RuntimeSettingsSections: View {
    let store: CoreStore
    @State private var runtime: RtRuntime?
    @State private var busy = false
    @State private var editor: SettingsEditor.Kind?
    @State private var confirmRemoval = false

    var body: some View {
        Group {
            Section("网络与性能") {
                if runtime == nil {
                    Text("启动内核后可调整网络、DNS 和高级设置").font(.caption).foregroundStyle(.secondary)
                }
                SettingsToggle(icon: "lucide-zap", title: "TCP 并发", isOn: binding(runtime?.tcp) { RtOverrides(tcp: $0) })
                SettingsToggle(icon: "lucide-activity", title: "统一延迟", isOn: binding(runtime?.unified) { RtOverrides(unified: $0) })
                editRow(.speed, "lucide-link", runtime.flatMap { URL(string: $0.testURL)?.host } ?? "—")
            }
            .disabled(runtime == nil || busy)
            .task(id: store.isConnected) {
                let value = try? await store.apiInspect()
                guard !Task.isCancelled else { return }
                runtime = value
                if value == nil { editor = nil }
            }
            .sheet(item: $editor) { kind in
                if let runtime {
                    SettingsEditor(kind: kind, store: store, runtime: runtime) { next in
                        self.runtime = next
                        store.showToast("设置已保存")
                    }
                }
            }

            Section("DNS") {
                SettingsToggle(icon: "lucide-globe", title: "内置 DNS", isOn: binding(runtime?.dns) { RtOverrides(dns: $0) })
                if let r = runtime, r.dns {
                    SettingsRow(title: "解析模式") {
                        Picker("解析模式", selection: binding(r.fake) { RtOverrides(fake: $0) }) {
                            Text("Fake-IP").tag(true)
                            Text("Redir-Host").tag(false)
                        }
                        .labelsHidden().fixedSize()
                    }
                    editRow(.servers, nil, "\(r.servers) 个")
                        .disabled(r.servers > 0 && r.upstreams == nil)
                        .help(r.upstreams == nil && r.servers > 0 ? "请更新后台服务以编辑现有地址" : "编辑上游服务器")
                    SettingsToggle(title: "IPv6 解析", isOn: binding(r.ipv6) { RtOverrides(ipv6: $0) })
                }
            }
            .disabled(runtime == nil || busy)

            Section("流量嗅探") {
                SettingsToggle(icon: "lucide-route", title: "域名嗅探", subtitle: "从连接中识别目标域名", isOn: binding(runtime?.sniffer) { RtOverrides(sniffer: $0) })
                if let r = runtime, r.sniffer {
                    SettingsToggle(title: "覆盖目标地址", subtitle: "使用识别出的域名替换原始目标地址", isOn: binding(r.overrideDest) { RtOverrides(overrideDest: $0) })
                }
            }
            .disabled(runtime == nil || busy)

            #if os(macOS)
            Section("系统服务") {
                SettingsRow(icon: "lucide-shield", title: "TUN 后台服务") {
                    if store.busy {
                        ProgressView().controlSize(.small)
                    } else if store.daemonInstalled {
                        HStack {
                            Circle().fill(store.daemonRunning ? Color.green : .orange).frame(width: 6, height: 6)
                            Text(store.daemonRunning ? "运行中" : "已安装")
                            Menu {
                                Button("卸载…", role: .destructive) { confirmRemoval = true }
                            } label: {
                                Image(systemName: "ellipsis.circle")
                            }
                            .menuStyle(.borderlessButton)
                            .menuIndicator(.hidden)
                            .fixedSize()
                            .accessibilityLabel("管理 TUN 后台服务")
                        }
                    } else {
                        Button("安装") { store.installTUNDaemon() }
                    }
                }
                .confirmationDialog("卸载 TUN 后台服务？", isPresented: $confirmRemoval, titleVisibility: .visible) {
                    Button("卸载", role: .destructive) { store.uninstallTUNDaemon() }
                } message: {
                    Text("再次使用 TUN 时需要重新安装。")
                }
            }
            #endif

            Section("高级") {
                SettingsRow(icon: "lucide-file-text", title: "日志等级") {
                    Picker("日志等级", selection: Binding(get: { runtime?.log.lowercased() ?? "" }, set: { apply(RtOverrides(log: $0)) })) {
                        if runtime == nil { Text("—").tag("") }
                        ForEach(["debug", "info", "warning", "error", "silent"], id: \.self) {
                            Text($0.capitalized).tag($0)
                        }
                    }
                    .labelsHidden().fixedSize()
                }
                editRow(.lookup, "lucide-search", "")
                SettingsDisclosure(title: "缓存与内存", icon: "lucide-activity") {
                    SettingsActionRow(title: "内核内存", value: TrafficMonitor.formatBytes(Double(store.kernelMemory)), button: "释放") {
                        run("已触发内存回收") {
                            store.kernelMemory = Int64(try await store.apiFreeMemory())
                        }
                    }
                    SettingsActionRow(title: "DNS 缓存", button: "清空") {
                        run("已清空 DNS 缓存") { _ = try await store.apiClearDNS() }
                    }
                    SettingsActionRow(title: "Fake-IP 映射", button: "清空") {
                        run("已清空 Fake-IP 映射") { _ = try await store.apiClearFakeIP() }
                    }
                }
                SettingsDisclosure(title: "地理数据库", icon: "lucide-library") {
                    SettingsActionRow(title: "GeoIP / MMDB", button: "更新") {
                        run("GeoIP 已更新") { _ = try await store.apiUpdateGeoIP() }
                    }
                    SettingsActionRow(title: "GeoSite", button: "更新") {
                        run("GeoSite 已更新") { _ = try await store.apiUpdateGeoSite() }
                    }
                }
                if busy { ProgressView().controlSize(.small) }
            }
            .disabled(runtime == nil || busy)
        }
    }

    private func editRow(_ kind: SettingsEditor.Kind, _ icon: String?, _ summary: String) -> some View {
        SettingsLink(title: kind.rawValue, icon: icon, value: summary) { editor = kind }
    }

    private func binding(_ value: Bool?, _ patch: @escaping (Bool) -> RtOverrides) -> Binding<Bool> {
        Binding(get: { value ?? false }, set: { apply(patch($0)) })
    }

    private func apply(_ patch: RtOverrides) {
        run("设置已保存") { runtime = try await store.apiApply(patch) }
    }

    private func run(_ message: String, _ work: @escaping () async throws -> Void) {
        guard !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                try await work()
                store.showToast(message)
            } catch {
                store.errorMessage = error.localizedDescription
            }
        }
    }
}
