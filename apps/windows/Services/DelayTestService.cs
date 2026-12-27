using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal sealed class DelayTestService(Func<string, Task<long>> measure)
{
    private const int BatchSize = 6;
    private int generation;
    private readonly Dictionary<string, long> delays = new(StringComparer.Ordinal);
    private readonly HashSet<string> groups = new(StringComparer.Ordinal);
    private readonly HashSet<string> proxies = new(StringComparer.Ordinal);

    public event Action? Changed;
    public IReadOnlyDictionary<string, long> Results => delays;
    public bool TestingAll { get; private set; }
    public bool CanTestAll => !TestingAll && groups.Count == 0 && proxies.Count == 0;
    public bool TestingGroup(string name) => groups.Contains(name);
    public bool TestingProxy(string name) => proxies.Contains(name);

    // Outstanding native calls can finish after the configuration changes.
    public void Reset()
    {
        generation++;
        delays.Clear();
        groups.Clear();
        proxies.Clear();
        TestingAll = false;
    }

    public void Seed(ProxyGroup[] snapshot)
    {
        foreach (var group in snapshot)
        {
            if (group.MemberDelays == null) continue;
            foreach (var (name, ms) in group.MemberDelays)
                if (ms > 0) delays.TryAdd(name, ms);
        }
    }

    internal static string[] Targets(ProxyGroup[] snapshot)
    {
        var names = snapshot.Select(g => g.Name).ToHashSet(StringComparer.Ordinal);
        return snapshot.SelectMany(g => g.Proxies ?? Array.Empty<string>())
            .Where(n => n is not ("DIRECT" or "REJECT") && !names.Contains(n)).Distinct().ToArray();
    }

    public async Task<string?> TestAll(ProxyGroup[] snapshot)
    {
        if (!CanTestAll) return null;
        var targets = Targets(snapshot);
        if (targets.Length == 0) return "没有可测速的节点";
        int current = generation;
        TestingAll = true;
        proxies.UnionWith(targets);
        Changed?.Invoke();
        try
        {
            int passed = 0;
            foreach (var batch in targets.Chunk(BatchSize))
            {
                var results = await Task.WhenAll(batch.Select(measure));
                if (current != generation) return null;
                for (int i = 0; i < batch.Length; i++)
                {
                    if (results[i] > 0) passed++;
                    delays[batch[i]] = results[i] > 0 ? results[i] : -1;
                    proxies.Remove(batch[i]);
                }
                if (proxies.Count > 0) Changed?.Invoke();
            }
            return $"测速完成 · {passed} / {targets.Length} 个节点可用";
        }
        finally
        {
            if (current == generation)
            {
                TestingAll = false;
                proxies.Clear();
                Changed?.Invoke();
            }
        }
    }

    public async Task TestGroup(ProxyGroup group, ProxyGroup[] snapshot)
    {
        if (TestingAll || !groups.Add(group.Name)) return;
        int current = generation;
        Changed?.Invoke();
        try
        {
            var results = await DitCore.TestGroupDelay(group.Name);
            if (current != generation) return;
            var names = snapshot.Select(g => g.Name).ToHashSet(StringComparer.Ordinal);
            foreach (var name in group.Proxies ?? Array.Empty<string>())
            {
                if (names.Contains(name) || name is "DIRECT" or "REJECT") continue;
                delays[name] = results.TryGetValue(name, out var ms) && ms > 0 ? ms : -1;
            }
            foreach (var (name, ms) in results)
                if (ms > 0) delays[name] = ms;
        }
        finally
        {
            if (current == generation && groups.Remove(group.Name)) Changed?.Invoke();
        }
    }

    public async Task TestProxy(string name)
    {
        if (TestingAll || !proxies.Add(name)) return;
        int current = generation;
        Changed?.Invoke();
        try
        {
            var ms = await measure(name);
            if (current == generation) delays[name] = ms > 0 ? ms : -1;
        }
        finally
        {
            if (current == generation && proxies.Remove(name)) Changed?.Invoke();
        }
    }
}
