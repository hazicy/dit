using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using Windows.ApplicationModel.DataTransfer;
using System.Threading.Tasks;

namespace Dit.Pages;

internal sealed class SubRowItem
{
    public string Id { get; }
    public string MetaText { get; }

    public bool Remote { get; }
    public string Usage { get; } = "";
    public double Percent { get; }
    public Visibility UsageVisibility => Usage.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
    public Visibility BarVisibility { get; } = Visibility.Collapsed;

    public SubRowItem(string id, int count, string? updated, SubscriptionDetail? detail)
    {
        Id = id;
        Remote = detail != null;
        if (detail is { Total: > 0, Upload: long up, Download: long down })
        {
            var total = detail.Total.Value;
            var used = (double)up + down;
            Percent = Math.Min(100, 100 * used / total);
            Usage = $"剩余 {TrafficMonitor.FormatBytes(Math.Max(0, total - used))} / {TrafficMonitor.FormatBytes(total)}";
            BarVisibility = Visibility.Visible;
        }
        if (detail?.Expire is long expiry)
            Usage += (Usage.Length == 0 ? "" : "  ·  ") + $"{DateTimeOffset.FromUnixTimeSeconds(expiry).LocalDateTime:yyyy-MM-dd} 到期";
        MetaText = string.IsNullOrEmpty(updated) ? $"{count} 个节点" : $"{count} 个节点 · {updated}";
    }
}

internal sealed class ProviderRowItem
{
    public string Name { get; }
    public string Kind { get; }
    public string MetaText { get; }
    public string Usage { get; } = "";
    public string LastError { get; }
    public Visibility UsageVisibility => Usage.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
    public Visibility ErrorVisibility => !string.IsNullOrEmpty(LastError) ? Visibility.Visible : Visibility.Collapsed;
    public Visibility UpdateVisibility { get; }
    public Visibility CheckVisibility { get; }

    public ProviderRowItem(RtProvider p)
    {
        Name = p.Name;
        Kind = p.Kind;
        LastError = p.LastError ?? "";
        var updated = DateTimeOffset.TryParse(p.UpdatedAt, out var dt) && dt.Year > 1 ? $" · 更新于 {dt.LocalDateTime:g}" : "";
        MetaText = $"{p.Kind} · {p.Vehicle} · {p.Count} 项{updated}";
        if (p.SubscriptionInfo is { } q)
        {
            var used = TrafficMonitor.FormatBytes(q.Upload + q.Download);
            var total = q.Total > 0 ? TrafficMonitor.FormatBytes(q.Total) : "不限";
            Usage = $"已用 {used} / {total}";
            if (q.Expire > 0) Usage += $" · 到期 {DateTimeOffset.FromUnixTimeSeconds(q.Expire).LocalDateTime:yyyy-MM-dd}";
        }
        UpdateVisibility = p.Vehicle != "Inline" ? Visibility.Visible : Visibility.Collapsed;
        CheckVisibility = p.Kind == "Proxy" ? Visibility.Visible : Visibility.Collapsed;
    }
}

public sealed partial class SubscriptionsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool showingProviders;
    private bool syncingProfiles;

    public SubscriptionsPage()
    {
        InitializeComponent();
        SubSelector.SelectionChanged += (_, _) => SwitchTab(SubSelector.SelectedItem == TabProviders);
        RefreshProvidersButton.Click += async (_, _) => await RefreshProviders();
        UpdateAllProvidersButton.Click += async (_, _) =>
        {
            UpdateAllProvidersButton.IsEnabled = false;
            try
            {
                await DitCore.UpdateProviders();
                state.Toast("已更新全部外部提供者");
                await RefreshProviders();
            }
            catch (Exception ex) { state.Toast(ex.Message); }
            finally { UpdateAllProvidersButton.IsEnabled = true; }
        };
        ImportButton.Click += async (_, _) => await ShowAddDialog();
        AddSubButton.Click += async (_, _) => await ShowAddDialog();
        RefreshAllButton.Click += async (_, _) =>
        {
            await state.RefreshAllSubscriptions();
            if (state.Running || DitCore.KernelMemory() > 0)
            {
                try { await DitCore.UpdateProviders(); } catch { }
            }
        };

        state.StateChanged += Sync;
        state.Subscriptions.Changed += RefreshRows;
        Unloaded += (_, _) =>
        {
            state.StateChanged -= Sync;
            state.Subscriptions.Changed -= RefreshRows;
        };
        RefreshRows();
        Sync();
    }

    private void SwitchTab(bool providers)
    {
        if (showingProviders == providers) return;
        showingProviders = providers;
        SubscriptionList.Visibility = providers ? Visibility.Collapsed : Visibility.Visible;
        SubActions.Visibility = providers ? Visibility.Collapsed : Visibility.Visible;
        ProvidersList.Visibility = providers ? Visibility.Visible : Visibility.Collapsed;
        ProviderActions.Visibility = providers ? Visibility.Visible : Visibility.Collapsed;
        if (providers) _ = RefreshProviders();
    }

    private async Task RefreshProviders()
    {
        try
        {
            var items = (await RuntimeApi.Providers()).Select(p => new ProviderRowItem(p)).ToArray();
            ProvidersRepeater.ItemsSource = items;
            EmptyProvidersTitle.Text = "暂无外部提供者";
            EmptyProvidersText.Visibility = items.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
        }
        catch (Exception ex)
        {
            ProvidersRepeater.ItemsSource = Array.Empty<ProviderRowItem>();
            EmptyProvidersTitle.Text = ex.Message;
            EmptyProvidersText.Visibility = Visibility.Visible;
        }
    }

    private async void ProviderUpdate_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: ProviderRowItem item } btn) return;
        btn.IsEnabled = false;
        try
        {
            await RuntimeApi.UpdateProvider(new RtProviderRef(item.Kind, item.Name));
            state.Toast($"已更新 {item.Name}");
            await RefreshProviders();
        }
        catch (Exception ex) { state.Toast(ex.Message); }
        finally { btn.IsEnabled = true; }
    }

    private async void ProviderCheck_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string name } btn) return;
        btn.IsEnabled = false;
        try
        {
            await RuntimeApi.CheckProvider(name);
            state.Toast($"已完成 {name} 健康检查");
            await RefreshProviders();
        }
        catch (Exception ex) { state.Toast(ex.Message); }
        finally { btn.IsEnabled = true; }
    }

    private void RefreshRows()
    {
        var list = state.Nodes
            .GroupBy(n => n.Subscription)
            .Select(g => new SubRowItem(g.Key, g.Count(), state.Subscriptions.UpdatedAt(g.Key), state.Subscriptions.Details.TryGetValue(g.Key, out var detail) ? detail : null))
            .ToArray();
        syncingProfiles = true;
        try
        {
            var profiles = new[] { new RtProfile("", "自动（兼容）", "") }
                .Concat(state.Subscriptions.ProfileState.Profiles).ToArray();
            ProfilePicker.ItemsSource = profiles.Select(profile => new ComboBoxItem
            {
                Content = profile.Name,
                Tag = profile.ID,
            }).ToArray();
            ProfilePicker.SelectedIndex = Math.Max(0, Array.FindIndex(profiles, p => p.ID == state.Subscriptions.ActiveProfile));
        }
        finally { syncingProfiles = false; }
        SubsRepeater.ItemsSource = list;
        EmptySubsText.Visibility = list.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    private async void ProfilePicker_SelectionChanged(object sender, SelectionChangedEventArgs e)
    {
        if (syncingProfiles || ProfilePicker.SelectedItem is not ComboBoxItem { Tag: string id }) return;
        await state.SelectProfile(id);
        RefreshRows();
    }

    private void Sync()
    {
        var enabled = !state.Busy && !state.SwitchingMode;
        SubscriptionList.IsEnabled = AddSubButton.IsEnabled = ProfilePicker.IsEnabled = enabled;
        RefreshAllButton.IsEnabled = enabled && state.Subscriptions.Details.Count > 0;
        UpdateProgress.IsIndeterminate = state.UpdatingSubscriptions;
        UpdateProgress.Visibility = state.UpdatingSubscriptions ? Visibility.Visible : Visibility.Collapsed;
        SyncAutoUpdate();
        if (showingProviders) _ = RefreshProviders();
    }

    private void SyncAutoUpdate()
    {
        var hours = DitCore.GetAutoUpdateHours();
        AutoUpdateLabel.Text = hours > 0 ? $"全部更新 · 每{hours}h" : "全部更新";
        foreach (var obj in AutoUpdateFlyout.Items)
        {
            if (obj is RadioMenuFlyoutItem item)
                item.IsChecked = item.Tag?.ToString() == hours.ToString();
        }
    }

    private async void AutoUpdate_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not RadioMenuFlyoutItem item || !int.TryParse(item.Tag?.ToString(), out var hours)) return;
        try
        {
            await DitCore.SetAutoUpdateHours(hours);
            SyncAutoUpdate();
            state.Toast(hours > 0 ? $"已开启每 {hours} 小时自动更新订阅" : "已关闭订阅自动更新");
        }
        catch
        {
            SyncAutoUpdate();
            state.Toast("设置订阅自动更新失败");
        }
    }

    private async Task ShowAddDialog(string? editId = null)
    {
        var nameBox = new TextBox { Header = "名称", PlaceholderText = "小写字母、数字、连字符或下划线", MaxLength = 64 };
        var sourceBox = new TextBox { Header = "订阅地址或配置文本", PlaceholderText = "http(s)://... 或粘贴 Clash YAML / 节点链接", AcceptsReturn = true, Height = 100, TextWrapping = TextWrapping.Wrap };
        if (editId != null)
        {
            nameBox.Text = editId;
            nameBox.IsReadOnly = true;
            if (state.Subscriptions.Details.TryGetValue(editId, out var current)) sourceBox.Text = current.Source;
            else sourceBox.PlaceholderText = "粘贴新配置以替换本地节点";
        }
        var panel = new StackPanel { Spacing = 12, Width = 400 };
        panel.Children.Add(nameBox);
        panel.Children.Add(sourceBox);

        var dialog = new ContentDialog
        {
            XamlRoot = XamlRoot,
            Title = editId == null ? "添加订阅" : "编辑订阅",
            Content = panel,
            PrimaryButtonText = editId == null ? "添加" : "保存",
            CloseButtonText = "取消",
            DefaultButton = ContentDialogButton.Primary
        };
        dialog.IsPrimaryButtonEnabled = false;
        void Validate(object sender, TextChangedEventArgs args) =>
            dialog.IsPrimaryButtonEnabled = !string.IsNullOrWhiteSpace(nameBox.Text)
                && !string.IsNullOrWhiteSpace(sourceBox.Text);
        nameBox.TextChanged += Validate;
        sourceBox.TextChanged += Validate;
        if (await dialog.ShowAsync() != ContentDialogResult.Primary) return;
        var id = nameBox.Text.Trim();
        var src = sourceBox.Text.Trim();
        if (string.IsNullOrEmpty(id) || string.IsNullOrEmpty(src)) return;
        var isUrl = src.StartsWith("http://", StringComparison.OrdinalIgnoreCase) ||
                    src.StartsWith("https://", StringComparison.OrdinalIgnoreCase);
        await state.RunSubscriptionOp(isUrl ? FeedAction.Subscribe : FeedAction.Import, id, src);
    }

    private async void Edit_Click(object sender, RoutedEventArgs e)
    {
        if (sender is MenuFlyoutItem { Tag: string id }) await ShowAddDialog(id);
    }

    private void Copy_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not MenuFlyoutItem { Tag: string id } || !state.Subscriptions.Details.TryGetValue(id, out var detail)) return;
        try
        {
            var data = new DataPackage();
            data.SetText(detail.Source);
            Clipboard.SetContent(data);
            state.Toast("已复制订阅地址");
        }
        catch { state.Toast("无法访问剪贴板"); }
    }

    private async void SubRefresh_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string id }) return;
        await state.RunSubscriptionOp(FeedAction.Refresh, id, "");
    }

    private async void SubRemove_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not MenuFlyoutItem { Tag: string id }) return;
        var dialog = new ContentDialog
        {
            XamlRoot = XamlRoot,
            Title = $"删除 {id}？",
            PrimaryButtonText = "删除",
            CloseButtonText = "取消"
        };
        if (await dialog.ShowAsync() == ContentDialogResult.Primary)
            await state.RunSubscriptionOp(FeedAction.Remove, id, "");
    }
}
