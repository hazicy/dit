using System;
using System.Diagnostics;

namespace Dit.Services;

internal sealed class TrafficMonitor
{
    private long connectedAt;
    public string Duration
    {
        get
        {
            var t = Stopwatch.GetElapsedTime(connectedAt);
            return $"{(int)t.TotalHours:00}:{t.Minutes:00}:{t.Seconds:00}";
        }
    }
    private double sessionBytes;
    public string TotalTraffic => FormatBytes(sessionBytes);
    private long lastDown, lastUp, lastTime;
    public string DownloadSpeed { get; private set; } = "—";
    public string UploadSpeed { get; private set; } = "—";
    public event Action<double, double>? Sampled;

    public void Reset()
    {
        connectedAt = Stopwatch.GetTimestamp();
        lastTime = 0;
        sessionBytes = 0;
        DownloadSpeed = UploadSpeed = "—";
    }

    public void Record(long up, long down, long now)
    {
        if (lastTime != 0 && now > lastTime)
        {
            var seconds = Stopwatch.GetElapsedTime(lastTime, now).TotalSeconds;
            var received = down >= lastDown ? down - lastDown : down;
            var sent = up >= lastUp ? up - lastUp : up;
            sessionBytes += received + (double)sent;
            DownloadSpeed = FormatBytes(received / seconds) + "/s";
            UploadSpeed = FormatBytes(sent / seconds) + "/s";
            Sampled?.Invoke(received / seconds, sent / seconds);
        }
        lastTime = now;
        lastDown = down;
        lastUp = up;
    }

    internal static string FormatBytes(double bytes)
    {
        var units = new[] { "B", "KB", "MB", "GB", "TB" };
        int i = 0;
        while (bytes >= 1024 && i < units.Length - 1) { bytes /= 1024; i++; }
        return $"{bytes:0.#}{units[i]}";
    }
}
