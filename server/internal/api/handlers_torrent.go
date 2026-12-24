package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func readTorrentUpload(r *http.Request) ([]byte, map[string]string, error) {
	if err := r.ParseMultipartForm(24 << 20); err != nil {
		return nil, nil, fmt.Errorf("上传内容过大或格式无效")
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("torrent")
	if err != nil {
		file, _, err = r.FormFile("file")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("请选择 .torrent 文件")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (20<<20)+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > 20<<20 {
		return nil, nil, fmt.Errorf("种子文件不能超过 20 MB")
	}
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("种子文件为空")
	}
	fields := map[string]string{}
	for k := range r.MultipartForm.Value {
		fields[k] = r.FormValue(k)
	}
	return data, fields, nil
}

func (s *Server) inspectTorrent(w http.ResponseWriter, r *http.Request) {
	data, _, err := readTorrentUpload(r)
	if err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	info, err := s.App.InspectTorrent(data)
	if err != nil {
		writeError(w, 400, "invalid_torrent", err.Error(), nil)
		return
	}
	writeJSON(w, 200, info)
}

func (s *Server) pushCollection(w http.ResponseWriter, r *http.Request) {
	data, fields, err := readTorrentUpload(r)
	if err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	animeID, _ := strconv.ParseInt(fields["anime_id"], 10, 64)
	var dlID *int64
	if v, _ := strconv.ParseInt(fields["downloader_id"], 10, 64); v > 0 {
		dlID = &v
	}
	var files []int
	fileJSON := strings.TrimSpace(fields["files"])
	if json.Unmarshal([]byte(fileJSON), &files) != nil || len(files) == 0 {
		writeError(w, 400, "invalid_files", "请至少选择一个文件", nil)
		return
	}
	rec, err := s.App.PushCollection(r.Context(), data, strings.TrimSpace(fields["title"]), animeID, dlID, files)
	if err != nil {
		writeError(w, 502, "push_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, rec)
}
