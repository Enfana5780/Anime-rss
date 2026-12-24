package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/util"
	"gopkg.in/yaml.v3"
)

type Manager struct {
	DB      *db.DB
	DataDir string
	BinDir  string
	Log     *util.Logger
	Cipher  *util.Cipher

	mu        sync.Mutex
	controlMu sync.Mutex
	cmd       *exec.Cmd
	secret    string
	stopping  bool
	restarts  []time.Time
	lastStart time.Time
}

type Status struct {
	Running        bool   `json:"running"`
	Starting       bool   `json:"starting,omitempty"`
	Version        string `json:"version,omitempty"`
	Port           int    `json:"port"`
	ControllerPort int    `json:"controller_port"`
	BinaryFound    bool   `json:"binary_found"`
	Error          string `json:"error,omitempty"`
	StartedAt      string `json:"started_at,omitempty"`
}

func New(dbh *db.DB, dataDir, binDir string, log *util.Logger, cipher *util.Cipher) *Manager {
	return &Manager{DB: dbh, DataDir: dataDir, BinDir: binDir, Log: log, Cipher: cipher}
}

func (m *Manager) configPath() string { return filepath.Join(m.DataDir, "config.yaml") }
func (m *Manager) logPath() string {
	return filepath.Join(filepath.Dir(m.DataDir), "logs", "mihomo.log")
}
func (m *Manager) pidPath() string { return filepath.Join(m.DataDir, "mihomo.pid") }

func (m *Manager) BinaryPath() string {
	for _, name := range []string{"mihomo", "mihomo-linux-amd64", "clash-meta"} {
		p := filepath.Join(m.BinDir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func (m *Manager) SubscriptionURL() string {
	enc := m.DB.GetSetting("proxy_subscription")
	if enc == "" {
		return ""
	}
	plain, err := m.Cipher.Decrypt(enc)
	if err != nil {
		return ""
	}
	return plain
}

func (m *Manager) SetSubscriptionURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "https://") {
		return fmt.Errorf("订阅链接必须以 https:// 开头")
	}
	if strings.ContainsAny(raw, "\r\n") {
		return fmt.Errorf("订阅链接包含非法字符")
	}
	if _, err := url.Parse(raw); err != nil {
		return fmt.Errorf("订阅链接无效")
	}
	enc, err := m.Cipher.Encrypt(raw)
	if err != nil {
		return err
	}
	if err := m.DB.SetSetting("proxy_subscription", enc); err != nil {
		return err
	}
	return m.WriteConfig(raw)
}

func (m *Manager) generateSecret() string {
	secret := m.DB.GetSetting("proxy_secret")
	if secret == "" {
		secret = util.RandomHex(16)
		_ = m.DB.SetSetting("proxy_secret", secret)
	}
	m.secret = secret
	return secret
}

func freePort(start int) int {
	for p := start; p < start+100; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			_ = l.Close()
			return p
		}
	}
	return start
}

func (m *Manager) WriteConfig(subscription string) error {
	if err := os.MkdirAll(m.DataDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(m.DataDir, "providers"), 0o700); err != nil {
		return err
	}
	if subscription == "" {
		subscription = m.SubscriptionURL()
	}
	if subscription == "" {
		return fmt.Errorf("尚未设置代理订阅链接")
	}
	port, _ := strconv.Atoi(m.DB.GetSetting("proxy_port"))
	if port == 0 {
		port = 7890
	}
	m.mu.Lock()
	running := m.cmd != nil && m.cmd.Process != nil
	m.mu.Unlock()
	if !running {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
			port = freePort(port + 1)
			_ = m.DB.SetSetting("proxy_port", strconv.Itoa(port))
		} else {
			_ = l.Close()
		}
	}
	controller, _ := strconv.Atoi(m.DB.GetSetting("proxy_controller_port"))
	if controller == 0 {
		controller = 9090
	}
	if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", controller)); err != nil {
		controller = freePort(controller + 1)
		_ = m.DB.SetSetting("proxy_controller_port", strconv.Itoa(controller))
	} else {
		_ = l.Close()
	}
	secret := m.generateSecret()
	cfg := map[string]any{
		"mixed-port":          port,
		"bind-address":        "127.0.0.1",
		"allow-lan":           false,
		"mode":                "rule",
		"log-level":           "warning",
		"external-controller": fmt.Sprintf("127.0.0.1:%d", controller),
		"secret":              secret,
		"proxy-providers": map[string]any{
			"sub": map[string]any{
				"type":     "http",
				"url":      subscription,
				"interval": 86400,
				"path":     "./providers/sub.yaml",
				"health-check": map[string]any{
					"enable": true, "url": "https://www.gstatic.com/generate_204", "interval": 1800,
				},
			},
		},
		"proxy-groups": []any{
			map[string]any{"name": "PROXY", "type": "select", "use": []string{"sub"}},
			map[string]any{"name": "AUTO", "type": "url-test", "use": []string{"sub"}, "url": "https://www.gstatic.com/generate_204", "interval": 1800},
		},
		"rules": []string{"GEOIP,LAN,DIRECT", "GEOIP,CN,DIRECT", "MATCH,PROXY"},
	}
	if geo := m.DB.GetSetting("geox_url"); geo != "" {
		cfg["geox-url"] = map[string]any{"geoip": geo}
	}
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(m.configPath(), b, 0o600)
}

func (m *Manager) logFile() (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(m.logPath()), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(m.logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func (m *Manager) Start(ctx context.Context) error {
	// Serialize lifecycle control, but never hold m.mu while WriteConfig
	// acquires it (that caused the start request to hang forever).
	m.controlMu.Lock()
	defer m.controlMu.Unlock()

	m.mu.Lock()
	running := m.cmd != nil && m.cmd.Process != nil
	m.mu.Unlock()
	if running {
		return nil
	}
	if m.SubscriptionURL() == "" {
		return fmt.Errorf("尚未设置代理订阅链接")
	}
	if err := m.WriteConfig(""); err != nil {
		return err
	}
	geoDst := filepath.Join(m.DataDir, "geoip.metadb")
	if _, err := os.Stat(geoDst); os.IsNotExist(err) {
		if b, err := os.ReadFile(filepath.Join(m.BinDir, "geoip.metadb")); err == nil {
			_ = os.WriteFile(geoDst, b, 0o600)
		}
	}
	bin := m.BinaryPath()
	if bin == "" {
		return fmt.Errorf("未检测到 mihomo 内核。请将 mihomo 放入 app/bin/ 后重试")
	}
	if st, err := os.Stat(m.logPath()); err == nil && st.Size() > 20<<20 {
		_ = os.Remove(m.logPath() + ".1")
		_ = os.Rename(m.logPath(), m.logPath()+".1")
	}
	lf, err := m.logFile()
	if err != nil {
		return err
	}
	defer lf.Close()
	cmd := exec.Command(bin, "-d", m.DataDir, "-f", m.configPath())
	cmd.Stdout = lf
	cmd.Stderr = lf
	cmd.Dir = m.DataDir
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 mihomo 失败: %w", err)
	}
	m.mu.Lock()
	m.cmd = cmd
	m.stopping = false
	m.lastStart = time.Now()
	m.mu.Unlock()
	_ = os.WriteFile(m.pidPath(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	if m.DB.GetSetting("proxy_enabled") != "true" {
		_ = m.DB.SetSetting("proxy_enabled", "true")
	}
	if m.Log != nil {
		m.Log.Infof("mihomo started pid=%d", cmd.Process.Pid)
	}
	go m.watch(cmd)
	return nil
}

func (m *Manager) watch(cmd *exec.Cmd) {
	err := cmd.Wait()
	m.mu.Lock()
	isCurrent := m.cmd == cmd
	if isCurrent {
		m.cmd = nil
	}
	stopping := m.stopping
	m.mu.Unlock()
	_ = os.Remove(m.pidPath())
	if stopping || !isCurrent {
		return
	}
	if m.Log != nil {
		m.Log.Warnf("mihomo exited unexpectedly: %v", err)
	}
	m.mu.Lock()
	now := time.Now()
	kept := m.restarts[:0]
	for _, t := range m.restarts {
		if now.Sub(t) < 10*time.Minute {
			kept = append(kept, t)
		}
	}
	m.restarts = append(kept, now)
	tooMany := len(m.restarts) > 5
	m.mu.Unlock()
	if tooMany {
		if m.Log != nil {
			m.Log.Errorf("mihomo crash loop stopped after 5 restarts in 10 minutes")
		}
		return
	}
	time.Sleep(2 * time.Second)
	m.mu.Lock()
	stopped := m.stopping
	m.mu.Unlock()
	if stopped {
		return
	}
	// Create a fresh context only for the restart; the process itself is detached.
	_ = m.Start(context.Background())
}

func (m *Manager) Stop() error {
	m.controlMu.Lock()
	defer m.controlMu.Unlock()
	m.mu.Lock()
	cmd := m.cmd
	m.stopping = true
	m.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		_ = os.Remove(m.pidPath())
		return nil
	}
	_ = cmd.Process.Signal(os.Interrupt)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		alive := m.cmd != nil
		m.mu.Unlock()
		if !alive {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	m.mu.Lock()
	alive := m.cmd != nil
	m.mu.Unlock()
	if alive {
		_ = cmd.Process.Kill()
	}
	_ = os.Remove(m.pidPath())
	if m.Log != nil {
		m.Log.Infof("mihomo stopped")
	}
	return nil
}

func (m *Manager) Restart(ctx context.Context) error {
	_ = m.Stop()
	time.Sleep(300 * time.Millisecond)
	return m.Start(ctx)
}

func (m *Manager) controllerURL(path string) string {
	port, _ := strconv.Atoi(m.DB.GetSetting("proxy_controller_port"))
	if port == 0 {
		port = 9090
	}
	return fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
}

func (m *Manager) controller(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.controllerURL(path), rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.DB.GetSetting("proxy_secret"))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return b, fmt.Errorf("mihomo controller 返回 %d", resp.StatusCode)
	}
	return b, nil
}

func (m *Manager) Status(ctx context.Context) Status {
	port, _ := strconv.Atoi(m.DB.GetSetting("proxy_port"))
	controller, _ := strconv.Atoi(m.DB.GetSetting("proxy_controller_port"))
	st := Status{Port: port, ControllerPort: controller, BinaryFound: m.BinaryPath() != ""}
	m.mu.Lock()
	if m.cmd != nil && m.cmd.Process != nil {
		st.Running = true
		st.StartedAt = util.FormatTime(m.lastStart)
	}
	m.mu.Unlock()
	body, err := m.controller(ctx, "GET", "/version", nil)
	if err != nil {
		if st.Running {
			// mihomo may still be fetching its provider or binding ports.
			st.Starting = true
		} else {
			st.Error = err.Error()
		}
		return st
	}
	st.Running = true
	var v struct {
		Version string `json:"version"`
		Meta    bool   `json:"meta"`
	}
	_ = json.Unmarshal(body, &v)
	st.Version = v.Version
	if st.StartedAt == "" {
		st.StartedAt = util.FormatTime(m.lastStart)
	}
	return st
}

type Node struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Now     string   `json:"now,omitempty"`
	All     []string `json:"all,omitempty"`
	Delay   int      `json:"delay,omitempty"`
	History []any    `json:"history,omitempty"`
}

func (m *Manager) Nodes(ctx context.Context) ([]Node, error) {
	body, err := m.controller(ctx, "GET", "/proxies", nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Proxies map[string]struct {
			Type    string   `json:"type"`
			Now     string   `json:"now"`
			All     []string `json:"all"`
			History []any    `json:"history"`
		} `json:"proxies"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	var out []Node
	for name, p := range payload.Proxies {
		if name == "GLOBAL" {
			// Built-in mihomo group; not part of the app's generated config.
			continue
		}
		if p.Type == "Selector" || p.Type == "URLTest" || p.Type == "Fallback" || p.Type == "LoadBalance" {
			all := append([]string(nil), p.All...)
			sort.Strings(all)
			if p.Now != "" {
				found := false
				for _, n := range all {
					if n == p.Now {
						found = true
						break
					}
				}
				if !found {
					all = append([]string{p.Now}, all...)
				}
			}
			out = append(out, Node{Name: name, Type: p.Type, Now: p.Now, All: all, History: p.History})
		}
	}
	rank := map[string]int{"PROXY": 0, "AUTO": 1}
	sort.SliceStable(out, func(i, j int) bool {
		ri, iok := rank[out[i].Name]
		rj, jok := rank[out[j].Name]
		if !iok {
			ri = 100
		}
		if !jok {
			rj = 100
		}
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *Manager) Select(ctx context.Context, group, node string) error {
	_, err := m.controller(ctx, "PUT", "/proxies/"+url.PathEscape(group), map[string]string{"name": node})
	return err
}

func (m *Manager) Delay(ctx context.Context, node string) (int, error) {
	u := "/proxies/" + url.PathEscape(node) + "/delay?timeout=5000&url=" + url.QueryEscape("https://www.gstatic.com/generate_204")
	body, err := m.controller(ctx, "GET", u, nil)
	if err != nil {
		return 0, err
	}
	var out struct {
		Delay int `json:"delay"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Delay, nil
}

func (m *Manager) Logs(n int) []string {
	if n <= 0 {
		n = 200
	}
	f, err := os.Open(m.logPath())
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	const tailBytes = 512 * 1024
	start := st.Size() - tailBytes
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(f, tailBytes))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func (m *Manager) RunningURL() string {
	m.mu.Lock()
	running := m.cmd != nil && m.cmd.Process != nil
	m.mu.Unlock()
	if !running {
		return ""
	}
	port, _ := strconv.Atoi(m.DB.GetSetting("proxy_port"))
	if port == 0 {
		port = 7890
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

func (m *Manager) ProxyURL() string {
	if !m.Status(context.Background()).Running {
		return ""
	}
	port, _ := strconv.Atoi(m.DB.GetSetting("proxy_port"))
	if port == 0 {
		port = 7890
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}
