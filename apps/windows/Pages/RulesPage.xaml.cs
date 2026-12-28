using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Pages;

public sealed partial class RulesPage : UserControl
{
    private readonly AppState state = AppState.Current;
    private RuleInfo[] allRules = Array.Empty<RuleInfo>();
    private long visibilityToken;

    public RulesPage()
    {
        InitializeComponent();
        SearchBox.TextChanged += _ => Render();
        RefreshButton.Click += async (_, _) => await ReloadAsync();
        MatchButton.Click += async (_, _) =>
        {
            var target = MatchInput.Text.Trim();
            if (string.IsNullOrEmpty(target)) return;
            MatchButton.IsEnabled = false;
            MatchResultText.Visibility = Visibility.Visible;
            MatchResultText.Text = "匹配中…";
            try
            {
                var m = await RuntimeApi.MatchRule(target);
                var rule = string.IsNullOrEmpty(m.RulePayload) ? m.RuleType : $"{m.RuleType}, {m.RulePayload}";
                var chain = string.IsNullOrEmpty(m.Resolved) || m.Resolved == m.Proxy ? m.Proxy : $"{m.Proxy} → {m.Resolved}";
                MatchResultText.Text = $"命中规则：{rule}   →   {chain}";
            }
            catch (Exception ex) { MatchResultText.Text = ex.Message; }
            finally { MatchButton.IsEnabled = true; }
        };
        state.StateChanged += async () =>
        {
            if (Visibility == Visibility.Visible) await ReloadAsync();
        };
        visibilityToken = RegisterPropertyChangedCallback(VisibilityProperty, async (_, _) =>
        {
            if (Visibility == Visibility.Visible)
            {
                await ReloadAsync();
            }
            else
            {
                allRules = Array.Empty<RuleInfo>();
                RulesRepeater.ItemsSource = null;
            }
        });
        Loaded += async (_, _) =>
        {
            if (Visibility == Visibility.Visible) await ReloadAsync();
        };
        Unloaded += (_, _) =>
        {
            if (visibilityToken != 0)
            {
                UnregisterPropertyChangedCallback(VisibilityProperty, visibilityToken);
                visibilityToken = 0;
            }
        };
    }

    private async void ToggleRule(object sender, RoutedEventArgs args)
    {
        if (sender is not Button { DataContext: RuleInfo rule } button) return;
        button.IsEnabled = false;
        try
        {
            await RuntimeApi.SetRule(new(rule.Index, rule.Generation, !rule.Disabled));
        }
        catch (Exception error) { state.Toast(error.Message); }
        finally { button.IsEnabled = true; await ReloadAsync(); }
    }

    private async Task ReloadAsync()
    {
        allRules = await DitCore.Rules();
        Render();
    }

    private void Render()
    {
        var q = SearchBox.Text.Trim();
        var filtered = string.IsNullOrEmpty(q)
            ? allRules
            : allRules.Where(r =>
                r.Type.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                r.Payload.Contains(q, StringComparison.OrdinalIgnoreCase) ||
                r.Proxy.Contains(q, StringComparison.OrdinalIgnoreCase)).ToArray();

        CountBadge.Visibility = filtered.Length > 0 ? Visibility.Visible : Visibility.Collapsed;
        CountText.Text = $"{filtered.Length} 条";
        RulesRepeater.ItemsSource = filtered.Take(300).ToArray();
        EmptyState.Visibility = filtered.Length == 0 ? Visibility.Visible : Visibility.Collapsed;
        EmptyText.Text = string.IsNullOrEmpty(q) ? "暂无分流规则" : "没有匹配规则";
        EmptySubText.Text = string.IsNullOrEmpty(q) ? "连接代理后即可查看生效规则" : "尝试修改搜索关键词";
    }
}
