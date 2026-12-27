package subscription

import (
	"dit/internal/model"
	"encoding/base64"
	"strings"
	"testing"
)

const trojan = "trojan://pass%40word@example.org:443?sni=example.org#%E9%A6%99%E6%B8%AF"
const vless = "vless://11111111-2222-3333-4444-555555555555@[::1]:443?security=tls&type=ws&path=%2Fproxy&host=example.org"
const ss = "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#local"

func TestPortableIDs(t *testing.T) {
	for _, id := range []string{"", "../test", "a/b", "a:b", "A", strings.Repeat("a", 65)} {
		if model.ValidID(id) {
			t.Fatal(id)
		}
	}
	if !model.ValidID("home-01_v2") {
		t.Fatal("valid id rejected")
	}
}

func TestParse(t *testing.T) {
	text := trojan + "\n" + vless + "\n" + ss
	for _, s := range []string{
		text,
		base64.StdEncoding.EncodeToString([]byte(text)),
		base64.RawURLEncoding.EncodeToString([]byte(text)),
	} {
		nodes, err := Parse(s)
		if err != nil || len(nodes) != 3 {
			t.Fatal(err)
		}
		if nodes[0].Name != "香港" || nodes[0].Password != "pass@word" ||
			nodes[1].Server != "::1" || nodes[1].Transport == nil || nodes[1].Transport.Path != "/proxy" ||
			nodes[2].Method != "aes-128-gcm" {
			t.Fatal("incorrect node decoding")
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, s := range []string{
		"",
		"ss://bad",
		"trojan://secret@host:443?allowInsecure=1",
		"vless://invalid@host:443",
		vless + "&type=tcp",
		strings.Repeat("x", MaxBody+1),
	} {
		if _, err := Parse(s); err == nil {
			t.Error("invalid subscription accepted")
		}
	}
	if _, err := Download("ftp://example.org"); err == nil {
		t.Fatal("accepted non-HTTP scheme")
	}
}

func TestParseClashYAML(t *testing.T) {
	doc := `
proxies:
  - name: 香港 SS
    type: ss
    server: 1.2.3.4
    port: 8388
    cipher: aes-256-gcm
    password: secret
  - name: 日本 Trojan
    type: trojan
    server: jp.example.org
    port: 443
    password: pass
    sni: jp.example.org
    network: ws
    ws-opts:
      path: /ws
      headers:
        Host: cdn.example.org
  - name: 美国 VLESS
    type: vless
    server: us.example.org
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    tls: true
    servername: us.example.org
`
	nodes, err := Parse(doc)
	if err != nil || len(nodes) != 3 {
		t.Fatalf("unexpected result: len=%d err=%v", len(nodes), err)
	}
	if nodes[0].Protocol != model.ProtocolShadowsocks || nodes[0].Method != "aes-256-gcm" {
		t.Fatalf("bad ss node: %+v", nodes[0])
	}
	if nodes[1].Protocol != model.ProtocolTrojan || nodes[1].Transport == nil || nodes[1].Transport.Host != "cdn.example.org" {
		t.Fatalf("bad trojan node: %+v", nodes[1])
	}
	if nodes[2].Protocol != model.ProtocolVLESS || nodes[2].TLS == nil || nodes[2].TLS.ServerName != "us.example.org" {
		t.Fatalf("bad vless node: %+v", nodes[2])
	}
}
