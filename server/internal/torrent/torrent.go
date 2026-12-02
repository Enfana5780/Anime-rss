package torrent

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type File struct {
	Index  int    `json:"index"`
	Path   string `json:"path"`
	Length int64  `json:"length"`
}

type Info struct {
	Name     string `json:"name"`
	Total    int64  `json:"total"`
	Files    []File `json:"files"`
	InfoHash string `json:"infohash"`
}

type decoder struct {
	data  []byte
	pos   int
	depth int
}

const maxDecodeDepth = 64

func Inspect(data []byte) (*Info, error) {
	d := &decoder{data: data}
	val, err := d.parse()
	if err != nil {
		return nil, err
	}
	root, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("种子根节点不是字典")
	}
	infoRaw, ok := root["__info_raw__"].([]byte)
	if !ok {
		return nil, fmt.Errorf("缺少 info 字典")
	}
	info, ok := root["info"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("info 字典无效")
	}
	sum := sha1.Sum(infoRaw)
	out := &Info{Name: stringValue(info["name"]), InfoHash: hex.EncodeToString(sum[:])}
	if files, ok := info["files"].([]any); ok {
		for i, item := range files {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			parts := pathParts(m["path"])
			path := strings.Join(parts, "/")
			if path == "" {
				path = fmt.Sprintf("file-%d", i+1)
			}
			length := intValue(m["length"])
			out.Files = append(out.Files, File{Index: i, Path: path, Length: length})
			out.Total += length
		}
	} else {
		length := intValue(info["length"])
		if out.Name == "" {
			out.Name = "合集"
		}
		out.Files = append(out.Files, File{Index: 0, Path: out.Name, Length: length})
		out.Total = length
	}
	sort.SliceStable(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out, nil
}

func (d *decoder) parse() (any, error) {
	d.depth++
	if d.depth > maxDecodeDepth {
		return nil, fmt.Errorf("bencode 嵌套层级过深")
	}
	defer func() { d.depth-- }()
	if d.pos >= len(d.data) {
		return nil, fmt.Errorf("意外的结尾")
	}
	switch c := d.data[d.pos]; {
	case c == 'i':
		d.pos++
		start := d.pos
		for d.pos < len(d.data) && d.data[d.pos] != 'e' {
			d.pos++
		}
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("整数未结束")
		}
		n, err := strconv.ParseInt(string(d.data[start:d.pos]), 10, 64)
		d.pos++
		return n, err
	case c == 'l':
		d.pos++
		var out []any
		for d.pos < len(d.data) && d.data[d.pos] != 'e' {
			v, err := d.parse()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("列表未结束")
		}
		d.pos++
		return out, nil
	case c == 'd':
		d.pos++
		out := map[string]any{}
		for d.pos < len(d.data) && d.data[d.pos] != 'e' {
			k, err := d.parse()
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("字典键不是字符串")
			}
			start := d.pos
			v, err := d.parse()
			if err != nil {
				return nil, err
			}
			if key == "info" && d.pos > start {
				out["__info_raw__"] = append([]byte(nil), d.data[start:d.pos]...)
			}
			out[key] = v
		}
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("字典未结束")
		}
		d.pos++
		return out, nil
	case c >= '0' && c <= '9':
		start := d.pos
		for d.pos < len(d.data) && d.data[d.pos] != ':' {
			d.pos++
		}
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("字符串长度未结束")
		}
		n, err := strconv.Atoi(string(d.data[start:d.pos]))
		if err != nil || n < 0 || d.pos+1+n > len(d.data) {
			return nil, fmt.Errorf("字符串长度无效")
		}
		d.pos++
		s := string(d.data[d.pos : d.pos+n])
		d.pos += n
		return s, nil
	default:
		return nil, fmt.Errorf("未知 bencode 类型 %q", c)
	}
}

func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intValue(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return 0
}

func pathParts(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, x := range arr {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
