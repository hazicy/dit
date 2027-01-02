import SwiftUI

struct MainView: View {
    @Bindable var store: CoreStore

    var body: some View {
        ZStack(alignment: .bottom) {
            #if os(macOS)
            NavigationSplitView {
                List(selection: Binding<NavTab?>(
                    get: { store.selectedTab },
                    set: { if let tab = $0 { store.selectedTab = tab } }
                )) {
                    Section("运行") {
                        ForEach(NavTab.runtimeTabs) { tab in
                            Label(tab.rawValue, image: tab.icon)
                                .tag(tab)
                        }
                    }
                    Section("配置") {
                        ForEach(NavTab.configTabs) { tab in
                            Label(tab.rawValue, image: tab.icon)
                                .tag(tab)
                        }
                    }
                }
                .listStyle(.sidebar)
                .navigationSplitViewColumnWidth(min: 160, ideal: 176, max: 210)
            } detail: {
                detailView
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            #else
            TabView(selection: $store.selectedTab) {
                ForEach(NavTab.mobileTabs) { tab in
                    NavigationStack {
                        pageView(for: tab)
                    }
                    .tabItem { Label(tab.rawValue, image: tab.icon) }
                    .tag(tab)
                }
            }
            #endif

            if let toast = store.toastMessage {
                ToastBanner(message: toast)
                    .padding(.bottom, 22)
                    .allowsHitTesting(false)
            }
        }
        .animation(.easeInOut(duration: 0.18), value: store.toastMessage)
        .alert("错误", isPresented: Binding(
            get: { store.errorMessage != nil },
            set: { if !$0 { store.errorMessage = nil } }
        )) {
            Button("确定", role: .cancel) {}
        } message: {
            Text(store.errorMessage ?? "")
        }
    }

    @ViewBuilder
    private var detailView: some View {
        pageView(for: store.selectedTab)
    }

    @ViewBuilder
    private func pageView(for tab: NavTab) -> some View {
        switch tab {
        case .dashboard: DashboardView(store: store)
        case .proxies: ProxiesView(store: store)
        case .connections: ConnectionsView(store: store)
        case .traffic: TrafficAnalyticsView(store: store)
        case .rules: RulesView(store: store)
        case .logs: LogsView(store: store)
        case .subscriptions: SubscriptionsView(store: store)
        case .settings: SettingsView(store: store)
        }
    }
}
