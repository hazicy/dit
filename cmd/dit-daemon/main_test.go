//go:build !windows

package main

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
)

func TestDaemonPingAndOpen(t *testing.T) {
	dir := t.TempDir()
	d := &daemon{}
	defer d.closeApp()

	call := func(payload string) map[string]any {
		t.Helper()
		client, server := net.Pipe()
		go serveConn(server, d)
		defer client.Close()

		if _, err := client.Write([]byte(payload + "\n")); err != nil {
			t.Fatalf("write: %v", err)
		}
		line, err := bufio.NewReader(client).ReadBytes('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(line, &out); err != nil {
			t.Fatalf("unmarshal %q: %v", string(line), err)
		}
		return out
	}

	ping := call(`{"method":"_daemon_ping"}`)
	data, ok := ping["data"].(map[string]any)
	if !ok || data["active"] != false {
		t.Fatalf("unexpected ping reply: %+v", ping)
	}

	openReq, _ := json.Marshal(map[string]any{
		"method": "_daemon_open",
		"params": map[string]string{"home": dir},
	})
	openResp := call(string(openReq))
	if openResp["data"] != true {
		t.Fatalf("unexpected open reply: %+v", openResp)
	}

	nodesResp := call(`{"method":"Nodes"}`)
	if nodesResp["error"] != nil {
		t.Fatalf("unexpected Nodes error: %+v", nodesResp)
	}

	stopResp := call(`{"method":"_daemon_stop"}`)
	if stopResp["data"] != true {
		t.Fatalf("unexpected stop reply: %+v", stopResp)
	}
}
