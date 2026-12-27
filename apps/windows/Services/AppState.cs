using Microsoft.UI.Xaml;
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal sealed class AppState
{
    public static AppState Current { get; } = new();

    public event Action? StateChanged;
    public event Action? GroupsChanged;
    public event Action<string>? ErrorOccurred;

    public Node[] Nodes { get; private set; } = Array.Empty<Node>();
    public ProxyGroup[] Groups { get; private set; } = Array.Empty<ProxyGroup>();
    public Dictionary<long, long> Delays { get; private set; } = new();
    public Dictionary<string, string> SubUpdated { get; } = new();

    public bool Busy { get; private set; }
    public bool Running { get; private set; }
    public bool TestingDelays { get; private set; }
    public bool SystemProxyEnabled { get; private set; } = true;
    public bool TunEnabled { get; private set; }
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
        if (Busy || TestingDelays || Nodes.Length == 0) return;
        TestingDelays = true;
        NotifyGroups();
        try { Delays = await DitCore.TestAllDelays(); }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            TestingDelays = false;
            if (!closed) NotifyGroups();
        }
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
                SubUpdated[id] = "刚刚更新";
            if (Nodes.Length > 0)
                await DitCore.StartCore();
            await RefreshGroups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            Busy = false;
            NotifyState();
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
            foreach (var id in ids)
            {
                Nodes = await DitCore.Request(new { op = "refresh", id, source = "" });
                SubUpdated[id] = "刚刚更新";
            }
            if (!closed) await RefreshGroups();
        }
        catch (Exception e) { EmitError(e.Message); }
        finally
        {
            Busy = false;
            NotifyState();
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
