using Dit.Services;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;

namespace Dit;

public sealed partial class MainWindow : Window
{
    private readonly AppState state = AppState.Current;
    private readonly TrayService tray;
    private bool allowClose;

    [DllImport("user32.dll")]
    private static extern uint GetDpiForWindow(IntPtr hwnd);

    public MainWindow()
    {
        state.Initialize(DispatcherQueue);
        InitializeComponent();

        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

        var iconPath = Path.Combine(AppContext.BaseDirectory, "Assets", "dit.ico");
        if (File.Exists(iconPath)) AppWindow.SetIcon(iconPath);
        tray = new TrayService(TrayIcon, state, iconPath, ShowMain, () =>
        {
            allowClose = true;
            Close();
        });

        var area = DisplayArea.GetFromWindowId(AppWindow.Id, DisplayAreaFallback.Primary).WorkArea;
        var scale = GetDpiForWindow(WinRT.Interop.WindowNative.GetWindowHandle(this)) / 96.0;
        var winW = Math.Min(area.Width, Math.Clamp(area.Width / 2, (int)(920 * scale), (int)(1180 * scale)));
        var winH = Math.Min(area.Height, Math.Clamp((int)(area.Height * 0.62), (int)(640 * scale), (int)(780 * scale)));
        var winX = area.X + (area.Width - winW) / 2;
        var winY = area.Y + (area.Height - winH) / 2;
        var savedBounds = DitCore.GetSetting("win_bounds", "").Split(',');
        if (savedBounds.Length == 4 &&
            int.TryParse(savedBounds[0], out var sx) &&
            int.TryParse(savedBounds[1], out var sy) &&
            int.TryParse(savedBounds[2], out var sw) &&
            int.TryParse(savedBounds[3], out var sh) &&
            sw >= (int)(640 * scale) && sh >= (int)(440 * scale) &&
            sx >= area.X - 100 && sy >= area.Y - 100 &&
            sx < area.X + area.Width - 100 && sy < area.Y + area.Height - 100)
        {
            winX = sx; winY = sy; winW = sw; winH = sh;
        }
        AppWindow.Resize(new Windows.Graphics.SizeInt32(winW, winH));
        AppWindow.Move(new Windows.Graphics.PointInt32(winX, winY));

        if (AppWindow.Presenter is OverlappedPresenter presenter)
        {
            presenter.PreferredMinimumWidth = Math.Min(area.Width, (int)(640 * scale));
            presenter.PreferredMinimumHeight = Math.Min(area.Height, (int)(440 * scale));
        }

        Nav.SizeChanged += (_, args) =>
        {
            var compact = args.NewSize.Width < 760;
            Nav.PaneDisplayMode = compact
                ? NavigationViewPaneDisplayMode.LeftCompact
                : NavigationViewPaneDisplayMode.Left;
            Nav.IsPaneOpen = !compact;
        };
        Nav.SelectionChanged += (_, _) =>
        {
            if (Nav.SelectedItem is NavigationViewItem { Tag: string tag } && Enum.TryParse<NavPage>(tag, out var page))
                ShowPage(page);
        };
        Nav.SelectedItem = Nav.MenuItems[0];

        state.Notification += ShowToast;
        state.StateChanged += SyncTitle;
        state.ErrorOccurred += ShowError;
        state.NavigationRequested += NavigateTo;
        Notice.Closed += (_, _) => Notice.Visibility = Visibility.Collapsed;
        if (Content is FrameworkElement rootEl)
            rootEl.ActualThemeChanged += (_, _) => SyncTitle();

        AppWindow.Closing += (_, args) =>
        {
            var pos = AppWindow.Position;
            var size = AppWindow.Size;
            if (size.Width > 0 && size.Height > 0)
                DitCore.SetSetting("win_bounds", $"{pos.X},{pos.Y},{size.Width},{size.Height}");
            if (!allowClose && state.CloseToTray)
            {
                args.Cancel = true;
                AppWindow.Hide();
                TrimMemory();
            }
        };

        Closed += (_, _) =>
        {
            state.Notification -= ShowToast;
            state.StateChanged -= SyncTitle;
            state.ErrorOccurred -= ShowError;
            state.NavigationRequested -= NavigateTo;
            toastVersion++;
            tray.Dispose();
            state.Shutdown();
        };
        SyncTitle();
    }

    private int toastVersion;
    private async void ShowToast(string message)
    {
        var version = ++toastVersion;
        ToastLabel.Text = message;
        ToastPanel.Opacity = 1;
        await System.Threading.Tasks.Task.Delay(2100);
        if (version == toastVersion) ToastPanel.Opacity = 0;
    }

    private void ShowPage(NavPage page)
    {
        DashboardView.Visibility = page == NavPage.Dashboard ? Visibility.Visible : Visibility.Collapsed;
        ProxiesView.Visibility = page == NavPage.Proxies ? Visibility.Visible : Visibility.Collapsed;
        ConnectionsView.Visibility = page == NavPage.Connections ? Visibility.Visible : Visibility.Collapsed;
        RulesView.Visibility = page == NavPage.Rules ? Visibility.Visible : Visibility.Collapsed;
        LogsView.Visibility = page == NavPage.Logs ? Visibility.Visible : Visibility.Collapsed;
        SubscriptionsView.Visibility = page == NavPage.Subscriptions ? Visibility.Visible : Visibility.Collapsed;
        SettingsView.Visibility = page == NavPage.Settings ? Visibility.Visible : Visibility.Collapsed;
    }

    private void NavigateTo(NavPage page)
    {
        var tag = page.ToString();
        foreach (var item in Nav.MenuItems)
        {
            if (item is NavigationViewItem nvi && nvi.Tag as string == tag)
            {
                Nav.SelectedItem = nvi;
                return;
            }
        }
        foreach (var item in Nav.FooterMenuItems)
        {
            if (item is NavigationViewItem nvi && nvi.Tag as string == tag)
            {
                Nav.SelectedItem = nvi;
                return;
            }
        }
    }

    public void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    private void SyncTitle()
    {
        TitleStatusDot.Fill = ThemeHelper.Brush(Content as FrameworkElement, state.StatusText switch
        {
            "已连接" => "DitStatusSuccessBrush",
            "连接中" or "运行中" => "DitStatusWarningBrush",
            _ => "DitStatusMutedBrush"
        });
    }

    [DllImport("kernel32.dll")]
    private static extern bool SetProcessWorkingSetSize(IntPtr proc, nint min, nint max);

    private static void TrimMemory()
    {
        GC.Collect(GC.MaxGeneration, GCCollectionMode.Optimized, blocking: false);
        using var proc = Process.GetCurrentProcess();
        SetProcessWorkingSetSize(proc.Handle, -1, -1);
    }

    private void ShowError(string message)
    {
        Notice.Message = message;
        Notice.Visibility = Visibility.Visible;
        Notice.IsOpen = true;
    }
}
