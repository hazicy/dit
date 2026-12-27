using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Pages;

internal sealed class SubRowItem
{
    public string Id { get; }
    public string MetaText { get; }

    public SubRowItem(string id, int count, string? updated)
    {
        Id = id;
        MetaText = string.IsNullOrEmpty(updated) ? $"{count} 个节点" : $"{count} 个节点 · {updated}";
    }
}

public sealed partial class SubscriptionsPage : UserControl
{
    private readonly AppState state = AppState.Current;

    public SubscriptionsPage()
    {
        InitializeComponent();
        ImportButton.Click += async (_, _) => await ShowAddDialog();
        AddSubButton.Click += async (_, _) => await ShowAddDialog();
        RefreshAllButton.Click += async (_, _) => await state.RefreshAllSubscriptions();

        state.StateChanged += Sync;
        state.GroupsChanged += Sync;
        Unloaded += (_, _) =>
        {
            state.StateChanged -= Sync;
            state.GroupsChanged -= Sync;
        };
        Sync();
    }

    private void Sync()
    {
        var list = state.Nodes
            .GroupBy(n => n.Subscription)
            .Select(g => new SubRowItem(g.Key, g.Count(), state.SubUpdated.TryGetValue(g.Key, out var t) ? t : null))
            .ToArray();
        SubscriptionList.IsEnabled = AddSubButton.IsEnabled = !state.Busy;
        RefreshAllButton.IsEnabled = !state.Busy && list.Length > 0;
        if (SubsRepeater.ItemsSource is not SubRowItem[] previous ||
            !previous.Select(i => (i.Id, i.MetaText)).SequenceEqual(list.Select(i => (i.Id, i.MetaText))))
            SubsRepeater.ItemsSource = list;
        EmptySubsText.Visibility = list.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    private async Task ShowAddDialog()
    {
        var nameBox = new TextBox { Header = "名称", PlaceholderText = "小写字母、数字、连字符或下划线", MaxLength = 64 };
        var sourceBox = new TextBox { Header = "订阅地址或配置文本", PlaceholderText = "http(s)://... 或粘贴 Clash YAML / 节点链接", AcceptsReturn = true, Height = 100, TextWrapping = TextWrapping.Wrap };
        var panel = new StackPanel { Spacing = 12, Width = 400 };
        panel.Children.Add(nameBox);
        panel.Children.Add(sourceBox);

        var dialog = new ContentDialog
        {
            XamlRoot = XamlRoot,
            Title = "添加订阅",
            Content = panel,
            PrimaryButtonText = "添加",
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
        await state.RunSubscriptionOp(isUrl ? "subscribe" : "import", id, src);
    }

    private async void SubRefresh_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string id }) return;
        await state.RunSubscriptionOp("refresh", id, "");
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
            await state.RunSubscriptionOp("remove", id, "");
    }
}
