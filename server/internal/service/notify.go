package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
)

type NotifyData struct {
	Event          string
	Emoji          string
	Action         string
	Title          string
	Season         int
	Episode        float64
	EpisodeSet     bool
	Total          int
	Subgroup       string
	Text           string
	Downloader     string
	Error          string
	Link           string
	SubscriptionID *int64
}

var eventMeta = map[string][2]string{
	"download_started":   {"🚀", "开始下载"},
	"download_completed": {"✅", "下载完成"},
	"missing":            {"⚠️", "缺集"},
	"error":              {"❌", "错误"},
	"finished":           {"🏁", "订阅完结"},
	"fish":               {"🎣", "摸鱼检测"},
	"missed_week":        {"⏰", "本周停更"},
	"hiatus":             {"😴", "疑似停更"},
	"downloader_error":   {"🔌", "下载器连接异常"},
	"source_switched":    {"🔁", "数据源已切换"},
}

const defaultNotifyTemplate = "[${emoji}] ${action}\n${title} 第 ${episodeFormat} 集\n${subgroup}\n${text}"

func (a *App) Notify(event string, data NotifyData) {
	if data.SubscriptionID != nil {
		if sub, err := a.DB.GetSubscription(*data.SubscriptionID); err == nil && !sub.NotifyEnabled {
			return
		}
	}
	data.Event = event
	if meta, ok := eventMeta[event]; ok {
		if data.Emoji == "" {
			data.Emoji = meta[0]
		}
		if data.Action == "" {
			data.Action = meta[1]
		}
	}
	if data.Emoji == "" {
		data.Emoji = "🔔"
	}
	if data.Action == "" {
		data.Action = event
	}
	notifications, err := a.DB.ListNotifications()
	if err != nil {
		return
	}
	for i := range notifications {
		n := notifications[i]
		if !n.Enabled || !notificationHasEvent(n.Events, event) {
			continue
		}
		cfg := a.decryptNotificationConfig(n.ConfigJSON)
		tpl := n.Template
		if strings.TrimSpace(tpl) == "" {
			tpl = a.DB.GetSetting("notify_template")
		}
		if strings.TrimSpace(tpl) == "" {
			tpl = defaultNotifyTemplate
		}
		text := renderNotify(tpl, data)
		subject := fmt.Sprintf("%s %s · %s", data.Emoji, data.Action, data.Title)
		var lastErr error
		attempts := n.Retry
		if attempts <= 0 {
			attempts = 3
		}
		for attempt := 0; attempt <= attempts; attempt++ {
			if attempt > 0 {
				time.Sleep(time.Duration(attempt) * 2 * time.Second)
			}
			lastErr = a.sendNotification(n.Channel, cfg, subject, text, data)
			if lastErr == nil {
				break
			}
			if a.Log != nil {
				a.Log.Warnf("notification %d (%s) attempt %d failed: %v", n.ID, n.Channel, attempt+1, lastErr)
			}
		}
		logEntry := &model.NotificationLog{
			NotificationID: n.ID, SubscriptionID: data.SubscriptionID, Event: event, Title: subject,
			Success: lastErr == nil,
		}
		if lastErr != nil {
			logEntry.Error = lastErr.Error()
		}
		a.DB.AddNotificationLog(logEntry)
	}
}

func notificationHasEvent(events []string, event string) bool {
	if len(events) == 0 {
		return true
	}
	for _, e := range events {
		if e == event || e == "*" {
			return true
		}
	}
	return false
}

func (a *App) decryptNotificationConfig(raw string) map[string]any {
	out := map[string]any{}
	if raw == "" {
		return out
	}
	plain, err := a.Cipher.Decrypt(raw)
	if err != nil {
		plain = raw
	}
	_ = json.Unmarshal([]byte(plain), &out)
	return out
}

func (a *App) encryptNotificationConfig(cfg map[string]any) (string, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return a.Cipher.Encrypt(string(b))
}

func (a *App) SendNotificationTest(n *model.Notification) error {
	data := NotifyData{
		Event: "download_completed", Emoji: "✅", Action: "下载完成",
		Title: "示例番名", Season: 1, Episode: 10, EpisodeSet: true, Total: 12,
		Subgroup: "示例字幕组", Text: "这是一条测试消息，用于验证通知渠道配置。",
		Downloader: "qBittorrent", Link: "https://example.com/subject/0",
	}
	cfg := a.decryptNotificationConfig(n.ConfigJSON)
	tpl := n.Template
	if strings.TrimSpace(tpl) == "" {
		tpl = a.DB.GetSetting("notify_template")
	}
	if strings.TrimSpace(tpl) == "" {
		tpl = defaultNotifyTemplate
	}
	text := renderNotify(tpl, data)
	subject := fmt.Sprintf("%s %s · %s", data.Emoji, data.Action, data.Title)
	return a.sendNotification(n.Channel, cfg, subject, text, data)
}

func renderNotify(tpl string, d NotifyData) string {
	episode := ""
	if d.EpisodeSet {
		episode = strconv.FormatFloat(d.Episode, 'f', -1, 64)
	}
	epFormat := ""
	if d.EpisodeSet {
		if d.Episode == float64(int(d.Episode)) {
			epFormat = fmt.Sprintf("%02d", int(d.Episode))
		} else {
			epFormat = fmt.Sprintf("%04.1f", d.Episode)
		}
	}
	total := ""
	if d.Total > 0 {
		total = strconv.Itoa(d.Total)
	}
	season := d.Season
	if season <= 0 {
		season = 1
	}
	dict := map[string]string{
		"emoji": d.Emoji, "action": d.Action, "title": d.Title,
		"season": strconv.Itoa(season), "seasonFormat": fmt.Sprintf("%02d", season),
		"episode": episode, "episodeFormat": epFormat,
		"currentEpisodeNumber": episode, "totalEpisodeNumber": total,
		"subgroup": d.Subgroup, "text": d.Text, "downloader": d.Downloader,
		"error": d.Error, "link": d.Link,
	}
	out := tpl
	for k, v := range dict {
		out = strings.ReplaceAll(out, "${"+k+"}", v)
	}
	if !d.EpisodeSet {
		out = strings.ReplaceAll(out, "第  集", "")
		out = strings.ReplaceAll(out, "第 集", "")
	}
	return out
}

func (a *App) sendNotification(channel string, cfg map[string]any, subject, text string, data NotifyData) error {
	switch channel {
	case "telegram":
		return a.sendTelegram(cfg, text)
	case "email":
		return sendEmail(cfg, subject, text)
	case "serverchan", "serverchan3":
		return a.sendServerChan(channel, cfg, subject, text)
	case "bark":
		return a.sendBark(cfg, subject, text)
	case "webhook":
		return a.sendWebhook(cfg, subject, text, data)
	case "astrbot":
		return a.sendAstrBot(cfg, subject, text, data)
	default:
		return fmt.Errorf("未知通知渠道 %s", channel)
	}
}

func cfgString(cfg map[string]any, key string) string {
	if v, ok := cfg[key]; ok {
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x)
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64)
		}
	}
	return ""
}
func cfgBool(cfg map[string]any, key string) bool {
	if v, ok := cfg[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}
func cfgInt(cfg map[string]any, key string, def int) int {
	if v := cfgString(cfg, key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func (a *App) notifyRequest(rawURL, method string, headers map[string]string, body []byte, proxy bool, timeout time.Duration) error {
	mode := "direct"
	if proxy {
		mode = "proxy"
	}
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	_, err := a.Client.Do(ctxBackground(), rawURL, httpclient.RequestOptions{
		SourceID: "notify", ProxyMode: mode, Method: method, Headers: headers, Body: body, Timeout: timeout,
	})
	return err
}

// ctxBackground keeps notification code compact; callers already bound their own
// retry budgets and the client applies a timeout.
func ctxBackground() (ctx context.Context) { return context.Background() }

func (a *App) sendTelegram(cfg map[string]any, text string) error {
	token := cfgString(cfg, "bot_token")
	chat := cfgString(cfg, "chat_id")
	if token == "" || chat == "" {
		return fmt.Errorf("Telegram 需要 bot_token 与 chat_id")
	}
	payload, _ := json.Marshal(map[string]any{"chat_id": chat, "text": text, "disable_web_page_preview": true})
	return a.notifyRequest("https://api.telegram.org/bot"+url.PathEscape(token)+"/sendMessage", "POST",
		map[string]string{"Content-Type": "application/json"}, payload, cfgBool(cfg, "proxy"), 25*time.Second)
}

func (a *App) sendServerChan(channel string, cfg map[string]any, title, text string) error {
	sendkey := cfgString(cfg, "sendkey")
	if sendkey == "" {
		return fmt.Errorf("Server酱需要 sendkey")
	}
	endpoint := cfgString(cfg, "endpoint")
	if endpoint == "" {
		if channel == "serverchan3" {
			uid := cfgString(cfg, "uid")
			if uid == "" {
				return fmt.Errorf("ServerChan3 需要 uid 与 sendkey")
			}
			endpoint = fmt.Sprintf("https://%s.push.ft07.com/send/%s.send", uid, sendkey)
		} else {
			endpoint = "https://sctapi.ftqq.com/" + sendkey + ".send"
		}
	}
	form := url.Values{"title": {title}, "desp": {text}}
	return a.notifyRequest(endpoint, "POST", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, []byte(form.Encode()), cfgBool(cfg, "proxy"), 25*time.Second)
}

func (a *App) sendBark(cfg map[string]any, title, text string) error {
	server := strings.TrimRight(cfgString(cfg, "server"), "/")
	if server == "" {
		server = "https://api.day.app"
	}
	key := cfgString(cfg, "device_key")
	if key == "" {
		return fmt.Errorf("Bark 需要 device_key")
	}
	body := map[string]any{"title": title, "body": text}
	if group := cfgString(cfg, "group"); group != "" {
		body["group"] = group
	}
	if sound := cfgString(cfg, "sound"); sound != "" {
		body["sound"] = sound
	}
	payload, _ := json.Marshal(body)
	return a.notifyRequest(server+"/"+url.PathEscape(key), "POST", map[string]string{"Content-Type": "application/json"}, payload, cfgBool(cfg, "proxy"), 25*time.Second)
}

func (a *App) sendWebhook(cfg map[string]any, subject, text string, data NotifyData) error {
	rawURL := cfgString(cfg, "url")
	if rawURL == "" {
		return fmt.Errorf("Webhook 需要 url")
	}
	method := strings.ToUpper(cfgString(cfg, "method"))
	if method == "" {
		method = "POST"
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if v, ok := cfg["headers"]; ok {
		switch h := v.(type) {
		case map[string]any:
			for k, x := range h {
				headers[k] = fmt.Sprint(x)
			}
		case string:
			var m map[string]string
			if json.Unmarshal([]byte(h), &m) == nil {
				for k, x := range m {
					headers[k] = x
				}
			}
		}
	}
	bodyTpl := cfgString(cfg, "body")
	var payload []byte
	if bodyTpl == "" {
		payload, _ = json.Marshal(map[string]any{"event": data.Event, "title": subject, "text": text, "data": data})
	} else {
		payload = []byte(renderNotify(bodyTpl, data))
	}
	return a.notifyRequest(rawURL, method, headers, payload, cfgBool(cfg, "proxy"), 25*time.Second)
}

func (a *App) sendAstrBot(cfg map[string]any, subject, text string, data NotifyData) error {
	rawURL := cfgString(cfg, "url")
	if rawURL == "" {
		return fmt.Errorf("AstrBot 需要 API 地址")
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if token := cfgString(cfg, "token"); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	body := map[string]any{
		"message": text, "title": subject,
		"session_id": cfgString(cfg, "session_id"),
		"target":     cfgString(cfg, "target"),
		"event":      data.Event,
	}
	if tpl := cfgString(cfg, "body"); tpl != "" {
		return a.notifyRequest(rawURL, "POST", headers, []byte(renderNotify(tpl, data)), cfgBool(cfg, "proxy"), 25*time.Second)
	}
	payload, _ := json.Marshal(body)
	return a.notifyRequest(rawURL, "POST", headers, payload, cfgBool(cfg, "proxy"), 25*time.Second)
}

func sendEmail(cfg map[string]any, subject, body string) error {
	host := cfgString(cfg, "host")
	port := cfgInt(cfg, "port", 587)
	username := cfgString(cfg, "username")
	password := cfgString(cfg, "password")
	from := cfgString(cfg, "from")
	if from == "" {
		from = username
	}
	toRaw := cfgString(cfg, "to")
	if host == "" || from == "" || toRaw == "" {
		return fmt.Errorf("邮件需要 host、from、to")
	}
	mode := cfgString(cfg, "tls")
	if mode == "" {
		if port == 465 {
			mode = "ssl"
		} else if port == 587 {
			mode = "starttls"
		} else {
			mode = "none"
		}
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if mode == "ssl" || mode == "tls" {
		tc := tls.Client(conn, &tls.Config{ServerName: host, InsecureSkipVerify: cfgBool(cfg, "insecure")})
		if err := tc.Handshake(); err != nil {
			return err
		}
		conn = tc
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if mode == "starttls" {
		if err := client.StartTLS(&tls.Config{ServerName: host, InsecureSkipVerify: cfgBool(cfg, "insecure")}); err != nil {
			return err
		}
	}
	if username != "" {
		if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
			return err
		}
	}
	msg := &bytes.Buffer{}
	msg.WriteString("From: " + from + "\r\n")
	msg.WriteString("To: " + toRaw + "\r\n")
	msg.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n")
	msg.WriteString(body)
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, addr := range strings.Split(toRaw, ",") {
		addr = strings.TrimSpace(addr)
		if addr != "" {
			if err := client.Rcpt(addr); err != nil {
				return err
			}
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg.Bytes()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
