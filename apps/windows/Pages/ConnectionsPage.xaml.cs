using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;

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

public sealed partial class ConnectionsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private readonly DispatcherTimer pollTimer = new() { Interval = TimeSpan.FromSeconds(1) };
    private readonly long visibilityToken;
    private bool paused;

    public ConnectionsPage()
    {
        InitializeComponent();
        SearchBox.TextChanged += _ => Render();
        PauseButton.Click += async (_, _) =>
        {
            paused = PauseButton.IsChecked == true;
            PauseButton.Content = paused ? "继续" : "暂停";
            if (!paused && Visibility == Visibility.Visible)
                await state.ReloadConnections();
        };
        pollTimer.Tick += async (_, _) =>
        {
            if (Visibility == Visibility.Visible && !paused)
                await state.ReloadConnections();
        };

        state.ConnectionsChanged += Render;
        state.StateChanged += Render;
        visibilityToken = RegisterPropertyChangedCallback(VisibilityProperty, (_, _) => OnVisibilityChanged());
        Loaded += (_, _) => OnVisibilityChanged();
        Unloaded += (_, _) =>
        {
            pollTimer.Stop();
            UnregisterPropertyChangedCallback(VisibilityProperty, visibilityToken);
            state.ConnectionsChanged -= Render;
            state.StateChanged -= Render;
        };
        Render();
    }

    private async void OnVisibilityChanged()
    {
        if (Visibility == Visibility.Visible)
        {
            await state.ReloadConnections();
            if (!pollTimer.IsEnabled) pollTimer.Start();
        }
        else
        {
            pollTimer.Stop();
            ConnectionsRepeater.ItemsSource = null;
        }
    }

    private void Render()
    {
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
