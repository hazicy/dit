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
internal sealed record RuleInfo(string Type, string Payload, string Proxy, int Size, int Index, ulong Generation, bool Disabled, ulong Hits)
{
    public string ToggleText => Disabled ? "启用" : "禁用";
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
    internal static extern int dit_shutdown();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_request([MarshalAs(UnmanagedType.LPUTF8Str)] string request);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern void dit_free(IntPtr ptr);

    internal static bool Active() => CallSync<bool>(nameof(RuntimeApi.Active));
    internal static bool GetTun() => CallSync<bool>(nameof(RuntimeApi.TUNEnabled));
    internal static void DisconnectSync() => CallSync<bool>(nameof(RuntimeApi.Disconnect));

    internal static string GetSetting(string key, string fallback = "")
    {
        var val = CallSync<string>(nameof(RuntimeApi.GetSetting), key);
        return string.IsNullOrEmpty(val) ? fallback : val;
    }

    internal static void SetSetting(string key, string value) => CallSync<bool>(nameof(RuntimeApi.SetSetting), new RtSetting(key, value));

    internal static string GetMode() => CallSync<string>(nameof(RuntimeApi.RoutingMode)) is { Length: > 0 } mode ? mode : "rule";

    internal static Task StartCore() => RuntimeApi.StartCore();

    internal static Task Pause() => RuntimeApi.Pause();

    internal static Task ConnectAll() => RuntimeApi.ConnectAll();

    internal static Task Disconnect() => RuntimeApi.Disconnect();

    internal static async Task<ProxyGroup[]> Groups() =>
        (await RuntimeApi.Groups()).Select(g => new ProxyGroup(
            g.Name, g.Type, g.TypeLabel, g.Selectable ?? false, g.Now, g.ResolvedNow,
            g.Fixed, g.Icon, g.Proxies, g.MemberTypes, g.MemberDelays)).ToArray();

    internal static Task SelectGroupProxy(string group, string name, ulong revision) =>
        RuntimeApi.SelectGroupProxy(new RtGroupProxy(group, name, revision));

    internal static Task UnfixGroupProxy(string group, ulong revision) => RuntimeApi.UnfixGroupProxy(new RtProfileGroup(group, revision));

    internal static async Task<ConnectionInfo[]> Connections() =>
        (await RuntimeApi.Connections()).Select(c => new ConnectionInfo(
            c.ID, c.Host, c.Network, c.Rule, c.Chains, c.Upload, c.Download, c.Start)).ToArray();

    internal static Task CloseConnection(string id) => RuntimeApi.CloseConnection(id);

    internal static Task CloseAllConnections() => RuntimeApi.CloseAllConnections();

    internal static Task SetTUN(bool enabled) => RuntimeApi.SetTUNEnabled(enabled);

    internal static Task SetMode(string mode) => RuntimeApi.SetRoutingMode(mode);

    internal static async Task<(long Upload, long Download)> Traffic()
    {
        var t = await RuntimeApi.Traffic();
        return (t.Upload, t.Download);
    }

    internal static Task<Dictionary<string, long>> TestGroupDelay(string group) => RuntimeApi.TestGroupDelay(group);

    internal static Task<long> TestProxyDelay(string name) => RuntimeApi.TestProxyDelay(name);

    internal static int GetAutoUpdateHours() => CallSync<int>(nameof(RuntimeApi.AutoUpdateHours));

    internal static Task SetAutoUpdateHours(int hours) => RuntimeApi.SetAutoUpdateHours(hours);

    internal static int GetMixedPort() => CallSync<int>(nameof(RuntimeApi.MixedPort));

    internal static bool GetAllowLan() => CallSync<bool>(nameof(RuntimeApi.AllowLAN));

    internal static Task SetAllowLan(bool enabled) => RuntimeApi.SetAllowLAN(enabled);

    internal static Task SetMixedPort(int port) => RuntimeApi.SetMixedPort(port);

    internal static async Task<LogEntry[]> Logs() =>
        (await RuntimeApi.Logs()).Select(l => new LogEntry(l.Time, l.Level, l.Message)).ToArray();

    internal static async Task<RuleInfo[]> Rules() =>
        (await RuntimeApi.Rules()).Select(r => new RuleInfo(r.Type, r.Payload, r.Proxy, r.Size ?? 0, r.Index, r.Generation, r.Disabled, r.Hits)).ToArray();

    internal static ulong KernelMemory() => CallSync<ulong>(nameof(RuntimeApi.Memory));

    internal static Task FlushDns() => RuntimeApi.FlushDNS();

    internal static Task UpdateProviders() => RuntimeApi.UpdateProviders();

    private static T CallSync<T>(string method, object? parameters = null)
    {
        var ptr = dit_request(JsonSerializer.Serialize(new { method, @params = parameters }));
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
    }

    internal static Task<T> Call<T>(string method, object? parameters = null) =>
        Task.Run(() => CallSync<T>(method, parameters));
}
