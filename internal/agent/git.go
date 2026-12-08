package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"docker-paas/internal/validate"
)

func gitCloneArgs(repo, branch, dest string) ([]string, error) {
	canonical, err := validate.CanonicalGitHubRepo(repo)
	if err != nil {
		return nil, err
	}
	if !validate.ValidBranch(branch) {
		return nil, fmt.Errorf("ブランチ名が不正です")
	}
	args := []string{
		"-c", "protocol.file.allow=never",
		"-c", "core.hooksPath=/dev/null",
		"clone",
		"--depth", "1",
		"--single-branch",
	}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, "--", canonical, dest)
	return args, nil
}

func gitClone(ctx context.Context, repo, branch, dest string) error {
	args, err := gitCloneArgs(repo, branch, dest)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("git clone に失敗しました: %s", tailText(detail, 2000))
	}
	return nil
}
