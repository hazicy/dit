using Microsoft.Win32;
using System;
using System.Runtime.InteropServices;

namespace Dit.Services;

[System.Runtime.Versioning.SupportedOSPlatform("windows")]
internal static class SystemProxy
{
    private const string KeyPath = @"Software\Microsoft\Windows\CurrentVersion\Internet Settings";
    private const int InternetOptionSettingsChanged = 39;
    private const int InternetOptionRefresh = 37;

    private static bool hasSnapshot;
    private static object? prevEnable;
    private static object? prevServer;
    private static object? prevOverride;

    [DllImport("wininet.dll", SetLastError = true)]
    private static extern bool InternetSetOption(IntPtr hInternet, int dwOption, IntPtr lpBuffer, int dwBufferLength);

    public static void Enable(string server, ProxyBypass bypass)
    {
        using var key = Registry.CurrentUser.OpenSubKey(KeyPath, writable: true);
        if (key == null) return;
        if (!hasSnapshot)
        {
            prevEnable = key.GetValue("ProxyEnable");
            prevServer = key.GetValue("ProxyServer");
            prevOverride = key.GetValue("ProxyOverride");
            hasSnapshot = true;
        }
        key.SetValue("ProxyEnable", 1, RegistryValueKind.DWord);
        key.SetValue("ProxyServer", server, RegistryValueKind.String);
        key.SetValue("ProxyOverride", bypass.Merge(prevOverride as string), RegistryValueKind.String);
        Notify();
    }

    public static void Disable()
    {
        if (!hasSnapshot) return;
        using var key = Registry.CurrentUser.OpenSubKey(KeyPath, writable: true);
        if (key == null) return;
        RestoreValue(key, "ProxyEnable", prevEnable, RegistryValueKind.DWord);
        RestoreValue(key, "ProxyServer", prevServer, RegistryValueKind.String);
        RestoreValue(key, "ProxyOverride", prevOverride, RegistryValueKind.String);
        hasSnapshot = false;
        Notify();
    }

    private static void RestoreValue(RegistryKey key, string name, object? value, RegistryValueKind kind)
    {
        if (value == null) key.DeleteValue(name, throwOnMissingValue: false);
        else key.SetValue(name, value, kind);
    }

    private static void Notify()
    {
        InternetSetOption(IntPtr.Zero, InternetOptionSettingsChanged, IntPtr.Zero, 0);
        InternetSetOption(IntPtr.Zero, InternetOptionRefresh, IntPtr.Zero, 0);
    }
}
