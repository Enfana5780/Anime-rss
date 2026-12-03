package service

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type StorageFile struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

type StorageStats struct {
	LogsBytes        int64         `json:"logs_bytes"`
	LogsFiles        int           `json:"logs_files"`
	LogFiles         []StorageFile `json:"log_files"`
	CoversBytes      int64         `json:"covers_bytes"`
	CoversFiles      int           `json:"covers_files"`
	CheckLogs        int           `json:"check_logs"`
	NotificationLogs int           `json:"notification_logs"`
}

type StorageClearResult struct {
	RemovedFiles   int    `json:"removed_files"`
	RemovedBytes   int64  `json:"removed_bytes"`
	ProxyRestarted bool   `json:"proxy_restarted"`
	Warning        string `json:"warning,omitempty"`
}

func (a *App) logDir() string {
	if a.Cfg.LogDir != "" {
		return a.Cfg.LogDir
	}
	if a.Log != nil {
		return filepath.Dir(a.Log.Path())
	}
	return ""
}

func dirStats(dir string) (int64, int, []StorageFile) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0, nil
	}
	var total int64
	var count int
	files := make([]StorageFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		total += info.Size()
		count++
		files = append(files, StorageFile{Name: entry.Name(), Bytes: info.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return total, count, files
}

func (a *App) StorageStats() StorageStats {
	logsBytes, logsFiles, logFiles := dirStats(a.logDir())
	coversBytes, coversFiles, _ := dirStats(a.Cfg.CoverDir)
	return StorageStats{
		LogsBytes: logsBytes, LogsFiles: logsFiles, LogFiles: logFiles,
		CoversBytes: coversBytes, CoversFiles: coversFiles,
		CheckLogs: a.DB.CountCheckLogs(), NotificationLogs: a.DB.CountNotificationLogs(),
	}
}

func (a *App) ClearLogs(ctx context.Context) (StorageClearResult, error) {
	result := StorageClearResult{}
	logDir := a.logDir()
	proxyRunning := false
	if a.Proxy != nil {
		status := a.Proxy.Status(ctx)
		proxyRunning = status.Running
		if proxyRunning {
			if err := a.Proxy.Stop(); err != nil {
				result.Warning = "停止代理失败：" + err.Error()
			}
		}
	}
	if a.Log != nil {
		if err := a.Log.Clear(); err != nil && result.Warning == "" {
			result.Warning = "重置应用日志失败：" + err.Error()
		}
	}
	if logDir != "" {
		entries, _ := os.ReadDir(logDir)
		appLog := ""
		if a.Log != nil {
			appLog = a.Log.Path()
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			p := filepath.Join(logDir, entry.Name())
			if appLog != "" && p == appLog {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			if err := os.Remove(p); err == nil {
				result.RemovedFiles++
				result.RemovedBytes += info.Size()
			}
		}
	}
	_ = a.DB.ClearCheckLogs()
	_ = a.DB.ClearNotificationLogs()
	if proxyRunning && a.Proxy != nil {
		restartCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := a.Proxy.Start(restartCtx); err != nil {
			if result.Warning == "" {
				result.Warning = "代理重启失败：" + err.Error()
			}
		} else {
			result.ProxyRestarted = true
		}
	}
	return result, nil
}

func (a *App) ClearCovers() (StorageClearResult, error) {
	result := StorageClearResult{}
	entries, err := os.ReadDir(a.Cfg.CoverDir)
	if err != nil && !os.IsNotExist(err) {
		return result, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		p := filepath.Join(a.Cfg.CoverDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if err := os.Remove(p); err == nil {
			result.RemovedFiles++
			result.RemovedBytes += info.Size()
		}
	}
	if err := a.DB.ClearAnimeCovers(); err != nil {
		return result, err
	}
	a.cacheMu.Lock()
	a.weekCache = map[string]weekCacheEntry{}
	a.cacheMu.Unlock()
	a.searchMu.Lock()
	a.searchCache = map[string]searchCacheEntry{}
	a.searchMu.Unlock()
	if a.Log != nil {
		a.Log.Infof("cover cache cleared: files=%d bytes=%d", result.RemovedFiles, result.RemovedBytes)
	}
	return result, nil
}
