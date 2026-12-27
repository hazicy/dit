using Microsoft.UI;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using Forms = System.Windows.Forms;

namespace Dit;

internal sealed class NodeCard
{
    public string Name { get; }
    public string Subtitle { get; }
    public string DelayText { get; }
    public SolidColorBrush DelayBrush { get; }

    public NodeCard(string name, Node? node, long? delayMs)
    {
        Name = name;
        Subtitle = node != null ? $"{node.Protocol.ToUpperInvariant()} · {node.Subscription}" : "策略组";
        if (delayMs == null)
        {
            DelayText = "";
            DelayBrush = new SolidColorBrush(Colors.Gray);
        }
        else if (delayMs <= 0)
        {
            DelayText = "超时";
            DelayBrush = new SolidColorBrush(Colors.Gray);
        }
        else
        {
            DelayText = $"{delayMs} ms";
            DelayBrush = new SolidColorBrush(
                delayMs < 150 ? Colors.MediumSeaGreen :
                delayMs < 400 ? Colors.Orange : Colors.IndianRed);
        }
    }
}

public sealed partial class MainWindow : Window
{
    readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(1) };
    readonly Forms.NotifyIcon tray = new() { Icon = System.Drawing.SystemIcons.Application, Text = "dit" };
    readonly Forms.ToolStripMenuItem action = new("连接");

    Node[] nodes = Array.Empty<Node>();
    ProxyGroup[] groups = Array.Empty<ProxyGroup>();
    string activeGroup = "PROXY";
    Dictionary<long, long> delays = new();
    bool busy, polling, running, closed, suppressingSelection;
    int generation;
    long lastDown, lastUp, lastTime;

    public MainWindow()
    {
        InitializeComponent();
        AppWindow.Resize(new Windows.Graphics.SizeInt32(980, 720));

        Nav.SelectionChanged += (_, _) =>
        {
            var page = Nav.MenuItems.IndexOf(Nav.SelectedItem);
            ProxiesPage.Visibility = page == 0 ? Visibility.Visible : Visibility.Collapsed;
            SubscriptionsPage.Visibility = page == 1 ? Visibility.Visible : Visibility.Collapsed;
            SettingsPage.Visibility = page == 2 ? Visibility.Visible : Visibility.Collapsed;
        };
        Nav.SelectedItem = Nav.MenuItems[0];
        Nav.ItemInvoked += (_, e) => { if (e.InvokedItemContainer == HideButton) AppWindow.Hide(); };

        var menu = new Forms.ContextMenuStrip();
        menu.Items.Add("显示 dit", null, (_, _) => ShowMain());
        menu.Items.Add(action);
        menu.Items.Add("退出", null, (_, _) => DispatcherQueue.TryEnqueue(Close));
        tray.ContextMenuStrip = menu;
        tray.DoubleClick += (_, _) => ShowMain();
        tray.Visible = true;

        action.Click += (_, _) => DispatcherQueue.TryEnqueue(ToggleConnection);
        Toggle.Click += (_, _) => ToggleConnection();
        Search.TextChanged += (_, _) => RenderNodes();

        ModePicker.SelectionChanged += async (_, _) =>
        {
            if (ModePicker.SelectedItem is ComboBoxItem item && item.Tag is string m)
            {
                try { await DitCore.SetMode(m); }
                catch (Exception e) { ShowError(e.Message); }
            }
        };

        GroupPicker.SelectionChanged += (_, _) =>
        {
            if (suppressingSelection) return;
            if (GroupPicker.SelectedItem is string g)
            {
                activeGroup = g;
                RenderNodes();
            }
        };

        NodesGrid.ItemClick += async (_, e) =>
        {
            if (suppressingSelection || e.ClickedItem is not NodeCard card) return;
            try
            {
                await DitCore.SelectGroupProxy(activeGroup, card.Name);
                await RefreshGroups();
            }
            catch (Exception ex) { ShowError(ex.Message); }
        };

        PingAllButton.Click += async (_, _) =>
        {
            if (busy || nodes.Length == 0) return;
            PingAllButton.IsEnabled = false;
            PingAllButton.Content = "测速中…";
            try
            {
                delays = await DitCore.TestAllDelays();
                if (!closed) RenderNodes();
            }
            catch (Exception e) { ShowError(e.Message); }
            finally
            {
                if (!closed)
                {
                    PingAllButton.Content = "⚡ 一键测速";
                    PingAllButton.IsEnabled = true;
                }
            }
        };

        Feeds.SelectionChanged += (_, _) => UpdateControls();
        Refresh.Click += (_, _) => Modify("refresh");
        Remove.Click += async (_, _) =>
        {
            if (Feeds.SelectedItem is not string id) return;
            var dialog = new ContentDialog
            {
                XamlRoot = Nav.XamlRoot,
                Title = $"删除 {id}？",
                Content = "此订阅的所有节点也会删除。",
                PrimaryButtonText = "删除",
                CloseButtonText = "取消"
            };
            if (await dialog.ShowAsync() == ContentDialogResult.Primary && !running) Modify("remove");
        };
        Add.Click += (_, _) => Modify("subscribe");
        Import.Click += (_, _) => Modify("import");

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

        var savedMode = DitCore.GetMode();
        ModePicker.SelectedItem = ModePicker.Items.OfType<ComboBoxItem>().FirstOrDefault(i => (string?)i.Tag == savedMode) ?? ModePicker.Items[0];
        suppressingSelection = true;
        TunToggle.IsOn = DitCore.dit_get_tun() == 1;
        suppressingSelection = false;
        SysProxyToggle.Toggled += (_, _) =>
        {
            if (suppressingSelection || !running) return;
            if (SysProxyToggle.IsOn) SystemProxy.Enable();
            else SystemProxy.Disable();
        };
        TunToggle.Toggled += async (_, _) =>
        {
            if (suppressingSelection) return;
            var on = TunToggle.IsOn;
            try
            {
                await DitCore.SetTUN(on);
            }
            catch (Exception e)
            {
                ShowError(e.Message);
                suppressingSelection = true;
                TunToggle.IsOn = !on;
                suppressingSelection = false;
            }
        };
        Modify("list");
    }

    void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    void ShowError(string msg)
    {
        if (closed) return;
        Notice.Message = msg;
        Notice.IsOpen = true;
    }

    void UpdateControls()
    {
        Toggle.IsEnabled = action.Enabled = !busy && (running || nodes.Length > 0);
        Toggle.Content = action.Text = running ? "断开" : "连接";
        Add.IsEnabled = Import.IsEnabled = !busy && !running;
        Refresh.IsEnabled = Remove.IsEnabled = !busy && !running && Feeds.SelectedItem != null;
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

    async Task RefreshGroups()
    {
        groups = await DitCore.Groups();
        if (closed) return;
        suppressingSelection = true;
        var names = groups.Select(g => g.name).ToArray();
        GroupPicker.ItemsSource = names;
        if (!names.Contains(activeGroup)) activeGroup = names.FirstOrDefault() ?? "PROXY";
        GroupPicker.SelectedItem = activeGroup;
        suppressingSelection = false;
        RenderNodes();
    }

    void RenderNodes()
    {
        var grp = groups.FirstOrDefault(g => g.name == activeGroup);
        if (grp == null)
        {
            NodesGrid.ItemsSource = Array.Empty<NodeCard>();
            return;
        }
        var nodeByName = new Dictionary<string, Node>(StringComparer.Ordinal);
        foreach (var n in nodes) nodeByName.TryAdd(n.Name, n);

        var query = Search.Text.Trim();
        var cards = grp.proxies
            .Where(name => string.IsNullOrEmpty(query) || name.Contains(query, StringComparison.OrdinalIgnoreCase))
            .Select(name =>
            {
                nodeByName.TryGetValue(name, out var node);
                long? ms = node != null && delays.TryGetValue(node.Id, out var d) ? d : null;
                return new NodeCard(name, node, ms);
            })
            .ToArray();

        suppressingSelection = true;
        NodesGrid.ItemsSource = cards;
        NodesGrid.SelectedItem = cards.FirstOrDefault(c => c.Name == grp.now);
        suppressingSelection = false;
    }

    void Modify(string op) => Run(async () =>
    {
        var adding = op is "subscribe" or "import";
        var id = adding ? FeedName.Text.Trim() : Feeds.SelectedItem as string;
        if (adding && nodes.Any(n => n.Subscription == id))
            throw new InvalidOperationException("名称已存在，请更换名称或更新现有订阅。");
        var source = op == "subscribe" ? Source.Text.Trim() : op == "import" ? Links.Text : "";
        nodes = await DitCore.Request(new { op, id, source });
        if (closed) return;
        var feeds = nodes.Select(n => n.Subscription).Distinct().ToArray();
        Feeds.ItemsSource = feeds;
        Feeds.SelectedItem = feeds.FirstOrDefault(f => f == id) ?? feeds.FirstOrDefault();
        await RefreshGroups();
        if (adding) { FeedName.Text = Links.Text = Source.Text = ""; }
    });

    void Reset()
    {
        generation++;
        timer.Stop();
        running = false;
        SystemProxy.Disable();
        lastTime = 0;
        Status.Text = "未连接";
        tray.Text = "dit · 未连接";
        Dot.Fill = new SolidColorBrush(Colors.Gray);
        SpeedLine.Text = "↓ —   ↑ —   ·   本次 — / —";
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
        Status.Text = "正在启动…";
        await DitCore.ConnectAll();
        if (closed) { DitCore.dit_disconnect(); return; }
        if (SysProxyToggle.IsOn) SystemProxy.Enable();
        running = true;
        await RefreshGroups();
        timer.Start();
    });

    static string Bytes(double bytes)
    {
        var units = new[] { "B", "KiB", "MiB", "GiB", "TiB" };
        int i = 0;
        while (bytes >= 1024 && i < units.Length - 1) { bytes /= 1024; i++; }
        return $"{bytes:0.#} {units[i]}";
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
                ShowError("代理进程已退出，请检查节点配置和端口 2080。");
                return;
            }
            var (up, down) = await DitCore.Traffic();
            if (closed || busy || current != generation) return;
            long now = Stopwatch.GetTimestamp();
            string downRate = "—", upRate = "—";
            if (lastTime != 0)
            {
                var seconds = Stopwatch.GetElapsedTime(lastTime, now).TotalSeconds;
                downRate = Bytes(Math.Max(0, down - lastDown) / seconds) + "/s";
                upRate = Bytes(Math.Max(0, up - lastUp) / seconds) + "/s";
            }
            lastTime = now;
            lastDown = down;
            lastUp = up;
            SpeedLine.Text = $"↓ {downRate}   ↑ {upRate}   ·   本次 {Bytes(down)} / {Bytes(up)}";
            Status.Text = "已连接";
            tray.Text = "dit · 已连接";
            Dot.Fill = new SolidColorBrush(Colors.MediumSeaGreen);
        }
        catch (Exception)
        {
            if (!closed && current == generation)
            {
                Status.Text = "运行中";
                Dot.Fill = new SolidColorBrush(Colors.Orange);
            }
        }
        finally { polling = false; }
    }
}
