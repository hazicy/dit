using Microsoft.UI.Dispatching;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Media;
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal enum NavPage
{
    Dashboard = 0,
    Proxies = 1,
    Connections = 2,
    Rules = 3,
    Logs = 4,
    Subscriptions = 5,
    Settings = 6
}

internal static class ThemeHelper
{
    public static Brush Brush(FrameworkElement? element, string key)
    {
        var isLight = element != null
            ? element.ActualTheme == ElementTheme.Light
            : Application.Current.RequestedTheme == ApplicationTheme.Light;
        var dictKey = isLight ? "Light" : "Default";
        foreach (var merged in Application.Current.Resources.MergedDictionaries)
        {
            if (merged.ThemeDictionaries.TryGetValue(dictKey, out var tdObj) &&
                tdObj is ResourceDictionary td &&
                td.TryGetValue(key, out var val) &&
                val is Brush b)
                return b;
        }
        if (Application.Current.Resources.TryGetValue(key, out var fallback) && fallback is Brush fb)
            return fb;
        return new SolidColorBrush();
    }
}

internal sealed class AppState
{
    public static AppState Current { get; } = new();

    public event Action<string>? Notification;
    public void Toast(string text) => Dispatch(() => Notification?.Invoke(text));
    public SubscriptionService Subscriptions { get; } = new();
    public bool SwitchingMode { get; private set; }
    public bool UpdatingSubscriptions { get; private set; }
    public TrafficMonitor Traffic { get; } = new();
    public event Action? StateChanged;
    public event Action? GroupsChanged;
    public event Action? ConnectionsChanged;
    public event Action<string>? ErrorOccurred;
    public event Action<NavPage>? NavigationRequested;

    public Node[] Nodes => Subscriptions.Nodes;
    public ProxyGroup[] Groups { get; private set; } = Array.Empty<ProxyGroup>();
    public ConnectionInfo[] Connections { get; private set; } = Array.Empty<ConnectionInfo>();
    public DelayTestService DelayTests { get; } = new(DitCore.TestProxyDelay);

    public bool Busy { get; private set; }
    public bool Running { get; private set; }
    public bool SystemProxyEnabled { get; private set; } = true;
    public bool TunEnabled { get; private set; }
    public bool CloseToTray { get; private set; } = true;
    public string Mode { get; private set; } = "rule";
    public string StatusText { get; private set; } = "未连接";

    private DispatcherQueue? dispatcher;
    private bool initialized, closed;
    private int generation;

    private AppState() { }

    public void RequestNavigate(NavPage page) => Dispatch(() => NavigationRequested?.Invoke(page));

    public void Initialize(DispatcherQueue uiDispatcher)
    {
        if (initialized) return;
        dispatcher = uiDispatcher;
        var root = Environment.GetEnvironmentVariable("DIT_HOME") ??
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "dit");
        if (DitCore.dit_init(root) != 0)
            throw new InvalidOperationException("无法初始化 dit");

        Mode = DitCore.GetMode();
        TunEnabled = DitCore.GetTun();
        SystemProxyEnabled = DitCore.GetSetting("system_proxy", "1") == "1";
        CloseToTray = DitCore.GetSetting("close_to_tray", "1") == "1";
        initialized = true;
    }

    public void Shutdown()
    {
        closed = true;
        DelayTests.Reset();
        SystemProxy.Disable();
        DitCore.dit_shutdown();
    }

    public async Task ToggleConnection()
    {
        if (Busy || SwitchingMode || closed) return;
        Busy = true;
        NotifyState();
        try
        {
            if (Running)
            {
                await DitCore.Pause();
                if (!closed) Reset();
                return;
            }
            if (Nodes.Length == 0) return;
            StatusText = "连接中";
            NotifyState();
            await DitCore.ConnectAll();
            if (closed) { DitCore.DisconnectSync(); return; }
            if (SystemProxyEnabled) SystemProxy.Enable($"127.0.0.1:{MixedPort}");
            Traffic.Reset();
            Running = true;
            StatusText = "已连接";
            try
            {
                var (up, down) = await DitCore.Traffic();
                if (closed) return;
                Traffic.Record(up, down, Stopwatch.GetTimestamp());
            }
            catch { /* The first successful poll will set the baseline. */ }
            if (closed) return;
            _ = WatchTraffic(generation);
            await RefreshGroups();
        }
        catch (Exception e)
        {
            if (!Running) StatusText = "未连接";
            EmitError(e.Message);
        }
        finally
        {
            Busy = false;
            NotifyState();
            NotifyGroups();
        }
    }

    public async Task SetMode(string mode)
    {
        if (closed || Busy || SwitchingMode || mode == Mode) { NotifyState(); return; }
        SwitchingMode = true;
        NotifyState();
        try
        {
            await DitCore.SetMode(mode);
            if (!closed) await RefreshGroups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            SwitchingMode = false;
            if (!closed) Mode = DitCore.GetMode();
            NotifyState();
        }
    }

    public int MixedPort => DitCore.GetMixedPort();

    public async Task SetMixedPort(int port)
    {
        await DitCore.SetMixedPort(port);
        if (Running && SystemProxyEnabled)
            SystemProxy.Enable($"127.0.0.1:{port}");
        NotifyState();
    }

    public void SetSystemProxy(bool enabled)
    {
        SystemProxyEnabled = enabled;
        DitCore.SetSetting("system_proxy", enabled ? "1" : "0");
        if (Running)
        {
            if (enabled) SystemProxy.Enable($"127.0.0.1:{MixedPort}");
            else SystemProxy.Disable();
        }
        NotifyState();
    }

    public void SetCloseToTray(bool enabled)
    {
        CloseToTray = enabled;
        DitCore.SetSetting("close_to_tray", enabled ? "1" : "0");
        NotifyState();
    }

    public async Task SetTun(bool enabled)
    {
        TunEnabled = enabled;
        NotifyState();
        try { await DitCore.SetTUN(enabled); }
        catch (Exception e)
        {
            TunEnabled = !enabled;
            NotifyState();
            EmitError(e.Message);
        }
    }

    public async Task SelectGroupProxy(string group, string member)
    {
        if (Busy || closed) return;
        var revision = Subscriptions.ProfileState.Revision;
        try
        {
            await DitCore.SelectGroupProxy(group, member, revision);
            if (Busy || revision != Subscriptions.ProfileState.Revision) return;
            await RefreshGroups();
            Toast($"已切换至 {member}");
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task UnfixGroupProxy(string group)
    {
        if (Busy || closed) return;
        var revision = Subscriptions.ProfileState.Revision;
        try
        {
            await DitCore.UnfixGroupProxy(group, revision);
            if (Busy || revision != Subscriptions.ProfileState.Revision) return;
            await RefreshGroups();
            Toast($"已恢复 {group} 自动选择");
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task ReloadConnections()
    {
        if (closed) return;
        try
        {
            var list = await DitCore.Connections();
            if (closed) return;
            Connections = list;
            NotifyConnections();
        }
        catch { /* ignore transient polling errors */ }
    }

    public async Task CloseConnection(string id)
    {
        try
        {
            await DitCore.CloseConnection(id);
            await ReloadConnections();
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task CloseAllConnections()
    {
        try
        {
            await DitCore.CloseAllConnections();
            await ReloadConnections();
            Toast("已断开全部连接");
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task TestAllDelays()
    {
        if (Busy || closed) return;
        try
        {
            var message = await DelayTests.TestAll(Groups);
            if (message != null) Toast(message);
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task TestGroupDelays(string groupName)
    {
        if (Busy || closed || DelayTests.TestingAll || DelayTests.TestingGroup(groupName)) return;
        var group = Groups.FirstOrDefault(g => g.Name == groupName);
        if (group == null) return;
        var nodes = Nodes;
        try
        {
            await DelayTests.TestGroup(group, Groups);
            if (!closed && !Busy && nodes == Nodes) await RefreshGroups();
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task TestProxyDelay(string name)
    {
        if (Busy || closed) return;
        try { await DelayTests.TestProxy(name); }
        catch (Exception e) { EmitError(e.Message); }
    }

    public Task RefreshAllSubscriptions() => RunSubscriptionOp(FeedAction.RefreshAll, "", "");

    public async Task RunSubscriptionOp(FeedAction op, string id, string source)
    {
        if (Busy || SwitchingMode || closed) return;
        Busy = true;
        UpdatingSubscriptions = op != FeedAction.List;
        DelayTests.Reset();
        NotifyState();
        try
        {
            var all = op == FeedAction.RefreshAll;
            var ids = all ? Subscriptions.Details.Keys.ToArray() : new[] { id };
            var failures = new List<string>();
            bool reloadFailed = false;
            foreach (var name in ids)
            {
                if (closed) return;
                try { await Subscriptions.Apply(all ? FeedAction.Refresh : op, name, source); }
                catch (Exception e)
                {
                    reloadFailed |= e is SubscriptionReloadException;
                    failures.Add(string.IsNullOrEmpty(name) ? e.Message : $"{name} · {e.Message}");
                }
            }
            if (closed) return;
            if (failures.Count > 0) EmitError(string.Join("，", failures));
            if (failures.Count == ids.Length && !reloadFailed) return;

            await Subscriptions.RefreshDetails();
            if (closed) return;
            if (Running && (Nodes.Length == 0 || !DitCore.Active())) Reset();
            if (Nodes.Length > 0 && !reloadFailed)
                await DitCore.StartCore();

            Groups = await DitCore.Groups();
            DelayTests.Seed(Groups);
            if (reloadFailed || op == FeedAction.List) return;
            if (all) Toast($"已更新 {ids.Length - failures.Count} / {ids.Length} 个订阅");
            else Toast(op == FeedAction.Remove ? "已删除订阅" : $"已更新订阅 · {id}");
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            UpdatingSubscriptions = false;
            Busy = false;
            NotifyState();
            NotifyGroups();
        }
    }

    public async Task SelectProfile(string id)
    {
        if (Busy || SwitchingMode || closed || id == Subscriptions.ActiveProfile) return;
        Busy = true;
        NotifyState();
        try
        {
            await Subscriptions.SelectProfile(id);
            DelayTests.Reset();
            await RefreshGroups();
            Toast(id.Length == 0 ? "已切换为自动配置" : $"已启用档案「{Subscriptions.ProfileState.Profiles.FirstOrDefault(p => p.ID == id)?.Name ?? id}」");
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            Busy = false;
            NotifyState();
        }
    }

    private async Task RefreshGroups()
    {
        var snapshot = Nodes;
        var revision = Subscriptions.ProfileState.Revision;
        var groups = await DitCore.Groups();
        if (closed || snapshot != Nodes || revision != Subscriptions.ProfileState.Revision) return;
        Groups = groups;
        DelayTests.Seed(groups);
        NotifyGroups();
    }

    private void Reset()
    {
        generation++;
        Running = false;
        Connections = Array.Empty<ConnectionInfo>();
        SystemProxy.Disable();
        Traffic.Reset();
        StatusText = "未连接";
        NotifyState();
        NotifyConnections();
    }


    private async Task WatchTraffic(int current)
    {
        while (!closed && current == generation && Running)
        {
            try
            {
                var sample = await RuntimeApi.Sample();
                if (closed || current != generation) return;
                Traffic.Record(sample.Upload, sample.Download, Stopwatch.GetTimestamp());
            }
            catch
            {
                if (closed || current != generation) return;
                if (!DitCore.Active())
                {
                    Reset();
                    EmitError("代理进程已退出");
                    return;
                }
                await Task.Delay(1000);
            }
        }
    }

    private void Dispatch(Action action)
    {
        if (closed) return;
        if (dispatcher == null || dispatcher.HasThreadAccess) action();
        else dispatcher.TryEnqueue(() => { if (!closed) action(); });
    }

    private void NotifyState() => Dispatch(() => StateChanged?.Invoke());
    private void NotifyGroups() => Dispatch(() => GroupsChanged?.Invoke());
    private void NotifyConnections() => Dispatch(() => ConnectionsChanged?.Invoke());
    private void EmitError(string msg) => Dispatch(() => ErrorOccurred?.Invoke(msg));
}
