using System;
using System.Collections.Generic;
using System.Linq;
using System.Runtime.InteropServices;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading.Tasks;

namespace Dit.Services;

internal sealed record SubscriptionDetail(string Source, long? Upload, long? Download, long? Total, long? Expire);
internal sealed record LogEntry(string Time, string Level, string Message);
internal sealed record RuleInfo(string Type, string Payload, string Proxy, int Size = 0)
{
    public string SizeText => Size > 0 ? $"{Size:N0} 条" : "";
}
internal sealed class SubscriptionReloadException(string message) : Exception(message);
internal sealed record Node(long Id, string Name, string Subscription, string Protocol);

internal sealed record ProxyGroup(
    string Name,
    string Type,
    [property: JsonPropertyName("type_label")] string? TypeLabel,
    bool Selectable,
    string Now,
    [property: JsonPropertyName("resolved_now")] string? ResolvedNow,
    [property: JsonPropertyName("fixed")] string? Fixed,
    string? Icon,
    string[] Proxies,
    [property: JsonPropertyName("member_types")] Dictionary<string, string>? MemberTypes,
    [property: JsonPropertyName("member_delays")] Dictionary<string, long>? MemberDelays)
{
    public bool IsFixed => !string.IsNullOrEmpty(Fixed);

    public string NowDisplay =>
        !string.IsNullOrEmpty(ResolvedNow) && ResolvedNow != Now
            ? $"{Now} → {ResolvedNow}"
            : Now;

    public bool IsSelectable => Selectable;
    public string DisplayType => string.IsNullOrEmpty(TypeLabel) ? Type : TypeLabel;
}

internal sealed record ConnectionInfo(
    string Id,
    string Host,
    string Network,
    string Rule,
    string[]? Chains,
    long Upload,
    long Download,
    long Start)
{
    public string ChainSummary =>
        Chains is { Length: > 0 } ? string.Join(" → ", Chains.Reverse()) : "";
}

internal static class DitCore
{
    private const string Library = "dit_ffi";
    private static readonly JsonSerializerOptions JsonOpts = new() { PropertyNameCaseInsensitive = true };

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_init(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string root);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_start_core();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_pause();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_connect_all();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_groups();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_select_group_proxy(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string group,
        [MarshalAs(UnmanagedType.LPUTF8Str)] string name);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_unfix_group_proxy(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string group);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_connections();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_rules();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern ulong dit_memory();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_flush_dns();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_update_providers();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_close_connection(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string id);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_close_all_connections();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_active();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_disconnect();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_get_setting([MarshalAs(UnmanagedType.LPUTF8Str)] string key);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_setting(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string key,
        [MarshalAs(UnmanagedType.LPUTF8Str)] string value);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_get_tun();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_tun(int enabled);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_get_allow_lan();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_allow_lan(int enabled);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_mode([MarshalAs(UnmanagedType.LPUTF8Str)] string mode);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_get_mode();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_logs();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_get_auto_update_hours();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_set_auto_update_hours(int hours);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_get_mixed_port();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_set_mixed_port(int port);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_traffic(out long upload, out long download);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_test_group_delay([MarshalAs(UnmanagedType.LPUTF8Str)] string group);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern long dit_test_proxy_delay([MarshalAs(UnmanagedType.LPUTF8Str)] string name);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_request([MarshalAs(UnmanagedType.LPUTF8Str)] string request);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern void dit_free(IntPtr ptr);

    internal static string GetSetting(string key, string fallback = "")
    {
        var ptr = dit_get_setting(key);
        try
        {
            var val = Marshal.PtrToStringUTF8(ptr);
            return string.IsNullOrEmpty(val) ? fallback : val;
        }
        finally { dit_free(ptr); }
    }

    internal static void SetSetting(string key, string value) => dit_set_setting(key, value);

    internal static string GetMode()
    {
        var ptr = dit_get_mode();
        try { return Marshal.PtrToStringUTF8(ptr) ?? "rule"; }
        finally { dit_free(ptr); }
    }

    internal static Task StartCore() => Task.Run(() =>
    {
        if (dit_start_core() != 0)
            throw new InvalidOperationException("启动后台内核失败");
    });

    internal static Task Pause() => Task.Run(() =>
    {
        if (dit_pause() != 0)
            throw new InvalidOperationException("断开失败");
    });

    internal static Task ConnectAll() => Task.Run(() =>
    {
        if (dit_connect_all() != 0)
            throw new InvalidOperationException("启动代理失败");
    });

    internal static Task Disconnect() => Task.Run(() =>
    {
        if (dit_disconnect() != 0)
            throw new InvalidOperationException("断开失败");
    });

    internal static Task<ProxyGroup[]> Groups() => Task.Run(() =>
    {
        var ptr = dit_groups();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "[]";
            return JsonSerializer.Deserialize<ProxyGroup[]>(json, JsonOpts) ?? Array.Empty<ProxyGroup>();
        }
        finally { dit_free(ptr); }
    });

    internal static Task SelectGroupProxy(string group, string name) => Task.Run(() =>
    {
        if (dit_select_group_proxy(group, name) != 0)
            throw new InvalidOperationException("切换节点失败");
    });

    internal static Task UnfixGroupProxy(string group) => Task.Run(() =>
    {
        if (dit_unfix_group_proxy(group) != 0)
            throw new InvalidOperationException("恢复自动选择失败");
    });

    internal static Task<ConnectionInfo[]> Connections() => Task.Run(() =>
    {
        var ptr = dit_connections();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "[]";
            return JsonSerializer.Deserialize<ConnectionInfo[]>(json, JsonOpts) ?? Array.Empty<ConnectionInfo>();
        }
        finally { dit_free(ptr); }
    });

    internal static Task CloseConnection(string id) => Task.Run(() =>
    {
        if (dit_close_connection(id) != 0)
            throw new InvalidOperationException("断开连接失败");
    });

    internal static Task CloseAllConnections() => Task.Run(() =>
    {
        if (dit_close_all_connections() != 0)
            throw new InvalidOperationException("断开全部连接失败");
    });

    internal static Task SetTUN(bool enabled) => Task.Run(() =>
    {
        if (dit_set_tun(enabled ? 1 : 0) != 0)
            throw new InvalidOperationException("切换 TUN 模式失败（可能需要以管理员身份运行）");
    });

    internal static Task SetMode(string mode) => Task.Run(() =>
    {
        if (dit_set_mode(mode) != 0)
            throw new InvalidOperationException("切换模式失败");
    });

    internal static Task<(long Upload, long Download)> Traffic() => Task.Run(() =>
    {
        if (dit_traffic(out var up, out var down) != 0)
            throw new InvalidOperationException("统计接口暂不可用");
        return (up, down);
    });

    internal static Task<Dictionary<string, long>> TestGroupDelay(string group) => Task.Run(() =>
    {
        var ptr = dit_test_group_delay(group);
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "{}";
            return JsonSerializer.Deserialize<Dictionary<string, long>>(json, JsonOpts) ?? new();
        }
        finally { dit_free(ptr); }
    });

    internal static Task<long> TestProxyDelay(string name) => Task.Run(() => dit_test_proxy_delay(name));

    internal static int GetAutoUpdateHours() => dit_get_auto_update_hours();

    internal static Task SetAutoUpdateHours(int hours) => Task.Run(() =>
    {
        if (dit_set_auto_update_hours(hours) != 0)
            throw new InvalidOperationException("设置订阅自动更新失败");
    });

    internal static int GetMixedPort() => dit_get_mixed_port();

    internal static bool GetAllowLan() => dit_get_allow_lan() != 0;

    internal static Task SetAllowLan(bool enabled) => Task.Run(() =>
    {
        if (dit_set_allow_lan(enabled ? 1 : 0) != 0)
            throw new InvalidOperationException("更新局域网共享失败");
    });

    internal static Task SetMixedPort(int port) => Task.Run(() =>
    {
        if (dit_set_mixed_port(port) != 0)
            throw new InvalidOperationException("更新混合监听端口失败（端口范围 1024–65535）");
    });

    internal static Task<LogEntry[]> Logs() => Task.Run(() =>
    {
        var ptr = dit_logs();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "[]";
            return JsonSerializer.Deserialize<LogEntry[]>(json, JsonOpts) ?? Array.Empty<LogEntry>();
        }
        finally { dit_free(ptr); }
    });

    internal static Task<RuleInfo[]> Rules() => Task.Run(() =>
    {
        var ptr = dit_rules();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "[]";
            return JsonSerializer.Deserialize<RuleInfo[]>(json, JsonOpts) ?? Array.Empty<RuleInfo>();
        }
        finally { dit_free(ptr); }
    });

    internal static ulong KernelMemory() => dit_memory();

    internal static Task FlushDns() => Task.Run(() =>
    {
        if (dit_flush_dns() != 0)
            throw new InvalidOperationException("清空 DNS 缓存失败");
    });

    internal static Task UpdateProviders() => Task.Run(() =>
    {
        if (dit_update_providers() != 0)
            throw new InvalidOperationException("更新外部 Provider 失败");
    });

    internal static Task<Node[]> Request(object request) => RequestData<Node[]>(request);
    internal static Task<T> RequestData<T>(object request) => Task.Run(() =>
    {
        var ptr = dit_request(JsonSerializer.Serialize(request));
        try
        {
            using var reply = JsonDocument.Parse(Marshal.PtrToStringUTF8(ptr)!);
            if (reply.RootElement.TryGetProperty("error", out var error))
            {
                if (reply.RootElement.TryGetProperty("saved", out var saved) && saved.GetBoolean())
                    throw new SubscriptionReloadException("订阅变更已保存，但内核重载失败");
                throw new InvalidOperationException(error.GetString());
            }
            return reply.RootElement.GetProperty("data").Deserialize<T>(JsonOpts) ?? throw new InvalidOperationException("未收到内核数据");
        }
        finally { dit_free(ptr); }
    });
}
