using Dit.Services;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using System;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Pages;

internal enum RuntimeSection { Settings, Dns, Tun, Health, Providers, Rules, Live, History, Geo }

internal sealed class RuntimeDialog
{
    private readonly StackPanel content = new() { Spacing = 12, MinWidth = 360 };
    private readonly TextBlock message = Label("");
    private readonly ComboBox sections = new() { HorizontalAlignment = HorizontalAlignment.Stretch };
    private readonly ScrollViewer scroll = new() { MaxHeight = 440 };
    private int version;
    private bool busy;
    private string period = DateTime.Today.ToString("yyyy-MM-dd");
    private int offset;

    public static Task Show(FrameworkElement owner, RuntimeSection initial = RuntimeSection.Settings) =>
        new RuntimeDialog().Open(owner, initial);

    private async Task Open(FrameworkElement owner, RuntimeSection initial)
    {
        sections.ItemsSource = new[] { "运行配置", "DNS 与嗅探", "TUN", "节点健康", "提供者", "规则", "实时流量", "历史流量", "地理数据库" };
        sections.SelectedIndex = (int)initial;
        var layout = new StackPanel { Spacing = 12 };
        scroll.Content = content;
        layout.Children.Add(sections);
        layout.Children.Add(message);
        layout.Children.Add(scroll);
        var dialog = new ContentDialog { XamlRoot = owner.XamlRoot, Title = "运行时管理", Content = layout, CloseButtonText = "关闭" };
        sections.SelectionChanged += async (_, _) => { offset = 0; await Render(); };
        dialog.Opened += async (_, _) => await Render();
        dialog.Closed += (_, _) => version++;
        await dialog.ShowAsync();
    }

    private static TextBlock Label(string text) => new() { Text = text, TextWrapping = TextWrapping.Wrap, IsTextSelectionEnabled = true };
    private void Text(string text) => content.Children.Add(Label(text));

    private async Task Run(Func<Task> work)
    {
        if (busy) return;
        int token = version;
        busy = true;
        content.IsHitTestVisible = sections.IsEnabled = false;
        message.Text = "处理中…";
        try
        {
            await work();
            if (token == version) await Render("已完成");
        }
        catch (Exception ex) { message.Text = ex.Message; }
        finally { content.IsHitTestVisible = sections.IsEnabled = true; busy = false; }
    }

    private void ActionButton(string title, Func<Task> work)
    {
        var button = new Button { Content = title, HorizontalAlignment = HorizontalAlignment.Stretch };
        button.Click += async (_, _) => await Run(work);
        content.Children.Add(button);
    }

    private void Toggle(string title, bool value, Func<bool, RtOverrides> patch)
    {
        var control = new ToggleSwitch { Header = title, IsOn = value };
        control.Toggled += async (_, _) =>
        {
            await Run(() => RuntimeApi.Apply(patch(control.IsOn)));
            if (control.IsOn != value && content.Children.Contains(control)) await Render(message.Text);
        };
        content.Children.Add(control);
    }

    private void Choice(string header, string[] values, string selected, Func<string, RtOverrides> patch)
    {
        var box = new ComboBox { Header = header, ItemsSource = values, SelectedItem = selected, HorizontalAlignment = HorizontalAlignment.Stretch };
        box.SelectionChanged += async (_, _) =>
        {
            if (box.SelectedItem is string value) await Run(() => RuntimeApi.Apply(patch(value)));
        };
        content.Children.Add(box);
    }

    private TextBox Field(string hint, string value = "")
    {
        var field = new TextBox { PlaceholderText = hint, Text = value };
        content.Children.Add(field);
        return field;
    }

    private async Task Render(string status = "")
    {
        int token = ++version;
        var section = (RuntimeSection)sections.SelectedIndex;
        message.Text = status;
        content.Children.Clear();
        scroll.ChangeView(null, 0, null);
        try
        {
            switch (section)
            {
                case RuntimeSection.Settings:
                case RuntimeSection.Dns:
                case RuntimeSection.Tun:
                    var config = await RuntimeApi.Inspect();
                    if (token == version) Settings(section, config);
                    break;
                case RuntimeSection.Providers:
                    var providers = await RuntimeApi.Providers();
                    if (token != version) return;
                    foreach (var p in providers)
                    {
                        Text($"{p.Name} · {p.Kind} · {p.Vehicle} · {p.Count} 项");
                        if (DateTimeOffset.TryParse(p.UpdatedAt, out var date) && date.Year > 1) Text($"更新于 {date.LocalDateTime:g}");
                        if (p.SubscriptionInfo is { } q)
                        {
                            Text($"已用 {Bytes(q.Upload + q.Download)} / {(q.Total > 0 ? Bytes(q.Total) : "不限")}");
                            if (q.Expire > 0) Text($"到期 {DateTimeOffset.FromUnixTimeSeconds(q.Expire).LocalDateTime:d}");
                        }
                        if (!string.IsNullOrEmpty(p.LastError)) Text(p.LastError);
                        if (p.Vehicle != "Inline") ActionButton("更新", () => RuntimeApi.UpdateProvider(new(p.Kind, p.Name)));
                        if (p.Kind == "Proxy") ActionButton("健康检查", () => RuntimeApi.CheckProvider(p.Name));
                    }
                    break;
                case RuntimeSection.Health:
                    var nodes = await RuntimeApi.Health();
                    if (token != version) return;
                    foreach (var n in Page(nodes))
                    {
                        Text(n.Name + " · " + (n.Samples.Length == 0 ? "未测速" : n.Alive ? "可用" : "不可用"));
                        if (n.Samples.Length > 0) Text(string.Join("   ", n.Samples.Select(h =>
                            $"{DateTimeOffset.FromUnixTimeSeconds(h.At).LocalDateTime:T} {(h.Delay > 0 ? h.Delay + " ms" : "失败")}")));
                    }
                    break;
                case RuntimeSection.Rules:
                    var rules = await RuntimeApi.Rules();
                    if (token != version) return;
                    foreach (var r in Page(rules))
                    {
                        Text($"{r.Type} {r.Payload} → {r.Proxy} · 命中 {r.Hits} / 未命中 {r.Misses}");
                        ActionButton(r.Disabled ? "启用" : "禁用", () => RuntimeApi.SetRule(new(r.Index, r.Generation, !r.Disabled)));
                    }
                    break;
                case RuntimeSection.Geo:
                    Text("数据库更新完成后，重新加载订阅以使用新数据。");
                    ActionButton("更新 GEOIP / MMDB", RuntimeApi.UpdateGeoIP);
                    ActionButton("更新 GEOSITE", RuntimeApi.UpdateGeoSite);
                    break;
                case RuntimeSection.History:
                    var input = Field("yyyy-MM-dd 或 yyyy-MM", period);
                    ActionButton("查询", () => { period = input.Text.Trim(); offset = 0; return Task.CompletedTask; });
                    ActionButton("本月", () => { period = DateTime.Today.ToString("yyyy-MM"); offset = 0; return Task.CompletedTask; });
                    Text("分类按活跃连接采样，可能遗漏短连接。策略组统计可重叠。");
                    var history = await RuntimeApi.History(period);
                    if (token != version) return;
                    if (history.Length == 0) Text("暂无记录");
                    foreach (var u in Page(history)) Text(Usage(u));
                    break;
                case RuntimeSection.Live:
                    message.Text = "等待流量采样…";
                    while (token == version)
                    {
                        var live = await RuntimeApi.Live();
                        if (token != version) return;
                        message.Text = $"↑ {Bytes(live.Rates.UploadRate)}/s    ↓ {Bytes(live.Rates.DownloadRate)}/s";
                        content.Children.Clear();
                        foreach (var u in live.Entries) Text(Usage(u));
                    }
                    return;
            }
            if (token == version && content.Children.Count == 0) Text("暂无数据");
        }
        catch (Exception ex) { if (token == version) message.Text = ex.Message; }
    }

    private System.Collections.Generic.IEnumerable<T> Page<T>(T[] data)
    {
        const int count = 40;
        if (offset >= data.Length) offset = 0;
        if (offset > 0) ActionButton("上一页", () => { offset -= count; return Task.CompletedTask; });
        foreach (var item in data.Skip(offset).Take(count)) yield return item;
        if (offset + count < data.Length) ActionButton("下一页", () => { offset += count; return Task.CompletedTask; });
    }

    private void Settings(RuntimeSection section, RtRuntime r)
    {
        if (section == RuntimeSection.Settings)
        {
            Text($"模式 {r.Mode} · Mixed {r.MixedPort} · 修改自动保存");
            Toggle("TCP 并发", r.TCP, v => new(TCP: v));
            Toggle("统一延迟", r.Unified, v => new(Unified: v));
            Choice("日志等级", new[] { "debug", "info", "warning", "error", "silent" }, r.Log, v => new(Log: v));
        }
        else if (section == RuntimeSection.Tun)
        {
            Text($"MTU {r.MTU} · DNS {string.Join(", ", r.Hijack)}");
            if (r.VPN) { Text("系统 VPN 管理隧道参数"); return; }
            Choice("协议栈", new[] { "mixed", "system", "gvisor" }, r.Stack, v => new(Stack: v));
            var mtu = new NumberBox { Header = "MTU", Minimum = 1280, Maximum = 65535, Value = r.MTU >= 1280 ? r.MTU : 1500 };
            content.Children.Add(mtu);
            ActionButton("应用 MTU", () => RuntimeApi.Apply(new(MTU: checked((int)mtu.Value))));
        }
        else
        {
            Text($"{r.DNSMode} · {r.Servers} 个上游 · {r.FakeRange}");
            var host = Field("域名或 FakeIP");
            var result = Label("");
            var lookup = new Button { Content = "解析 / 反查" };
            lookup.Click += async (_, _) =>
            {
                lookup.IsEnabled = false;
                try
                {
                    var query = host.Text.Trim();
                    result.Text = System.Net.IPAddress.TryParse(query, out _) ? await RuntimeApi.Reverse(query)
                        : string.Join("\n", (await RuntimeApi.Resolve(query)).Select(a => $"{a.Kind}  {a.Result} · {a.Millis} ms"));
                }
                catch (Exception ex) { result.Text = ex.Message; }
                finally { lookup.IsEnabled = true; }
            };
            content.Children.Add(lookup);
            content.Children.Add(result);
            Toggle("内置 DNS", r.DNS, v => new(DNS: v));
            Toggle("DNS IPv6", r.IPv6, v => new(IPv6: v));
            Toggle("FakeIP", r.Fake, v => new(Fake: v));
            Toggle("域名嗅探", r.Sniffer, v => new(Sniffer: v));
            Toggle("覆盖目标", r.Override, v => new(Override: v));
            var servers = Field("多个 DNS 地址用逗号分隔");
            ActionButton("替换上游", () => RuntimeApi.Apply(new(Servers: servers.Text.Split(',', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries))));
            ActionButton("清理 DNS 缓存", RuntimeApi.ClearDNS);
            ActionButton("清理 FakeIP 映射", RuntimeApi.ClearFakeIP);
        }
    }

    private static string Bytes(long n) => TrafficMonitor.FormatBytes(n);
    private static string Usage(RtUsage u)
    {
        var kind = u.Dimension switch { "total" => "合计", "node" => "节点", "group" => "策略组", _ => "进程" };
        return $"{kind} {u.Name}   ↑ {Bytes(u.Upload)}   ↓ {Bytes(u.Download)}";
    }
}
