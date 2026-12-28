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

public sealed partial class SubscriptionsPage : UserControl
{
    private readonly AppState state = AppState.Current;

    public SubscriptionsPage()
    {
        InitializeComponent();
        ProvidersButton.Click += async (_, _) => await RuntimeDialog.Show(this, RuntimeSection.Providers);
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

    private void RefreshRows()
    {
        var list = state.Nodes
            .GroupBy(n => n.Subscription)
            .Select(g => new SubRowItem(g.Key, g.Count(), state.Subscriptions.UpdatedAt(g.Key), state.Subscriptions.Details.TryGetValue(g.Key, out var detail) ? detail : null))
            .ToArray();
        SubsRepeater.ItemsSource = list;
        EmptySubsText.Visibility = list.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    private void Sync()
    {
        var enabled = !state.Busy && !state.SwitchingMode;
        SubscriptionList.IsEnabled = AddSubButton.IsEnabled = AutoUpdateButton.IsEnabled = enabled;
        RefreshAllButton.IsEnabled = enabled && state.Subscriptions.Details.Count > 0;
        UpdateProgress.IsIndeterminate = state.UpdatingSubscriptions;
        UpdateProgress.Visibility = state.UpdatingSubscriptions ? Visibility.Visible : Visibility.Collapsed;
        SyncAutoUpdate();
    }

    private void SyncAutoUpdate()
    {
        var hours = DitCore.GetAutoUpdateHours();
        AutoUpdateLabel.Text = hours > 0 ? $"每 {hours}h" : "自动更新";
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
