package remote

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"io"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"
)

type StartArgs struct {
	Raw       string
	Options   kernel.StartOptions
	Overrides model.Overrides
}
type ReloadArgs struct {
	Raw        string
	Selections map[string]string
}
type Log struct{ Level, Text string }
type Sample struct {
	Stats model.TrafficStats
	Logs  []Log
}
type endpoint struct {
	engine kernel.Kernel
	mu     sync.Mutex
	logs   []Log
}

// The service owns all filesystem paths, management endpoints and TUN handles.
// Rebuild runtime fields instead of trusting a profile received over the pipe.
func profile(raw string, opts kernel.StartOptions, compiler kernel.Compiler) (string, error) {
	if opts.VPN || opts.TunFD != 0 || opts.MixedPort < 1024 || opts.MixedPort > 65535 {
		return "", errors.New("invalid desktop options")
	}
	var input map[string]any
	if err := yaml.Unmarshal([]byte(raw), &input); err != nil {
		return "", err
	}
	cfg := map[string]any{}
	for _, k := range []string{
		"proxies", "proxy-groups", "proxy-providers", "rule-providers", "rules", "sub-rules",
		"dns", "sniffer", "hosts", "ipv6", "log-level", "tcp-concurrent", "unified-delay",
		"find-process-mode", "geodata-mode", "geodata-loader", "global-client-fingerprint",
		"authentication", "profile",
	} {
		if value, ok := input[k]; ok {
			cfg[k] = value
		}
	}
	for _, k := range []string{"proxy-providers", "rule-providers"} {
		if cfg[k] == nil {
			continue
		}
		providers, ok := cfg[k].(map[string]any)
		if !ok {
			return "", errors.New("invalid provider map")
		}
		for _, v := range providers {
			provider, ok := v.(map[string]any)
			if !ok || (provider["type"] != "http" && provider["type"] != "inline") {
				return "", errors.New("服务模式仅支持 HTTP 和内联提供者")
			}
			delete(provider, "path")
		}
	}
	if cfg["dns"] != nil {
		dns, ok := cfg["dns"].(map[string]any)
		if !ok {
			return "", errors.New("invalid DNS configuration")
		}
		delete(dns, "listen")
	}
	mode, _ := input["mode"].(string)
	m, err := routing.ParseMode(mode)
	if err != nil {
		return "", err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return compiler.InjectRuntime(string(data), routing.Config{Mode: m}, opts)
}

func (s *endpoint) Start(in StartArgs, _ *struct{}) error {
	raw, err := profile(in.Raw, in.Options, s.engine)
	if err != nil {
		return err
	}
	if err = s.engine.Configure(in.Overrides); err != nil {
		return err
	}
	return s.engine.Start(raw, in.Options)
}
func (s *endpoint) Stop(_ struct{}, _ *struct{}) error             { return s.engine.Stop() }
func (s *endpoint) Configure(o model.Overrides, _ *struct{}) error { return s.engine.Configure(o) }
func (s *endpoint) SetMixedPort(port int, _ *struct{}) error {
	if port < 1024 || port > 65535 {
		return errors.New("port must be between 1024 and 65535")
	}
	return s.engine.SetMixedPort(port)
}
func (s *endpoint) Reload(in ReloadArgs, _ *struct{}) error {
	raw, err := profile(in.Raw, s.engine.RuntimeOptions(), s.engine)
	if err != nil {
		return err
	}
	return s.engine.Reload(raw, in.Selections)
}
func (s *endpoint) Traffic(_ struct{}, out *Sample) error {
	stats, err := s.engine.Traffic()
	s.mu.Lock()
	*out = Sample{stats, s.logs}
	s.logs = nil
	s.mu.Unlock()
	return err
}
func (s *endpoint) log(level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.logs) < 1000 {
		s.logs = append(s.logs, Log{level, msg})
	}
}

// jsonrpc emits one line per request. Limit each request and the number of
// concurrent handlers, including when a peer stops reading its responses.
type requestStream struct {
	net.Conn
	size int
}

func (s *requestStream) Read(p []byte) (int, error) {
	n, err := s.Conn.Read(p)
	for _, b := range p[:n] {
		s.size++
		if s.size > 32<<20 {
			return 0, errors.New("kernel request too large")
		}
		if b == '\n' {
			s.size = 0
		}
	}
	return n, err
}

func (s *requestStream) Write(p []byte) (int, error) {
	if err := s.Conn.SetWriteDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return 0, err
	}
	n, err := s.Conn.Write(p)
	if err != nil {
		s.Conn.Close()
	}
	return n, err
}

type codec struct {
	rpc.ServerCodec
	slots chan struct{}
}

func (c *codec) ReadRequestHeader(r *rpc.Request) error {
	if err := c.ServerCodec.ReadRequestHeader(r); err != nil {
		return err
	}
	select {
	case c.slots <- struct{}{}:
		return nil
	default:
		return io.ErrShortBuffer
	}
}
func (c *codec) WriteResponse(r *rpc.Response, v any) error {
	defer func() { <-c.slots }()
	return c.ServerCodec.WriteResponse(r, v)
}

func Serve(conn net.Conn, engine kernel.Kernel) error {
	defer conn.Close()
	defer engine.Stop()
	s := &endpoint{engine: engine}
	engine.SetLogHandler(s.log)
	server := rpc.NewServer()
	if err := server.RegisterName("Kernel", s); err != nil {
		return err
	}
	stream := &requestStream{Conn: conn}
	server.ServeCodec(&codec{jsonrpc.NewServerCodec(stream), make(chan struct{}, 64)})
	return nil
}
