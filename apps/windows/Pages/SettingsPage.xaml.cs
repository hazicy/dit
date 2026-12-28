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
        OpenLogsButton.Click += (_, _) => state.RequestNavigate(NavPage.Logs);
        OpenRulesButton.Click += async (_, _) => await ShowRulesDialog();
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
        UpdateProvidersButton.Click += async (_, _) =>
        {
            UpdateProvidersButton.IsEnabled = false;
            try
            {
                await DitCore.UpdateProviders();
                state.Toast("已更新全部外部 Provider");
            }
            catch (Exception ex) { state.Toast(ex.Message); }
            finally { Sync(); }
        };

        state.StateChanged += Sync;
        Unloaded += (_, _) => state.StateChanged -= Sync;
        Sync();
    }

    private async Task ShowRulesDialog()
    {
        var rules = await DitCore.Rules();
        var searchBox = new TextBox { PlaceholderText = $"搜索 {rules.Length} 条规则（类型、域名或策略）" };
        var listView = new ListView
        {
            Height = 360,
            SelectionMode = ListViewSelectionMode.None,
        };
        void Render(string query)
        {
            var q = query.Trim();
            var filtered = string.IsNullOrEmpty(q)
                ? rules.Take(300)
                : rules.Where(r =>
                    r.Type.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                    r.Payload.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                    r.Proxy.Contains(q, StringComparison.OrdinalIgnoreCase)).Take(300);
            listView.ItemsSource = filtered
                .Select(r => string.IsNullOrEmpty(r.Payload) ? $"{r.Type}  →  {r.Proxy}" : $"{r.Type}  {r.Payload}  →  {r.Proxy}")
                .ToArray();
        }
        searchBox.TextChanged += (_, _) => Render(searchBox.Text);
        Render("");

        var panel = new StackPanel { Spacing = 10, Width = 520 };
        panel.Children.Add(searchBox);
        panel.Children.Add(listView);

        var dialog = new ContentDialog
        {
            XamlRoot = XamlRoot,
            Title = $"分流规则（共 {rules.Length} 条）",
            Content = panel,
            CloseButtonText = "关闭"
        };
        await dialog.ShowAsync();
    }

    private void Sync()
    {
        syncing = true;
        CloseToTrayToggle.IsOn = state.CloseToTray;
        LaunchAtLoginToggle.IsOn = LaunchAtLogin.IsEnabled();
        var port = state.MixedPort;
        PortInput.Text = port.ToString();
        MixedAddressText.Text = $"http://127.0.0.1:{port}";
        var mem = DitCore.KernelMemory();
        KernelMemoryText.Text = mem > 0 ? $"内核内存占用：{TrafficMonitor.FormatBytes(mem)}" : "内核未运行";
        OpenRulesButton.IsEnabled = FlushDnsButton.IsEnabled = UpdateProvidersButton.IsEnabled = mem > 0 || state.Running;
        syncing = false;
    }
}
