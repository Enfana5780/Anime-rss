package downloader

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Aria2 struct {
	base    string
	secret  string
	timeout time.Duration
	client  *http.Client
}

func NewAria2(base, secret string, timeout time.Duration) *Aria2 {
	base = strings.TrimRight(base, "/")
	if !strings.Contains(base, "/jsonrpc") {
		base += "/jsonrpc"
	}
	if secret != "" && !strings.HasPrefix(secret, "token:") {
		secret = "token:" + secret
	}
	return &Aria2{base: base, secret: secret, timeout: timeout, client: &http.Client{Timeout: timeout}}
}

func (a *Aria2) Kind() string { return "aria2" }

func (a *Aria2) call(ctx context.Context, method string, params []any, out any) error {
	if a.secret != "" {
		params = append([]any{a.secret}, params...)
	}
	payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "animerss", "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, "POST", a.base, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("aria2 连接失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode == 401 {
		return fmt.Errorf("aria2 RPC 认证失败")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("aria2 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("aria2 返回格式异常: %w", err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("aria2 错误: %s", envelope.Error.Message)
	}
	if out != nil {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

func (a *Aria2) Test(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	if err := a.call(ctx, "aria2.getVersion", []any{}, &out); err != nil {
		return "", err
	}
	if out.Version == "" {
		out.Version = "aria2"
	}
	return out.Version, nil
}

func (a *Aria2) Exists(ctx context.Context, infoHash string) (bool, error) {
	if infoHash == "" {
		return false, nil
	}
	type status struct {
		InfoHash string `json:"infoHash"`
	}
	checks := []struct {
		method string
		params []any
	}{
		{"aria2.tellActive", []any{[]string{"gid", "infoHash"}}},
		{"aria2.tellWaiting", []any{0, 1000, []string{"gid", "infoHash"}}},
		{"aria2.tellStopped", []any{0, 1000, []string{"gid", "infoHash"}}},
	}
	for _, check := range checks {
		var list []status
		if err := a.call(ctx, check.method, check.params, &list); err != nil {
			continue
		}
		for _, item := range list {
			if strings.EqualFold(item.InfoHash, infoHash) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (a *Aria2) AddTorrent(ctx context.Context, data []byte, opt AddOptions) (string, error) {
	options := map[string]any{}
	if opt.SavePath != "" {
		options["dir"] = opt.SavePath
	}
	if len(opt.FilesWanted) > 0 {
		parts := make([]string, 0, len(opt.FilesWanted))
		for _, idx := range opt.FilesWanted {
			parts = append(parts, strconv.Itoa(idx+1))
		}
		options["select-file"] = strings.Join(parts, ",")
	}
	var gid string
	if err := a.call(ctx, "aria2.addTorrent", []any{base64.StdEncoding.EncodeToString(data), []string{}, options}, &gid); err != nil {
		return "", err
	}
	return gid, nil
}

func (a *Aria2) Status(ctx context.Context, remoteID, infoHash string) (*TaskStatus, error) {
	if remoteID == "" {
		return nil, fmt.Errorf("缺少 aria2 GID")
	}
	var out struct {
		GID             string `json:"gid"`
		Status          string `json:"status"`
		CompletedLength string `json:"completedLength"`
		TotalLength     string `json:"totalLength"`
		Dir             string `json:"dir"`
		ErrorMessage    string `json:"errorMessage"`
		Bittorrent      struct {
			Name string `json:"name"`
			Info struct {
				Name string `json:"name"`
			} `json:"info"`
		} `json:"bittorrent"`
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := a.call(ctx, "aria2.tellStatus", []any{remoteID}, &out); err != nil {
		return nil, err
	}
	completed, _ := strconv.ParseInt(out.CompletedLength, 10, 64)
	total, _ := strconv.ParseInt(out.TotalLength, 10, 64)
	progress := 0.0
	if total > 0 {
		progress = float64(completed) / float64(total)
	}
	if out.Bittorrent.Info.Name != "" {
		out.Bittorrent.Name = out.Bittorrent.Info.Name
	}
	path := out.Dir
	switch {
	case len(out.Files) == 1 && out.Files[0].Path != "":
		path = out.Files[0].Path
	case len(out.Files) > 1 && out.Bittorrent.Name != "":
		path = filepath.Join(out.Dir, out.Bittorrent.Name)
	}
	return &TaskStatus{Completed: out.Status == "complete", Progress: progress, ContentPath: path, DownloadDir: out.Dir, State: out.Status, Error: out.ErrorMessage}, nil
}

func (a *Aria2) RemoveTask(ctx context.Context, remoteID, infoHash string, deleteFiles bool) error {
	if remoteID == "" {
		return nil
	}
	_ = a.call(ctx, "aria2.remove", []any{remoteID}, nil)
	_ = a.call(ctx, "aria2.removeDownloadResult", []any{remoteID}, nil)
	return nil
}

func (a *Aria2) ActiveTasks(ctx context.Context) (int, error) {
	var out struct {
		NumActive string `json:"numActive"`
	}
	if err := a.call(ctx, "aria2.getGlobalStat", []any{}, &out); err != nil {
		return 0, err
	}
	n, _ := strconv.Atoi(out.NumActive)
	return n, nil
}
