package downloader

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type QBittorrent struct {
	base     string
	username string
	password string
	timeout  time.Duration
	client   *http.Client
}

func NewQBittorrent(base, username, password string, timeout time.Duration) *QBittorrent {
	jar, _ := cookiejar.New(nil)
	return &QBittorrent{
		base: strings.TrimRight(base, "/"), username: username, password: password, timeout: timeout,
		client: &http.Client{Jar: jar, Timeout: timeout},
	}
}

func (q *QBittorrent) Kind() string { return "qbittorrent" }

func (q *QBittorrent) login(ctx context.Context) error {
	form := url.Values{"username": {q.username}, "password": {q.password}}
	req, err := http.NewRequestWithContext(ctx, "POST", q.base+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", q.base)
	req.Header.Set("Origin", q.base)
	resp, err := q.client.Do(req)
	if err != nil {
		return fmt.Errorf("qBittorrent 连接失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch resp.StatusCode {
	case http.StatusOK:
		// qBittorrent <= 5.1 returns 200 with "Ok." or "Fails.".
		if strings.Contains(strings.ToLower(string(body)), "fails") {
			return fmt.Errorf("qBittorrent 用户名或密码错误")
		}
		return nil
	case http.StatusNoContent:
		// qBittorrent 5.2.0+ returns 204 No Content on success.
		return nil
	case http.StatusUnauthorized:
		return fmt.Errorf("qBittorrent 用户名或密码错误")
	case http.StatusForbidden:
		return fmt.Errorf("qBittorrent 拒绝登录（IP 被封禁或 Host/Origin 校验失败）")
	default:
		reason := strings.TrimSpace(string(body))
		if reason == "" {
			return fmt.Errorf("qBittorrent 登录返回 %d", resp.StatusCode)
		}
		return fmt.Errorf("qBittorrent 登录返回 %d: %s", resp.StatusCode, reason)
	}
}

func (q *QBittorrent) do(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = io.ReadAll(body)
		if err != nil {
			return nil, err
		}
	}
	return q.doBytes(ctx, method, path, payload, contentType)
}

func (q *QBittorrent) doBytes(ctx context.Context, method, path string, payload []byte, contentType string) (*http.Response, error) {
	newRequest := func() (*http.Request, error) {
		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, q.base+path, body)
		if err != nil {
			return nil, err
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		req.Header.Set("Referer", q.base)
		req.Header.Set("Origin", q.base)
		return req, nil
	}
	req, err := newRequest()
	if err != nil {
		return nil, err
	}
	resp, err := q.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		// Expired/invalid session cookies return 401 on qBittorrent 5.2+;
		// older versions and host-validation failures use 403.
		_ = resp.Body.Close()
		if err := q.login(ctx); err != nil {
			return nil, err
		}
		req2, err := newRequest()
		if err != nil {
			return nil, err
		}
		return q.client.Do(req2)
	}
	return resp, nil
}

func (q *QBittorrent) Test(ctx context.Context) (string, error) {
	if err := q.login(ctx); err != nil {
		return "", err
	}
	resp, err := q.do(ctx, "GET", "/api/v2/app/version", nil, "")
	if err != nil {
		return "", fmt.Errorf("qBittorrent 连接失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("qBittorrent 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return strings.TrimSpace(string(body)), nil
}

func (q *QBittorrent) Exists(ctx context.Context, infoHash string) (bool, error) {
	if infoHash == "" {
		return false, nil
	}
	resp, err := q.do(ctx, "GET", "/api/v2/torrents/info?hashes="+url.QueryEscape(infoHash), nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return false, fmt.Errorf("qBittorrent 查询任务失败: %d", resp.StatusCode)
	}
	return strings.TrimSpace(string(body)) != "[]", nil
}

func (q *QBittorrent) AddTorrent(ctx context.Context, data []byte, opt AddOptions) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("torrents", opt.InfoHash+".torrent")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	_ = mw.WriteField("savepath", opt.SavePath)
	_ = mw.WriteField("autoTMM", "false")
	if opt.Category != "" {
		_ = mw.WriteField("category", opt.Category)
	}
	if len(opt.Tags) > 0 {
		_ = mw.WriteField("tags", strings.Join(opt.Tags, ","))
	}
	if opt.Paused || (len(opt.FilesWanted) > 0 && opt.InfoHash != "") {
		_ = mw.WriteField("paused", "true")
		_ = mw.WriteField("stopped", "true")
	}
	if opt.FirstPriority {
		_ = mw.WriteField("firstLastPiecePrio", "true")
	}
	_ = mw.Close()
	resp, err := q.do(ctx, "POST", "/api/v2/torrents/add", &buf, mw.FormDataContentType())
	if err != nil {
		return "", fmt.Errorf("qBittorrent 添加失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("qBittorrent 添加返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if strings.Contains(strings.ToLower(string(body)), "fails") {
		return "", fmt.Errorf("qBittorrent 拒绝种子: %s", strings.TrimSpace(string(body)))
	}
	if len(opt.FilesWanted) > 0 && opt.InfoHash != "" {
		if err := q.setFilePriorities(ctx, opt.InfoHash, opt.FilesWanted, opt.Paused); err != nil {
			return "", err
		}
	}
	return opt.InfoHash, nil
}

func (q *QBittorrent) setFilePriorities(ctx context.Context, hash string, wanted []int, paused bool) error {
	resp, err := q.do(ctx, "GET", "/api/v2/torrents/files?hash="+url.QueryEscape(hash), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return fmt.Errorf("qBittorrent 查询文件失败: %d", resp.StatusCode)
	}
	var files []struct {
		Index int `json:"index"`
	}
	if err := json.Unmarshal(body, &files); err != nil {
		return err
	}
	want := map[int]bool{}
	for _, i := range wanted {
		want[i] = true
	}
	groups := [2][]string{}
	for _, f := range files {
		priority := 0
		if want[f.Index] {
			priority = 1
		}
		groups[priority] = append(groups[priority], fmt.Sprint(f.Index))
	}
	if len(groups[1]) != len(want) {
		return fmt.Errorf("下载器的文件列表与所选文件不符，未启动任务")
	}
	for priority, ids := range groups {
		if len(ids) == 0 {
			continue
		}
		form := url.Values{"hash": {hash}, "id": {strings.Join(ids, "|")}, "priority": {fmt.Sprint(priority)}}
		r, err := q.do(ctx, "POST", "/api/v2/torrents/filePrio", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
		if err != nil {
			return err
		}
		_ = r.Body.Close()
		if r.StatusCode/100 != 2 {
			return fmt.Errorf("qBittorrent 设置文件优先级失败 (%d)，未启动任务", r.StatusCode)
		}
	}
	if paused {
		return nil
	}
	form := url.Values{"hashes": {hash}}
	for _, method := range []string{"start", "resume"} {
		r, err := q.do(ctx, "POST", "/api/v2/torrents/"+method, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
		if err != nil {
			return err
		}
		_ = r.Body.Close()
		if r.StatusCode/100 == 2 {
			return nil
		}
		if method == "start" && (r.StatusCode == 404 || r.StatusCode == 405) {
			continue
		}
		return fmt.Errorf("qBittorrent 启动任务失败 (%d)", r.StatusCode)
	}
	return fmt.Errorf("qBittorrent 不支持启动任务")
}

type qbTorrent struct {
	Hash         string  `json:"hash"`
	Name         string  `json:"name"`
	Progress     float64 `json:"progress"`
	State        string  `json:"state"`
	SavePath     string  `json:"save_path"`
	ContentPath  string  `json:"content_path"`
	CompletionOn int64   `json:"completion_on"`
}

func (q *QBittorrent) Status(ctx context.Context, remoteID, infoHash string) (*TaskStatus, error) {
	hash := infoHash
	if hash == "" {
		hash = remoteID
	}
	if hash == "" {
		return nil, fmt.Errorf("缺少任务标识")
	}
	resp, err := q.do(ctx, "GET", "/api/v2/torrents/info?hashes="+url.QueryEscape(hash), nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("qBittorrent 查询任务失败: %d", resp.StatusCode)
	}
	var list []qbTorrent
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("下载器中找不到任务")
	}
	t := list[0]
	path := t.ContentPath
	if path == "" && t.SavePath != "" {
		path = strings.TrimRight(t.SavePath, "/") + "/" + t.Name
	}
	return &TaskStatus{Completed: t.Progress >= 1 && t.State != "missingFiles" && t.State != "error", Progress: t.Progress, Name: t.Name, ContentPath: path, DownloadDir: t.SavePath, State: t.State}, nil
}

func (q *QBittorrent) RemoveTask(ctx context.Context, remoteID, infoHash string, deleteFiles bool) error {
	hash := infoHash
	if hash == "" {
		hash = remoteID
	}
	if hash == "" {
		return nil
	}
	form := url.Values{"hashes": {hash}, "deleteFiles": {fmt.Sprintf("%t", deleteFiles)}}
	resp, err := q.do(ctx, "POST", "/api/v2/torrents/delete", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("qBittorrent 删除任务失败: %d", resp.StatusCode)
	}
	return nil
}

func (q *QBittorrent) ActiveTasks(ctx context.Context) (int, error) {
	resp, err := q.do(ctx, "GET", "/api/v2/torrents/info?filter=downloading", nil, "")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var list []qbTorrent
	if err := json.Unmarshal(body, &list); err != nil {
		return 0, err
	}
	return len(list), nil
}
