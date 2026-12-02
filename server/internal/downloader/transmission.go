package downloader

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Transmission struct {
	base       string
	username   string
	password   string
	timeout    time.Duration
	client     *http.Client
	sessionID  string
	rpcVersion string
}

func NewTransmission(base, username, password string, timeout time.Duration) *Transmission {
	base = strings.TrimRight(base, "/")
	if !strings.Contains(base, "/transmission/rpc") {
		base += "/transmission/rpc"
	}
	return &Transmission{base: base, username: username, password: password, timeout: timeout, client: &http.Client{Timeout: timeout}}
}

func (t *Transmission) Kind() string { return "transmission" }

type trResponse struct {
	Result    string          `json:"result"`
	Arguments json.RawMessage `json:"arguments"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (t *Transmission) rawRPC(ctx context.Context, method string, args any) (*trResponse, error) {
	payload, _ := json.Marshal(map[string]any{"method": method, "arguments": args, "jsonrpc": "2.0", "id": 1})
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "POST", t.base, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if t.username != "" || t.password != "" {
			req.SetBasicAuth(t.username, t.password)
		}
		if t.sessionID != "" {
			req.Header.Set("X-Transmission-Session-Id", t.sessionID)
		}
		resp, err := t.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("Transmission 连接失败: %w", err)
		}
		if resp.StatusCode == 409 {
			t.sessionID = resp.Header.Get("X-Transmission-Session-Id")
			t.rpcVersion = resp.Header.Get("X-Transmission-Rpc-Version")
			_ = resp.Body.Close()
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if resp.StatusCode == 401 {
			return nil, fmt.Errorf("Transmission 认证失败")
		}
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("Transmission 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		var out trResponse
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, fmt.Errorf("Transmission 返回格式异常: %w", err)
		}
		return &out, nil
	}
	return nil, fmt.Errorf("Transmission 会话握手失败")
}

func (t *Transmission) rpc(ctx context.Context, method string, args any) (*trResponse, error) {
	resp, err := t.rawRPC(ctx, method, args)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil && resp.Error.Message != "" {
		// 4.1+ may require snake_case method names. Retry with the other form.
		alt := strings.ReplaceAll(method, "-", "_")
		if alt != method {
			if r2, err2 := t.rawRPC(ctx, alt, args); err2 == nil && (r2.Error == nil || r2.Error.Message == "") {
				return r2, nil
			}
		}
		return nil, fmt.Errorf("Transmission 错误: %s", resp.Error.Message)
	}
	if resp.Result != "" && resp.Result != "success" {
		return nil, fmt.Errorf("Transmission 错误: %s", resp.Result)
	}
	return resp, nil
}

func (t *Transmission) Test(ctx context.Context) (string, error) {
	resp, err := t.rpc(ctx, "session-get", map[string]any{})
	if err != nil {
		return "", err
	}
	var args struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(resp.Arguments, &args)
	if args.Version == "" {
		args.Version = "Transmission"
	}
	if t.rpcVersion != "" {
		args.Version += " (RPC " + t.rpcVersion + ")"
	}
	return args.Version, nil
}

func (t *Transmission) Exists(ctx context.Context, infoHash string) (bool, error) {
	if infoHash == "" {
		return false, nil
	}
	resp, err := t.rpc(ctx, "torrent-get", map[string]any{"fields": []string{"hashString"}, "ids": []string{infoHash}})
	if err != nil {
		return false, err
	}
	var args struct {
		Torrents []struct {
			Hash string `json:"hashString"`
		} `json:"torrents"`
	}
	_ = json.Unmarshal(resp.Arguments, &args)
	return len(args.Torrents) > 0, nil
}

func (t *Transmission) AddTorrent(ctx context.Context, data []byte, opt AddOptions) (string, error) {
	args := map[string]any{
		"metainfo":     base64.StdEncoding.EncodeToString(data),
		"download_dir": opt.SavePath,
		"paused":       opt.Paused,
	}
	if len(opt.Tags) > 0 {
		args["labels"] = opt.Tags
	}
	if len(opt.FilesWanted) > 0 {
		args["files_wanted"] = opt.FilesWanted
	}
	if opt.FirstPriority {
		args["priority-high"] = true
	}
	resp, err := t.rpc(ctx, "torrent-add", args)
	if err != nil {
		return "", err
	}
	var out struct {
		TorrentAdded *struct {
			ID   int64  `json:"id"`
			Hash string `json:"hashString"`
		} `json:"torrent-added"`
		TorrentDuplicate *struct {
			ID   int64  `json:"id"`
			Hash string `json:"hashString"`
		} `json:"torrent-duplicate"`
	}
	_ = json.Unmarshal(resp.Arguments, &out)
	if out.TorrentDuplicate != nil {
		return fmt.Sprintf("%d", out.TorrentDuplicate.ID), nil
	}
	if out.TorrentAdded != nil {
		return fmt.Sprintf("%d", out.TorrentAdded.ID), nil
	}
	return opt.InfoHash, nil
}

func (t *Transmission) Status(ctx context.Context, remoteID, infoHash string) (*TaskStatus, error) {
	id := infoHash
	if id == "" {
		id = remoteID
	}
	if id == "" {
		return nil, fmt.Errorf("缺少任务标识")
	}
	resp, err := t.rpc(ctx, "torrent-get", map[string]any{
		"ids":    []string{id},
		"fields": []string{"hashString", "name", "percentDone", "status", "downloadDir", "doneDate", "errorString"},
	})
	if err != nil {
		return nil, err
	}
	var args struct {
		Torrents []struct {
			Hash        string  `json:"hashString"`
			Name        string  `json:"name"`
			PercentDone float64 `json:"percentDone"`
			Status      int     `json:"status"`
			DownloadDir string  `json:"downloadDir"`
			DoneDate    int64   `json:"doneDate"`
			ErrorString string  `json:"errorString"`
		} `json:"torrents"`
	}
	_ = json.Unmarshal(resp.Arguments, &args)
	if len(args.Torrents) == 0 {
		return nil, fmt.Errorf("下载器中找不到任务")
	}
	tor := args.Torrents[0]
	path := strings.TrimRight(tor.DownloadDir, "/") + "/" + tor.Name
	return &TaskStatus{Completed: tor.PercentDone >= 0.999, Progress: tor.PercentDone, Name: tor.Name, ContentPath: path, DownloadDir: tor.DownloadDir, Error: tor.ErrorString}, nil
}

func (t *Transmission) RemoveTask(ctx context.Context, remoteID, infoHash string, deleteFiles bool) error {
	id := infoHash
	if id == "" {
		id = remoteID
	}
	if id == "" {
		return nil
	}
	_, err := t.rpc(ctx, "torrent-remove", map[string]any{"ids": []string{id}, "delete-local-data": deleteFiles})
	return err
}

func (t *Transmission) ActiveTasks(ctx context.Context) (int, error) {
	resp, err := t.rpc(ctx, "session-stats", map[string]any{})
	if err != nil {
		return 0, err
	}
	var args struct {
		ActiveTorrentCount int `json:"activeTorrentCount"`
	}
	_ = json.Unmarshal(resp.Arguments, &args)
	return args.ActiveTorrentCount, nil
}
