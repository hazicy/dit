using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal enum FeedAction { List, Refresh, RefreshAll, Remove, Import, Subscribe }

internal sealed class SubscriptionService
{
    public RtProfileState ProfileState { get; private set; } = new("", "", 0, Array.Empty<RtProfile>());
    public string ActiveProfile => ProfileState.ActiveID;
    public Node[] Nodes { get; private set; } = Array.Empty<Node>();
    public Dictionary<string, SubscriptionDetail> Details { get; private set; } = new();
    private readonly Dictionary<string, string> updated = new();
    public string? UpdatedAt(string id) => updated.GetValueOrDefault(id);
    public event Action? Changed;

    private static async Task<Node[]> Load() =>
        (await RuntimeApi.Nodes()).Select(n => new Node(n.Id, n.Name, n.Subscription, n.Protocol)).ToArray();

    public async Task Apply(FeedAction op, string id, string source)
    {
        try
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
            Nodes = await Load();
        }
        catch (SubscriptionReloadException)
        {
            Nodes = await Load();
            RecordChange(op, id);
            throw;
        }
        if (op == FeedAction.List)
        {
            foreach (var name in Nodes.Select(n => n.Subscription).Distinct())
                updated[name] = DitCore.GetSetting($"sub_updated:{name}");
        }
        else RecordChange(op, id);
    }

    private void RecordChange(FeedAction op, string id)
    {
        if (op == FeedAction.Remove)
        {
            updated.Remove(id);
            return;
        }
        var stamp = DateTime.Now.ToString("MM-dd HH:mm");
        updated[id] = stamp;
        DitCore.SetSetting($"sub_updated:{id}", stamp);
    }

    public async Task SelectProfile(string id)
    {
        await RuntimeApi.SelectProfile(id);
        ProfileState = await RuntimeApi.Profiles();
        Changed?.Invoke();
    }

    public async Task RefreshDetails()
    {
        ProfileState = await RuntimeApi.Profiles();
        Details = (await RuntimeApi.Details()).ToDictionary(p => p.Key, p =>
            new SubscriptionDetail(p.Value.Source, p.Value.Upload, p.Value.Download, p.Value.Total, p.Value.Expire));
        Changed?.Invoke();
    }
}
