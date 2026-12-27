using Microsoft.UI.Xaml;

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

    protected override void OnLaunched(LaunchActivatedEventArgs args)
    {
        window = new MainWindow();
        window.Activate();
        window.DispatcherQueue.TryEnqueue(async () =>
            await Services.AppState.Current.RunSubscriptionOp("list", "", ""));
    }
}
