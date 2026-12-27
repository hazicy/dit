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
    new("group", "Selector", "A", null, ["A", "B", "DIRECT", "REJECT", "region"], null, null),
    new("region", "Selector", "A", null, ["A", "C"], null, null)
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
