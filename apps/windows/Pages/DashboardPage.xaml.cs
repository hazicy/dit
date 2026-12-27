using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;

namespace Dit.Pages;

public sealed partial class DashboardPage : UserControl
{
    private readonly AppState state = AppState.Current;

    public DashboardPage()
    {
        InitializeComponent();
        ToggleButton.Click += async (_, _) => await state.ToggleConnection();
        ModeRule.Click += async (_, _) => await state.SetMode("rule");
        ModeGlobal.Click += async (_, _) => await state.SetMode("global");
        ModeDirect.Click += async (_, _) => await state.SetMode("direct");
        QuickSysProxy.Click += (_, _) => state.SetSystemProxy(QuickSysProxy.IsChecked == true);
        QuickTun.Click += async (_, _) => await state.SetTun(QuickTun.IsChecked == true);

        state.StateChanged += Sync;
        Unloaded += (_, _) => state.StateChanged -= Sync;
        Sync();
    }

    private void Sync()
    {
        var res = Application.Current.Resources;
        StatusText.Text = state.StatusText;
        SpeedText.Text = state.SpeedText;
        Dot.Fill = (Brush)res[state.StatusText switch
        {
            "已连接" => "DitStatusSuccessBrush",
            "连接中" or "运行中" => "DitStatusWarningBrush",
            _ => "DitStatusMutedBrush"
        }];
        ToggleButton.Content = state.Running ? "断开" : "连接";
        ToggleButton.IsEnabled = !state.Busy && (state.Running || state.Nodes.Length > 0);

        ModeRule.IsChecked = state.Mode == "rule";
        ModeGlobal.IsChecked = state.Mode == "global";
        ModeDirect.IsChecked = state.Mode == "direct";

        QuickSysProxy.IsChecked = state.SystemProxyEnabled;
        QuickSysProxy.Content = state.SystemProxyEnabled ? "开" : "关";
        QuickTun.IsChecked = state.TunEnabled;
        QuickTun.Content = state.TunEnabled ? "开" : "关";
    }
}
