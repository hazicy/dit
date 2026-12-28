using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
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
        RuntimeButton.Click += async (_, _) => await RuntimeDialog.Show(this);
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
        AllowLanToggle.Toggled += async (_, _) =>
        {
            if (syncing) return;
            try
            {
                await DitCore.SetAllowLan(AllowLanToggle.IsOn);
                state.Toast(AllowLanToggle.IsOn ? "已开启局域网共享" : "已关闭局域网共享");
            }
            catch (Exception ex)
            {
                Sync();
                state.Toast(ex.Message);
            }
        };
        FlushDnsButton.Click += async (_, _) =>
        {
            FlushDnsButton.IsEnabled = false;
            try
            {
                await DitCore.FlushDns();
                state.Toast("已清空 DNS 与 FakeIP 缓存");
            }
            catch (Exception ex) { state.Toast(ex.Message); }
            finally { Sync(); }
        };

        state.StateChanged += Sync;
        Unloaded += (_, _) => state.StateChanged -= Sync;
        Sync();
    }

    private void Sync()
    {
        syncing = true;
        CloseToTrayToggle.IsOn = state.CloseToTray;
        LaunchAtLoginToggle.IsOn = LaunchAtLogin.IsEnabled();
        var port = state.MixedPort;
        PortInput.Text = port.ToString();
        MixedAddressText.Text = $"http://127.0.0.1:{port}";
        AllowLanToggle.IsOn = DitCore.GetAllowLan();
        var mem = DitCore.KernelMemory();
        KernelMemoryText.Text = mem > 0 ? $"内核内存占用：{TrafficMonitor.FormatBytes(mem)}" : "内核未运行";
        FlushDnsButton.IsEnabled = mem > 0 || state.Running;
        syncing = false;
    }
}
