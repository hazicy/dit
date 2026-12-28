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
        LaunchAtLoginToggle.Toggled += (_, _) =>
        {
            if (syncing) return;
            try
            {
                LaunchAtLogin.SetEnabled(LaunchAtLoginToggle.IsOn);
                state.Toast(LaunchAtLoginToggle.IsOn ? "已开启开机自启" : "已关闭开机自启");
            }
            catch
            {
                Sync();
                state.Toast("设置开机自启失败");
            }
        };
        AutoUpdateCombo.SelectionChanged += async (_, _) =>
        {
            if (syncing || AutoUpdateCombo.SelectedItem is not ComboBoxItem item) return;
            if (!int.TryParse(item.Tag?.ToString(), out var hours)) return;
            try
            {
                await DitCore.SetAutoUpdateHours(hours);
                AutoUpdateHint.Text = hours > 0 ? $"每 {hours} 小时后台更新远程订阅" : "仅手动更新订阅";
                state.Toast(hours > 0 ? $"已开启每 {hours} 小时自动更新订阅" : "已关闭订阅自动更新");
            }
            catch
            {
                Sync();
                state.Toast("设置订阅自动更新失败");
            }
        };
        SavePortButton.Click += async (_, _) =>
        {
            if (!int.TryParse(PortInput.Text?.Trim(), out var port) || port < 1024 || port > 65535)
            {
                state.Toast("请输入有效端口号（1024–65535）");
                return;
            }
            try
            {
                await state.SetMixedPort(port);
                state.Toast($"混合监听端口已更新为 {port}");
            }
            catch
            {
                Sync();
                state.Toast("更新混合监听端口失败");
            }
        };
        CopyPortButton.Click += async (_, _) =>
        {
            var pkg = new DataPackage();
            pkg.SetText(MixedAddressText.Text);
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
        LaunchAtLoginToggle.IsOn = LaunchAtLogin.IsEnabled();
        var hours = DitCore.GetAutoUpdateHours();
        AutoUpdateHint.Text = hours > 0 ? $"每 {hours} 小时后台更新远程订阅" : "仅手动更新订阅";
        foreach (var obj in AutoUpdateCombo.Items)
        {
            if (obj is ComboBoxItem item && item.Tag?.ToString() == hours.ToString())
            {
                AutoUpdateCombo.SelectedItem = item;
                break;
            }
        }
        var port = state.MixedPort;
        PortInput.Text = port.ToString();
        SysProxyAddressText.Text = $"127.0.0.1:{port}";
        MixedAddressText.Text = $"http://127.0.0.1:{port}";
        syncing = false;
    }
}
