using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;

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
        syncing = true;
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

        QuickSysProxy.IsOn = state.SystemProxyEnabled;
        QuickTun.IsOn = state.TunEnabled;
        NodeCountText.Text = state.Nodes.Length.ToString();
        GroupCountText.Text = state.Groups.Length.ToString();
        syncing = false;
    }
}
