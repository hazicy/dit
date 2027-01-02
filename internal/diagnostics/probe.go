package diagnostics

import (
	"context"
	"net"
	"strconv"
	"time"
)

// TCPDelay measures TCP handshake latency to host:port in milliseconds.
func TCPDelay(ctx context.Context, host string, port uint16) (int64, error) {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	addr := net.JoinHostPort(host, strconv.Itoa(int(port)))
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	_ = conn.Close()
	return max(time.Since(start).Milliseconds(), 1), nil
}
