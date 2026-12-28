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
    public bool CanSelect { get; }
    public bool CanTestDelay { get; }
    public Visibility DelayButtonVisibility => CanTestDelay ? Visibility.Visible : Visibility.Collapsed;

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

    private bool isSelected;
    public Visibility SelectedIndicatorVisibility => isSelected ? Visibility.Visible : Visibility.Collapsed;

    public ProxyCardItem(string groupName, string name, string typeLabel, bool canSelect, bool canTestDelay, bool isSelected, string delayText, Brush delayBrush, Brush cardBackground, Brush cardBorderBrush)
    {
        GroupName = groupName;
        Name = name;
        TypeLabel = typeLabel;
        CanSelect = canSelect;
        CanTestDelay = canTestDelay;
        this.isSelected = isSelected;
        this.delayText = delayText;
        this.delayBrush = delayBrush;
        this.cardBackground = cardBackground;
        this.cardBorderBrush = cardBorderBrush;
    }

    public void Update(bool selected, string newDelayText, Brush newDelayBrush, Brush newBg, Brush newBorder)
    {
        if (isSelected != selected)
        {
            isSelected = selected;
            OnChanged(nameof(SelectedIndicatorVisibility));
        }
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
    public bool CanPing { get; }
    public Visibility CanPingVisibility => CanPing ? Visibility.Visible : Visibility.Collapsed;

    private string nowDisplay;
    public string NowDisplay
    {
        get => nowDisplay;
        set
        {
            if (nowDisplay != value)
            {
                nowDisplay = value;
                OnChanged(nameof(NowDisplay));
                OnChanged(nameof(NowVisibility));
            }
        }
    }

    private bool isFixed;
    public bool IsFixed
    {
        get => isFixed;
        set
        {
            if (isFixed != value)
            {
                isFixed = value;
                OnChanged(nameof(IsFixed));
                OnChanged(nameof(UnfixVisibility));
            }
        }
    }

    public Visibility UnfixVisibility => isFixed ? Visibility.Visible : Visibility.Collapsed;

    private bool isExpanded;
    public bool IsExpanded
    {
        get => isExpanded;
        set
        {
            if (isExpanded != value)
            {
                isExpanded = value;
                OnChanged(nameof(IsExpanded));
            }
        }
    }

    private bool isTesting;
    public bool IsTesting
    {
        get => isTesting;
        set
        {
            if (isTesting != value)
            {
                isTesting = value;
                OnChanged(nameof(IsTesting));
                OnChanged(nameof(CanPingNow));
                OnChanged(nameof(PingIconVisibility));
                OnChanged(nameof(PingSpinnerVisibility));
            }
        }
    }

    public bool CanPingNow => !isTesting;
    public Visibility PingIconVisibility => isTesting ? Visibility.Collapsed : Visibility.Visible;
    public Visibility PingSpinnerVisibility => isTesting ? Visibility.Visible : Visibility.Collapsed;

    public Visibility NowVisibility => !string.IsNullOrEmpty(NowDisplay) ? Visibility.Visible : Visibility.Collapsed;
    public ImageSource? IconSource { get; }
    public Visibility IconVisibility => IconSource != null ? Visibility.Visible : Visibility.Collapsed;
    public ProxyCardItem[] Cards { get; }

    private static readonly Dictionary<string, BitmapImage> IconCache = new(StringComparer.Ordinal);

    public ProxyGroupItem(ProxyGroup group, bool expanded, bool canPing, bool isTesting, ProxyCardItem[] cards)
    {
        Name = group.Name;
        MetaLabel = $"{group.DisplayType} · {cards.Length}";
        CanPing = canPing;
        nowDisplay = group.NowDisplay;
        isFixed = group.IsFixed;
        isExpanded = expanded;
        this.isTesting = isTesting;
        Cards = cards;
        if (!string.IsNullOrWhiteSpace(group.Icon))
        {
            if (IconCache.TryGetValue(group.Icon, out var cached))
            {
                IconSource = cached;
            }
            else if (Uri.TryCreate(group.Icon, UriKind.Absolute, out var uri))
            {
                var bmp = new BitmapImage(uri) { DecodePixelWidth = 44 };
                IconCache[group.Icon] = bmp;
                IconSource = bmp;
            }
        }
    }

    private void OnChanged(string name) => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
}

public sealed partial class ProxiesPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private readonly HashSet<string> expandedGroups = new(StringComparer.Ordinal);
    private List<ProxyGroupItem> currentItems = new();
    private string sortMode = "default"; // "default" | "delay" | "name"

    public ProxiesPage()
    {
        InitializeComponent();
        HealthButton.Click += async (_, _) => await ToggleHealthView();
        sortMode = DitCore.GetSetting("proxy_sort", "default");
        if (sortMode is not ("default" or "delay" or "name")) sortMode = "default";

        SearchBox.TextChanged += _ => Render();
        var sortMenu = new MenuFlyout();
        foreach (var (key, label) in new[] { ("default", "默认顺序"), ("delay", "按延迟"), ("name", "按名称") })
        {
            var item = new RadioMenuFlyoutItem { Text = label, IsChecked = sortMode == key };
            item.Click += (_, _) =>
            {
                if (sortMode == key) return;
                sortMode = key;
                DitCore.SetSetting("proxy_sort", key);
                Render();
            };
            sortMenu.Items.Add(item);
        }
        SortModeButton.Flyout = sortMenu;
        ToggleAllButton.Click += (_, _) => ToggleAllGroups();

        state.DelayTests.Changed += Render;
        state.GroupsChanged += Render;
        state.StateChanged += SyncToolbar;
        ActualThemeChanged += (_, _) => Render();
        Unloaded += (_, _) =>
        {
            state.DelayTests.Changed -= Render;
            state.GroupsChanged -= Render;
            state.StateChanged -= SyncToolbar;
        };
        Render();
    }

    private void SyncToolbar()
    {
        TestAllButton.IsEnabled = !state.Busy && state.DelayTests.CanTestAll && state.Groups.Length > 0;
        TestAllButton.Content = state.DelayTests.TestingAll ? "测速中…" : "全部测速";
        (SortModeIcon.Glyph, SortModeText.Text) = sortMode switch
        {
            "delay" => ("\uE1B4", "按延迟"),
            "name" => ("\uE198", "按名称"),
            _ => ("\uE37D", "默认")
        };

        var anyExpanded = currentItems.Count > 0
            ? currentItems.Any(i => i.IsExpanded)
            : expandedGroups.Count > 0;
        ToggleAllIcon.Glyph = anyExpanded ? "\uE070" : "\uE06D";
        ToolTipService.SetToolTip(ToggleAllButton, anyExpanded ? "全部折叠" : "全部展开");
    }

    private void ToggleAllGroups()
    {
        if (currentItems.Count == 0) return;
        var expand = !currentItems.Any(i => i.IsExpanded);
        expandedGroups.Clear();
        foreach (var item in currentItems)
        {
            if (expand) expandedGroups.Add(item.Name);
            item.IsExpanded = expand;
        }
        SyncToolbar();
    }

    private bool initialExpansion = true;

    private void Render()
    {
        if (initialExpansion && state.Groups.Length > 0)
        {
            initialExpansion = false;
            expandedGroups.Add(state.Groups[0].Name);
        }

        SyncToolbar();

        var groupByName = state.Groups.ToDictionary(g => g.Name, StringComparer.Ordinal);
        var query = SearchBox.Text.Trim();
        var mutedBrush = ThemeHelper.Brush(this, "DitStatusMutedBrush");
        var successBrush = ThemeHelper.Brush(this, "DitStatusSuccessBrush");
        var warningBrush = ThemeHelper.Brush(this, "DitStatusWarningBrush");
        var dangerBrush = ThemeHelper.Brush(this, "DitStatusDangerBrush");
        var selectedBg = ThemeHelper.Brush(this, "DitGroupBadgeBgBrush");
        var normalBg = ThemeHelper.Brush(this, "DitSurfaceCardBrush");
        var selectedBorder = ThemeHelper.Brush(this, "DitAccentBorderBrush");
        var normalBorder = ThemeHelper.Brush(this, "DitBorderSubtleBrush");

        var items = new List<ProxyGroupItem>(state.Groups.Length);
        foreach (var grp in state.Groups)
        {
            var allMembers = grp.Proxies ?? Array.Empty<string>();
            var groupMatched = !string.IsNullOrEmpty(query) && grp.Name.Contains(query, StringComparison.OrdinalIgnoreCase);
            var members = string.IsNullOrEmpty(query)
                ? allMembers.ToList()
                : allMembers.Where(m => m.Contains(query, StringComparison.OrdinalIgnoreCase)).ToList();
            if (!string.IsNullOrEmpty(query) && members.Count == 0)
            {
                if (groupMatched) members = allMembers.ToList();
                else continue;
            }

            if (sortMode == "delay")
            {
                members = members.OrderBy(m =>
                {
                    if (!TryResolveDelay(m, groupByName, out var d)) return long.MaxValue - 1;
                    return d > 0 ? d : long.MaxValue;
                }).ToList();
            }
            else if (sortMode == "name")
            {
                members = members.OrderBy(m => m, StringComparer.OrdinalIgnoreCase).ToList();
            }

            var canSelect = grp.IsSelectable;
            var groupTesting = state.DelayTests.TestingGroup(grp.Name);

            var cards = members.Select(member =>
            {
                string rawType = "";
                if (grp.MemberTypes != null && grp.MemberTypes.TryGetValue(member, out var mt))
                    rawType = mt;
                else if (groupByName.TryGetValue(member, out var subGrp))
                    rawType = subGrp.DisplayType;
                else if (member is "DIRECT" or "REJECT")
                    rawType = member == "DIRECT" ? "直连" : "拒绝";
                var typeLabel = string.IsNullOrEmpty(rawType) ? "节点" : rawType;

                var isBuiltIn = member is "DIRECT" or "REJECT";
                var canTestDelay = !isBuiltIn;
                string delayText = "测速";
                Brush delayBrush = ThemeHelper.Brush(this, "DitGroupBadgeFgBrush");
                if (canTestDelay)
                {
                    if (groupTesting || state.DelayTests.TestingProxy(member))
                        delayText = "…";
                    else if (TryResolveDelay(member, groupByName, out var ms))
                    {
                        delayText = ms > 0 ? $"{ms} ms" : "超时";
                        delayBrush = ms <= 0 ? dangerBrush : ms < 150 ? successBrush : ms < 400 ? warningBrush : dangerBrush;
                    }
                }
                var isSelected = member == grp.Now;
                return new ProxyCardItem(
                    grp.Name,
                    member,
                    typeLabel,
                    canSelect,
                    canTestDelay,
                    isSelected,
                    delayText,
                    delayBrush,
                    isSelected ? selectedBg : normalBg,
                    isSelected ? selectedBorder : normalBorder);
            }).ToArray();

            var expanded = expandedGroups.Contains(grp.Name) || !string.IsNullOrEmpty(query);
            items.Add(new ProxyGroupItem(grp, expanded, true, groupTesting, cards));
        }

        if (CanUpdateInPlace(items))
        {
            for (int i = 0; i < items.Count; i++)
            {
                currentItems[i].NowDisplay = items[i].NowDisplay;
                currentItems[i].IsFixed = items[i].IsFixed;
                currentItems[i].IsTesting = items[i].IsTesting;
                for (int j = 0; j < items[i].Cards.Length; j++)
                {
                    var src = items[i].Cards[j];
                    currentItems[i].Cards[j].Update(src.SelectedIndicatorVisibility == Visibility.Visible, src.DelayText, src.DelayBrush, src.CardBackground, src.CardBorderBrush);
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

    private bool TryResolveDelay(string name, Dictionary<string, ProxyGroup> groupByName, out long ms)
    {
        var cur = name;
        for (int depth = 0; depth < 8; depth++)
        {
            if (state.DelayTests.Results.TryGetValue(cur, out ms)) return true;
            if (!groupByName.TryGetValue(cur, out var sub) || string.IsNullOrEmpty(sub.Now) || sub.Now == cur)
                break;
            cur = sub.Now;
        }
        ms = 0;
        return false;
    }

    private bool CanUpdateInPlace(List<ProxyGroupItem> next)
    {
        if (currentItems.Count != next.Count) return false;
        for (int i = 0; i < next.Count; i++)
        {
            if (currentItems[i].Name != next[i].Name || currentItems[i].MetaLabel != next[i].MetaLabel) return false;
            var a = currentItems[i].Cards;
            var b = next[i].Cards;
            if (a.Length != b.Length) return false;
            for (int j = 0; j < a.Length; j++)
                if (a[j].Name != b[j].Name || a[j].TypeLabel != b[j].TypeLabel || a[j].CanSelect != b[j].CanSelect) return false;
        }
        return true;
    }

    private void Group_Expanding(Expander sender, ExpanderExpandingEventArgs args)
    {
        if (sender.Tag is string name) { expandedGroups.Add(name); SyncToolbar(); }
    }

    private void Group_Collapsed(Expander sender, ExpanderCollapsedEventArgs args)
    {
        if (sender.Tag is string name) { expandedGroups.Remove(name); SyncToolbar(); }
    }

    private async void TestAll_Click(object sender, RoutedEventArgs e) => await state.TestAllDelays();

    private async void GroupPing_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { Tag: string groupName })
            await state.TestGroupDelays(groupName);
    }

    private async void GroupUnfix_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { Tag: string groupName })
            await state.UnfixGroupProxy(groupName);
    }

    private async void NodeDelay_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { DataContext: ProxyCardItem card } && card.CanTestDelay)
            await state.TestProxyDelay(card.Name);
    }

    private async void NodeCard_Click(object sender, RoutedEventArgs e)
    {
        if (sender is Button { DataContext: ProxyCardItem card } && card.CanSelect)
            await state.SelectGroupProxy(card.GroupName, card.Name);
    }

    private void QuickPick_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { DataContext: ProxyGroupItem item } button) return;
        var group = state.Groups.FirstOrDefault(g => g.Name == item.Name);
        if (group?.Proxies == null) return;
        if (!item.Cards.Any(c => c.CanSelect))
        {
            item.IsExpanded = !item.IsExpanded;
            return;
        }
        var menu = new MenuFlyout();
        foreach (var node in group.Proxies)
        {
            var option = new RadioMenuFlyoutItem { Text = node, IsChecked = group.Now == node };
            option.Click += async (_, _) =>
            {
                if (node != group.Now) await state.SelectGroupProxy(group.Name, node);
            };
            menu.Items.Add(option);
        }
        menu.ShowAt(button);
    }

    private sealed record HealthRowItem(string Name, string Status, Microsoft.UI.Xaml.Media.Brush StatusBrush, string SamplesText)
    {
        public Visibility SamplesVisibility => string.IsNullOrEmpty(SamplesText) ? Visibility.Collapsed : Visibility.Visible;
    }

    private async System.Threading.Tasks.Task ToggleHealthView()
    {
        var show = HealthButton.IsChecked == true;
        GroupsScroll.Visibility = show ? Visibility.Collapsed : Visibility.Visible;
        HealthScroll.Visibility = show ? Visibility.Visible : Visibility.Collapsed;
        if (!show) return;
        try
        {
            var nodes = await RuntimeApi.Health();
            var okBrush = ThemeHelper.Brush(this, "DitStatusSuccessBrush");
            var errBrush = ThemeHelper.Brush(this, "DitStatusErrorBrush");
            var mutedBrush = ThemeHelper.Brush(this, "DitStatusMutedBrush");
            var rows = nodes.Select(n => new HealthRowItem(
                n.Name,
                n.Samples.Length == 0 ? "未测速" : n.Alive ? "可用" : "不可用",
                n.Samples.Length == 0 ? mutedBrush : n.Alive ? okBrush : errBrush,
                n.Samples.Length == 0 ? "" : string.Join("   ", n.Samples.Select(h =>
                    $"{DateTimeOffset.FromUnixTimeSeconds(h.At).LocalDateTime:T} {(h.Delay > 0 ? h.Delay + " ms" : "失败")}"))
            )).ToArray();
            HealthRepeater.ItemsSource = rows;
            EmptyHealthText.Text = "暂无健康记录";
            EmptyHealthText.Visibility = rows.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
        }
        catch (Exception ex)
        {
            HealthRepeater.ItemsSource = Array.Empty<HealthRowItem>();
            EmptyHealthText.Text = ex.Message;
            EmptyHealthText.Visibility = Visibility.Visible;
        }
    }
}
