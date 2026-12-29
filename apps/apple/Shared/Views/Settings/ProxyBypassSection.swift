#if os(macOS)
import SwiftUI

struct ProxyBypassSection: View {
    let store: CoreStore
    @State private var settings = ProxyBypass.saved
    @State private var editing = false
    @State private var saving = false

    var body: some View {
        Section("系统代理") {
            SettingsToggle(icon: "lucide-network", title: "绕过局域网地址", isOn: Binding(get: { settings.bypassLAN }, set: changeLAN))
            .help(ProxyBypass.local.joined(separator: "、"))
            SettingsLink(title: "代理绕过列表", icon: "lucide-route", value: "\(settings.entries.count) 项") {
                editing = true
            }
            .sheet(isPresented: $editing) {
                SettingsListEditor(
                    title: "代理绕过列表",
                    hint: "支持域名、IP 和网段，可用逗号或换行批量粘贴。启用系统代理时会合并 macOS 已有的例外，不影响 TUN 规则。",
                    original: settings.entries,
                    defaults: ProxyBypass.defaults,
                    caseInsensitive: true,
                    validate: { entries in
                        entries.first { !ProxyBypass.valid($0) }.map { "无效地址：\($0)" }
                    }
                ) { entries in
                    try await save(ProxyBypass(bypassLAN: settings.bypassLAN, entries: entries))
                }
            }
        }
        .disabled(saving)
    }

    private func changeLAN(_ enabled: Bool) {
        saving = true
        Task {
            defer { saving = false }
            do { try await save(ProxyBypass(bypassLAN: enabled, entries: settings.entries)) }
            catch { store.errorMessage = error.localizedDescription }
        }
    }

    private func save(_ next: ProxyBypass) async throws {
        let active = store.isConnected && store.systemProxyEnabled
        try await SystemProxyService.save(next, active: active)
        settings = next
        store.showToast(active ? "代理绕过设置已更新" : "已保存，开启系统代理时生效")
    }
}
#endif
