using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text.Json;
using System.Threading.Tasks;

namespace Dit;

internal record Node(long Id, string Name, string Subscription, string Protocol);

internal record ProxyGroup(string name, string type, string now, string? icon, string[] proxies);

internal static class DitCore
{
    private const string Library = "dit_ffi";

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_init([MarshalAs(UnmanagedType.LPUTF8Str)] string binary,
        [MarshalAs(UnmanagedType.LPUTF8Str)] string root);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_connect_all();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_groups();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_select_group_proxy(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string group,
        [MarshalAs(UnmanagedType.LPUTF8Str)] string name);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_select_proxy([MarshalAs(UnmanagedType.LPUTF8Str)] string name);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_active();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_disconnect();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_get_tun();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_tun(int enabled);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_mode([MarshalAs(UnmanagedType.LPUTF8Str)] string mode);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_get_mode();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern long dit_selected_node();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_traffic(out long upload, out long download);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_test_all_delays();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_request([MarshalAs(UnmanagedType.LPUTF8Str)] string request);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern void dit_free(IntPtr ptr);

    internal static string GetMode()
    {
        var ptr = dit_get_mode();
        try { return Marshal.PtrToStringUTF8(ptr) ?? "global"; }
        finally { dit_free(ptr); }
    }

    internal static Task ConnectAll() => Task.Run(() =>
    {
        if (dit_connect_all() != 0)
            throw new InvalidOperationException("启动代理失败");
    });

    internal static Task<ProxyGroup[]> Groups() => Task.Run(() =>
    {
        var ptr = dit_groups();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "[]";
            return JsonSerializer.Deserialize<ProxyGroup[]>(json) ?? Array.Empty<ProxyGroup>();
        }
        finally { dit_free(ptr); }
    });

    internal static Task SelectGroupProxy(string group, string name) => Task.Run(() =>
    {
        if (dit_select_group_proxy(group, name) != 0)
            throw new InvalidOperationException("切换节点失败");
    });

    internal static Task SelectProxy(string name) => Task.Run(() =>
    {
        if (dit_select_proxy(name) != 0)
            throw new InvalidOperationException("切换节点失败");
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

    internal static Task<Dictionary<long, long>> TestAllDelays() => Task.Run(() =>
    {
        var ptr = dit_test_all_delays();
        try
        {
            var json = Marshal.PtrToStringUTF8(ptr) ?? "{}";
            return JsonSerializer.Deserialize<Dictionary<long, long>>(json) ?? new();
        }
        finally { dit_free(ptr); }
    });

    internal static Task<Node[]> Request(object request) => Task.Run(() =>
    {
        var ptr = dit_request(JsonSerializer.Serialize(request));
        try
        {
            using var reply = JsonDocument.Parse(Marshal.PtrToStringUTF8(ptr)!);
            if (reply.RootElement.TryGetProperty("error", out var error))
                throw new InvalidOperationException(error.GetString());
            return reply.RootElement.GetProperty("data").Deserialize<Node[]>() ?? Array.Empty<Node>();
        }
        finally { dit_free(ptr); }
    });
}
