using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Controls.Primitives;
using Microsoft.UI.Xaml.Media;
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Windows.ApplicationModel.DataTransfer;

namespace Dit.Pages;

public sealed partial class LogsPage : UserControl
{
    private sealed record LogRow(string ShortTime, string LevelLabel, Brush LevelBrush, string Message);

    private readonly AppState state = AppState.Current;
    private readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(2) };
    private LogEntry[] rawLogs = Array.Empty<LogEntry>();
    private string levelFilter = "all";
    private string searchQuery = "";
    private string? clearedAt;
    private bool refreshing;
    private long visibilityToken;

    public LogsPage()
    {
        InitializeComponent();

        SearchBox.TextChanged += (_, _) =>
        {
            searchQuery = SearchBox.Text?.Trim() ?? "";
            Render();
        };

        LevelAll.Click += (_, _) => SetLevel("all");
        LevelInfo.Click += (_, _) => SetLevel("info");
        LevelWarn.Click += (_, _) => SetLevel("warn");
        LevelError.Click += (_, _) => SetLevel("error");
        RefreshButton.Click += async (_, _) => await RefreshAsync();
        CopyButton.Click += (_, _) => CopyVisible();
        ClearButton.Click += (_, _) =>
        {
            clearedAt = rawLogs.Length > 0 ? rawLogs[0].Time : DateTimeOffset.UtcNow.ToString("O");
            Render();
        };

        timer.Tick += async (_, _) =>
        {
            if (Visibility == Visibility.Visible) await RefreshAsync();
        };
        Loaded += async (_, _) =>
        {
            timer.Start();
            await RefreshAsync();
        };
        Unloaded += (_, _) =>
        {
            timer.Stop();
            if (visibilityToken != 0)
            {
                UnregisterPropertyChangedCallback(VisibilityProperty, visibilityToken);
                visibilityToken = 0;
            }
        };
        visibilityToken = RegisterPropertyChangedCallback(VisibilityProperty, async (_, _) =>
        {
            if (Visibility == Visibility.Visible) await RefreshAsync();
        });
    }

    private void SetLevel(string level)
    {
        levelFilter = level;
        LevelAll.IsChecked = level == "all";
        LevelInfo.IsChecked = level == "info";
        LevelWarn.IsChecked = level == "warn";
        LevelError.IsChecked = level == "error";
        Render();
    }

    private async Task RefreshAsync()
    {
        if (refreshing) return;
        refreshing = true;
        try
        {
            rawLogs = (await DitCore.Logs()).Reverse().ToArray();
            Render();
        }
        finally
        {
            refreshing = false;
        }
    }

    private IEnumerable<LogEntry> Filtered()
    {
        return rawLogs.Where(e =>
            (string.IsNullOrEmpty(clearedAt) || string.CompareOrdinal(e.Time, clearedAt) > 0) &&
            (levelFilter == "all" || string.Equals(e.Level, levelFilter, StringComparison.OrdinalIgnoreCase)) &&
            (string.IsNullOrEmpty(searchQuery) || e.Message.Contains(searchQuery, StringComparison.OrdinalIgnoreCase)));
    }

    private void Render()
    {
        var items = Filtered().Select(e => new LogRow(
            ShortTime(e.Time),
            e.Level.ToUpperInvariant(),
            LevelBrush(e.Level),
            e.Message
        )).ToList();

        LogsRepeater.ItemsSource = items;
        EmptyState.Visibility = items.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
        CopyButton.IsEnabled = ClearButton.IsEnabled = items.Count > 0;
    }

    private void CopyVisible()
    {
        var list = Filtered().ToList();
        if (list.Count == 0) return;
        var text = string.Join(Environment.NewLine, list.Select(e => $"[{ShortTime(e.Time)}] [{e.Level.ToUpperInvariant()}] {e.Message}"));
        var dp = new DataPackage();
        dp.SetText(text);
        Clipboard.SetContent(dp);
        state.Toast($"已复制 {list.Count} 条日志");
    }

    private static string ShortTime(string iso)
    {
        var t = iso.IndexOf('T');
        return t >= 0 && t + 9 <= iso.Length ? iso.Substring(t + 1, 8) : iso;
    }

    private Brush LevelBrush(string level) => ThemeHelper.Brush(this, level.ToLowerInvariant() switch
    {
        "error" => "DitStatusDangerBrush",
        "warn" => "DitStatusWarningBrush",
        _ => "DitGroupBadgeFgBrush"
    });
}
