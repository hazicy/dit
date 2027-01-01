using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal enum FeedAction { List, Refresh, RefreshAll, Remove, Import, Subscribe }

internal sealed class SubscriptionService
{
    public Node[] Nodes { get; private set; } = Array.Empty<Node>();
    public IReadOnlyDictionary<string, RtDetail> Details { get; private set; } = new Dictionary<string, RtDetail>();
    public IEnumerable<string> RemoteIds => Details.Where(p => p.Value.Source.Length > 0).Select(p => p.Key);
    public event Action? Changed;

    public static async Task Apply(FeedAction op, string id, string source)
    {
        switch (op)
        {
            case FeedAction.Subscribe: await RuntimeApi.Subscribe(new(id, source)); break;
            case FeedAction.Import: await RuntimeApi.ImportFeed(new(id, source)); break;
            case FeedAction.Refresh: await RuntimeApi.RefreshFeed(id); break;
            case FeedAction.Remove: await RuntimeApi.RemoveFeed(id); break;
            case FeedAction.List: break;
            default: throw new ArgumentOutOfRangeException(nameof(op));
        }
    }

    public async Task Reload()
    {
        var nodes = await RuntimeApi.Nodes();
        var details = await RuntimeApi.Details();
        Nodes = nodes.Select(n => new Node(n.Id, n.Name, n.Subscription, n.Protocol)).ToArray();
        Details = details;
        Changed?.Invoke();
    }
}
