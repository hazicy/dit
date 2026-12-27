using Dit.Services;
using System;
using Microsoft.UI.Xaml.Media;
using Windows.Foundation;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class DashboardPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool syncing;

    public DashboardPage()
    {
        InitializeComponent();
        ToggleButton.Click += async (_, _) => await state.ToggleConnection();
        ModeRule.Click += async (_, _) => await state.SetMode("rule");
        ModeGlobal.Click += async (_, _) => await state.SetMode("global");
        ModeDirect.Click += async (_, _) => await state.SetMode("direct");
        QuickSysProxy.Toggled += (_, _) => { if (!syncing) state.SetSystemProxy(QuickSysProxy.IsOn); };
        QuickTun.Toggled += async (_, _) => { if (!syncing) await state.SetTun(QuickTun.IsOn); };
        NodesCardButton.Click += (_, _) => state.RequestNavigate(2);
        GroupsCardButton.Click += (_, _) => state.RequestNavigate(1);
        PortCardButton.Click += async (_, _) =>
        {
            var pkg = new DataPackage();
            pkg.SetText("http://127.0.0.1:2080");
            Clipboard.SetContent(pkg);
            PortLabelText.Text = "监听端口 · 已复制";
            await Task.Delay(1500);
            PortLabelText.Text = "监听端口";
        };

        state.TrafficSampled += AddSample;
        ChartArea.SizeChanged += (_, _) => DrawTraffic();
        state.StateChanged += Sync;
        state.GroupsChanged += Sync;
        ActualThemeChanged += (_, _) => Sync();
        Unloaded += (_, _) =>
        {
            state.TrafficSampled -= AddSample;
            state.StateChanged -= Sync;
            state.GroupsChanged -= Sync;
        };
        Sync();
    }

    private readonly (double Down, double Up)[] samples = new (double, double)[40];
    private int sampleCount;

    private void AddSample(double down, double up)
    {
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
    }

    private void Sync()
    {
        syncing = true;
        StatusText.Text = state.StatusText;
        DownloadText.Text = state.DownloadSpeed;
        UploadText.Text = state.UploadSpeed;
        if (!state.Running && sampleCount > 0)
        {
            sampleCount = 0;
            Array.Clear(samples);
            DrawTraffic();
        }
        ConnectionHint.Text = state.Running ? "混合代理 · 127.0.0.1:2080"
            : state.Nodes.Length == 0 ? "请先在订阅页添加节点" : "连接后可查看实时流量";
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
        ToggleButton.Content = state.Running ? "断开" : "连接";
        ToggleButton.Style = state.Running
            ? null
            : (Style)Application.Current.Resources["AccentButtonStyle"];
        ToggleButton.IsEnabled = !state.Busy && (state.Running || state.Nodes.Length > 0);

        ModeRule.IsChecked = state.Mode == "rule";
        ModeGlobal.IsChecked = state.Mode == "global";
        ModeDirect.IsChecked = state.Mode == "direct";

        QuickSysProxy.IsOn = state.SystemProxyEnabled;
        QuickTun.IsOn = state.TunEnabled;
        NodeCountText.Text = state.Nodes.Length.ToString();
        GroupCountText.Text = state.Groups.Length.ToString();
        syncing = false;
    }
}
