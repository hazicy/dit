import SwiftUI
#if os(macOS)
import AppKit
#endif

@main
struct DitApp: App {
    @State private var store = CoreStore()
    #if os(macOS)
    @State private var menuBar = MenuBarController()
    @Environment(\.openWindow) private var openWindow
    #endif

    var body: some Scene {
        WindowGroup(id: "main") {
            MainView(store: store)
                .task { await store.bootstrap() }
                #if os(macOS)
                .onAppear {
                    menuBar.setup(store: store) {
                        NSApplication.shared.activate(ignoringOtherApps: true)
                        openWindow(id: "main")
                    }
                }
                #endif
        }
        #if os(macOS)
        .defaultSize(width: 900, height: 620)
        #endif
    }
}

#if os(macOS)
@MainActor
private final class MenuBarController: NSObject, NSPopoverDelegate {
    private var statusItem: NSStatusItem?
    private let popover = NSPopover()
    private weak var store: CoreStore?
    private var openMainWindow: (() -> Void)?
    private var globalMonitor: Any?
    private var closeObserver: Any?
    private var visibilityObservers: [NSObjectProtocol] = []
    private var terminationObserver: Any?

    func setup(store: CoreStore, openMainWindow: @escaping () -> Void) {
        self.store = store
        self.openMainWindow = openMainWindow
        guard statusItem == nil else { return }

        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        if let button = item.button {
            button.image = NSImage(named: "lucide-shield")
            button.image?.isTemplate = true
            button.action = #selector(handleClick)
            button.target = self
            button.sendAction(on: [.leftMouseUp, .rightMouseUp])
        }
        statusItem = item

        popover.behavior = .transient
        popover.delegate = self

        observeConnectionState(store: store)
        observeWindowVisibility(store: store)

        terminationObserver = NotificationCenter.default.addObserver(
            forName: NSApplication.willTerminateNotification, object: nil, queue: .main
        ) { _ in
            MainActor.assumeIsolated { store.cleanupOnTerminate() }
        }

        closeObserver = NotificationCenter.default.addObserver(
            forName: NSWindow.willCloseNotification,
            object: nil,
            queue: .main
        ) { notification in
            guard let closing = notification.object as? NSWindow, closing.canBecomeMain else { return }
            Task { @MainActor in
                let hasMainWindow = NSApp.windows.contains { $0.canBecomeMain && $0.isVisible }
                if !hasMainWindow {
                    if UserDefaults.standard.object(forKey: "closeToTray") as? Bool ?? true {
                        NSApp.setActivationPolicy(.accessory)
                    } else {
                        NSApp.terminate(nil)
                    }
                }
            }
        }
    }

    private func observeWindowVisibility(store: CoreStore) {
        let update: @MainActor @Sendable () -> Void = { [weak store] in
            let visible = NSApp.windows.contains {
                $0.canBecomeMain && $0.isVisible && !$0.isMiniaturized && $0.occlusionState.contains(.visible)
            }
            store?.setMainWindowVisible(visible)
        }
        for name in [
            NSWindow.didChangeOcclusionStateNotification,
            NSWindow.didMiniaturizeNotification,
            NSWindow.didDeminiaturizeNotification,
            NSWindow.willCloseNotification
        ] {
            visibilityObservers.append(
                NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { notification in
                    guard let win = notification.object as? NSWindow, win.canBecomeMain else { return }
                    Task { @MainActor in update() }
                }
            )
        }
    }

    private func observeConnectionState(store: CoreStore) {
        let connected = withObservationTracking {
            store.isConnected
        } onChange: { [weak self, weak store] in
            Task { @MainActor in
                guard let self, let store else { return }
                self.observeConnectionState(store: store)
            }
        }
        let img = NSImage(named: connected ? "lucide-shield-check" : "lucide-shield")
        img?.isTemplate = true
        statusItem?.button?.image = img
    }

    @objc private func handleClick() {
        guard let event = NSApp.currentEvent, let button = statusItem?.button else { return }
        if event.type == .rightMouseUp {
            closePopover()
            let menu = NSMenu()
            let openItem = NSMenuItem(title: "打开主窗口", action: #selector(openMain), keyEquivalent: "")
            openItem.target = self
            menu.addItem(openItem)
            menu.addItem(.separator())
            let quitItem = NSMenuItem(title: "退出 dit", action: #selector(quitApp), keyEquivalent: "q")
            quitItem.target = self
            menu.addItem(quitItem)
            statusItem?.menu = menu
            button.performClick(nil)
            statusItem?.menu = nil
        } else {
            if popover.isShown {
                closePopover()
            } else {
                if popover.contentViewController == nil, let store {
                    popover.contentViewController = NSHostingController(rootView: MenuBarPanel(store: store))
                }
                popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
                popover.contentViewController?.view.window?.makeKey()
                startGlobalMonitor()
            }
        }
    }

    private func closePopover() {
        popover.performClose(nil)
        stopGlobalMonitor()
    }

    private func startGlobalMonitor() {
        stopGlobalMonitor()
        globalMonitor = NSEvent.addGlobalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown]) { [weak self] _ in
            Task { @MainActor in
                self?.closePopover()
            }
        }
    }

    private func stopGlobalMonitor() {
        if let monitor = globalMonitor {
            NSEvent.removeMonitor(monitor)
            globalMonitor = nil
        }
    }

    nonisolated func popoverDidClose(_ notification: Notification) {
        Task { @MainActor in
            stopGlobalMonitor()
            popover.contentViewController = nil
        }
    }

    @objc private func openMain() {
        NSApp.setActivationPolicy(.regular)
        openMainWindow?()
    }

    @objc private func quitApp() {
        NSApplication.shared.terminate(nil)
    }
}

private struct MenuBarPanel: View {
    @Bindable var store: CoreStore
    @State private var showMoreGroups = false

    private var selectableGroups: [ProxyGroup] {
        store.groups.filter(\.isSelectable)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            // 1. 顶部总开关（对齐 macOS Wi-Fi / 蓝牙单行标题，零高度抖动）
            HStack {
                Text("dit")
                    .font(.headline)
                Spacer()
                Toggle("", isOn: Binding(
                    get: { store.isConnected || store.localConnecting },
                    set: { _ in Task { await store.toggleConnection() } }
                ))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.small)
                .disabled(store.busy || (!store.isConnected && store.nodes.isEmpty))
            }
            .padding(.horizontal, 4)

            Divider()

            // 2. 系统代理 + TUN 模式 + 分流模式
            HStack {
                Text("系统代理")
                    .font(.body)
                Spacer()
                Toggle("", isOn: Binding(
                    get: { store.systemProxyEnabled },
                    set: { store.setSystemProxy($0) }
                ))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.small)
            }
            .padding(.horizontal, 4)

            HStack {
                Text("TUN 模式")
                    .font(.body)
                Spacer()
                Toggle("", isOn: Binding(
                    get: { store.tunEnabled },
                    set: { store.setTUNEnabled($0) }
                ))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.small)
                .disabled(store.busy)
            }
            .padding(.horizontal, 4)

            HStack(spacing: 2) {
                ForEach(RoutingMode.allCases) { mode in
                    let active = store.routingMode == mode
                    Button {
                        store.setRoutingMode(mode)
                    } label: {
                        Text(mode.title)
                            .font(.subheadline.weight(active ? .semibold : .regular))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 5)
                            .background(
                                active ? AnyShapeStyle(.background) : AnyShapeStyle(.clear),
                                in: RoundedRectangle(cornerRadius: 6, style: .continuous)
                            )
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(active ? .primary : .secondary)
                }
            }
            .padding(2)
            .background(.quaternary.opacity(0.6), in: RoundedRectangle(cornerRadius: 8, style: .continuous))

            // 3. 策略组快捷切换
            if !selectableGroups.isEmpty {
                Divider()
                VStack(alignment: .leading, spacing: 2) {
                    let primary = Array(selectableGroups.prefix(5))
                    let overflow = Array(selectableGroups.dropFirst(5))
                    ForEach(primary) { group in
                        groupRow(group)
                    }
                    if !overflow.isEmpty {
                        Button {
                            withAnimation(.easeInOut(duration: 0.16)) {
                                showMoreGroups.toggle()
                            }
                        } label: {
                            MenuBarHoverRow {
                                HStack {
                                    Text("其他分组")
                                        .font(.subheadline.weight(.medium))
                                        .foregroundStyle(.secondary)
                                    Spacer()
                                    Image(systemName: "chevron.right")
                                        .font(.caption2.weight(.semibold))
                                        .foregroundStyle(.tertiary)
                                        .rotationEffect(.degrees(showMoreGroups ? 90 : 0))
                                }
                                .contentShape(Rectangle())
                            }
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 2)

                        if showMoreGroups {
                            ScrollView {
                                VStack(alignment: .leading, spacing: 2) {
                                    ForEach(overflow) { group in
                                        groupRow(group)
                                    }
                                }
                            }
                            .frame(height: min(CGFloat(overflow.count) * 30, 200))
                        }
                    }
                }
            }
        }
        .padding(12)
        .frame(width: 300)
    }

    private func conciseNodeLabel(_ group: ProxyGroup) -> String {
        if let leaf = group.resolvedNow, !leaf.isEmpty {
            return leaf
        }
        return group.now.isEmpty ? "选择" : group.now
    }

    private func groupRow(_ group: ProxyGroup) -> some View {
        MenuBarHoverRow {
            HStack(spacing: 8) {
                Text(group.name)
                    .font(.body)
                    .lineLimit(1)
                Spacer(minLength: 6)
                Menu {
                    groupMenuItems(group)
                } label: {
                    HStack(spacing: 4) {
                        Text(conciseNodeLabel(group))
                            .font(.caption)
                            .lineLimit(1)
                            .truncationMode(.tail)
                            .foregroundStyle(.secondary)
                        Image(systemName: "chevron.up.chevron.down")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(.tertiary)
                    }
                    .frame(maxWidth: 165, alignment: .trailing)
                }
                .buttonStyle(.plain)
                .menuIndicator(.hidden)
            }
        }
    }

    @ViewBuilder
    private func groupMenuItems(_ group: ProxyGroup) -> some View {
        if group.isFixed {
            Button("恢复自动") {
                store.unfixGroupProxy(group.name)
            }
            Divider()
        }
        ForEach(group.proxies, id: \.self) { name in
            let delay = store.delay(forProxy: name, in: group)
            let label = if let delay, delay > 0 {
                "\(name)  (\(delay) ms)"
            } else {
                name
            }
            Toggle(label, isOn: Binding(
                get: { group.now == name },
                set: { if $0 { store.selectGroupProxy(group.name, name: name) } }
            ))
        }
        Divider()
        Button("测试该组延迟") {
            Task { await store.testGroupDelays(group) }
        }
        .disabled(store.testingGroups.contains(group.name))
    }
}

private struct MenuBarHoverRow<Content: View>: View {
    @ViewBuilder let content: Content
    @State private var hovered = false

    var body: some View {
        content
            .padding(.horizontal, 6)
            .padding(.vertical, 4)
            .background(
                hovered ? AnyShapeStyle(.quaternary.opacity(0.7)) : AnyShapeStyle(.clear),
                in: RoundedRectangle(cornerRadius: 6, style: .continuous)
            )
            .onHover { hovered = $0 }
    }
}
#endif
