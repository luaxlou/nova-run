package project

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// CheckoutVersion reads the current Git revision and whether the checkout has local changes.
func CheckoutVersion(ctx context.Context, dir string) (string, bool, error) {
	status := exec.CommandContext(ctx, "git", "status", "--porcelain")
	status.Dir = dir
	state, err := status.Output()
	if err != nil {
		return "", false, fmt.Errorf("git status failed: %w", err)
	}
	dirty := strings.TrimSpace(string(state)) != ""
	rev := exec.CommandContext(ctx, "git", "rev-parse", "--short=12", "HEAD")
	rev.Dir = dir
	revision, err := rev.Output()
	if err != nil {
		return "", dirty, fmt.Errorf("git version failed: %w", err)
	}
	version := strings.TrimSpace(string(revision))
	if version == "" {
		return "", dirty, fmt.Errorf("git version is empty")
	}
	return version, dirty, nil
}
