using Dit.Services;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using System;
using Forms = System.Windows.Forms;

namespace Dit;

public sealed partial class MainWindow : Window
{
    private readonly Forms.NotifyIcon tray = new() { Icon = System.Drawing.SystemIcons.Application, Text = "dit" };
    private readonly Forms.ToolStripMenuItem trayAction = new("连接");
    private readonly AppState state = AppState.Current;
    private bool allowClose;

    public MainWindow()
    {
        state.Initialize();
        InitializeComponent();

        ExtendsContentIntoTitleBar = true;
        SetTitleBar(AppTitleBar);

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

        var menu = new Forms.ContextMenuStrip();
        menu.Items.Add("显示 dit", null, (_, _) => ShowMain());
        menu.Items.Add(trayAction);
        menu.Items.Add("退出", null, (_, _) => DispatcherQueue.TryEnqueue(() => { allowClose = true; Close(); }));
        tray.ContextMenuStrip = menu;
        tray.DoubleClick += (_, _) => ShowMain();
        tray.Visible = true;
        trayAction.Click += (_, _) => DispatcherQueue.TryEnqueue(async () => await state.ToggleConnection());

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
            }
        };

        Closed += (_, _) =>
        {
            state.StateChanged -= SyncTray;
            state.ErrorOccurred -= ShowError;
            state.NavigationRequested -= NavigateTo;
            tray.Dispose();
            menu.Dispose();
            state.Shutdown();
        };
        SyncTray();
    }

    private void NavigateTo(int pageIndex)
    {
        if (pageIndex >= 0 && pageIndex < Nav.MenuItems.Count)
            Nav.SelectedItem = Nav.MenuItems[pageIndex];
    }

    private void ShowMain() => DispatcherQueue.TryEnqueue(() => { AppWindow.Show(); Activate(); });

    private void SyncTray()
    {
        trayAction.Text = state.Running ? "断开" : "连接";
        trayAction.Enabled = !state.Busy && (state.Running || state.Nodes.Length > 0);
        tray.Text = $"dit · {state.StatusText}";
        TitleStatusDot.Fill = ThemeHelper.Brush(Content as FrameworkElement, state.StatusText switch
        {
            "已连接" => "DitStatusSuccessBrush",
            "连接中" or "运行中" => "DitStatusWarningBrush",
            _ => "DitStatusMutedBrush"
        });
    }

    private void ShowError(string message)
    {
        Notice.Message = message;
        Notice.Visibility = Visibility.Visible;
        Notice.IsOpen = true;
    }
}
