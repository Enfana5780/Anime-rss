package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
)

type Paths struct {
	DB *db.DB
}

func (p *Paths) Authorized() []string {
	raw := os.Getenv("TRIM_DATA_ACCESSIBLE_PATHS")
	var out []string
	if raw != "" {
		for _, part := range strings.Split(raw, ":") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	if len(out) == 0 && os.Getenv("ANIMERSS_DEV") == "1" {
		if home, err := os.UserHomeDir(); err == nil {
			out = append(out, home)
		}
	}
	return out
}

func (p *Paths) SaveRoot() string  { return p.DB.GetSetting("save_root") }
func (p *Paths) MovieRoot() string { return p.DB.GetSetting("movie_root") }

func (p *Paths) ValidateSaveRoot(root string) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("尚未设置保存根目录，请先在设置中选择并授权目录")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	allowed := p.Authorized()
	if len(allowed) == 0 {
		return fmt.Errorf("未检测到已授权目录，请先在飞牛应用设置中授权文件夹")
	}
	ok := false
	for _, a := range allowed {
		aa, err := filepath.Abs(a)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(aa, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("保存根目录必须位于已授权目录内")
	}
	if st, err := os.Stat(abs); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("保存根目录不是文件夹")
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return fmt.Errorf("无法创建保存根目录：%w", err)
		}
	} else {
		return fmt.Errorf("无法访问保存根目录：%w", err)
	}
	probe, err := os.CreateTemp(abs, ".animerss-write-*")
	if err != nil {
		return fmt.Errorf("保存根目录不可写：%w", err)
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return nil
}

func (p *Paths) ValidateMovieRoot(root string) error {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	saveRoot := p.SaveRoot()
	if saveRoot == "" {
		return fmt.Errorf("请先设置保存根目录")
	}
	full, err := pathrender.Resolve(saveRoot, root)
	if err != nil {
		// Allow an absolute authorized path as well.
		if verr := p.ValidateSaveRoot(root); verr == nil {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		return err
	}
	return nil
}

func (p *Paths) RequireReady() error {
	return p.ValidateSaveRoot(p.SaveRoot())
}

// The downloader may see the same mount at a different absolute path.
// Paths outside the configured root (e.g. a dedicated movie volume) are unchanged.
func mapMount(path, from, to string) string {
	if !filepath.IsAbs(from) || !filepath.IsAbs(to) || !filepath.IsAbs(path) {
		return path
	}
	rel, err := filepath.Rel(from, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Join(to, rel)
}

func withinDownload(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	src, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, src)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
