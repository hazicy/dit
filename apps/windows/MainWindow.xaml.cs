using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using Forms = System.Windows.Forms;

namespace Dit;

public sealed partial class MainWindow : Window
{
    readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(1) };
    readonly Forms.NotifyIcon tray = new() { Icon = System.Drawing.SystemIcons.Application, Text = "dit" };
    readonly Forms.ToolStripMenuItem action = new("连接");
    Node[] nodes = Array.Empty<Node>();
    bool busy, polling, running, closed;
    int generation;
    long lastDown, lastUp, lastTime;

    public MainWindow()
    {
        InitializeComponent();
        AppWindow.Resize(new Windows.Graphics.SizeInt32(1020, 760));
        Nav.SelectionChanged += (_, _) => {
            var page = Nav.MenuItems.IndexOf(Nav.SelectedItem);
            Dashboard.Visibility = PageVisibility(page == 0);
            NodesPage.Visibility = PageVisibility(page == 1);
            Subscriptions.Visibility = PageVisibility(page == 2);
            Heading.Text = page == 1 ? "节点" : page == 2 ? "订阅" : "概览";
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
        action.Click += (_, _) => DispatcherQueue.TryEnqueue(() => ChangeConnection());
        Toggle.Click += (_, _) => ChangeConnection();
        Picker.SelectionChanged += (_, _) => {
            if (Picker.SelectedItem is Node n) DitCore.dit_set_selected_node(n.Id);
            UpdateControls();
        };
        ModePicker.SelectionChanged += (_, _) => {
            if (ModePicker.SelectedItem is ComboBoxItem item && item.Tag is string m)
                DitCore.dit_set_mode(m);
        };
        Nodes.SelectionChanged += (_, _) => { DelayText.Text = ""; UpdateControls(); };
        PingButton.Click += async (_, _) => {
            if (Nodes.SelectedItem is not Node selected) return;
            DelayText.Text = "测速中…";
            var ms = await DitCore.Delay(selected.Id);
            if (!closed) DelayText.Text = ms > 0 ? $"{ms} ms" : "超时";
        };
        Search.TextChanged += (_, _) => Filter();
        Choose.Click += (_, _) => {
            if (Nodes.SelectedItem is not Node selected) return;
            Picker.SelectedItem = selected;
            Nav.SelectedItem = Nav.MenuItems[0];
            if (running) ChangeConnection(true);
        };
        Feeds.SelectionChanged += (_, _) => UpdateControls();
        Refresh.Click += (_, _) => Modify("refresh");
        Remove.Click += async (_, _) => {
            if (Feeds.SelectedItem is not string id) return;
            var dialog = new ContentDialog { XamlRoot = Nav.XamlRoot, Title = $"删除 {id}？",
                Content = "此订阅的所有节点也会删除。", PrimaryButtonText = "删除", CloseButtonText = "取消" };
            if (await dialog.ShowAsync() == ContentDialogResult.Primary && !running) Modify("remove");
        };
        Add.Click += (_, _) => Modify("subscribe");
        Import.Click += (_, _) => Modify("import");
        timer.Tick += async (_, _) => await Sample();
        Closed += (_, _) => {
            closed = true;
            timer.Stop();
            tray.Dispose();
            menu.Dispose();
            SystemProxy.Disable();
            DitCore.dit_disconnect();
        };
        var root = Environment.GetEnvironmentVariable("DIT_HOME") ??
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "dit");
        var binary = Environment.GetEnvironmentVariable("DIT_ENGINE") ?? Path.Combine(AppContext.BaseDirectory,"mihomo.exe");
        if (DitCore.dit_init(binary, root) != 0) throw new InvalidOperationException("无法初始化 dit");
        var savedMode = DitCore.GetMode();
        ModePicker.SelectedItem = ModePicker.Items.OfType<ComboBoxItem>().FirstOrDefault(i => (string?)i.Tag == savedMode) ?? ModePicker.Items[0];
        Modify("list");
    }

    static Visibility PageVisibility(bool value) => value ? Visibility.Visible : Visibility.Collapsed;
    void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    void UpdateControls()
    {
        Picker.IsEnabled = ModePicker.IsEnabled = !busy && !running;
        Toggle.IsEnabled = action.Enabled = !busy && (running || Picker.SelectedItem != null);
        Toggle.Content = action.Text = running ? "断开连接" : "连接";
        Choose.IsEnabled = PingButton.IsEnabled = !busy && Nodes.SelectedItem != null;
        Choose.Content = running ? "切换并重新连接" : "使用所选节点";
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
        catch (Exception e) {
            if (!closed) {
                Notice.Message = e.Message;
                Notice.IsOpen = true;
                if (!running) Status.Text = "未连接";
            }
        }
        finally { busy = false; if (!closed) UpdateControls(); }
    }

    void Filter() => Nodes.ItemsSource = nodes.Where(n =>
        n.ToString().Contains(Search.Text.Trim(), StringComparison.OrdinalIgnoreCase)).ToArray();

    void Modify(string op) => Run(async () => {
        var adding = op is "subscribe" or "import";
        var id = adding ? FeedName.Text.Trim() : Feeds.SelectedItem as string;
        if (adding && nodes.Any(n => n.Subscription == id))
            throw new InvalidOperationException("名称已存在，请更换名称或更新现有订阅。");
        var source = op == "subscribe" ? Source.Password.Trim() : op == "import" ? Links.Text : "";
        var prior = Picker.SelectedItem as Node;
        var savedId = prior?.Id ?? DitCore.dit_selected_node();
        nodes = await DitCore.Request(new { op, id, source });
        if (closed) return;
        Picker.ItemsSource = nodes;
        Picker.SelectedItem = nodes.FirstOrDefault(n => n.Id == savedId) ?? nodes.FirstOrDefault();
        var feeds = nodes.Select(n => n.Subscription).Distinct().ToArray();
        Feeds.ItemsSource = feeds;
        Feeds.SelectedItem = feeds.FirstOrDefault(f => f == id) ?? feeds.FirstOrDefault();
        Filter();
        if (adding) { FeedName.Text = Links.Text = Source.Password = ""; }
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
        Dot.Fill = new SolidColorBrush(Microsoft.UI.Colors.Gray);
        Down.Text = Up.Text = "—";
        DownTotal.Text = UpTotal.Text = "本次 —";
        UpdateControls();
    }

    void ChangeConnection(bool reconnect = false) => Run(async () => {
        if (running) {
            if (await Task.Run(DitCore.dit_disconnect) != 0) throw new InvalidOperationException("断开失败");
            if (closed) return;
            Reset();
            if (!reconnect) return;
        }
        if (Picker.SelectedItem is not Node node) return;
        Status.Text = "正在启动代理…";
        await DitCore.ConnectNode(node.Id);
        if (closed) { DitCore.dit_disconnect(); return; }
        SystemProxy.Enable();
        running = true;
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
        try {
            if (DitCore.dit_active() != 1) {
                Reset();
                Notice.Message = "代理进程已退出，请检查节点配置和端口 2080。";
                Notice.IsOpen = true;
                return;
            }
            var (up, down) = await DitCore.Traffic();
            if (closed || busy || current != generation) return;
            long now = Stopwatch.GetTimestamp();
            if (lastTime != 0) {
                var seconds = Stopwatch.GetElapsedTime(lastTime, now).TotalSeconds;
                Down.Text = Bytes(Math.Max(0, down - lastDown) / seconds) + "/s";
                Up.Text = Bytes(Math.Max(0, up - lastUp) / seconds) + "/s";
            }
            lastTime = now;
            lastDown = down;
            lastUp = up;
            DownTotal.Text = "本次 " + Bytes(down);
            UpTotal.Text = "本次 " + Bytes(up);
            Status.Text = "本地代理已就绪";
            tray.Text = "dit · 本地代理已就绪";
            Dot.Fill = new SolidColorBrush(Microsoft.UI.Colors.MediumSeaGreen);
        }
        catch (Exception) {
            if (!closed && current == generation) {
                Status.Text = "代理进程运行中，统计接口暂不可用";
                Down.Text = Up.Text = "—";
                Dot.Fill = new SolidColorBrush(Microsoft.UI.Colors.Orange);
            }
        }
        finally { polling = false; }
    }
}

