package backend

import (
	"context"

	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/genfile"
)

// SyncPreviewItem is one path a sync would touch: relative to the root, or
// absolute when it lies outside the worktree. Status uses the sync --check
// words.
type SyncPreviewItem struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

// SyncPreview lists what a sync would change; unchanged paths are only
// counted.
type SyncPreview struct {
	Items     []SyncPreviewItem `json:"items"`
	Unchanged int               `json:"unchanged"`
}

// PreviewSyncHome runs the sync --check plan: offline, without writing.
// Like the prune dry run it is a plain read, so it takes no job slot or
// directory lock and works while a job runs.
func (b *Backend) PreviewSyncHome(ctx context.Context, path string) Result[SyncPreview] {
	return Reply(previewSyncHome(ctx, path))
}

// PreviewSyncProject is PreviewSyncHome for a personal project worktree. It
// never probes the personal lock, even when the personal file is broken.
func (b *Backend) PreviewSyncProject(ctx context.Context, path string) Result[SyncPreview] {
	return Reply(previewSyncProject(ctx, path))
}

func previewSyncHome(ctx context.Context, path string) (SyncPreview, error) {
	service, err := openHome(path)
	if err != nil {
		return SyncPreview{}, err
	}
	items, err := service.CheckSync(ctx, false)
	if err != nil {
		return SyncPreview{}, err
	}
	return newSyncPreview(items), nil
}

func previewSyncProject(ctx context.Context, path string) (SyncPreview, error) {
	if err := outsideHome(path); err != nil {
		return SyncPreview{}, err
	}
	git, wt, file, err := projectWorktree(ctx, path, true)
	if err != nil {
		return SyncPreview{}, err
	}
	items, err := core.NewProjectToRead(git, wt, file).CheckSync(ctx, false)
	if err != nil {
		return SyncPreview{}, err
	}
	return newSyncPreview(items), nil
}

func newSyncPreview(items []core.SyncItem) SyncPreview {
	preview := SyncPreview{Items: []SyncPreviewItem{}}
	for _, item := range items {
		if item.Status == genfile.Unchanged {
			preview.Unchanged++
			continue
		}
		preview.Items = append(preview.Items, SyncPreviewItem{Path: item.Path, Status: string(item.Status), Note: item.Note})
	}
	return preview
}
