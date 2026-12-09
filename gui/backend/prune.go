package backend

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/CTHua/hearth/internal/core"
)

type PruneCandidate struct {
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Modified bool   `json:"modified"`
}

type PrunePlan struct {
	Candidates []PruneCandidate `json:"candidates"`
	TotalBytes int64            `json:"totalBytes"`
}

func (b *Backend) PrunePreview(ctx context.Context) Result[PrunePlan] {
	return Reply(previewPrune(ctx))
}

func previewPrune(ctx context.Context) (PrunePlan, error) {
	service, err := machineService()
	if err != nil {
		return PrunePlan{}, err
	}
	var text strings.Builder
	if err := service.PruneStore(ctx, true, core.Output{Out: &text, Err: io.Discard}); err != nil {
		return PrunePlan{}, err
	}
	plan := PrunePlan{Candidates: []PruneCandidate{}}
	// Parse the final line separately so a path may contain the summary text.
	lines := strings.Split(strings.TrimSuffix(text.String(), "\n"), "\n")
	for _, line := range lines[:len(lines)-1] {
		body, ok := strings.CutPrefix(line, "would remove ")
		i := strings.LastIndex(body, ": ")
		if !ok || i < 1 {
			return PrunePlan{}, fmt.Errorf("unexpected prune candidate: %q", line)
		}
		size, err := parseByteCount(body[i+2:])
		if err != nil {
			return PrunePlan{}, err
		}
		path, modified := strings.CutSuffix(body[:i], " (modified)")
		plan.Candidates = append(plan.Candidates, PruneCandidate{Path: path, Bytes: size, Modified: modified})
		plan.TotalBytes += size
	}
	summary := fmt.Sprintf("would free %d bytes", plan.TotalBytes)
	if lines[len(lines)-1] != summary {
		return PrunePlan{}, fmt.Errorf("unexpected prune summary: %q", lines[len(lines)-1])
	}
	return plan, nil
}

func parseByteCount(text string) (int64, error) {
	number, ok := strings.CutSuffix(text, " bytes")
	size, err := strconv.ParseInt(number, 10, 64)
	if !ok || err != nil || size < 0 {
		return 0, fmt.Errorf("invalid prune byte count: %q", text)
	}
	return size, nil
}

func (b *Backend) StartPrune(expected []PruneCandidate) Result[JobStarted] {
	var plan PrunePlan
	review := func(ctx context.Context) (*PrunePlan, error) {
		current, err := previewPrune(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(current.Candidates, expected) {
			return &current, nil
		}
		plan = current
		return nil, nil
	}
	return b.start(jobPrune, "", review, func(ctx context.Context, out core.Output, job *JobResult) error {
		job.Plan = &plan
		service, err := machineService()
		if err == nil {
			// External writers can change pins after review. Closing this gap
			// requires core to compare the plan under its prune lock.
			err = service.PruneStore(ctx, false, out)
		}
		refreshMachine(ctx, job, err)
		return err
	})
}
