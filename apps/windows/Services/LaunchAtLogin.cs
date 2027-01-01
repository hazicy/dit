using Microsoft.Win32;
using System;

namespace Dit.Services;

[System.Runtime.Versioning.SupportedOSPlatform("windows")]
internal static class LaunchAtLogin
{
    private const string Name = "dit";
    private const string RunKey = @"Software\Microsoft\Windows\CurrentVersion\Run";

    internal static bool IsEnabled()
    {
        using var key = Registry.CurrentUser.OpenSubKey(RunKey);
        return key?.GetValue(Name) is string command && !string.IsNullOrWhiteSpace(command);
    }

    internal static void SetEnabled(bool enabled)
    {
        using var key = Registry.CurrentUser.CreateSubKey(RunKey);
        if (!enabled)
        {
            key.DeleteValue(Name, throwOnMissingValue: false);
            return;
        }
        var exe = Environment.ProcessPath ?? throw new InvalidOperationException("无法定位 dit");
        key.SetValue(Name, $"\"{exe}\" --minimized", RegistryValueKind.String);
    }
}
