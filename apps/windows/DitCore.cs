using System;
using System.Runtime.InteropServices;
using System.Text.Json;
using System.Threading.Tasks;

namespace Dit;

internal record Node(long Id, string Name, string Subscription, string Protocol)
{
    public override string ToString() => $"{Name}    ·    {Protocol.ToUpperInvariant()}    ·    {Subscription}";
}

internal static class DitCore
{
    private const string Library = "dit_ffi";

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_init([MarshalAs(UnmanagedType.LPUTF8Str)] string binary,
        [MarshalAs(UnmanagedType.LPUTF8Str)] string root);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_connect([MarshalAs(UnmanagedType.LPUTF8Str)] string id);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_connect_node(long node);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_active();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_disconnect();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_mode([MarshalAs(UnmanagedType.LPUTF8Str)] string mode);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_get_mode();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern long dit_selected_node();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_set_selected_node(long node);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern long dit_delay(long node);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    internal static extern int dit_traffic(out long upload, out long download);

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

    internal static Task<long> Delay(long nodeId) => Task.Run(() => dit_delay(nodeId));

    internal static Task ConnectNode(long nodeId) => Task.Run(() =>
    {
        if (dit_connect_node(nodeId) != 0)
            throw new InvalidOperationException("连接失败");
    });

    internal static Task<(long Upload, long Download)> Traffic() => Task.Run(() =>
    {
        if (dit_traffic(out var up, out var down) != 0)
            throw new InvalidOperationException("统计接口暂不可用");
        return (up, down);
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
