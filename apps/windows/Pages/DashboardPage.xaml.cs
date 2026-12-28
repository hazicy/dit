using Dit.Services;
using System;
using Microsoft.UI.Xaml.Media;
using Windows.Foundation;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class DashboardPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool syncing;

    public DashboardPage()
    {
        InitializeComponent();
        ToggleButton.Click += async (_, _) =>
        {
            if (!state.Running && state.Nodes.Length == 0)
            {
                state.RequestNavigate(NavPage.Subscriptions);
                return;
            }
            await state.ToggleConnection();
        };
        ModeRule.Click += async (_, _) => await state.SetMode("rule");
        ModeGlobal.Click += async (_, _) => await state.SetMode("global");
        ModeDirect.Click += async (_, _) => await state.SetMode("direct");
        QuickSysProxy.Toggled += (_, _) => { if (!syncing) state.SetSystemProxy(QuickSysProxy.IsOn); };
        QuickTun.Toggled += async (_, _) => { if (!syncing) await state.SetTun(QuickTun.IsOn); };
        NodesCardButton.Click += (_, _) => state.RequestNavigate(NavPage.Subscriptions);
        GroupsCardButton.Click += (_, _) => state.RequestNavigate(NavPage.Proxies);
        PortCardButton.Click += (_, _) =>
        {
            var addr = $"http://127.0.0.1:{state.MixedPort}";
            var pkg = new DataPackage();
            pkg.SetText(addr);
            Clipboard.SetContent(pkg);
            state.Toast($"已复制 {addr}");
        };

        state.Traffic.Sampled += AddSample;
        ChartArea.SizeChanged += (_, _) => DrawTraffic();
        state.StateChanged += Sync;
        state.GroupsChanged += Sync;
        ActualThemeChanged += (_, _) => Sync();
        Unloaded += (_, _) =>
        {
            state.Traffic.Sampled -= AddSample;
            state.StateChanged -= Sync;
            state.GroupsChanged -= Sync;
        };
        Sync();
    }

    private readonly (double Down, double Up)[] samples = new (double, double)[40];
    private int sampleCount;

    private void AddSample(double down, double up)
    {
        SyncTraffic();
        Array.Copy(samples, 1, samples, 0, samples.Length - 1);
        samples[^1] = (down, up);
        sampleCount = Math.Min(sampleCount + 1, samples.Length);
        DrawTraffic();
    }

    private void DrawTraffic()
    {
        var width = ChartArea.ActualWidth;
        double peak = 1;
        foreach (var sample in samples)
            peak = Math.Max(peak, Math.Max(sample.Down, sample.Up));

        var down = new PointCollection();
        var up = new PointCollection();
        for (int i = samples.Length - sampleCount; i < samples.Length; i++)
        {
            double x = width * i / (samples.Length - 1);
            down.Add(new Point(x, 34 - 32 * samples[i].Down / peak));
            up.Add(new Point(x, 34 - 32 * samples[i].Up / peak));
        }
        DownloadLine.Points = down;
        UploadLine.Points = up;
        DownloadFill.Points = Area(down);
        UploadFill.Points = Area(up);

        static PointCollection Area(PointCollection line)
        {
            var points = new PointCollection();
            if (line.Count < 2) return points;
            points.Add(new Point(line[0].X, 35));
            foreach (var point in line) points.Add(point);
            points.Add(new Point(line[line.Count - 1].X, 35));
            return points;
        }
    }

    private void SyncTraffic()
    {
        DownloadText.Text = state.Traffic.DownloadSpeed;
        UploadText.Text = state.Traffic.UploadSpeed;
        if (!state.Running && sampleCount > 0)
        {
            sampleCount = 0;
            Array.Clear(samples);
            DrawTraffic();
        }
        ConnectionHint.Text = state.Running ? $"连接时长  {state.Traffic.Duration}     ·     累计流量  {state.Traffic.TotalTraffic}"
            : state.Nodes.Length == 0 ? "请先在订阅页添加节点" : "连接后可查看实时流量";
    }

    private void Sync()
    {
        syncing = true;
        SyncTraffic();
        StatusText.Text = state.StatusText;
        var policy = state.Mode switch { "global" => "全局", "direct" => "直连", _ => "规则" };
        ModeTitle.Text = $"当前策略 · {policy}";
        ModeHint.Text = state.Mode switch
        {
            "global" => "所有请求通过代理转发",
            "direct" => "所有请求直接连接",
            _ => "根据规则选择代理或直连"
        };
        Dot.Fill = ThemeHelper.Brush(this, state.StatusText switch
        {
            "已连接" => "DitStatusSuccessBrush",
            "连接中" or "运行中" => "DitStatusWarningBrush",
            _ => "DitStatusMutedBrush"
        });
        ToggleButton.Content = state.Running ? "断开连接" : state.StatusText == "连接中" ? "连接中…" : state.Nodes.Length == 0 ? "导入订阅" : "连接";
        ToggleButton.Style = state.Running
            ? null
            : (Style)Application.Current.Resources["AccentButtonStyle"];
        ToggleButton.IsEnabled = !state.Busy && !state.SwitchingMode;

        ModeRule.IsEnabled = ModeGlobal.IsEnabled = ModeDirect.IsEnabled = !state.Busy && !state.SwitchingMode;
        ModeRule.IsChecked = state.Mode == "rule";
        ModeGlobal.IsChecked = state.Mode == "global";
        ModeDirect.IsChecked = state.Mode == "direct";
        PortValueText.Text = state.MixedPort.ToString();

        QuickSysProxy.IsOn = state.SystemProxyEnabled;
        QuickTun.IsOn = state.TunEnabled;
        NodeCountText.Text = state.Nodes.Length.ToString();
        GroupCountText.Text = state.Groups.Length.ToString();
        syncing = false;
    }
}
