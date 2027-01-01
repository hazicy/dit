using Microsoft.Win32;
using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Principal;
using System.Threading.Tasks;

namespace Dit.Services;

// The app facade and database are always local. Only an explicit host change
// needs exclusive access. Runtime TUN changes use the normal typed bridge.
internal static class KernelHost
{
    private const string Library = "dit_ffi";
    internal static bool UsingService { get; private set; }
    [System.Runtime.Versioning.SupportedOSPlatform("windows")]
    private static string Owner
    {
        get
        {
            using var identity = WindowsIdentity.GetCurrent();
            return identity.User!.Value;
        }
    }
    [System.Runtime.Versioning.SupportedOSPlatform("windows")]
    internal static bool Installed
    {
        get
        {
            using var key = Registry.LocalMachine.OpenSubKey($@"SYSTEM\CurrentControlSet\Services\DitKernel-{Owner}");
            return key != null;
        }
    }

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_init(
        [MarshalAs(UnmanagedType.LPUTF8Str)] string root);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern int dit_shutdown();

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_request([MarshalAs(UnmanagedType.LPUTF8Str)] string request);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern void dit_free(IntPtr ptr);

    [DllImport(Library, CallingConvention = CallingConvention.Cdecl)]
    private static extern IntPtr dit_use_service(int enabled);

    [System.Runtime.Versioning.SupportedOSPlatform("windows")]
    internal static void Initialize(string root)
    {
        if (dit_init(root) != 0) throw new InvalidOperationException("无法初始化 dit");
        if (Installed)
        {
            try { Select(true); }
            catch (InvalidOperationException) { UsingService = false; }
        }
    }

    internal static void Shutdown() => dit_shutdown();

    internal static string Request(string request) => ReadAndFree(dit_request(request));

    private static string ReadAndFree(IntPtr ptr)
    {
        try { return Marshal.PtrToStringUTF8(ptr)!; }
        finally { dit_free(ptr); }
    }

    private static void Select(bool service)
    {
        var error = dit_use_service(service ? 1 : 0);
        if (error != IntPtr.Zero) throw new InvalidOperationException(ReadAndFree(error));
        UsingService = service;
    }

    [System.Runtime.Versioning.SupportedOSPlatform("windows")]
    internal static async Task Manage(bool install)
    {
        var exe = Path.Combine(AppContext.BaseDirectory, "dit-service.exe");
        if (!File.Exists(exe)) throw new FileNotFoundException("缺少 dit-service.exe");
        var command = new ProcessStartInfo(exe, $"{(install ? "install" : "remove")} {Owner}")
        {
            UseShellExecute = true, Verb = "runas", WindowStyle = ProcessWindowStyle.Hidden
        };
        using var process = await Task.Run(() => Process.Start(command))
            ?? throw new IOException("无法启动服务管理程序");
        await process.WaitForExitAsync();
        if (process.ExitCode != 0) throw new IOException(install ? "安装 TUN 服务失败" : "卸载 TUN 服务失败");
    }

    internal static Task SelectAsync(bool service) => Task.Run(() => Select(service));
}
