//go:build !windows

package main

import (
	"bufio"
	"dit/internal/app"
	"dit/internal/bridge"
	"dit/internal/kernel/mihomo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
)

type daemon struct {
	mu      sync.Mutex
	app     *app.App
	home    string
	homeUID int
	homeGID int
	onStop  func()
	dns     dnsGuard
}

type pingReply struct {
	Active bool   `json:"active"`
	Home   string `json:"home"`
}

type openParams struct {
	Home string `json:"home"`
}

func (d *daemon) handleRaw(raw []byte) []byte {
	var envelope struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return encodeError("invalid request: " + err.Error())
	}

	switch envelope.Method {
	case "_daemon_ping":
		d.mu.Lock()
		active := d.app != nil && d.app.Active()
		home := d.home
		d.mu.Unlock()
		return encodeData(pingReply{
			Active: active,
			Home:   home,
		})

	case "_daemon_open":
		var p openParams
		if err := json.Unmarshal(envelope.Params, &p); err != nil || p.Home == "" {
			return encodeError("missing home directory")
		}
		if err := d.open(p.Home); err != nil {
			return encodeError(err.Error())
		}
		return encodeData(true)

	case "_daemon_stop":
		if err := d.closeApp(); err != nil {
			return encodeError(err.Error())
		}
		if d.onStop != nil {
			go d.onStop()
		}
		return encodeData(true)

	default:
		d.mu.Lock()
		a := d.app
		d.mu.Unlock()
		if a == nil {
			return encodeError("daemon not opened")
		}
		reply := []byte(bridge.Call(a, string(raw)))
		d.syncDNS(a)
		return reply
	}
}

func (d *daemon) syncDNS(a *app.App) {
	if a != nil && a.Active() && a.TUNEnabled() {
		d.dns.Apply("198.18.0.2")
	} else {
		d.dns.Restore()
	}
}

func (d *daemon) open(home string) error {
	clean := filepath.Clean(home)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.app != nil && d.home == clean {
		return nil
	}
	if d.app != nil {
		_ = d.app.Close()
		restoreOwnership(d.home, d.homeUID, d.homeGID)
		d.app = nil
		d.home = ""
		d.homeUID = 0
		d.homeGID = 0
	}
	uid, gid := dirOwner(clean)
	a, err := app.New(clean, mihomo.NewEmbeddedEngine(clean))
	if err != nil {
		restoreOwnership(clean, uid, gid)
		return err
	}
	restoreOwnership(clean, uid, gid)
	d.app = a
	d.home = clean
	d.homeUID = uid
	d.homeGID = gid
	return nil
}

func (d *daemon) closeApp() error {
	d.dns.Restore()
	d.mu.Lock()
	a := d.app
	home := d.home
	uid, gid := d.homeUID, d.homeGID
	d.app = nil
	d.home = ""
	d.homeUID = 0
	d.homeGID = 0
	d.mu.Unlock()
	if a == nil {
		return nil
	}
	err := a.Close()
	restoreOwnership(home, uid, gid)
	return err
}

func dirOwner(path string) (int, int) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0
	}
	return int(st.Uid), int(st.Gid)
}

func restoreOwnership(root string, uid, gid int) {
	if root == "" || os.Geteuid() != 0 || uid <= 0 {
		return
	}
	_ = filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, statErr := os.Lstat(p)
		if statErr != nil {
			return nil
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid == 0 {
			_ = os.Lchown(p, uid, gid)
		}
		return nil
	})
}

func encodeData(v any) []byte {
	b, err := json.Marshal(struct {
		Data any `json:"data"`
	}{Data: v})
	if err != nil {
		return encodeError("response encoding failed")
	}
	return b
}

func encodeError(msg string) []byte {
	b, _ := json.Marshal(struct {
		Error string `json:"error"`
	}{Error: msg})
	return b
}

func (d *daemon) streamLogs(conn net.Conn) {
	d.mu.Lock()
	a := d.app
	d.mu.Unlock()
	if a == nil {
		_, _ = conn.Write(append(encodeError("daemon not opened"), '\n'))
		return
	}
	snapshot, ch, cancel := a.SubscribeLogs()
	defer cancel()

	// Unblock when client closes the stream.
	closed := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, conn)
		close(closed)
	}()

	writeEntry := func(entry any) bool {
		b, err := json.Marshal(entry)
		if err != nil {
			return true
		}
		b = append(b, '\n')
		_, err = conn.Write(b)
		return err == nil
	}

	if b, err := json.Marshal(snapshot); err == nil {
		b = append(b, '\n')
		if _, err = conn.Write(b); err != nil {
			return
		}
	}
	for {
		select {
		case entry, ok := <-ch:
			if !ok || !writeEntry(entry) {
				return
			}
		case <-closed:
			return
		}
	}
}

func serveConn(conn net.Conn, d *daemon) {
	defer conn.Close()
	reader := bufio.NewReaderSize(conn, 1024*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			var probe struct {
				Method string `json:"method"`
			}
			if json.Unmarshal(line, &probe) == nil && probe.Method == "_daemon_logs" {
				d.streamLogs(conn)
				return
			}
			resp := d.handleRaw(line)
			resp = append(resp, '\n')
			if _, werr := conn.Write(resp); werr != nil {
				return
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return
			}
			return
		}
	}
}

func run(socketPath string, ownerUID int) error {
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(socketPath)

	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	if ownerUID >= 0 {
		if err := os.Chown(socketPath, ownerUID, -1); err != nil {
			ln.Close()
			return err
		}
		if err := os.Chmod(socketPath, 0o600); err != nil {
			ln.Close()
			return err
		}
	} else {
		if err := os.Chmod(socketPath, 0o666); err != nil {
			ln.Close()
			return err
		}
	}

	d := &daemon{}
	shutdown := func() {
		_ = d.closeApp()
		_ = ln.Close()
		_ = os.Remove(socketPath)
	}
	d.onStop = func() {
		_ = ln.Close()
		_ = os.Remove(socketPath)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		shutdown()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			continue
		}
		go serveConn(conn, d)
	}
}

func main() {
	socketPath := flag.String("socket", "/var/run/dit.sock", "unix domain socket path")
	ownerUID := flag.Int("uid", -1, "restrict socket ownership to this UID (0600)")
	flag.Parse()

	if err := run(*socketPath, *ownerUID); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
