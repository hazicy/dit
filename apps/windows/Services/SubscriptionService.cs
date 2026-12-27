using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace Dit.Services;

internal sealed class SubscriptionService
{
    public Node[] Nodes { get; private set; } = Array.Empty<Node>();
    public Dictionary<string, SubscriptionDetail> Details { get; private set; } = new();
    private readonly Dictionary<string, string> updated = new();
    public string? UpdatedAt(string id) => updated.GetValueOrDefault(id);
    public event Action? Changed;

    public async Task Apply(string op, string id, string source)
    {
        try
        {
            Nodes = await DitCore.Request(new { op, id, source });
        }
        catch (SubscriptionReloadException)
        {
            Nodes = await DitCore.Request(new { op = "list" });
            RecordChange(op, id);
            throw;
        }
        if (op == "list")
        {
            foreach (var name in Nodes.Select(n => n.Subscription).Distinct())
                updated[name] = DitCore.GetSetting($"sub_updated:{name}");
        }
        else RecordChange(op, id);
    }

    private void RecordChange(string op, string id)
    {
        if (op == "remove")
        {
            updated.Remove(id);
            return;
        }
        var stamp = DateTime.Now.ToString("MM-dd HH:mm");
        updated[id] = stamp;
        DitCore.SetSetting($"sub_updated:{id}", stamp);
    }

    public async Task RefreshDetails()
    {
        Details = await DitCore.RequestData<Dictionary<string, SubscriptionDetail>>(new { op = "subscription_details" });
        Changed?.Invoke();
    }
}
