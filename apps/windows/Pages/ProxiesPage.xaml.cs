using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Imaging;
using System;
using System.Collections.Generic;
using System.Linq;

namespace Dit.Pages;

internal sealed class ProxyCardItem
{
    public string Name { get; }
    public string TypeLabel { get; }
    public string DelayText { get; }
    public Brush DelayBrush { get; }
    public Brush CardBackground { get; }
    public Brush CardBorderBrush { get; }

    public ProxyCardItem(string name, string typeLabel, string delayText, Brush delayBrush, Brush cardBackground, Brush cardBorderBrush)
    {
        Name = name;
        TypeLabel = typeLabel;
        DelayText = delayText;
        DelayBrush = delayBrush;
        CardBackground = cardBackground;
        CardBorderBrush = cardBorderBrush;
    }
}

internal sealed class ProxyGroupItem
{
    public string Name { get; }
    public string MetaLabel { get; }
    public string Now { get; }
    public Visibility NowVisibility => !string.IsNullOrEmpty(Now) ? Visibility.Visible : Visibility.Collapsed;
    public ImageSource? IconSource { get; }
    public Visibility IconVisibility => IconSource != null ? Visibility.Visible : Visibility.Collapsed;
    public bool IsExpanded { get; }
    public ProxyCardItem[] Cards { get; }
    public ProxyCardItem? SelectedCard { get; }

    public ProxyGroupItem(ProxyGroup group, bool expanded, ProxyCardItem[] cards)
    {
        Name = group.Name;
        MetaLabel = $"{group.Type} · {cards.Length}";
        Now = group.Now;
        IsExpanded = expanded;
        Cards = cards;
        SelectedCard = cards.FirstOrDefault(c => c.Name == group.Now);
        if (!string.IsNullOrWhiteSpace(group.Icon) && Uri.TryCreate(group.Icon, UriKind.Absolute, out var uri))
            IconSource = new BitmapImage(uri);
    }
}

public sealed partial class ProxiesPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private readonly HashSet<string> expandedGroups = new(StringComparer.Ordinal);
    private bool sortByDelay;

    public ProxiesPage()
    {
        InitializeComponent();
        SearchBox.TextChanged += (_, _) => Render();
        SortDelayButton.Click += (_, _) => { sortByDelay = SortDelayButton.IsChecked == true; Render(); };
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
                return new ProxyCardItem(member, typeLabel, delayText, delayBrush, cardBg, cardBorder);
            }).ToArray();

            var expanded = expandedGroups.Contains(grp.Name) || !string.IsNullOrEmpty(query);
            items.Add(new ProxyGroupItem(grp, expanded, cards));
        }

        GroupsRepeater.ItemsSource = items;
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

    private void Group_Expanding(Expander sender, ExpanderExpandingEventArgs args)
    {
        if (sender.Tag is string name) expandedGroups.Add(name);
    }

    private void Group_Collapsed(Expander sender, ExpanderCollapsedEventArgs args)
    {
        if (sender.Tag is string name) expandedGroups.Remove(name);
    }

    private async void NodeCard_Click(object sender, ItemClickEventArgs e)
    {
        if (sender is GridView { Tag: string groupName } && e.ClickedItem is ProxyCardItem card)
            await state.SelectGroupProxy(groupName, card.Name);
    }
}
