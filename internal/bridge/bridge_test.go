package bridge

import (
	"dit/internal/app"
	"dit/internal/kernel/mihomo"
	"encoding/json"
	"testing"
)

func TestBridge(t *testing.T) {
	root := t.TempDir()
	a, err := app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, tc := range []struct{ request, want string }{
		{`{"method":"Nodes"}`, "[]"},
		{`{"method":"Rules","params":null}`, "[]"},
		{`{"method":"History","params":"2026-02"}`, "[]"},
		{`{"method":"Details"}`, "{}"},
		{`{"method":"ImportFeed","params":{"ID":"demo","Source":"ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#node1"}}`, "1"},
		{`{"method":"RemoveFeed","params":"demo"}`, "true"},
		{`{"method":"Apply","params":{"MTU":"1450"}}`, ""},
		{`{"method":"Apply","params":{"mtu":-1}}`, ""},
		{`{"method":"Apply","params":{"unexpected":true}}`, ""},
		{`{"method":"SetRule"}`, ""},
		{`{"method":"Unknown"}`, ""},
		{`{"method":"Nodes"} {}`, ""},
	} {
		var reply struct {
			Data  json.RawMessage
			Error string
		}
		raw := Call(a, tc.request)
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		if string(reply.Data) != tc.want || (reply.Error != "") != (tc.want == "") {
			t.Errorf("%s: %s", tc.request, raw)
		}
	}
}
