using System;
using System.Collections.Generic;
using System.Linq;
using System.Net;
using System.Net.Sockets;

namespace Dit.Services;

// WinINet uses host patterns, not CIDR notation.
internal sealed record ProxyBypass(bool BypassLAN, string[] Entries)
{
    public static ProxyBypass Default => new(true, ProxyExceptions.Loopback.Select(Normalize).ToArray());

    private static IEnumerable<string> LocalPatterns()
    {
        yield return "<local>";
        foreach (var entry in ProxyExceptions.Lan)
        {
            // WinINet matches bracketed IPv6 hosts by their text prefix.
            var patterns = entry switch
            {
                "fc00::/7" => new[] { "[fc*]", "[fd*]" },
                "fe80::/10" => new[] { "[fe8*]", "[fe9*]", "[fea*]", "[feb*]" },
                _ => Expand(entry)
            };
            foreach (var pattern in patterns) yield return pattern;
        }
    }

    public static ProxyBypass Parse(bool lan, string input)
    {
        var entries = input.Split(new[] { ',', ';', '\r', '\n' },
            StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries);
        return new(lan, entries.Select(Normalize).Distinct(StringComparer.OrdinalIgnoreCase).ToArray());
    }

    // Enumerate only the partial octet. A /12 needs 16 patterns, not
    // a million addresses. A /25 uses exact hosts to avoid matching siblings.
    private static IEnumerable<string> Expand(string entry)
    {
        if (!entry.Contains('/')) { yield return entry; yield break; }
        var network = IPNetwork.Parse(entry);
        var bytes = network.BaseAddress.GetAddressBytes();
        int count = (network.PrefixLength + 7) / 8;
        int variants = 1 << (count * 8 - network.PrefixLength);
        int start = bytes[count - 1];
        for (int i = 0; i < variants; i++)
        {
            bytes[count - 1] = (byte)(start + i);
            yield return string.Join(".", bytes.Take(count)) + (count == 4 ? "" : ".*");
        }
    }

    private static string Normalize(string host)
    {
        if (IPNetwork.TryParse(host, out var network) && network.PrefixLength > 0 &&
            network.BaseAddress.AddressFamily == AddressFamily.InterNetwork) return network.ToString();
        if (!host.Contains('%') && IPAddress.TryParse(host, out var ip))
            return ip.AddressFamily == AddressFamily.InterNetworkV6 ? $"[{ip}]" : ip.ToString();
        var domain = host.StartsWith("*.") ? host[2..] : host;
        if (Uri.CheckHostName(domain) == UriHostNameType.Dns && domain.Any(char.IsLetter) &&
            domain.All(c => char.IsAsciiLetterOrDigit(c) || c is '-' or '.')) return host;
        if (host.EndsWith(".*", StringComparison.Ordinal))
        {
            var octets = host[..^2].Split('.');
            if (octets.Length <= 3 && octets.All(s => byte.TryParse(s, out var n) && s == n.ToString()))
                return host;
        }
        throw new FormatException($"无效绕过地址：{host}。请使用域名、IP、IPv4 网段或通配符");
    }

    public string Merge(string? existing) => string.Join(";", (existing ?? "").Split(';',
        StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries)
        .Concat((Entries ?? Array.Empty<string>()).SelectMany(Expand)).Concat(BypassLAN ? LocalPatterns() : Array.Empty<string>())
        .Distinct(StringComparer.OrdinalIgnoreCase));
}
