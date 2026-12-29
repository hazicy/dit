using Microsoft.Win32;
using System;
using System.ComponentModel;
using System.Diagnostics;
using System.Security.Principal;

namespace Dit.Services;

internal static class LaunchAtLogin
{
    private const string TaskName = "dit";
    private const string LegacyRunKeyPath = @"Software\Microsoft\Windows\CurrentVersion\Run";

    internal static bool IsElevated()
    {
        using var identity = WindowsIdentity.GetCurrent();
        return new WindowsPrincipal(identity).IsInRole(WindowsBuiltInRole.Administrator);
    }

    internal static bool IsEnabled()
    {
        if (RunSchtasks($"/Query /TN \"{TaskName}\"", elevate: false) == 0)
            return true;
        using var key = Registry.CurrentUser.OpenSubKey(LegacyRunKeyPath, writable: false);
        return key?.GetValue(TaskName) is string val && !string.IsNullOrWhiteSpace(val);
    }

    internal static void SetEnabled(bool enabled)
    {
        ClearLegacyRunKey();
        if (enabled)
        {
            var exe = Environment.ProcessPath;
            if (string.IsNullOrWhiteSpace(exe)) return;
            var args = $"/Create /TN \"{TaskName}\" /TR \"\\\"{exe}\\\" --minimized\" /SC ONLOGON /RL HIGHEST /F";
            var code = RunSchtasks(args, elevate: !IsElevated());
            if (code != 0)
                throw new InvalidOperationException("设置开机自启失败（需要管理员权限）");
        }
        else
        {
            _ = RunSchtasks($"/Delete /TN \"{TaskName}\" /F", elevate: !IsElevated());
        }
    }

    private static void ClearLegacyRunKey()
    {
        using var key = Registry.CurrentUser.CreateSubKey(LegacyRunKeyPath, writable: true);
        key?.DeleteValue(TaskName, throwOnMissingValue: false);
    }

    private static int RunSchtasks(string arguments, bool elevate)
    {
        var psi = new ProcessStartInfo("schtasks.exe", arguments)
        {
            UseShellExecute = elevate,
            CreateNoWindow = !elevate,
            WindowStyle = ProcessWindowStyle.Hidden
        };
        if (elevate) psi.Verb = "runas";
        try
        {
            using var proc = Process.Start(psi);
            if (proc == null) return -1;
            proc.WaitForExit(5000);
            return proc.ExitCode;
        }
        catch (Win32Exception)
        {
            return -1;
        }
    }
}
