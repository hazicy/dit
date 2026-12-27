package mihomo

import (
	"bytes"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"time"
)

var controllerHTTP = &http.Client{
	Timeout:   2 * time.Second,
	Transport: &http.Transport{Proxy: nil},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// ProcessEngine runs mihomo as an isolated child process (desktop platforms).
type ProcessEngine struct {
	Binary     string
	Root       string
	mu         sync.Mutex
	child      *exec.Cmd
	done       chan error
	ctrlPort   int
	ctrlSecret string
}

func NewProcessEngine(binary, root string) *ProcessEngine {
	return &ProcessEngine{Binary: binary, Root: root}
}

func (e *ProcessEngine) Compile(node model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	return Compile(node, route, opts)
}

func (e *ProcessEngine) CompileAll(nodes []model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	return CompileAll(nodes, route, opts)
}

func (e *ProcessEngine) InjectRuntime(rawConfig string, route routing.Config, opts kernel.StartOptions) (string, error) {
	return InjectRuntime(rawConfig, route, opts)
}

func (e *ProcessEngine) Groups() ([]model.ProxyGroup, error) {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return nil, nil
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/proxies", port), nil)
	if err != nil {
		return nil, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := controllerHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxies HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Proxies map[string]struct {
			Name    string   `json:"name"`
			Type    string   `json:"type"`
			Now     string   `json:"now"`
			Icon    string   `json:"icon"`
			All     []string `json:"all"`
			History []struct {
				Delay int64 `json:"delay"`
			} `json:"history"`
		} `json:"proxies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	out := make([]model.ProxyGroup, 0, len(payload.Proxies))
	seen := make(map[string]struct{}, len(payload.Proxies))
	appendGroup := func(name string) {
		if name == "GLOBAL" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		p, ok := payload.Proxies[name]
		if !ok || len(p.All) == 0 {
			return
		}
		seen[name] = struct{}{}
		memberTypes := make(map[string]string, len(p.All))
		memberDelays := make(map[string]int64)
		for _, m := range p.All {
			if mp, ok := payload.Proxies[m]; ok {
				if mp.Type != "" {
					memberTypes[m] = mp.Type
				}
				if n := len(mp.History); n > 0 && mp.History[n-1].Delay > 0 {
					memberDelays[m] = mp.History[n-1].Delay
				}
			}
		}
		out = append(out, model.ProxyGroup{
			Name:         name,
			Type:         p.Type,
			Now:          p.Now,
			Icon:         p.Icon,
			Proxies:      p.All,
			MemberTypes:  memberTypes,
			MemberDelays: memberDelays,
		})
	}
	if global, ok := payload.Proxies["GLOBAL"]; ok {
		for _, name := range global.All {
			appendGroup(name)
		}
	}
	for name := range payload.Proxies {
		appendGroup(name)
	}
	return out, nil
}

func (e *ProcessEngine) command(testOnly bool, path string) *exec.Cmd {
	args := []string{"-d", e.Root, "-f", path}
	if testOnly {
		args = append([]string{"-t"}, args...)
	}
	cmd := exec.Command(e.Binary, args...)
	cmd.Stderr = os.Stderr
	configureCmd(cmd)
	return cmd
}

func (e *ProcessEngine) ValidateFile(path string) error {
	return e.command(true, path).Run()
}

func (e *ProcessEngine) StartFile(path string) error {
	return e.start(path, false)
}

func (e *ProcessEngine) Start(config string, opts kernel.StartOptions) error {
	f, err := os.CreateTemp(e.Root, "dit-*.yaml")
	if err != nil {
		return err
	}
	path := f.Name()
	_, err = f.Write([]byte(config))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	if err = e.start(path, true); err != nil {
		os.Remove(path)
		return err
	}
	e.mu.Lock()
	e.ctrlPort = opts.ControllerPort
	e.ctrlSecret = opts.ControllerSecret
	e.mu.Unlock()
	if opts.ControllerPort != 0 {
		e.waitController(opts.ControllerPort, opts.ControllerSecret)
	}
	return nil
}

func (e *ProcessEngine) waitController(port int, secret string) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !e.Active() {
			return
		}
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/version", port), nil)
		if err != nil {
			return
		}
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		resp, err := controllerHTTP.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *ProcessEngine) start(path string, temporary bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.activeLocked() {
		return errors.New("engine running")
	}
	if err := e.command(true, path).Run(); err != nil {
		return err
	}
	cmd := e.command(false, path)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	e.child, e.done = cmd, done
	go func() {
		err := cmd.Wait()
		if temporary {
			os.Remove(path)
		}
		done <- err
		close(done)
	}()
	return nil
}

func (e *ProcessEngine) activeLocked() bool {
	if e.child == nil {
		return false
	}
	select {
	case <-e.done:
		e.child = nil
		return false
	default:
		return true
	}
}

func (e *ProcessEngine) Active() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.activeLocked()
}

func (e *ProcessEngine) Done() <-chan error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.done
}

func (e *ProcessEngine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.activeLocked() {
		return nil
	}
	if err := e.child.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-e.done
	e.child = nil
	e.ctrlPort = 0
	e.ctrlSecret = ""
	return nil
}

func (e *ProcessEngine) Traffic() (model.TrafficStats, error) {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return model.TrafficStats{}, nil
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/connections", port), nil)
	if err != nil {
		return model.TrafficStats{}, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := controllerHTTP.Do(req)
	if err != nil {
		return model.TrafficStats{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return model.TrafficStats{}, fmt.Errorf("controller HTTP %d", resp.StatusCode)
	}
	var payload struct {
		UploadTotal   int64 `json:"uploadTotal"`
		DownloadTotal int64 `json:"downloadTotal"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return model.TrafficStats{}, err
	}
	return model.TrafficStats{Upload: payload.UploadTotal, Download: payload.DownloadTotal}, nil
}

func (e *ProcessEngine) TestGroupDelay(group string) (map[string]int64, error) {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return nil, nil
	}
	client := &http.Client{
		Timeout:   8 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/group/%s/delay?url=%s&timeout=5000",
		port, url.PathEscape(group), url.QueryEscape("http://www.gstatic.com/generate_204"))
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("delay HTTP %d", resp.StatusCode)
	}
	var delays map[string]int64
	if err := json.NewDecoder(resp.Body).Decode(&delays); err != nil {
		return nil, err
	}
	return delays, nil
}

func (e *ProcessEngine) TestProxyDelay(name string) (int64, error) {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return -1, nil
	}
	client := &http.Client{
		Timeout:   6 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/proxies/%s/delay?url=%s&timeout=5000",
		port, url.PathEscape(name), url.QueryEscape("http://www.gstatic.com/generate_204"))
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return -1, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return -1, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return -1, fmt.Errorf("proxy delay HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Delay int64 `json:"delay"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return -1, err
	}
	if payload.Delay <= 0 {
		return -1, nil
	}
	return payload.Delay, nil
}

func (e *ProcessEngine) SelectProxy(group, name string) error {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"name": name})
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/proxies/%s", port, url.PathEscape(group))
	req, err := http.NewRequest(http.MethodPut, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := controllerHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("select proxy HTTP %d", resp.StatusCode)
	}
	return nil
}

func (e *ProcessEngine) SetMode(mode routing.Mode) error {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return nil
	}
	mihomoMode := "rule"
	if mode == routing.ModeDirect {
		mihomoMode = "direct"
	} else if mode == routing.ModeGlobal {
		mihomoMode = "global"
	}
	body, _ := json.Marshal(map[string]string{"mode": mihomoMode})
	req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("http://127.0.0.1:%d/configs", port), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := controllerHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("set mode HTTP %d", resp.StatusCode)
	}
	return nil
}

func (e *ProcessEngine) SetTUN(enabled bool) error {
	e.mu.Lock()
	active := e.activeLocked()
	port, secret := e.ctrlPort, e.ctrlSecret
	e.mu.Unlock()
	if !active || port == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]any{"tun": map[string]any{"enable": enabled}})
	req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("http://127.0.0.1:%d/configs", port), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := controllerHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("set tun HTTP %d", resp.StatusCode)
	}
	return nil
}
