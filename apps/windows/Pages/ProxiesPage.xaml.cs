using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Imaging;
using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Linq;

namespace Dit.Pages;

internal sealed class ProxyCardItem : INotifyPropertyChanged
{
    public event PropertyChangedEventHandler? PropertyChanged;

    public string GroupName { get; }
    public string Name { get; }
    public string TypeLabel { get; }

    private string delayText;
    public string DelayText
    {
        get => delayText;
        private set { if (delayText != value) { delayText = value; OnChanged(nameof(DelayText)); } }
    }

    private Brush delayBrush;
    public Brush DelayBrush
    {
        get => delayBrush;
        private set { if (delayBrush != value) { delayBrush = value; OnChanged(nameof(DelayBrush)); } }
    }

    private Brush cardBackground;
    public Brush CardBackground
    {
        get => cardBackground;
        private set { if (cardBackground != value) { cardBackground = value; OnChanged(nameof(CardBackground)); } }
    }

    private Brush cardBorderBrush;
    public Brush CardBorderBrush
    {
        get => cardBorderBrush;
        private set { if (cardBorderBrush != value) { cardBorderBrush = value; OnChanged(nameof(CardBorderBrush)); } }
    }

    public ProxyCardItem(string groupName, string name, string typeLabel, string delayText, Brush delayBrush, Brush cardBackground, Brush cardBorderBrush)
    {
        GroupName = groupName;
        Name = name;
        TypeLabel = typeLabel;
        this.delayText = delayText;
        this.delayBrush = delayBrush;
        this.cardBackground = cardBackground;
        this.cardBorderBrush = cardBorderBrush;
    }

    public void Update(string newDelayText, Brush newDelayBrush, Brush newBg, Brush newBorder)
    {
        DelayText = newDelayText;
        DelayBrush = newDelayBrush;
        CardBackground = newBg;
        CardBorderBrush = newBorder;
    }

    private void OnChanged(string name) => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
}

internal sealed class ProxyGroupItem : INotifyPropertyChanged
{
    public event PropertyChangedEventHandler? PropertyChanged;

    public string Name { get; }
    public string MetaLabel { get; }

    private string now;
    public string Now
    {
        get => now;
        set
        {
            if (now != value)
            {
                now = value;
                PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(nameof(Now)));
                PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(nameof(NowVisibility)));
            }
        }
    }

    public Visibility NowVisibility => !string.IsNullOrEmpty(Now) ? Visibility.Visible : Visibility.Collapsed;
    public ImageSource? IconSource { get; }
    public Visibility IconVisibility => IconSource != null ? Visibility.Visible : Visibility.Collapsed;
    public bool IsExpanded { get; }
    public ProxyCardItem[] Cards { get; }

    public ProxyGroupItem(ProxyGroup group, bool expanded, ProxyCardItem[] cards)
    {
        Name = group.Name;
        MetaLabel = $"{group.Type} · {cards.Length}";
        now = group.Now;
        IsExpanded = expanded;
        Cards = cards;
        if (!string.IsNullOrWhiteSpace(group.Icon) && Uri.TryCreate(group.Icon, UriKind.Absolute, out var uri))
            IconSource = new BitmapImage(uri);
    }
}

public sealed partial class ProxiesPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private readonly HashSet<string> expandedGroups = new(StringComparer.Ordinal);
    private List<ProxyGroupItem> currentItems = new();
    private bool sortByDelay;

    public ProxiesPage()
    {
        InitializeComponent();
        sortByDelay = DitCore.GetSetting("sort_by_delay", "0") == "1";
        SortDelayButton.IsChecked = sortByDelay;
        SearchBox.TextChanged += (_, _) => Render();
        SortDelayButton.Click += (_, _) =>
        {
            sortByDelay = SortDelayButton.IsChecked == true;
            DitCore.SetSetting("sort_by_delay", sortByDelay ? "1" : "0");
            Render();
        };
        PingAllButton.Click += async (_, _) => await state.TestAllDelays();

        state.GroupsChanged += Render;
        Unloaded += (_, _) => state.GroupsChanged -= Render;
        Render();
    }

    private void Render()
    {
        PingAllButton.IsEnabled = !state.Busy && !state.TestingDelays && state.Nodes.Length > 0;
        PingAllButton.Content = state.TestingDelays ? "测速中" : "测速";

        if (expandedGroups.Count == 0 && state.Groups.Length > 0)
            expandedGroups.Add(state.Groups[0].Name);

        var nodeByName = new Dictionary<string, Node>(StringComparer.Ordinal);
        foreach (var n in state.Nodes) nodeByName.TryAdd(n.Name, n);
        var groupByName = state.Groups.ToDictionary(g => g.Name, StringComparer.Ordinal);
        var query = SearchBox.Text.Trim();
        var res = Application.Current.Resources;

        var items = new List<ProxyGroupItem>(state.Groups.Length);
        foreach (var grp in state.Groups)
        {
            var members = (grp.Proxies ?? Array.Empty<string>())
                .Where(m => string.IsNullOrEmpty(query) || m.Contains(query, StringComparison.OrdinalIgnoreCase))
                .ToList();
            if (!string.IsNullOrEmpty(query) && members.Count == 0 && !grp.Name.Contains(query, StringComparison.OrdinalIgnoreCase))
                continue;

            if (sortByDelay)
            {
                members = members.OrderBy(m =>
                {
                    if (!nodeByName.TryGetValue(m, out var n) || !state.Delays.TryGetValue(n.Id, out var d)) return long.MaxValue - 1;
                    return d > 0 ? d : long.MaxValue;
                }).ToList();
            }

            var cards = members.Select(member =>
            {
                nodeByName.TryGetValue(member, out var node);
                groupByName.TryGetValue(member, out var subGrp);
                var typeLabel = subGrp != null ? subGrp.Type : node != null ? node.Protocol.ToUpperInvariant() : member;

                string delayText = "";
                Brush delayBrush = (Brush)res["DitStatusMutedBrush"];
                if (node != null)
                {
                    if (state.TestingDelays) delayText = "…";
                    else if (state.Delays.TryGetValue(node.Id, out var ms))
                    {
                        delayText = ms > 0 ? $"{ms} ms" : "超时";
                        delayBrush = (Brush)res[ms <= 0 ? "DitStatusMutedBrush" : ms < 150 ? "DitStatusSuccessBrush" : ms < 400 ? "DitStatusWarningBrush" : "DitStatusDangerBrush"];
                    }
                }
                var isSelected = member == grp.Now;
                var cardBg = (Brush)res[isSelected ? "DitGroupBadgeBgBrush" : "DitSurfaceCardBrush"];
                var cardBorder = (Brush)res[isSelected ? "DitGroupBadgeFgBrush" : "DitBorderSubtleBrush"];
                return new ProxyCardItem(grp.Name, member, typeLabel, delayText, delayBrush, cardBg, cardBorder);
            }).ToArray();

            var expanded = expandedGroups.Contains(grp.Name) || !string.IsNullOrEmpty(query);
            items.Add(new ProxyGroupItem(grp, expanded, cards));
        }

        if (CanUpdateInPlace(items))
        {
            for (int i = 0; i < items.Count; i++)
            {
                currentItems[i].Now = items[i].Now;
                for (int j = 0; j < items[i].Cards.Length; j++)
                {
                    var src = items[i].Cards[j];
                    currentItems[i].Cards[j].Update(src.DelayText, src.DelayBrush, src.CardBackground, src.CardBorderBrush);
                }
            }
        }
        else
        {
            currentItems = items;
            GroupsRepeater.ItemsSource = currentItems;
        }

        if (items.Count == 0)
        {
            EmptyStateText.Text = string.IsNullOrEmpty(query) ? "暂无代理分组" : "未找到匹配的节点";
            EmptyStateSubText.Text = string.IsNullOrEmpty(query) ? "请先在「订阅」页添加订阅" : $"没有包含 “{query}” 的分组或节点";
            EmptyState.Visibility = Visibility.Visible;
        }
        else
        {
            EmptyState.Visibility = Visibility.Collapsed;
        }
    }

    private bool CanUpdateInPlace(List<ProxyGroupItem> next)
    {
        if (currentItems.Count != next.Count) return false;
        for (int i = 0; i < next.Count; i++)
        {
            if (currentItems[i].Name != next[i].Name) return false;
            var a = currentItems[i].Cards;
            var b = next[i].Cards;
            if (a.Length != b.Length) return false;
            for (int j = 0; j < a.Length; j++)
                if (a[j].Name != b[j].Name) return false;
        }
        return true;
    }

    private void Group_Expanding(Expander sender, ExpanderExpandingEventArgs args)
    {
        if (sender.Tag is string name) expandedGroups.Add(name);
    }

    private void Group_Collapsed(Expander sender, ExpanderCollapsedEventArgs args)
    {
        if (sender.Tag is string name) expandedGroups.Remove(name);
    }

    private async void NodeCard_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { DataContext: ProxyCardItem card })
            await state.SelectGroupProxy(card.GroupName, card.Name);
    }
}
