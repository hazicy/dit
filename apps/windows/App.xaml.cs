using Microsoft.UI.Xaml;
using Microsoft.Windows.AppLifecycle;
using System;

namespace Dit;

public partial class App : Application
{
    private MainWindow? window;
    public App()
    {
        InitializeComponent();
        UnhandledException += (_, e) =>
        {
            System.IO.File.WriteAllText(
                System.IO.Path.Combine(System.IO.Path.GetTempPath(), "dit_crash.log"),
                e.Message + "\n" + e.Exception);
        };
    }

    protected override async void OnLaunched(LaunchActivatedEventArgs args)
    {
        var cmdArgs = Environment.GetCommandLineArgs();
        var elevatedRelaunch = Array.Exists(cmdArgs, a => string.Equals(a, "--elevated", StringComparison.OrdinalIgnoreCase));
        AppInstance mainInstance = AppInstance.FindOrRegisterForKey("dit_main_instance");
        if (!mainInstance.IsCurrent && elevatedRelaunch)
        {
            for (int i = 0; i < 15 && !mainInstance.IsCurrent; i++)
            {
                await System.Threading.Tasks.Task.Delay(100);
                mainInstance = AppInstance.FindOrRegisterForKey("dit_main_instance");
            }
        }
        if (!mainInstance.IsCurrent)
        {
            await mainInstance.RedirectActivationToAsync(AppInstance.GetCurrent().GetActivatedEventArgs());
            Exit();
            return;
        }
        mainInstance.Activated += (_, _) => window?.ShowMain();

        var minimized = Array.Exists(cmdArgs, a => string.Equals(a, "--minimized", StringComparison.OrdinalIgnoreCase));

        window = new MainWindow();
        if (minimized)
            window.AppWindow.Hide();
        else
            window.Activate();
        window.DispatcherQueue.TryEnqueue(async () =>
            await Services.AppState.Current.RunSubscriptionOp(Services.FeedAction.List, "", ""));
    }
}
