package backend

import (
	"context"
	"strings"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/upgrade"
)

type UpgradeChange struct {
	File   string `json:"file"`
	Detail string `json:"detail"`
}

type UpgradeResult struct {
	Snapshot        FolderSnapshot  `json:"snapshot"`
	PlanChanged     bool            `json:"planChanged"`
	Changes         []UpgradeChange `json:"changes"`
	TeamFileChanged bool            `json:"teamFileChanged"`
	CommitHint      string          `json:"commitHint"`
}

func checkUpgrade(root string) ([]UpgradeChange, error) {
	pending, err := upgrade.Run(root, upgrade.Default(), true)
	if err != nil {
		return []UpgradeChange{}, err
	}
	changes := make([]UpgradeChange, 0, len(pending))
	for _, change := range pending {
		changes = append(changes, UpgradeChange{File: change.File, Detail: change.Detail})
	}
	return changes, nil
}

// The check lists each file once. The client may return those entries in any order.
func sameUpgradePlan(current, expected []UpgradeChange) bool {
	if len(current) != len(expected) {
		return false
	}
	pending := make(map[UpgradeChange]bool, len(current))
	for _, change := range current {
		pending[change] = true
	}
	for _, change := range expected {
		if !pending[change] {
			return false
		}
		delete(pending, change)
	}
	return true
}

func (b *Backend) Upgrade(ctx context.Context, path string, expected []UpgradeChange) Result[UpgradeResult] {
	if err := b.lockWrite(); err != nil {
		return Reply(UpgradeResult{}, err)
	}
	defer b.unlockWrite()
	var result UpgradeResult
	root, err := findRoot(path, true)
	if err != nil {
		return Reply(result, err)
	}
	result.Changes, err = checkUpgrade(root)
	if err != nil {
		return Reply(result, err)
	}
	if !sameUpgradePlan(result.Changes, expected) {
		result.PlanChanged = true
		return Reply(result, nil)
	}
	// As with prune, another process can change the plan between this check
	// and the write acquiring the root directory lock.
	changes, err := upgrade.Run(root, upgrade.Default(), false)
	if err != nil {
		return Reply(result, err)
	}
	var shared []string
	for _, change := range changes {
		if change.File != brand.LocalFile {
			shared = append(shared, change.File)
		}
		if change.File == brand.TeamFile {
			result.TeamFileChanged = true
		}
	}
	if len(shared) > 0 {
		result.CommitHint = "commit " + strings.Join(shared, ", ") + " and open a PR"
	}
	refreshed := readFolder(ctx, root, true)
	if refreshed.Error != nil {
		return Result[UpgradeResult]{Error: refreshed.Error, Saved: true}
	}
	result.Snapshot = *refreshed.Data
	return Reply(result, nil)
}
