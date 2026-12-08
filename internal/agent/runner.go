package agent

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

// Result is reported back to the control plane.
type Result struct {
	Status      string
	Error       string
	ContainerID string
	ImageRef    string
	Logs        string
}

type builder interface {
	BuildImage(ctx context.Context, contextDir, dockerfile, tag string) (string, error)
	RemoveContainer(ctx context.Context, name string) error
	RunContainer(ctx context.Context, spec ContainerSpec) (string, error)
	ContainerLogs(ctx context.Context, id string) (string, error)
}

// Runner clones a repository and builds or stops its container.
type Runner struct {
	Engine  builder
	WorkDir string
	Clone   func(ctx context.Context, repo, branch, dest string) error
}

// Deploy builds an image before replacing the previous container.
func (r *Runner) Deploy(ctx context.Context, p jobspec.Deploy) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name {
		return failedResult("コンテナ名が不正なため実行しませんでした", "")
	}
	image, err := id.ImageRef(p.ApplicationID, p.DeploymentID)
	if err != nil {
		return failedResult("デプロイ ID が不正なため実行しませんでした", "")
	}
	in, err := validate.NormalizeApp(validate.AppInput{
		Name:           "deploy",
		RepoURL:        p.RepoURL,
		Branch:         p.Branch,
		DockerfilePath: p.DockerfilePath,
		HostPort:       p.HostPort,
		ContainerPort:  p.ContainerPort,
	})
	if err != nil {
		return failedResult(err.Error(), "")
	}
	dest := filepath.Join(r.WorkDir, p.ApplicationID, p.DeploymentID)
	clone := r.Clone
	if clone == nil {
		clone = gitClone
	}
	if err := clone(ctx, in.RepoURL, in.Branch, dest); err != nil {
		return failedResult(err.Error(), "")
	}
	defer os.RemoveAll(dest)
	dockerfilePath, err := dockerfileFile(dest, in.DockerfilePath)
	if err != nil {
		return failedResult(err.Error(), "")
	}
	buildLog, err := r.Engine.BuildImage(ctx, filepath.Dir(dockerfilePath), filepath.Base(dockerfilePath), image)
	if err != nil {
		return failedResult("イメージのビルドに失敗しました: "+firstLine(err.Error()), buildLog+"\n"+err.Error())
	}
	if err := r.Engine.RemoveContainer(ctx, name); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), buildLog)
	}
	containerID, err := r.Engine.RunContainer(ctx, ContainerSpec{
		Name:          name,
		Image:         image,
		HostPort:      in.HostPort,
		ContainerPort: in.ContainerPort,
		Labels: map[string]string{
			"docker-paas.managed":        "true",
			"docker-paas.application-id": p.ApplicationID,
			"docker-paas.deployment-id":  p.DeploymentID,
		},
	})
	if err != nil {
		return failedResult("コンテナの起動に失敗しました: "+err.Error(), buildLog)
	}
	logs, logErr := r.Engine.ContainerLogs(ctx, containerID)
	if logErr != nil || strings.TrimSpace(logs) == "" {
		logs = buildLog
	}
	return Result{
		Status:      "succeeded",
		ContainerID: containerID,
		ImageRef:    image,
		Logs:        tailText(logs, 16000),
	}
}

// Stop removes only the container that belongs to the application.
func (r *Runner) Stop(ctx context.Context, p jobspec.Stop) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name {
		return failedResult("コンテナ名が不正なため停止しませんでした", "")
	}
	if err := r.Engine.RemoveContainer(ctx, name); err != nil {
		return failedResult("コンテナの停止に失敗しました: "+err.Error(), "")
	}
	return Result{Status: "succeeded"}
}

func dockerfileFile(root, rel string) (string, error) {
	if !validate.ValidDockerfilePath(rel) {
		return "", errors.New("Dockerfile のパスが不正です")
	}
	clean := path.Clean(rel)
	full := filepath.Join(root, filepath.FromSlash(clean))
	relBack, err := filepath.Rel(root, full)
	if err != nil || relBack == ".." || strings.HasPrefix(relBack, ".."+string(filepath.Separator)) {
		return "", errors.New("Dockerfile のパスがリポジトリの外を指しています")
	}
	info, err := os.Lstat(full)
	if err != nil {
		return "", errors.New("Dockerfile が見つかりません")
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", errors.New("Dockerfile は通常ファイルである必要があります")
	}
	return full, nil
}

func failedResult(msg, logs string) Result {
	return Result{Status: "failed", Error: tailText(msg, 2000), Logs: tailText(logs, 16000)}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return tailText(s, 300)
}

func tailText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}
