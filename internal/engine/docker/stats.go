package docker

import (
	"context"
	"fmt"
	"strings"

	"github.com/arabcoders/dcompose/internal/engine"
)

func (d *Docker) Stats(ctx context.Context, stack engine.Stack) ([]engine.ContainerStats, error) {
	// Stats only needs the IDs and states from Compose, not per-container metadata.
	containers, err := d.CLI.Containers(ctx, stack)
	if nil != err {
		return nil, err
	}
	ids := []string{}
	for _, container := range containers {
		if "running" != container.State {
			continue
		}
		id := container.ID
		if "" == id {
			id = container.Name
		}
		if "" != id {
			ids = append(ids, id)
		}
	}
	// Without explicit containers, the native command would collect the whole node.
	if 0 == len(ids) {
		return []engine.ContainerStats{}, nil
	}
	args := append([]string{"stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"}, ids...)
	stdout, stderr, err := d.run(ctx, command("", args...))
	if nil != err {
		if nil == ctx.Err() && missingContainers(string(stderr)) {
			return nil, engine.ErrStatsContainerGone
		}
		return nil, &engine.Error{
			Code:      502,
			Message:   "Could not load stack statistics.",
			Cause:     fmt.Errorf("docker stats: %w", err),
			Operation: "docker stats",
		}
	}
	stats, err := parseStats(stdout)
	if nil != err {
		return nil, &engine.Error{
			Code:      502,
			Message:   "Could not load stack statistics.",
			Cause:     err,
			Operation: "decode docker stats output",
		}
	}
	return stats, nil
}

func missingContainers(stderr string) bool {
	// Require every error to report a missing container.
	for line := range strings.SplitSeq(strings.TrimSpace(stderr), "\n") {
		if !strings.HasPrefix(line, "Error response from daemon: No such container: ") {
			return false
		}
	}
	return true
}
