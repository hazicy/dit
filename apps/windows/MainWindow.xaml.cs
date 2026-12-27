using Dit.Services;
using H.NotifyIcon;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Windows.Input;

namespace Dit;

internal sealed class RelayCommand : ICommand
{
    private readonly Action execute;
    public RelayCommand(Action execute) => this.execute = execute;
    public event EventHandler? CanExecuteChanged { add { } remove { } }
    public bool CanExecute(object? parameter) => true;
    public void Execute(object? parameter) => execute();
}

public sealed partial class MainWindow : Window
{
    private readonly AppState state = AppState.Current;
    private System.Drawing.Icon? trayDrawingIcon;
    private bool allowClose;

    public MainWindow()
    {
        state.Initialize(DispatcherQueue);
        InitializeComponent();

        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

        var iconPath = Path.Combine(AppContext.BaseDirectory, "Assets", "dit.ico");
        if (File.Exists(iconPath))
        {
            AppWindow.SetIcon(iconPath);
            trayDrawingIcon = new System.Drawing.Icon(iconPath);
            TrayIcon.Icon = trayDrawingIcon;
        }
        TrayIcon.LeftClickCommand = new RelayCommand(ShowMain);
        TrayIcon.DoubleClickCommand = new RelayCommand(ShowMain);
        TrayIcon.ForceCreate();

        var area = DisplayArea.GetFromWindowId(AppWindow.Id, DisplayAreaFallback.Primary).WorkArea;
        var winW = Math.Clamp((int)(area.Width * 0.50), 960, Math.Min(1180, area.Width - 80));
        var winH = Math.Clamp((int)(area.Height * 0.62), 640, Math.Min(780, area.Height - 80));
        AppWindow.Resize(new Windows.Graphics.SizeInt32(winW, winH));
        AppWindow.Move(new Windows.Graphics.PointInt32(
            area.X + (area.Width - winW) / 2,
            area.Y + (area.Height - winH) / 2));

        if (AppWindow.Presenter is OverlappedPresenter presenter)
        {
            presenter.PreferredMinimumWidth = 760;
            presenter.PreferredMinimumHeight = 520;
        }

        Nav.SelectionChanged += (_, _) =>
        {
            var page = Nav.MenuItems.IndexOf(Nav.SelectedItem);
            DashboardView.Visibility = page == 0 ? Visibility.Visible : Visibility.Collapsed;
            ProxiesView.Visibility = page == 1 ? Visibility.Visible : Visibility.Collapsed;
            SubscriptionsView.Visibility = page == 2 ? Visibility.Visible : Visibility.Collapsed;
            SettingsView.Visibility = page == 3 ? Visibility.Visible : Visibility.Collapsed;
        };
        Nav.SelectedItem = Nav.MenuItems[0];

        state.StateChanged += SyncTray;
        state.ErrorOccurred += ShowError;
        state.NavigationRequested += NavigateTo;
        Notice.Closed += (_, _) => Notice.Visibility = Visibility.Collapsed;
        if (Content is FrameworkElement rootEl)
            rootEl.ActualThemeChanged += (_, _) => SyncTray();

        AppWindow.Closing += (_, args) =>
        {
            if (!allowClose && state.CloseToTray)
            {
                args.Cancel = true;
                AppWindow.Hide();
                TrimMemory();
            }
        };

        Closed += (_, _) =>
        {
            state.StateChanged -= SyncTray;
            state.ErrorOccurred -= ShowError;
            state.NavigationRequested -= NavigateTo;
            TrayIcon.Dispose();
            trayDrawingIcon?.Dispose();
            state.Shutdown();
        };
        SyncTray();
    }

    private void TrayShow_Click(object sender, RoutedEventArgs e) => ShowMain();
    private async void TrayToggle_Click(object sender, RoutedEventArgs e) => await state.ToggleConnection();
    private void TrayExit_Click(object sender, RoutedEventArgs e) { allowClose = true; Close(); }

    private void NavigateTo(int pageIndex)
    {
        if (pageIndex >= 0 && pageIndex < Nav.MenuItems.Count)
            Nav.SelectedItem = Nav.MenuItems[pageIndex];
    }

    private void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    private void SyncTray()
    {
        TrayToggleItem.Text = state.Running ? "断开" : "连接";
        TrayToggleItem.IsEnabled = !state.Busy && (state.Running || state.Nodes.Length > 0);
        TrayIcon.ToolTipText = $"dit · {state.StatusText}";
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
