package subscription

import (
	"context"
	"dit/internal/model"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxBody = 4 << 20

var uuidPattern = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")

func decodeBase64(s string) string {
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, e := enc.DecodeString(s); e == nil && utf8.Valid(b) {
			return string(b)
		}
	}
	return ""
}

// Parse decodes a Clash/Mihomo YAML, raw URI list, or base64-encoded subscription into kernel-independent nodes.
func Parse(body string) ([]model.Node, error) {
	if len(body) > MaxBody || !utf8.ValidString(body) {
		return nil, errors.New("invalid or oversized subscription")
	}
	if nodes, ok, err := parseClashYAML(body); ok {
		return nodes, err
	}
	if !strings.Contains(body, "://") {
		body = decodeBase64(strings.Join(strings.Fields(body), ""))
	}
	var nodes []model.Node
	for i, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(nodes) >= 10000 {
			return nil, errors.New("too many nodes")
		}
		n, err := parseLink(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		return nil, errors.New("empty or invalid subscription")
	}
	return nodes, nil
}

func parseLink(line string) (model.Node, error) {
	var n model.Node
	invalid := errors.New("invalid or unsupported link")
	u, e := url.Parse(line)
	if e != nil || u.Hostname() == "" || u.User == nil || u.User.Username() == "" || (u.Path != "" && u.Path != "/") {
		return n, invalid
	}
	if _, ok := u.User.Password(); ok {
		return n, invalid
	}
	port, e := strconv.ParseUint(u.Port(), 10, 16)
	if e != nil || port == 0 {
		return n, invalid
	}
	n.Name = u.Fragment
	if n.Name == "" {
		n.Name = u.Hostname()
	}
	if strings.IndexFunc(n.Name, unicode.IsControl) >= 0 || !utf8.ValidString(n.Name) {
		return n, invalid
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return n, invalid
	}
	for _, v := range q {
		if len(v) != 1 {
			return n, invalid
		}
	}
	take := func(k, def string) string {
		if !q.Has(k) {
			return def
		}
		v := q.Get(k)
		q.Del(k)
		return v
	}
	user := u.User.Username()
	if !utf8.ValidString(user) {
		return n, invalid
	}
	n.Server = u.Hostname()
	n.Port = uint16(port)
	switch u.Scheme {
	case "ss":
		method, password, _ := strings.Cut(decodeBase64(user), ":")
		if password == "" || (method != "aes-128-gcm" && method != "aes-256-gcm" && method != "chacha20-ietf-poly1305") {
			return n, invalid
		}
		n.Protocol = model.ProtocolShadowsocks
		n.Method = method
		n.Password = password
	case "trojan", "vless":
		security := "tls"
		if u.Scheme == "vless" {
			if !uuidPattern.MatchString(user) || take("encryption", "none") != "none" {
				return n, invalid
			}
			n.Protocol = model.ProtocolVLESS
			n.UUID = user
			security = "none"
		} else {
			n.Protocol = model.ProtocolTrojan
			n.Password = user
		}
		switch take("security", security) {
		case "tls":
			tlsCfg := &model.TLSConfig{Enabled: true}
			if q.Has("sni") {
				tlsCfg.ServerName = take("sni", "")
			}
			n.TLS = tlsCfg
		case "none":
			if u.Scheme != "vless" {
				return n, invalid
			}
		default:
			return n, invalid
		}
		switch take("type", "tcp") {
		case "tcp":
		case "ws":
			path := take("path", "/")
			if !strings.HasPrefix(path, "/") {
				return n, invalid
			}
			ws := &model.TransportConfig{Type: "ws", Path: path}
			if q.Has("host") {
				ws.Host = take("host", "")
			}
			n.Transport = ws
		default:
			return n, invalid
		}
	default:
		return n, invalid
	}
	if len(q) > 0 {
		return n, errors.New("unsupported link option")
	}
	return n, nil
}

// Download fetches a remote subscription over HTTP/HTTPS with redirect and size limits.
func Download(source string) (string, error) {
	body, _, err := DownloadWithInfo(source)
	return body, err
}

func DownloadWithInfo(source string) (string, string, error) {
	return DownloadContext(context.Background(), source)
}
func DownloadContext(ctx context.Context, source string) (string, string, error) {
	u, e := url.Parse(source)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return "", "", errors.New("HTTP or HTTPS URL required")
	}
	client := http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if (r.URL.Scheme != "https" && r.URL.Scheme != "http") || len(via) > 5 {
				return errors.New("redirect rejected")
			}
			return nil
		},
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if e != nil {
		return "", "", errors.New("invalid subscription URL")
	}
	req.Header.Set("User-Agent", "clash.meta/1.19 mihomo/1.19")
	resp, e := client.Do(req)
	if e != nil {
		return "", "", errors.New("subscription download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("subscription HTTP %d", resp.StatusCode)
	}
	body, e := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if e != nil || len(body) > MaxBody {
		return "", "", errors.New("invalid or oversized subscription")
	}
	return string(body), resp.Header.Get("Subscription-Userinfo"), nil
}
