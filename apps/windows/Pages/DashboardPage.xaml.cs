using Dit.Services;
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

        state.StateChanged += Sync;
        state.GroupsChanged += Sync;
        ActualThemeChanged += (_, _) => Sync();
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
        StatusText.Text = state.StatusText;
        SpeedText.Text = state.SpeedText;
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
