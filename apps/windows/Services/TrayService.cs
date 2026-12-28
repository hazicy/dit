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
    private static readonly Microsoft.UI.Xaml.Media.FontFamily LucideFont = new("ms-appx:///Assets/Fonts/lucide.ttf#lucide");
    private readonly MenuFlyoutItem trayToggle = new() { Icon = new FontIcon { FontFamily = LucideFont, Glyph = "\uE0E8" } };
    private readonly ToggleMenuFlyoutItem traySysProxy = new() { Text = "系统代理" };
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
        var show = new MenuFlyoutItem { Text = "显示 dit", Icon = new FontIcon { FontFamily = LucideFont, Glyph = "\uE426" } };
        var exit = new MenuFlyoutItem { Text = "退出", Icon = new FontIcon { FontFamily = LucideFont, Glyph = "\uE140" } };
        var modes = new MenuFlyoutSubItem { Text = "分流模式" };
        show.Click += (_, _) => showWindow();
        trayToggle.Click += TrayToggle_Click;
        traySysProxy.Click += (_, _) => state.SetSystemProxy(traySysProxy.IsChecked);
        exit.Click += (_, _) => exitApp();
        foreach (var item in trayModes)
        {
            item.Click += TrayMode_Click;
            modes.Items.Add(item);
        }
        menu.Items.Add(show);
        menu.Items.Add(trayToggle);
        menu.Items.Add(traySysProxy);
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
        traySysProxy.IsChecked = state.SystemProxyEnabled;
        icon.ToolTipText = $"dit · {state.StatusText}";
    }

    public void Dispose()
    {
        state.StateChanged -= Sync;
        icon.Dispose();
        drawingIcon?.Dispose();
    }
}
