using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Pages;

internal sealed class ConnectionRowItem
{
    public string Id { get; }
    public string Host { get; }
    public string Network { get; }
    public Visibility NetworkVisibility => string.IsNullOrEmpty(Network) ? Visibility.Collapsed : Visibility.Visible;
    public string ChainSummary { get; }
    public Visibility ChainVisibility => string.IsNullOrEmpty(ChainSummary) ? Visibility.Collapsed : Visibility.Visible;
    public string RuleDisplay { get; }
    public Visibility RuleVisibility => string.IsNullOrEmpty(RuleDisplay) ? Visibility.Collapsed : Visibility.Visible;
    public string DownloadText { get; }
    public string UploadText { get; }

    public ConnectionRowItem(ConnectionInfo info)
    {
        Id = info.Id;
        Host = info.Host;
        Network = info.Network.ToUpperInvariant();
        ChainSummary = info.ChainSummary;
        RuleDisplay = string.IsNullOrEmpty(info.Rule) ? "" : $"· {info.Rule}";
        DownloadText = $"↓ {TrafficMonitor.FormatBytes(info.Download)}";
        UploadText = $"↑ {TrafficMonitor.FormatBytes(info.Upload)}";
    }
}

internal sealed class UsageRowItem
{
    public string Kind { get; }
    public string Name { get; }
    public string UploadText { get; }
    public string DownloadText { get; }
    public double SharePercent { get; }

    public UsageRowItem(RtUsage u, long maxBytes)
    {
        Kind = u.Dimension switch { "total" => "合计", "node" => "节点", "group" => "策略组", _ => "进程" };
        Name = string.IsNullOrEmpty(u.Name) ? "全部流量" : u.Name;
        UploadText = $"↑ {TrafficMonitor.FormatBytes(u.Upload)}";
        DownloadText = $"↓ {TrafficMonitor.FormatBytes(u.Download)}";
        SharePercent = maxBytes > 0 ? Math.Min(100, 100.0 * (u.Upload + u.Download) / maxBytes) : 0;
    }
}

public sealed partial class ConnectionsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private readonly DispatcherTimer pollTimer = new() { Interval = TimeSpan.FromSeconds(1) };
    private readonly long visibilityToken;
    private bool paused;
    private bool showingTraffic;
    private bool liveTraffic = true;
    private int trafficVersion;
    private string selectedDimension = "";
    private RtUsage[] lastEntries = Array.Empty<RtUsage>();

    public ConnectionsPage()
    {
        InitializeComponent();
        PeriodInput.Text = DateTime.Today.ToString("yyyy-MM-dd");

        ConnSelector.SelectionChanged += (_, _) => SwitchTab(ConnSelector.SelectedItem == TabTraffic);
        DimSelector.SelectionChanged += (_, _) =>
        {
            selectedDimension = DimSelector.SelectedItem == DimProcess ? "process"
                : DimSelector.SelectedItem == DimNode ? "node"
                : DimSelector.SelectedItem == DimGroup ? "group"
                : "";
            RenderTrafficRows();
        };
        TrafficLiveBtn.Click += (_, _) => SetTrafficMode(true, null);
        TrafficTodayBtn.Click += (_, _) => SetTrafficMode(false, DateTime.Today.ToString("yyyy-MM-dd"));
        TrafficMonthBtn.Click += (_, _) => SetTrafficMode(false, DateTime.Today.ToString("yyyy-MM"));
        QueryPeriodBtn.Click += (_, _) => SetTrafficMode(false, PeriodInput.Text.Trim());

        SearchBox.TextChanged += _ => Render();
        PauseButton.Click += async (_, _) =>
        {
            paused = PauseButton.IsChecked == true;
            PauseButton.Label = paused ? "继续" : "暂停";
            if (!paused && Visibility == Visibility.Visible && !showingTraffic)
                await state.ReloadConnections();
        };
        pollTimer.Tick += async (_, _) =>
        {
            if (Visibility == Visibility.Visible && !paused && !showingTraffic)
                await state.ReloadConnections();
        };

        state.ConnectionsChanged += Render;
        state.StateChanged += Render;
        visibilityToken = RegisterPropertyChangedCallback(VisibilityProperty, (_, _) => OnVisibilityChanged());
        Loaded += (_, _) => OnVisibilityChanged();
        Unloaded += (_, _) =>
        {
            trafficVersion++;
            pollTimer.Stop();
            UnregisterPropertyChangedCallback(VisibilityProperty, visibilityToken);
            state.ConnectionsChanged -= Render;
            state.StateChanged -= Render;
        };
        Render();
    }

    private void SwitchTab(bool traffic)
    {
        if (showingTraffic == traffic) return;
        showingTraffic = traffic;
        ActiveView.Visibility = traffic ? Visibility.Collapsed : Visibility.Visible;
        ActiveActions.Visibility = traffic ? Visibility.Collapsed : Visibility.Visible;
        SearchBox.Visibility = traffic ? Visibility.Collapsed : Visibility.Visible;
        CountBadge.Visibility = !traffic && state.Connections.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        TrafficView.Visibility = traffic ? Visibility.Visible : Visibility.Collapsed;
        TrafficActions.Visibility = traffic ? Visibility.Visible : Visibility.Collapsed;
        if (traffic)
        {
            _ = LoadTraffic();
        }
        else
        {
            trafficVersion++;
            Render();
        }
    }

    private void RenderTrafficRows()
    {
        var filtered = string.IsNullOrEmpty(selectedDimension)
            ? lastEntries
            : lastEntries.Where(u => u.Dimension == selectedDimension).ToArray();
        var sorted = filtered.OrderByDescending(u => u.Upload + u.Download).ToArray();
        var maxBytes = sorted.Length > 0 ? sorted.Max(u => u.Upload + u.Download) : 0;
        var rows = sorted.Select(u => new UsageRowItem(u, maxBytes)).ToArray();
        TrafficRepeater.ItemsSource = rows;
        EmptyTrafficText.Visibility = rows.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    private void SetTrafficMode(bool live, string? period)
    {
        liveTraffic = live;
        TrafficLiveBtn.IsChecked = live;
        TrafficTodayBtn.IsChecked = !live && period == DateTime.Today.ToString("yyyy-MM-dd");
        TrafficMonthBtn.IsChecked = !live && period == DateTime.Today.ToString("yyyy-MM");
        if (!string.IsNullOrEmpty(period)) PeriodInput.Text = period;
        _ = LoadTraffic();
    }

    private async Task LoadTraffic()
    {
        int token = ++trafficVersion;
        if (liveTraffic)
        {
            TrafficSummaryText.Text = "等待实时流量采样…";
            try
            {
                while (token == trafficVersion && Visibility == Visibility.Visible && showingTraffic && liveTraffic)
                {
                    var live = await RuntimeApi.Live();
                    if (token != trafficVersion) return;
                    TrafficSummaryText.Text = $"实时速率  ↑ {TrafficMonitor.FormatBytes(live.Rates.UploadRate)}/s    ↓ {TrafficMonitor.FormatBytes(live.Rates.DownloadRate)}/s";
                    lastEntries = live.Entries;
                    RenderTrafficRows();
                }
            }
            catch (Exception ex)
            {
                if (token == trafficVersion)
                {
                    TrafficSummaryText.Text = ex.Message;
                    TrafficRepeater.ItemsSource = Array.Empty<UsageRowItem>();
                    EmptyTrafficText.Visibility = Visibility.Visible;
                }
            }
            return;
        }

        var query = PeriodInput.Text.Trim();
        TrafficSummaryText.Text = $"历史统计（{query}）· 分类按活跃连接采样，策略组统计可重叠";
        try
        {
            var history = await RuntimeApi.History(query);
            if (token != trafficVersion) return;
            lastEntries = history;
            RenderTrafficRows();
        }
        catch (Exception ex)
        {
            if (token == trafficVersion)
            {
                TrafficSummaryText.Text = ex.Message;
                TrafficRepeater.ItemsSource = Array.Empty<UsageRowItem>();
                EmptyTrafficText.Visibility = Visibility.Visible;
            }
        }
    }

    private async void OnVisibilityChanged()
    {
        if (Visibility == Visibility.Visible)
        {
            if (showingTraffic)
            {
                _ = LoadTraffic();
            }
            else
            {
                await state.ReloadConnections();
                if (!pollTimer.IsEnabled) pollTimer.Start();
            }
        }
        else
        {
            trafficVersion++;
            pollTimer.Stop();
            ConnectionsRepeater.ItemsSource = null;
        }
    }

    private void Render()
    {
        if (showingTraffic) return;
        var query = SearchBox.Text.Trim();
        var all = state.Connections;
        var filtered = string.IsNullOrEmpty(query)
            ? all
            : all.Where(c =>
                c.Host.Contains(query, StringComparison.OrdinalIgnoreCase) ||
                c.Rule.Contains(query, StringComparison.OrdinalIgnoreCase) ||
                c.ChainSummary.Contains(query, StringComparison.OrdinalIgnoreCase)).ToArray();

        CloseAllButton.Visibility = all.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        CountBadge.Visibility = filtered.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        CountText.Text = filtered.Length.ToString();

        ConnectionsRepeater.ItemsSource = filtered.Select(c => new ConnectionRowItem(c)).ToArray();

        if (filtered.Length == 0)
        {
            EmptyStateText.Text = string.IsNullOrEmpty(query) ? "暂无活跃连接" : "没有匹配连接";
            EmptyStateSubText.Text = string.IsNullOrEmpty(query)
                ? (state.Running ? "发起网络请求后将在此实时显示" : "连接代理后即可观测实时连接")
                : "尝试修改搜索关键词";
            EmptyState.Visibility = Visibility.Visible;
        }
        else
        {
            EmptyState.Visibility = Visibility.Collapsed;
        }
    }

    private async void CloseOne_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { Tag: string id })
            await state.CloseConnection(id);
    }

    private async void CloseAll_Click(object sender, RoutedEventArgs e) => await state.CloseAllConnections();
}
