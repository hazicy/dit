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
    private readonly ToggleMenuFlyoutItem tun = new() { Text = "TUN 模式" };
    private bool groupsDirty = true;
    private readonly MenuFlyoutSubItem groups = new() { Text = "策略组" };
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
        tun.Click += async (_, _) => await state.SetTun(tun.IsChecked);
        menu.Items.Add(tun);
        menu.Items.Add(modes);
        menu.Items.Add(groups);
        menu.Opening += (_, _) => PopulateGroups();
        menu.Items.Add(new MenuFlyoutSeparator());
        menu.Items.Add(exit);
        icon.ContextFlyout = menu;
        Sync();
        icon.ForceCreate();
        state.StateChanged += Sync;
        state.GroupsChanged += InvalidateGroups;
        state.DelayTests.Changed += InvalidateGroups;
    }

    private async void TrayMode_Click(object sender, RoutedEventArgs e)
    {
        if (sender is FrameworkElement { Tag: string mode }) await state.SetMode(mode);
    }

    private async void TrayToggle_Click(object sender, RoutedEventArgs e) => await state.ToggleConnection();

    private void InvalidateGroups() => groupsDirty = true;

    private void PopulateGroups()
    {
        groups.IsEnabled = !state.Busy && !state.SwitchingMode && state.Groups.Length > 0;
        if (!groups.IsEnabled || !groupsDirty) return;
        groupsDirty = false;
        groups.Items.Clear();
        foreach (var group in state.Groups)
        {
            var submenu = new MenuFlyoutSubItem { Text = $"{group.Name} · {group.NowDisplay}" };
            if (group.IsFixed)
            {
                var reset = new MenuFlyoutItem { Text = "恢复自动" };
                reset.Click += async (_, _) => await state.UnfixGroupProxy(group.Name);
                submenu.Items.Add(reset);
            }
            var test = new MenuFlyoutItem { Text = "测试该组延迟",
                IsEnabled = !state.DelayTests.TestingAll && !state.DelayTests.TestingGroup(group.Name) };
            test.Click += async (_, _) => await state.TestGroupDelays(group.Name);
            submenu.Items.Add(test);
            submenu.Items.Add(new MenuFlyoutSeparator());
            foreach (var member in group.Proxies ?? Array.Empty<string>())
            {
                var delay = state.DelayTests.Results.TryGetValue(member, out var ms)
                    ? ms > 0 ? $" · {ms} ms" : " · 超时" : "";
                var item = new ToggleMenuFlyoutItem { Text = member + delay,
                    IsChecked = member == group.Now, IsEnabled = group.IsSelectable };
                item.Click += async (_, _) =>
                {
                    InvalidateGroups();
                    await state.SelectGroupProxy(group.Name, member);
                };
                submenu.Items.Add(item);
            }
            groups.Items.Add(submenu);
        }
    }

    private void Sync()
    {
        foreach (var item in trayModes)
        {
            item.IsEnabled = !state.SwitchingMode && !state.Busy;
            item.IsChecked = Equals(item.Tag, state.Mode);
        }
        trayToggle.Text = state.Running ? "断开" : "连接";
        trayToggle.IsEnabled = !state.SwitchingMode && !state.Busy && (state.Running || state.Nodes.Length > 0);
        tun.IsChecked = state.TunEnabled;
        tun.IsEnabled = !state.Busy && !state.SwitchingMode;
        traySysProxy.IsChecked = state.SystemProxyEnabled;
        icon.ToolTipText = $"dit · {state.StatusText}";
    }

    public void Dispose()
    {
        state.StateChanged -= Sync;
        state.GroupsChanged -= InvalidateGroups;
        state.DelayTests.Changed -= InvalidateGroups;
        icon.Dispose();
        drawingIcon?.Dispose();
    }
}
