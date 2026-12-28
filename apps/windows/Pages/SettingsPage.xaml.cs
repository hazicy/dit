using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Net;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class SettingsPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private bool syncing;
    private bool applying;

    public SettingsPage()
    {
        InitializeComponent();
        TunStackBox.ItemsSource = new[] { "mixed", "system", "gvisor" };
        LogLevelBox.ItemsSource = new[] { "debug", "info", "warning", "error", "silent" };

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
            if (string.IsNullOrEmpty(url)) return;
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

        state.StateChanged += Sync;
        Unloaded += (_, _) => state.StateChanged -= Sync;
        Sync();
    }

    private async Task ApplyOverride(RtOverrides patch, string okToast)
    {
        if (applying) return;
        applying = true;
        try
        {
            var next = await RuntimeApi.Apply(patch);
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
        CloseToTrayToggle.IsOn = state.CloseToTray;
        LaunchAtLoginToggle.IsOn = LaunchAtLogin.IsEnabled();
        var port = state.MixedPort;
        if (PortInput.FocusState == FocusState.Unfocused) PortInput.Text = port.ToString();
        MixedAddressText.Text = $"http://127.0.0.1:{port}";
        AllowLanToggle.IsOn = DitCore.GetAllowLan();
        var mem = DitCore.KernelMemory();
        var online = mem > 0 || state.Running;
        KernelMemoryText.Text = mem > 0 ? $"内核内存占用：{TrafficMonitor.FormatBytes(mem)}" : "内核未运行";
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
        syncing = false;
        if (online) _ = RefreshRuntime();
    }

    private async Task RefreshRuntime()
    {
        try
        {
            var r = await RuntimeApi.Inspect();
            ApplyRuntimeState(r);
        }
        catch { }
    }

    private void ApplyRuntimeState(RtRuntime r)
    {
        if (r.MTU <= 0 || string.IsNullOrEmpty(r.Stack) || r.Stack == "mips")
        {
            TunSummaryText.Text = "启动内核后可调整";
            DnsSummaryText.Text = "启动内核后可配置";
            return;
        }
        syncing = true;
        TcpConcurrentToggle.IsOn = r.TCP;
        UnifiedDelayToggle.IsOn = r.Unified;
        LogLevelBox.SelectedItem = r.Log;
        if (TestUrlInput.FocusState == FocusState.Unfocused) TestUrlInput.Text = r.TestURL;
        TunStackBox.SelectedItem = r.Stack;
        TunMtuBox.Value = r.MTU >= 1280 ? r.MTU : 1500;
        TunStackBox.IsEnabled = TunMtuBox.IsEnabled = SaveMtuButton.IsEnabled = !r.VPN;
        TunSummaryText.Text = r.VPN ? "系统 VPN 管理隧道参数" : $"当前 MTU {r.MTU} · 协议栈 {r.Stack}";
        DnsSummaryText.Text = $"{r.DNSMode} · {r.Servers} 个上游 · {r.FakeRange}";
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
