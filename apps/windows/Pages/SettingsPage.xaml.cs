using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class SettingsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool syncing;
    private bool applying;
    private string dnsBaseline = "";
    private int revision;

    public SettingsPage()
    {
        InitializeComponent();
        TunStackBox.ItemsSource = new[] { "mixed", "system", "gvisor" };
        LogLevelBox.ItemsSource = new[] { "debug", "info", "warning", "error", "silent" };

        ManageServiceButton.Click += async (_, _) =>
        {
            if (KernelHost.Installed)
            {
                var dialog = new ContentDialog
                {
                    Title = "卸载 TUN 后台服务？",
                    Content = "卸载将关闭 TUN 模式，再次使用时需要重新安装。",
                    PrimaryButtonText = "卸载",
                    CloseButtonText = "取消",
                    DefaultButton = ContentDialogButton.Close,
                    XamlRoot = XamlRoot
                };
                if (await dialog.ShowAsync() != ContentDialogResult.Primary) return;
            }
            await state.ManageService();
        };
        ShowBypass(state.Bypass);
        ResetBypass.Click += (_, _) => ShowBypass(ProxyBypass.Default);
        SaveBypass.Click += (_, _) =>
        {
            try
            {
                state.SetBypass(ProxyBypass.Parse(BypassLanToggle.IsOn, BypassInput.Text));
                ShowBypass(state.Bypass);
                state.Toast("代理绕过设置已保存");
            }
            catch (Exception ex) { state.Toast(ex.Message); }
        };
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
                RefreshAddresses();
                state.Toast(AllowLanToggle.IsOn ? "已开启局域网共享" : "已关闭局域网共享");
            }
            catch (Exception ex)
            {
                Sync();
                state.Toast(ex.Message);
            }
        };

        TunStackBox.SelectionChanged += async (_, _) =>
        {
            if (!syncing && TunStackBox.SelectedItem is string stack)
                await ApplyOverride(new RtOverrides(Stack: stack), $"TUN 协议栈已切换为 {stack}");
        };
        SaveMtuButton.Click += async (_, _) =>
        {
            if (double.IsNaN(TunMtuBox.Value)) return;
            await ApplyOverride(new RtOverrides(MTU: checked((int)TunMtuBox.Value)), "TUN MTU 已更新");
        };

        TcpConcurrentToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(TCP: TcpConcurrentToggle.IsOn), "TCP 并发设置已保存"); };
        UnifiedDelayToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(Unified: UnifiedDelayToggle.IsOn), "统一延迟设置已保存"); };
        LogLevelBox.SelectionChanged += async (_, _) =>
        {
            if (!syncing && LogLevelBox.SelectedItem is string level)
                await ApplyOverride(new RtOverrides(Log: level), $"日志等级已切换为 {level}");
        };
        SaveTestUrlButton.Click += async (_, _) =>
        {
            var url = TestUrlInput.Text.Trim();
            if (!Uri.TryCreate(url, UriKind.Absolute, out var parsed) ||
                (parsed.Scheme != Uri.UriSchemeHttp && parsed.Scheme != Uri.UriSchemeHttps) ||
                string.IsNullOrEmpty(parsed.Host))
            {
                state.Toast("请输入有效的 HTTP/HTTPS 测速地址");
                return;
            }
            await ApplyOverride(new RtOverrides(TestURL: url), "测速地址已保存");
        };

        DnsEnableToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(DNS: DnsEnableToggle.IsOn), "内置 DNS 设置已保存"); };
        DnsIpv6Toggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(IPv6: DnsIpv6Toggle.IsOn), "DNS IPv6 设置已保存"); };
        FakeIpToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(Fake: FakeIpToggle.IsOn), "FakeIP 设置已保存"); };
        SnifferToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(Sniffer: SnifferToggle.IsOn), "域名嗅探设置已保存"); };
        OverrideDestToggle.Toggled += async (_, _) => { if (!syncing) await ApplyOverride(new RtOverrides(Override: OverrideDestToggle.IsOn), "覆盖目标设置已保存"); };

        SaveDnsServersButton.Click += async (_, _) =>
        {
            var servers = DnsServersInput.Text.Split(',', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries);
            if (servers.Length == 0) { state.Toast("请输入至少一个 DNS 地址"); return; }
            await ApplyOverride(new RtOverrides(Servers: servers), "上游 DNS 已更新");
        };

        DnsLookupInput.QuerySubmitted += async (_, _) => await RunDnsLookupAsync();

        FlushDnsButton.Click += async (_, _) => await RunAction(FlushDnsButton, () => RuntimeApi.ClearDNS(), "已清空 DNS 缓存");
        ClearFakeIpButton.Click += async (_, _) => await RunAction(ClearFakeIpButton, () => RuntimeApi.ClearFakeIP(), "已清空 FakeIP 映射");
        FreeMemoryButton.Click += async (_, _) =>
        {
            FreeMemoryButton.IsEnabled = false;
            try
            {
                var mem = await RuntimeApi.FreeMemory();
                KernelMemoryText.Text = mem > 0 ? $"内核内存占用：{TrafficMonitor.FormatBytes(mem)}" : "内核未运行";
                state.Toast("已触发内存回收");
            }
            catch (Exception ex) { state.Toast(ex.Message); }
            finally { Sync(); }
        };
        UpdateGeoIpButton.Click += async (_, _) => await RunAction(UpdateGeoIpButton, () => RuntimeApi.UpdateGeoIP(), "GeoIP / MMDB 已更新");
        UpdateGeoSiteButton.Click += async (_, _) => await RunAction(UpdateGeoSiteButton, () => RuntimeApi.UpdateGeoSite(), "GeoSite 已更新");
        UpdateProvidersButton.Click += async (_, _) => await RunAction(UpdateProvidersButton, () => DitCore.UpdateProviders(), "已更新全部外部提供者");

        Loaded += (_, _) =>
        {
            state.StateChanged += Sync;
            NetworkChange.NetworkAddressChanged += OnNetworkChanged;
            Sync();
        };
        Unloaded += (_, _) =>
        {
            state.StateChanged -= Sync;
            NetworkChange.NetworkAddressChanged -= OnNetworkChanged;
            revision++;
        };
    }

    private void ShowBypass(ProxyBypass bypass)
    {
        BypassLanToggle.IsOn = bypass.BypassLAN;
        BypassInput.Text = string.Join(Environment.NewLine, bypass.Entries);
    }

    private void OnNetworkChanged(object? sender, EventArgs e) =>
        DispatcherQueue.TryEnqueue(() => { if (IsLoaded) RefreshAddresses(); });

    private void RefreshAddresses()
    {
        LanAddresses.Children.Clear();
        LanAddresses.Visibility = Visibility.Collapsed;
        if (!AllowLanToggle.IsOn) return;
        try
        {
            var addresses = NetworkInterface.GetAllNetworkInterfaces()
                .Where(n => n.OperationalStatus == OperationalStatus.Up &&
                    n.NetworkInterfaceType is NetworkInterfaceType.Ethernet or NetworkInterfaceType.Wireless80211)
                .SelectMany(n => n.GetIPProperties().UnicastAddresses)
                .Where(a => a.Address.AddressFamily == AddressFamily.InterNetwork && !IPAddress.IsLoopback(a.Address))
                .Select(a => a.Address.ToString()).Where(ip => !ip.StartsWith("169.254.")).Distinct().Order();
            var port = state.MixedPort;
            foreach (var ip in addresses)
            {
                var address = $"http://{ip}:{port}";
                var copy = new Button { Content = $"复制局域网地址  {address}" };
                copy.Click += (_, _) =>
                {
                    var data = new DataPackage();
                    data.SetText(address);
                    Clipboard.SetContent(data);
                    state.Toast("局域网地址已复制");
                };
                LanAddresses.Children.Add(copy);
            }
            if (LanAddresses.Children.Count > 0) LanAddresses.Visibility = Visibility.Visible;
        }
        catch (NetworkInformationException) { /* Network adapter was removed. */ }
    }

    private async Task ApplyOverride(RtOverrides patch, string okToast)
    {
        if (applying) return;
        applying = true;
        revision++;
        try
        {
            var next = await RuntimeApi.Apply(patch);
            if (patch.Servers != null) dnsBaseline = DnsServersInput.Text;
            ApplyRuntimeState(next);
            state.Toast(okToast);
        }
        catch (Exception ex)
        {
            state.Toast(ex.Message);
            await RefreshRuntime();
        }
        finally { applying = false; }
    }

    private async Task RunAction(Button btn, Func<Task> work, string okToast)
    {
        btn.IsEnabled = false;
        try
        {
            await work();
            state.Toast(okToast);
        }
        catch (Exception ex) { state.Toast(ex.Message); }
        finally { Sync(); }
    }

    private void Sync()
    {
        syncing = true;
        var installed = KernelHost.Installed;
        ManageServiceButton.Content = installed ? "卸载" : "安装";
        ManageServiceButton.IsEnabled = !state.Running && !state.Busy && !state.SwitchingMode;
        ServiceSummary.Text = installed
            ? "已安装 · 断开连接后可卸载，卸载将关闭 TUN 模式"
            : "首次使用 TUN 时需授权安装，之后切换无需重复授权";
        CloseToTrayToggle.IsOn = state.CloseToTray;
        LaunchAtLoginToggle.IsOn = LaunchAtLogin.IsEnabled();
        var port = state.MixedPort;
        if (PortInput.FocusState == FocusState.Unfocused) PortInput.Text = port.ToString();
        MixedAddressText.Text = $"http://127.0.0.1:{port}";
        AllowLanToggle.IsOn = DitCore.GetAllowLan();
        RefreshAddresses();
        revision++;
        syncing = false;
        _ = SyncRuntimeAsync(revision);
    }

    private void ApplyOnlineState(bool online)
    {
        if (!online) KernelMemoryText.Text = "内核未运行";
        FlushDnsButton.IsEnabled = ClearFakeIpButton.IsEnabled = FreeMemoryButton.IsEnabled =
            UpdateGeoIpButton.IsEnabled = UpdateGeoSiteButton.IsEnabled = UpdateProvidersButton.IsEnabled = online;
        TcpConcurrentToggle.IsEnabled = UnifiedDelayToggle.IsEnabled = LogLevelBox.IsEnabled =
            TestUrlInput.IsEnabled = SaveTestUrlButton.IsEnabled = online;
        TunStackBox.IsEnabled = TunMtuBox.IsEnabled = SaveMtuButton.IsEnabled = online;
        DnsExpander.IsEnabled = online;
        OfflineInfoBar.Visibility = online ? Visibility.Collapsed : Visibility.Visible;
        if (!online)
        {
            TunSummaryText.Text = "启动内核后可调整";
            DnsSummaryText.Text = "启动内核后可配置";
        }
    }

    private async Task SyncRuntimeAsync(int current)
    {
        var online = state.Running || await Task.Run(DitCore.Active);
        if (current != revision) return;
        ApplyOnlineState(online);
        if (online && !applying) await RefreshRuntime();
    }

    private async Task RefreshRuntime()
    {
        try
        {
            var current = ++revision;
            var inspect = RuntimeApi.Inspect();
            var memory = RuntimeApi.Memory();
            await Task.WhenAll(inspect, memory);
            if (current != revision) return;
            var r = await inspect;
            KernelMemoryText.Text = $"内核内存占用：{TrafficMonitor.FormatBytes(await memory)}";
            ApplyRuntimeState(r);
        }
        catch { }
    }

    private void ApplyRuntimeState(RtRuntime r)
    {
        // DNS and performance settings are available even with TUN off.
        var stack = r.Stack is "mixed" or "system" or "gvisor" ? r.Stack : "mixed";
        var mtu = r.MTU >= 1280 ? r.MTU : 1500;
        syncing = true;
        TcpConcurrentToggle.IsOn = r.TCP;
        UnifiedDelayToggle.IsOn = r.Unified;
        LogLevelBox.SelectedItem = r.Log;
        if (TestUrlInput.FocusState == FocusState.Unfocused) TestUrlInput.Text = r.TestURL;
        TunStackBox.SelectedItem = stack;
        TunMtuBox.Value = mtu;
        TunStackBox.IsEnabled = TunMtuBox.IsEnabled = SaveMtuButton.IsEnabled = !r.VPN;
        TunSummaryText.Text = r.VPN ? "系统 VPN 管理隧道参数" : $"MTU {mtu} · 协议栈 {stack}";
        var upstreams = r.Upstreams ?? Array.Empty<string>();
        DnsSummaryText.Text = $"{r.DNSMode} · {upstreams.Length} 个上游 · {r.FakeRange}";
        if (DnsServersInput.Text == dnsBaseline)
            DnsServersInput.Text = dnsBaseline = string.Join(", ", upstreams);
        DnsEnableToggle.IsOn = r.DNS;
        DnsIpv6Toggle.IsOn = r.IPv6;
        FakeIpToggle.IsOn = r.Fake;
        SnifferToggle.IsOn = r.Sniffer;
        OverrideDestToggle.IsOn = r.Override;
        syncing = false;
    }

    private async Task RunDnsLookupAsync()
    {
        var query = DnsLookupInput.Text.Trim();
        if (string.IsNullOrEmpty(query)) return;
        DnsLookupInput.IsEnabled = false;
        DnsLookupResult.Visibility = Visibility.Visible;
        DnsLookupResult.Text = "查询中…";
        try
        {
            DnsLookupResult.Text = IPAddress.TryParse(query, out _)
                ? await RuntimeApi.Reverse(query)
                : string.Join("\n", (await RuntimeApi.Resolve(query)).Select(a => $"{a.Kind}  {a.Result} · {a.Millis} ms"));
        }
        catch (Exception ex) { DnsLookupResult.Text = ex.Message; }
        finally { DnsLookupInput.IsEnabled = true; }
    }
}
