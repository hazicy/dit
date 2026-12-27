using Dit.Services;
using Microsoft.UI.Xaml.Controls;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class SettingsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool syncing;

    public SettingsPage()
    {
        InitializeComponent();
        SysProxyToggle.Toggled += (_, _) => { if (!syncing) state.SetSystemProxy(SysProxyToggle.IsOn); };
        TunToggle.Toggled += async (_, _) => { if (!syncing) await state.SetTun(TunToggle.IsOn); };
        CloseToTrayToggle.Toggled += (_, _) => { if (!syncing) state.SetCloseToTray(CloseToTrayToggle.IsOn); };
        CopyPortButton.Click += async (_, _) =>
        {
            var pkg = new DataPackage();
            pkg.SetText("http://127.0.0.1:2080");
            Clipboard.SetContent(pkg);
            CopyPortButton.Content = "已复制";
            await Task.Delay(1500);
            CopyPortButton.Content = "复制";
        };

        state.StateChanged += Sync;
        Unloaded += (_, _) => state.StateChanged -= Sync;
        Sync();
    }

    private void Sync()
    {
        syncing = true;
        SysProxyToggle.IsOn = state.SystemProxyEnabled;
        TunToggle.IsOn = state.TunEnabled;
        CloseToTrayToggle.IsOn = state.CloseToTray;
        syncing = false;
    }
}
