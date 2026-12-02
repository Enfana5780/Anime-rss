package downloader

import "context"

type TaskStatus struct {
	Completed   bool    `json:"completed"`
	Progress    float64 `json:"progress"`
	Name        string  `json:"name"`
	ContentPath string  `json:"content_path"`
	DownloadDir string  `json:"download_dir"`
	State       string  `json:"state"`
	Error       string  `json:"error,omitempty"`
}

type StatusAdapter interface {
	Status(ctx context.Context, remoteID, infoHash string) (*TaskStatus, error)
	RemoveTask(ctx context.Context, remoteID, infoHash string, deleteFiles bool) error
}

type CapacityAdapter interface {
	ActiveTasks(ctx context.Context) (int, error)
}
