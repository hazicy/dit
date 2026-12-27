using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;
using Forms = System.Windows.Forms;

namespace Dit;

internal sealed class GroupRow
{
    public string Name { get; }
    public string Now { get; }
    public GroupRow(ProxyGroup g) { Name = g.name; Now = g.now; }
}

internal sealed class NodeRow
{
    public string Name { get; }
    public bool IsGroup { get; }
    public string BadgeText { get; }
    public Brush BadgeBg { get; }
    public Brush BadgeFg { get; }
    public string DelayText { get; }
    public Brush DelayBrush { get; }
    public Visibility DrillVisibility => IsGroup ? Visibility.Visible : Visibility.Collapsed;
    public long SortDelay { get; }

    public NodeRow(string name, Node? node, bool isSubGroup, long? delayMs, bool testing, ResourceDictionary res)
    {
        Name = name;
        IsGroup = isSubGroup;
        if (isSubGroup)
        {
            BadgeText = "策略组";
            BadgeBg = (Brush)res["DitGroupBadgeBgBrush"];
            BadgeFg = (Brush)res["DitGroupBadgeFgBrush"];
        }
        else if (node != null)
        {
            BadgeText = node.Protocol.ToUpperInvariant();
            BadgeBg = (Brush)res["DitBadgeBgBrush"];
            BadgeFg = (Brush)res["DitTextSecondaryBrush"];
        }
        else
        {
            BadgeText = "内置";
            BadgeBg = (Brush)res["DitBadgeBgBrush"];
            BadgeFg = (Brush)res["DitTextSecondaryBrush"];
        }

        if (isSubGroup)
        {
            DelayText = "";
            DelayBrush = (Brush)res["DitStatusMutedBrush"];
            SortDelay = -1;
        }
        else if (testing)
        {
            DelayText = "…";
            DelayBrush = (Brush)res["DitStatusMutedBrush"];
            SortDelay = long.MaxValue - 1;
        }
        else if (delayMs == null)
        {
            DelayText = "--";
            DelayBrush = (Brush)res["DitStatusMutedBrush"];
            SortDelay = long.MaxValue - 1;
        }
        else if (delayMs <= 0)
        {
            DelayText = "超时";
            DelayBrush = (Brush)res["DitStatusMutedBrush"];
            SortDelay = long.MaxValue;
        }
        else
        {
            DelayText = $"{delayMs} ms";
            DelayBrush = (Brush)res[
                delayMs < 150 ? "DitStatusSuccessBrush" :
                delayMs < 400 ? "DitStatusWarningBrush" : "DitStatusDangerBrush"];
            SortDelay = delayMs.Value;
        }
    }
}

internal sealed class SubRow
{
    public string Id { get; }
    public string MetaText { get; }
    public SubRow(string id, int count, string? updated)
    {
        Id = id;
        MetaText = string.IsNullOrEmpty(updated) ? $"{count} 个节点" : $"{count} 个节点 · {updated}";
    }
}

public sealed partial class MainWindow : Window
{
    readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(1) };
    readonly Forms.NotifyIcon tray = new() { Icon = System.Drawing.SystemIcons.Application, Text = "dit" };
    readonly Forms.ToolStripMenuItem action = new("连接");

    Node[] nodes = Array.Empty<Node>();
    ProxyGroup[] groups = Array.Empty<ProxyGroup>();
    readonly Stack<string> groupHistory = new();
    string activeGroup = "PROXY";
    string currentMode = "rule";
    Dictionary<long, long> delays = new();
    readonly Dictionary<string, string> subUpdated = new();
    bool busy, polling, running, closed, suppressing, testingDelays, sortByDelay;
    int generation;
    long lastDown, lastUp, lastTime;

    public MainWindow()
    {
        InitializeComponent();
        ExtendsContentIntoTitleBar = true;
        var area = DisplayArea.GetFromWindowId(AppWindow.Id, DisplayAreaFallback.Primary).WorkArea;
        var winW = Math.Clamp((int)(area.Width * 0.65), 1040, Math.Max(1040, area.Width - 80));
        var winH = Math.Clamp((int)(area.Height * 0.72), 680, Math.Max(680, area.Height - 80));
        AppWindow.Resize(new Windows.Graphics.SizeInt32(winW, winH));
        AppWindow.Move(new Windows.Graphics.PointInt32(
            area.X + (area.Width - winW) / 2,
            area.Y + (area.Height - winH) / 2));
        if (AppWindow.Presenter is OverlappedPresenter presenter)
        {
            presenter.PreferredMinimumWidth = 760;
            presenter.PreferredMinimumHeight = 520;
        }

        Nav.SelectionChanged += (_, _) =>
        {
            var page = Nav.MenuItems.IndexOf(Nav.SelectedItem);
            DashboardPage.Visibility = page == 0 ? Visibility.Visible : Visibility.Collapsed;
            ProxiesPage.Visibility = page == 1 ? Visibility.Visible : Visibility.Collapsed;
            SubscriptionsPage.Visibility = page == 2 ? Visibility.Visible : Visibility.Collapsed;
            SettingsPage.Visibility = page == 3 ? Visibility.Visible : Visibility.Collapsed;
        };
        Nav.SelectedItem = Nav.MenuItems[0];

        var menu = new Forms.ContextMenuStrip();
        menu.Items.Add("显示 dit", null, (_, _) => ShowMain());
        menu.Items.Add(action);
        menu.Items.Add("退出", null, (_, _) => DispatcherQueue.TryEnqueue(Close));
        tray.ContextMenuStrip = menu;
        tray.DoubleClick += (_, _) => ShowMain();
        tray.Visible = true;

        action.Click += (_, _) => DispatcherQueue.TryEnqueue(ToggleConnection);
        Toggle.Click += (_, _) => ToggleConnection();
        CopyPortButton.Click += (_, _) =>
        {
            var pkg = new DataPackage();
            pkg.SetText("http://127.0.0.1:2080");
            Clipboard.SetContent(pkg);
        };

        ModeRule.Click += async (_, _) => await SwitchMode("rule");
        ModeGlobal.Click += async (_, _) => await SwitchMode("global");
        ModeDirect.Click += async (_, _) => await SwitchMode("direct");
        Search.TextChanged += (_, _) => RenderNodes();
        SortDelayButton.Click += (_, _) => { sortByDelay = SortDelayButton.IsChecked == true; RenderNodes(); };

        GroupBackButton.Click += (_, _) =>
        {
            if (groupHistory.Count == 0) return;
            activeGroup = groupHistory.Pop();
            SyncGroupSelection();
            RenderNodes();
        };

        GroupsList.SelectionChanged += (_, _) =>
        {
            if (suppressing || GroupsList.SelectedItem is not GroupRow row) return;
            groupHistory.Clear();
            activeGroup = row.Name;
            RenderNodes();
        };

        NodesList.ItemClick += async (_, e) =>
        {
            if (suppressing || e.ClickedItem is not NodeRow row) return;
            var targetGroup = activeGroup;
            try
            {
                await DitCore.SelectGroupProxy(targetGroup, row.Name);
                for (int i = 0; i < groups.Length; i++)
                {
                    if (groups[i].name == targetGroup)
                        groups[i] = groups[i] with { now = row.Name };
                }
                SyncGroupSelection();
                suppressing = true;
                NodesList.SelectedItem = row;
                suppressing = false;
            }
            catch (Exception ex) { ShowError(ex.Message); }
        };

        PingAllButton.Click += async (_, _) =>
        {
            if (busy || testingDelays || nodes.Length == 0) return;
            testingDelays = true;
            PingAllButton.IsEnabled = false;
            PingAllButton.Content = "测速中";
            RenderNodes();
            try
            {
                delays = await DitCore.TestAllDelays();
            }
            catch (Exception e) { ShowError(e.Message); }
            finally
            {
                testingDelays = false;
                if (!closed)
                {
                    PingAllButton.Content = "测速";
                    PingAllButton.IsEnabled = true;
                    RenderNodes();
                }
            }
        };

        AddSubButton.Click += async (_, _) => await ShowAddSubDialog();
        RefreshAllButton.Click += (_, _) => Run(async () =>
        {
            var ids = nodes.Select(n => n.Subscription).Distinct().ToArray();
            foreach (var id in ids)
            {
                nodes = await DitCore.Request(new { op = "refresh", id, source = "" });
                subUpdated[id] = "刚刚更新";
            }
            if (!closed) { RenderSubs(); await RefreshGroups(); }
        });

        timer.Tick += async (_, _) => await Sample();
        Closed += (_, _) =>
        {
            closed = true;
            timer.Stop();
            tray.Dispose();
            menu.Dispose();
            SystemProxy.Disable();
            DitCore.dit_disconnect();
        };

        var root = Environment.GetEnvironmentVariable("DIT_HOME") ??
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "dit");
        var binary = Environment.GetEnvironmentVariable("DIT_ENGINE") ?? Path.Combine(AppContext.BaseDirectory, "mihomo.exe");
        if (DitCore.dit_init(binary, root) != 0) throw new InvalidOperationException("无法初始化 dit");

        currentMode = DitCore.GetMode();
        UpdateModeButtons();

        var tunOn = DitCore.dit_get_tun() == 1;
        suppressing = true;
        SysProxyToggle.IsOn = true;
        QuickSysProxy.IsChecked = true;
        QuickSysProxy.Content = "开";
        TunToggle.IsOn = tunOn;
        QuickTun.IsChecked = tunOn;
        QuickTun.Content = tunOn ? "开" : "关";
        suppressing = false;

        SysProxyToggle.Toggled += (_, _) => { if (!suppressing) SetSysProxy(SysProxyToggle.IsOn); };
        QuickSysProxy.Click += (_, _) => { if (!suppressing) SetSysProxy(QuickSysProxy.IsChecked == true); };
        TunToggle.Toggled += async (_, _) => { if (!suppressing) await SetTun(TunToggle.IsOn); };
        QuickTun.Click += async (_, _) => { if (!suppressing) await SetTun(QuickTun.IsChecked == true); };

        Modify("list", "", "");
    }

    void SetSysProxy(bool on)
    {
        suppressing = true;
        SysProxyToggle.IsOn = on;
        QuickSysProxy.IsChecked = on;
        QuickSysProxy.Content = on ? "开" : "关";
        suppressing = false;
        if (!running) return;
        if (on) SystemProxy.Enable();
        else SystemProxy.Disable();
    }

    async Task SetTun(bool on)
    {
        suppressing = true;
        TunToggle.IsOn = on;
        QuickTun.IsChecked = on;
        QuickTun.Content = on ? "开" : "关";
        suppressing = false;
        try { await DitCore.SetTUN(on); }
        catch (Exception e)
        {
            ShowError(e.Message);
            suppressing = true;
            TunToggle.IsOn = !on;
            QuickTun.IsChecked = !on;
            QuickTun.Content = !on ? "开" : "关";
            suppressing = false;
        }
    }

    void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    void ShowError(string msg)
    {
        if (closed) return;
        Notice.Message = msg;
        Notice.IsOpen = true;
    }

    void UpdateModeButtons()
    {
        ModeRule.IsChecked = currentMode == "rule";
        ModeGlobal.IsChecked = currentMode == "global";
        ModeDirect.IsChecked = currentMode == "direct";
    }

    async Task SwitchMode(string mode)
    {
        currentMode = mode;
        UpdateModeButtons();
        try { await DitCore.SetMode(mode); }
        catch (Exception e) { ShowError(e.Message); }
    }

    void UpdateControls()
    {
        Toggle.IsEnabled = action.Enabled = !busy && (running || nodes.Length > 0);
        Toggle.Content = action.Text = running ? "断开" : "连接";
        AddSubButton.IsEnabled = RefreshAllButton.IsEnabled = !busy && !running;
    }

    async void Run(Func<Task> work)
    {
        if (busy || closed) return;
        busy = true;
        UpdateControls();
        Notice.IsOpen = false;
        try { await work(); }
        catch (Exception e)
        {
            if (!closed)
            {
                ShowError(e.Message);
                if (!running) Status.Text = "未连接";
            }
        }
        finally { busy = false; if (!closed) UpdateControls(); }
    }

    void SyncGroupSelection()
    {
        suppressing = true;
        var rows = groups.Select(g => new GroupRow(g)).ToArray();
        GroupsList.ItemsSource = rows;
        GroupsList.SelectedItem = rows.FirstOrDefault(r => r.Name == activeGroup);
        suppressing = false;
    }

    async Task RefreshGroups()
    {
        groups = await DitCore.Groups();
        if (closed) return;
        if (!groups.Any(g => g.name == activeGroup))
        {
            groupHistory.Clear();
            activeGroup = groups.FirstOrDefault()?.name ?? "PROXY";
        }
        SyncGroupSelection();
        RenderNodes();
    }

    void DrillGroup_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string target }) return;
        if (!groups.Any(g => g.name == target)) return;
        groupHistory.Push(activeGroup);
        activeGroup = target;
        SyncGroupSelection();
        RenderNodes();
    }

    void RenderNodes()
    {
        GroupBackButton.Visibility = groupHistory.Count > 0 ? Visibility.Visible : Visibility.Collapsed;
        CurrentGroupTitle.Text = groupHistory.Count > 0
            ? string.Join(" › ", groupHistory.Reverse().Append(activeGroup))
            : activeGroup;

        var grp = groups.FirstOrDefault(g => g.name == activeGroup);
        if (grp == null) { NodesList.ItemsSource = Array.Empty<NodeRow>(); return; }

        var nodeByName = new Dictionary<string, Node>(StringComparer.Ordinal);
        foreach (var n in nodes) nodeByName.TryAdd(n.Name, n);
        var groupNames = new HashSet<string>(groups.Select(g => g.name), StringComparer.Ordinal);

        var query = Search.Text.Trim();
        var res = Application.Current.Resources;
        IEnumerable<NodeRow> rows = grp.proxies
            .Where(name => string.IsNullOrEmpty(query) || name.Contains(query, StringComparison.OrdinalIgnoreCase))
            .Select(name =>
            {
                var isSub = groupNames.Contains(name);
                nodeByName.TryGetValue(name, out var node);
                long? ms = node != null && delays.TryGetValue(node.Id, out var d) ? d : null;
                return new NodeRow(name, node, isSub, ms, testingDelays && !isSub, res);
            });

        if (sortByDelay) rows = rows.OrderBy(r => r.SortDelay);
        var list = rows.ToArray();

        suppressing = true;
        NodesList.ItemsSource = list;
        NodesList.SelectedItem = list.FirstOrDefault(r => r.Name == grp.now);
        suppressing = false;
    }

    void RenderSubs()
    {
        var list = nodes
            .GroupBy(n => n.Subscription)
            .Select(g => new SubRow(g.Key, g.Count(), subUpdated.TryGetValue(g.Key, out var t) ? t : null))
            .ToArray();
        SubsRepeater.ItemsSource = list;
        EmptySubsText.Visibility = list.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
    }

    void Modify(string op, string id, string source) => Run(async () =>
    {
        nodes = await DitCore.Request(new { op, id, source });
        if (closed) return;
        if (op is "refresh" or "subscribe" or "import") subUpdated[id] = "刚刚更新";
        RenderSubs();
        await RefreshGroups();
    });

    async Task ShowAddSubDialog()
    {
        var nameBox = new TextBox { Header = "名称", PlaceholderText = "小写字母、数字、连字符或下划线", MaxLength = 64 };
        var sourceBox = new TextBox { Header = "订阅地址或配置文本", PlaceholderText = "http(s)://... 或粘贴 Clash YAML / 节点链接", AcceptsReturn = true, Height = 100, TextWrapping = TextWrapping.Wrap };
        var panel = new StackPanel { Spacing = 12, Width = 400 };
        panel.Children.Add(nameBox);
        panel.Children.Add(sourceBox);

        var dialog = new ContentDialog
        {
            XamlRoot = Nav.XamlRoot,
            Title = "添加订阅",
            Content = panel,
            PrimaryButtonText = "添加",
            CloseButtonText = "取消",
            DefaultButton = ContentDialogButton.Primary
        };
        if (await dialog.ShowAsync() != ContentDialogResult.Primary) return;
        var id = nameBox.Text.Trim();
        var src = sourceBox.Text.Trim();
        if (string.IsNullOrEmpty(id) || string.IsNullOrEmpty(src)) return;
        var isUrl = src.StartsWith("http://", StringComparison.OrdinalIgnoreCase) ||
                    src.StartsWith("https://", StringComparison.OrdinalIgnoreCase);
        Modify(isUrl ? "subscribe" : "import", id, src);
    }

    void SubRefresh_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string id }) return;
        if (running) { ShowError("请先断开连接再更新订阅"); return; }
        Modify("refresh", id, "");
    }

    async void SubRemove_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not MenuFlyoutItem { Tag: string id }) return;
        if (running) { ShowError("请先断开连接再删除订阅"); return; }
        var dialog = new ContentDialog
        {
            XamlRoot = Nav.XamlRoot,
            Title = $"删除 {id}？",
            PrimaryButtonText = "删除",
            CloseButtonText = "取消"
        };
        if (await dialog.ShowAsync() == ContentDialogResult.Primary && !running)
            Modify("remove", id, "");
    }

    void Reset()
    {
        generation++;
        timer.Stop();
        running = false;
        SystemProxy.Disable();
        lastTime = 0;
        Status.Text = "未连接";
        tray.Text = "dit · 未连接";
        Dot.Fill = (Brush)Application.Current.Resources["DitStatusMutedBrush"];
        SpeedLine.Text = "↓ —   ↑ —";
        UpdateControls();
    }

    void ToggleConnection() => Run(async () =>
    {
        if (running)
        {
            if (await Task.Run(DitCore.dit_disconnect) != 0) throw new InvalidOperationException("断开失败");
            if (closed) return;
            Reset();
            return;
        }
        if (nodes.Length == 0) return;
        Status.Text = "连接中";
        Dot.Fill = (Brush)Application.Current.Resources["DitStatusWarningBrush"];
        await DitCore.ConnectAll();
        if (closed) { DitCore.dit_disconnect(); return; }
        if (SysProxyToggle.IsOn) SystemProxy.Enable();
        running = true;
        await RefreshGroups();
        timer.Start();
    });

    static string Bytes(double bytes)
    {
        var units = new[] { "B", "K", "M", "G", "T" };
        int i = 0;
        while (bytes >= 1024 && i < units.Length - 1) { bytes /= 1024; i++; }
        return $"{bytes:0.#}{units[i]}";
    }

    async Task Sample()
    {
        if (busy || polling || !running || closed) return;
        polling = true;
        int current = generation;
        try
        {
            if (DitCore.dit_active() != 1)
            {
                Reset();
                ShowError("代理进程已退出");
                return;
            }
            var (up, down) = await DitCore.Traffic();
            if (closed || busy || current != generation) return;
            long now = Stopwatch.GetTimestamp();
            if (lastTime != 0)
            {
                var seconds = Stopwatch.GetElapsedTime(lastTime, now).TotalSeconds;
                var dRate = Bytes(Math.Max(0, down - lastDown) / seconds) + "/s";
                var uRate = Bytes(Math.Max(0, up - lastUp) / seconds) + "/s";
                SpeedLine.Text = $"↓ {dRate}   ↑ {uRate}";
            }
            lastTime = now;
            lastDown = down;
            lastUp = up;
            Status.Text = "已连接";
            tray.Text = "dit · 已连接";
            Dot.Fill = (Brush)Application.Current.Resources["DitStatusSuccessBrush"];
        }
        catch (Exception)
        {
            if (!closed && current == generation)
            {
                Status.Text = "运行中";
                Dot.Fill = (Brush)Application.Current.Resources["DitStatusWarningBrush"];
            }
        }
        finally { polling = false; }
    }
}
