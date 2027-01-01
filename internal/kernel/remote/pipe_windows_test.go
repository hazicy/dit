package remote

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"

	"github.com/tailscale/go-winio"
)

// Exercise real Windows pipe access rights and process IDs on CI without
// installing a service or changing the machine's network settings.
func TestWindowsPipe(t *testing.T) {
	path := pipeName(fmt.Sprintf("test-%d", os.Getpid()))
	listener, err := winio.ListenPipe(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	p := &probe{Kernel: mihomo.NewEmbeddedEngine(t.TempDir())}
	finished := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			err = Serve(conn, p)
		}
		finished <- err
	}()
	client := New(p, func(ctx context.Context) (net.Conn, error) {
		return dialVerified(ctx, path, uint32(os.Getpid()))
	})
	if err = client.Start("mode: rule", kernel.StartOptions{MixedPort: 2080}); err != nil {
		t.Fatal(err)
	}
	if err = client.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session did not release pipe")
	}
}
