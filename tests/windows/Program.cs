using Dit.Services;
using System.Diagnostics;

static void Check(bool condition, string message)
{
    if (!condition) throw new InvalidOperationException(message);
}

var traffic = new TrafficMonitor();
traffic.Reset();
var tick = Stopwatch.Frequency;
traffic.Record(500, 400, tick);
Check(traffic.TotalTraffic == "0B", "Initial totals must be excluded");
traffic.Record(520, 500, tick * 2);
Check(traffic.DownloadSpeed == "100B/s" && traffic.UploadSpeed == "20B/s", "Incorrect transfer rates");
traffic.Record(2, 3, tick * 3);
Check(traffic.TotalTraffic == "125B", "Counter restart lost traffic");
traffic.Reset();
Check(traffic.TotalTraffic == "0B" && traffic.DownloadSpeed == "—", "Session reset failed");

ProxyGroup[] groups =
[
    new("group", "Selector", null, true, "A", null, null, null, ["A", "B", "DIRECT", "REJECT", "region"], null, null),
    new("region", "Selector", null, true, "A", null, null, null, ["A", "C"], null, null)
];
var measured = new List<string>();
var tests = new DelayTestService(name =>
{
    measured.Add(name);
    return Task.FromResult(name == "B" ? 0L : 50L);
});
await tests.TestAll(groups);
Check(measured.SequenceEqual(["A", "B", "C"]), "Repeated or invalid latency target");
Check(tests.Results["B"] == -1 && tests.CanTestAll, "Timeout or completion state incorrect");

var pending = new TaskCompletionSource<long>();
tests = new DelayTestService(_ => pending.Task);
var run = tests.TestAll(groups);
Check(!tests.CanTestAll && tests.TestingProxy("A"), "Missing in-flight state");
tests.Reset();
pending.SetResult(100);
Check(await run == null && tests.Results.Count == 0 && tests.CanTestAll, "Stale results after reset");
Console.WriteLine("Traffic and delay checks passed.");


var defaults = ProxyBypass.Default.Merge(null).Split(';');
Check(defaults.Contains("127.*") && defaults.Contains("[::1]") && defaults.Contains("[fea*]"), "Shared exceptions lost");
var bypass = ProxyBypass.Parse(true, "localhost, LOCALHOST;*.example.org\n127.*;::1");
var merged = bypass.Merge("intranet;localhost").Split(';');
Check(merged.Count(s => s == "localhost") == 1 && merged.Contains("intranet"), "Lost OS exceptions");
Check(merged.Contains("[::1]") && merged.Contains("*.example.org"), "Missing custom bypass");
Check(Enumerable.Range(16, 16).All(i => merged.Contains($"172.{i}.*")), "Incomplete private range");
Check(!merged.Contains("172.32.*") && !merged.Contains("172.15.*"), "Overbroad private range");
Check(ProxyBypass.Parse(false, "").Merge("office") == "office", "LAN bypass should be optional");
foreach (var invalid in new[] { "https://invalid", "192.168.0.0/33", "999.*", "*", "host:80" })
{
    try { ProxyBypass.Parse(false, invalid); throw new Exception($"Accepted {invalid}"); }
    catch (FormatException) { }
}
var network = ProxyBypass.Parse(false, "192.168.0.0/16,10.0.0.128/25").Merge(null).Split(';');
Check(network.Length == 129 && network[0] == "192.168.*" && network[1] == "10.0.0.128" &&
    network[^1] == "10.0.0.255", "CIDR expansion crossed a subnet boundary");
Console.WriteLine("Proxy bypass checks passed.");
