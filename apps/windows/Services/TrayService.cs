using H.NotifyIcon;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.IO;
using System.Windows.Input;

namespace Dit.Services;

internal sealed class RelayCommand : ICommand
{
    private readonly Action execute;
    public RelayCommand(Action execute) => this.execute = execute;
    public event EventHandler? CanExecuteChanged { add { } remove { } }
    public bool CanExecute(object? parameter) => true;
    public void Execute(object? parameter) => execute();
}

internal sealed class TrayService : IDisposable
{
    private readonly TaskbarIcon icon;
    private readonly AppState state;
    private readonly System.Drawing.Icon? drawingIcon;
    private readonly MenuFlyoutItem trayToggle = new() { Icon = new FontIcon { Glyph = "\uE774" } };
    private readonly RadioMenuFlyoutItem[] trayModes =
    {
        new() { Text = "规则", Tag = "rule" },
        new() { Text = "全局", Tag = "global" },
        new() { Text = "直连", Tag = "direct" }
    };

    public TrayService(TaskbarIcon icon, AppState state, string iconPath, Action showWindow, Action exitApp)
    {
        this.icon = icon;
        this.state = state;
        if (File.Exists(iconPath))
        {
            drawingIcon = new System.Drawing.Icon(iconPath);
            icon.Icon = drawingIcon;
        }
        icon.LeftClickCommand = icon.DoubleClickCommand = new RelayCommand(showWindow);
        var menu = new MenuFlyout();
        var show = new MenuFlyoutItem { Text = "显示 dit", Icon = new FontIcon { Glyph = "\uE8A7" } };
        var exit = new MenuFlyoutItem { Text = "退出", Icon = new FontIcon { Glyph = "\uE7E8" } };
        var modes = new MenuFlyoutSubItem { Text = "分流模式" };
        show.Click += (_, _) => showWindow();
        trayToggle.Click += TrayToggle_Click;
        exit.Click += (_, _) => exitApp();
        foreach (var item in trayModes)
        {
            item.Click += TrayMode_Click;
            modes.Items.Add(item);
        }
        menu.Items.Add(show);
        menu.Items.Add(trayToggle);
        menu.Items.Add(modes);
        menu.Items.Add(new MenuFlyoutSeparator());
        menu.Items.Add(exit);
        icon.ContextFlyout = menu;
        Sync();
        icon.ForceCreate();
        state.StateChanged += Sync;
    }

    private async void TrayMode_Click(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string mode }) await state.SetMode(mode);
    }

    private async void TrayToggle_Click(object sender, RoutedEventArgs e) => await state.ToggleConnection();

    private void Sync()
    {
        foreach (var item in trayModes)
        {
            item.IsEnabled = !state.SwitchingMode && !state.Busy;
            item.IsChecked = Equals(item.Tag, state.Mode);
        }
        trayToggle.Text = state.Running ? "断开" : "连接";
        trayToggle.IsEnabled = !state.SwitchingMode && !state.Busy && (state.Running || state.Nodes.Length > 0);
        icon.ToolTipText = $"dit · {state.StatusText}";
    }

    public void Dispose()
    {
        state.StateChanged -= Sync;
        icon.Dispose();
        drawingIcon?.Dispose();
    }
}
