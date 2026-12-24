package service

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
)

// One opening per event, shared by all default channels and their retries.
var notificationLines = map[string]map[string][]string{
	"cat": {
		"download_started": {
			"主人，新一集冒头啦！番喵这就去搬～",
			"叮！小爪子一按，已经开下啦 ฅ•ω•ฅ",
			"抓到新资源啦！等番喵把它叼回来喵～",
		},
		"download_completed": {
			"主人，下载好啦！沙发给你，膝盖留给我喵～",
			"小爪子交货啦，主人快来验收 ฅ՞•ﻌ•՞ฅ",
			"番喵把片子搬回来啦！今晚一起看好不好？",
		},
		"missing": {
			"咦，拼图少了几块，主人看看缺了哪几集喵？",
			"番喵数了两遍，小爪子还是对不上集数～",
			"片单里有空位啦，主人要去补齐看看吗？",
		},
		"error": {
			"主人，番喵碰到一点小麻烦，帮我看一眼好不好？",
			"呜，刚才那一步没成功，线索放在下面啦。",
			"小爪子卡住啦，主人来搭把手喵～",
		},
		"finished": {
			"主人，这一季收好啦！下一部也带上番喵吧～",
			"最后一集到家啦，番喵给这季盖个爪印 🐾",
			"完结撒花喵！这份追番回忆已经收进小抽屉啦。",
		},
		"fish": {
			"番喵蹲了好久，还没等到新动静呢。",
			"主人，这边安静好些天啦，要看看订阅源吗？",
			"小耳朵竖了好久，还是没听到更新的脚步声～",
		},
		"missed_week": {
			"主人，这周还没蹲到新集，先抱抱吧。",
			"这周的碗还是空的喵，下回再来瞧瞧～",
			"番喵翻过片单啦，这周暂时没见到新集。",
		},
		"hiatus": {
			"连续几周都没动静，可能在休息喵。",
			"主人，好久没见它更新了，要看看是不是停更啦？",
			"番喵守了好几个星期，这部可能暂停更新了。",
		},
		"downloader_error": {
			"主人，下载器没回我的喵喵呼叫！",
			"番喵敲了敲门，暂时联系不上下载器。",
			"下载器的小尾巴不见啦，帮我看看连接好吗？",
		},
		"source_switched": {
			"这条路走不通，番喵换了个入口喵～",
			"小爪子拐了个弯，已经切到备用站啦！",
			"主人，原来的站点没回应，我换条路找番啦。",
		},
	},
	"gentle": {
		"download_started": {
			"你等的更新来了，已经开始下载啦。",
			"新资源已经找到，下载的事交给我就好。",
			"有新片可看了，趁下载的工夫去泡杯茶吧。",
		},
		"download_completed": {
			"已经下载好了，等你有空慢慢看。",
			"今天的追番时间，随时都可以开始啦。",
			"给你留了一点小期待，片子已经下好啦。",
		},
		"missing": {
			"片单里还缺几集，开看前可以先补一补。",
			"有几集还没收录，我把缺的集数列在下面了。",
			"这部还没收齐，记得看看缺集清单哦。",
		},
		"error": {
			"这次没能顺利完成，下面是具体原因。",
			"有一步遇到了问题，有空时帮我看看吧。",
			"这次操作没有成功，先把错误信息留给你。",
		},
		"finished": {
			"又陪你追完了一季，期待和你一起看下一部。",
			"这一季已经归档了，喜欢的话随时可以重温。",
			"最后一集到了。谢谢你陪我看到这里。",
		},
		"fish": {
			"这部有一阵子没更新了，提醒你留意一下。",
			"最近一直没见到新资源，有空可以看看订阅源。",
			"等了些日子，还没有新的发布消息。",
		},
		"missed_week": {
			"这周暂时没等到更新，我们再等等吧。",
			"本周还没有新集，今晚可以先看看别的。",
			"这周的更新还没来，先把期待留到下次吧。",
		},
		"hiatus": {
			"连续几周没看到新集了，这部可能暂时停更。",
			"最近几周一直没有更新，或许要多等一阵子。",
			"这部可能暂停更新了，有空时留意一下播出安排吧。",
		},
		"downloader_error": {
			"暂时连不上下载器，方便时检查一下连接吧。",
			"下载器没有回应，可能需要你看一下设置。",
			"和下载器的连接出了点问题，详情放在下面了。",
		},
		"source_switched": {
			"原站点暂时连不上，已经换到备用地址了。",
			"刚才的来源没有响应，我换了一个入口继续查找。",
			"这次换了个站点，新的地址记在下面了。",
		},
	},
}

func ValidNotificationStyle(style string) bool {
	return style == "template" || style == "brief" || notificationLines[style] != nil
}

type linePicker struct {
	mu   sync.Mutex
	last map[[2]string]int
}

func (p *linePicker) pick(style, event string) string {
	choices := notificationLines[style][event]
	if len(choices) == 0 {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		p.last = make(map[[2]string]int)
	}
	key := [2]string{style, event}
	previous, ok := p.last[key]
	var i int
	if ok && len(choices) > 1 {
		i = rand.IntN(len(choices) - 1)
		if i >= previous {
			i++
		}
	} else {
		i = rand.IntN(len(choices))
	}
	p.last[key] = i
	return choices[i]
}

func withEvent(event string, data NotifyData) NotifyData {
	data.Event = event
	meta := eventMeta[event]
	if data.Emoji == "" {
		data.Emoji = meta[0]
	}
	if data.Action == "" {
		data.Action = meta[1]
	}
	if data.Emoji == "" {
		data.Emoji = "🔔"
	}
	if data.Action == "" {
		data.Action = event
	}
	return data
}

func renderStyled(style, tpl, opening string, d NotifyData) string {
	if style == "template" || !ValidNotificationStyle(style) {
		if strings.TrimSpace(tpl) == "" {
			tpl = defaultNotifyTemplate
		}
		return renderNotify(tpl, d)
	}
	lines := []string{}
	if opening != "" {
		lines = append(lines, opening, "")
	}
	headline := d.Emoji + " " + d.Action
	if d.Title != "" {
		headline += " · " + d.Title
	}
	if d.EpisodeSet {
		headline += " " + renderNotify("第 ${episodeFormat} 集", d)
	}
	lines = append(lines, headline)
	var details []string
	if d.Subgroup != "" {
		details = append(details, d.Subgroup)
	}
	if d.Downloader != "" && d.Downloader != d.Title {
		details = append(details, d.Downloader)
	}
	if len(details) > 0 {
		lines = append(lines, strings.Join(details, " · "))
	}
	text := strings.TrimSpace(d.Text)
	if text != "" && text != d.Title {
		lines = append(lines, text)
	}
	if d.Error != "" && !strings.Contains(text, d.Error) {
		lines = append(lines, d.Error)
	}
	return strings.Join(lines, "\n")
}

// A preview never sends, logs, saves or advances the live random sequence.
func NotificationPreview(style, tpl, event string) ([]string, error) {
	if !ValidNotificationStyle(style) {
		return nil, fmt.Errorf("未知通知风格")
	}
	if _, ok := eventMeta[event]; !ok {
		return nil, fmt.Errorf("未知通知事件")
	}
	d := withEvent(event, NotifyData{Title: "星空便利店", Season: 1, Total: 12})
	switch event {
	case "download_started", "download_completed":
		d.Episode, d.EpisodeSet, d.Subgroup, d.Downloader = 8, true, "星光字幕组", "qBittorrent"
		if event == "download_started" {
			d.Text = "[星光字幕组] 星空便利店 - 08 [1080p]"
		} else {
			d.Text = "/动画/星空便利店/Season 01/第08集.mkv"
		}
	case "missing":
		d.Text = "缺少第 3、5 集"
	case "finished":
		d.Text = "第 12 集下载完成，订阅已归档"
	case "fish":
		d.Text = "距离最近一次发布已超过 10 天"
	case "missed_week":
		d.Text = "本周窗口结束仍未取到新集"
	case "hiatus":
		d.Text = "连续 3 周未取到新集，已标记疑似停更"
	case "source_switched":
		d.Title = "Mikan"
		d.Text = "连续失败 3 次，已切换到备用站点"
	case "downloader_error":
		d.Title = "qBittorrent"
		d.Downloader = d.Title
		d.Text = "连接超时"
		d.Error = d.Text
	case "error":
		d.Text = "订阅源请求超时"
		d.Error = d.Text
	}
	choices := notificationLines[style][event]
	if len(choices) == 0 {
		choices = []string{""}
	}
	out := make([]string, 0, len(choices))
	for _, opening := range choices {
		out = append(out, renderStyled(style, tpl, opening, d))
	}
	return out, nil
}
