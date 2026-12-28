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
    private string searchQuery = "";
    private string? clearedAt;
    private bool paused;
    private bool refreshing;
    private long visibilityToken;

    public LogsPage()
    {
        InitializeComponent();

        SearchBox.TextChanged += text =>
        {
            searchQuery = text.Trim();
            Render();
        };

        LevelInfo.Click += (_, _) => OnLevelChanged();
        LevelWarn.Click += (_, _) => OnLevelChanged();
        LevelError.Click += (_, _) => OnLevelChanged();
        PauseButton.Click += async (_, _) =>
        {
            paused = PauseButton.IsChecked == true;
            PauseButton.Content = paused ? "继续" : "暂停";
            if (!paused && Visibility == Visibility.Visible) await RefreshAsync();
        };
        CopyButton.Click += (_, _) => CopyVisible();
        ClearButton.Click += (_, _) =>
        {
            clearedAt = rawLogs.Length > 0 ? rawLogs[0].Time : DateTimeOffset.UtcNow.ToString("O");
            Render();
        };

        timer.Tick += async (_, _) =>
        {
            if (Visibility == Visibility.Visible && !paused) await RefreshAsync();
        };
        Loaded += async (_, _) =>
        {
            if (Visibility == Visibility.Visible)
            {
                timer.Start();
                await RefreshAsync();
            }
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
            if (Visibility == Visibility.Visible)
            {
                if (!timer.IsEnabled) timer.Start();
                await RefreshAsync();
            }
            else
            {
                timer.Stop();
                rawLogs = Array.Empty<LogEntry>();
                LogsRepeater.ItemsSource = null;
            }
        });
    }

    private void OnLevelChanged()
    {
        var selected = new List<string>(3);
        if (LevelInfo.IsChecked) selected.Add("Info");
        if (LevelWarn.IsChecked) selected.Add("Warn");
        if (LevelError.IsChecked) selected.Add("Error");
        LevelFilterButton.Content = selected.Count switch
        {
            3 => "全部级别",
            0 => "未选级别",
            _ => string.Join(", ", selected)
        };
        Render();
    }

    private bool MatchesLevel(string level) => level.ToLowerInvariant() switch
    {
        "error" => LevelError.IsChecked,
        "warn" => LevelWarn.IsChecked,
        _ => LevelInfo.IsChecked
    };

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
            MatchesLevel(e.Level) &&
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
        LogsContainer.Visibility = items.Count > 0 ? Visibility.Visible : Visibility.Collapsed;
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
