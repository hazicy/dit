using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Media;
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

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

    public event Action? StateChanged;
    public event Action? GroupsChanged;
    public event Action<string>? ErrorOccurred;
    public event Action<int>? NavigationRequested;

    public Node[] Nodes { get; private set; } = Array.Empty<Node>();
    public ProxyGroup[] Groups { get; private set; } = Array.Empty<ProxyGroup>();
    public Dictionary<string, long> Delays { get; private set; } = new(StringComparer.Ordinal);
    public HashSet<string> TestingGroups { get; } = new(StringComparer.Ordinal);
    public HashSet<string> TestingProxies { get; } = new(StringComparer.Ordinal);
    public Dictionary<string, string> SubUpdated { get; } = new();

    public bool Busy { get; private set; }
    public bool Running { get; private set; }
    public bool TestingDelays { get; private set; }
    public bool SystemProxyEnabled { get; private set; } = true;
    public bool TunEnabled { get; private set; }
    public bool CloseToTray { get; private set; } = true;
    public string Mode { get; private set; } = "rule";
    public string StatusText { get; private set; } = "未连接";
    public string SpeedText { get; private set; } = "↓ —   ↑ —";

    private readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(1) };
    private bool initialized, polling, closed;
    private int generation;
    private long lastDown, lastUp, lastTime;

    private AppState()
    {
        timer.Tick += async (_, _) => await SampleTraffic();
    }

    public void RequestNavigate(int pageIndex)
    {
        if (!closed) NavigationRequested?.Invoke(pageIndex);
    }

    public void Initialize()
    {
        if (initialized) return;
        var root = Environment.GetEnvironmentVariable("DIT_HOME") ??
            Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "dit");
        var binary = Environment.GetEnvironmentVariable("DIT_ENGINE") ??
            Path.Combine(AppContext.BaseDirectory, "mihomo.exe");
        if (DitCore.dit_init(binary, root) != 0)
            throw new InvalidOperationException("无法初始化 dit");

        Mode = DitCore.GetMode();
        TunEnabled = DitCore.dit_get_tun() == 1;
        SystemProxyEnabled = DitCore.GetSetting("system_proxy", "1") == "1";
        CloseToTray = DitCore.GetSetting("close_to_tray", "1") == "1";
        initialized = true;
        _ = RunSubscriptionOp("list", "", "");
    }

    public void Shutdown()
    {
        closed = true;
        timer.Stop();
        SystemProxy.Disable();
        DitCore.dit_disconnect();
    }

    public async Task ToggleConnection()
    {
        if (Busy || closed) return;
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
            if (closed) { DitCore.dit_disconnect(); return; }
            if (SystemProxyEnabled) SystemProxy.Enable();
            Running = true;
            StatusText = "已连接";
            lastTime = 0;
            await RefreshGroups();
            timer.Start();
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
        Mode = mode;
        NotifyState();
        try { await DitCore.SetMode(mode); }
        catch (Exception e) { EmitError(e.Message); }
    }

    public void SetSystemProxy(bool enabled)
    {
        SystemProxyEnabled = enabled;
        DitCore.SetSetting("system_proxy", enabled ? "1" : "0");
        if (Running)
        {
            if (enabled) SystemProxy.Enable();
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
        try
        {
            await DitCore.SelectGroupProxy(group, member);
            for (int i = 0; i < Groups.Length; i++)
            {
                if (Groups[i].Name == group)
                    Groups[i] = Groups[i] with { Now = member };
            }
            NotifyGroups();
        }
        catch (Exception e) { EmitError(e.Message); }
    }

    public async Task TestAllDelays()
    {
        if (Busy || TestingDelays || Groups.Length == 0) return;
        TestingDelays = true;
        var groupNames = new HashSet<string>(Groups.Select(g => g.Name), StringComparer.Ordinal);
        // Only test groups that contain actual outbound nodes (not pure selector-of-groups),
        // falling back to all groups if every group is nested.
        var targets = Groups
            .Where(g => (g.Proxies ?? Array.Empty<string>()).Any(m => !groupNames.Contains(m) && m is not ("DIRECT" or "REJECT")))
            .ToArray();
        if (targets.Length == 0) targets = Groups;

        foreach (var g in targets) TestingGroups.Add(g.Name);
        NotifyGroups();

        try
        {
            var tasks = targets.Select(async grp =>
            {
                try
                {
                    var res = await DitCore.TestGroupDelay(grp.Name);
                    if (closed) return;
                    ApplyGroupDelays(grp, res, groupNames);
                }
                catch { }
                finally
                {
                    TestingGroups.Remove(grp.Name);
                    if (!closed) NotifyGroups();
                }
            });
            await Task.WhenAll(tasks);
        }
        finally
        {
            TestingDelays = false;
            TestingGroups.Clear();
            if (!closed) NotifyGroups();
        }
    }

    public async Task TestGroupDelays(string groupName)
    {
        if (Busy || TestingGroups.Contains(groupName)) return;
        var grp = Groups.FirstOrDefault(g => g.Name == groupName);
        if (grp == null) return;
        TestingGroups.Add(groupName);
        NotifyGroups();
        try
        {
            var res = await DitCore.TestGroupDelay(groupName);
            if (closed) return;
            var groupNames = new HashSet<string>(Groups.Select(g => g.Name), StringComparer.Ordinal);
            ApplyGroupDelays(grp, res, groupNames);
            Groups = await DitCore.Groups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            TestingGroups.Remove(groupName);
            if (!closed) NotifyGroups();
        }
    }

    public async Task TestProxyDelay(string proxyName)
    {
        if (Busy || TestingProxies.Contains(proxyName)) return;
        TestingProxies.Add(proxyName);
        NotifyGroups();
        try
        {
            var ms = await DitCore.TestProxyDelay(proxyName);
            if (closed) return;
            Delays[proxyName] = ms > 0 ? ms : -1;
        }
        catch { Delays[proxyName] = -1; }
        finally
        {
            TestingProxies.Remove(proxyName);
            if (!closed) NotifyGroups();
        }
    }

    private void ApplyGroupDelays(ProxyGroup grp, Dictionary<string, long> res, HashSet<string> groupNames)
    {
        foreach (var m in grp.Proxies ?? Array.Empty<string>())
        {
            if (groupNames.Contains(m) || m is "DIRECT" or "REJECT") continue;
            Delays[m] = res.TryGetValue(m, out var ms) && ms > 0 ? ms : -1;
        }
        foreach (var kv in res)
            if (kv.Value > 0) Delays[kv.Key] = kv.Value;
    }

    public async Task RunSubscriptionOp(string op, string id, string source)
    {
        if (Busy || closed) return;
        Busy = true;
        NotifyState();
        try
        {
            Nodes = await DitCore.Request(new { op, id, source });
            if (closed) return;
            if (op is "refresh" or "subscribe" or "import")
            {
                var stamp = DateTime.Now.ToString("MM-dd HH:mm");
                SubUpdated[id] = stamp;
                DitCore.SetSetting($"sub_updated:{id}", stamp);
            }
            else if (op == "list")
            {
                foreach (var subId in Nodes.Select(n => n.Subscription).Distinct())
                {
                    var saved = DitCore.GetSetting($"sub_updated:{subId}", "");
                    if (!string.IsNullOrEmpty(saved)) SubUpdated[subId] = saved;
                }
            }
            if (Nodes.Length > 0)
                await DitCore.StartCore();
            else if (Running)
                Reset();
            Groups = await DitCore.Groups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            Busy = false;
            NotifyState();
            NotifyGroups();
        }
    }

    public async Task RefreshAllSubscriptions()
    {
        if (Busy || closed) return;
        Busy = true;
        NotifyState();
        try
        {
            var ids = Nodes.Select(n => n.Subscription).Distinct().ToArray();
            var stamp = DateTime.Now.ToString("MM-dd HH:mm");
            foreach (var id in ids)
            {
                Nodes = await DitCore.Request(new { op = "refresh", id, source = "" });
                SubUpdated[id] = stamp;
                DitCore.SetSetting($"sub_updated:{id}", stamp);
            }
            if (!closed) Groups = await DitCore.Groups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            Busy = false;
            NotifyState();
            NotifyGroups();
        }
    }

    public async Task RefreshGroups()
    {
        Groups = await DitCore.Groups();
        if (!closed) NotifyGroups();
    }

    private void Reset()
    {
        generation++;
        timer.Stop();
        Running = false;
        SystemProxy.Disable();
        lastTime = 0;
        StatusText = "未连接";
        SpeedText = "↓ —   ↑ —";
        NotifyState();
    }

    private async Task SampleTraffic()
    {
        if (Busy || polling || !Running || closed) return;
        polling = true;
        int current = generation;
        try
        {
            if (DitCore.dit_active() != 1)
            {
                Reset();
                EmitError("代理进程已退出");
                return;
            }
            var (up, down) = await DitCore.Traffic();
            if (closed || Busy || current != generation) return;
            long now = Stopwatch.GetTimestamp();
            if (lastTime != 0)
            {
                var seconds = Stopwatch.GetElapsedTime(lastTime, now).TotalSeconds;
                SpeedText = $"↓ {FormatBytes(Math.Max(0, down - lastDown) / seconds)}/s   ↑ {FormatBytes(Math.Max(0, up - lastUp) / seconds)}/s";
            }
            lastTime = now;
            lastDown = down;
            lastUp = up;
            StatusText = "已连接";
            NotifyState();
        }
        catch
        {
            if (!closed && current == generation)
            {
                StatusText = "运行中";
                NotifyState();
            }
        }
        finally { polling = false; }
    }

    private static string FormatBytes(double bytes)
    {
        var units = new[] { "B", "K", "M", "G", "T" };
        int i = 0;
        while (bytes >= 1024 && i < units.Length - 1) { bytes /= 1024; i++; }
        return $"{bytes:0.#}{units[i]}";
    }

    private void NotifyState() { if (!closed) StateChanged?.Invoke(); }
    private void NotifyGroups() { if (!closed) GroupsChanged?.Invoke(); }
    private void EmitError(string msg) { if (!closed) ErrorOccurred?.Invoke(msg); }
}
