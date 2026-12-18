package agent

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

const (
	cloneTimeout = 5 * time.Minute
	buildTimeout = 25 * time.Minute
	jobTimeout   = 29 * time.Minute
)

// maxCloneBytes is the largest tree Deploy will build. Tests may lower it.
var maxCloneBytes int64 = int64(maxBuildContext)

var errCloneTooLarge = errors.New("clone too large")

// Result is reported back to the control plane.
type Result struct {
	Status         string
	Error          string
	ContainerID    string
	ImageRef       string
	Logs           string
	ObservedStatus string
}

type builder interface {
	BuildImage(ctx context.Context, contextDir, dockerfile, tag string) (string, error)
	ImageExists(ctx context.Context, ref string) (bool, error)
	RemoveImage(ctx context.Context, ref string) error
	RemoveContainer(ctx context.Context, name, applicationID string) error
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
	defer os.RemoveAll(dest)
	clone := r.Clone
	if clone == nil {
		clone = gitClone
	}
	cloneCtx, cancelClone := context.WithTimeout(ctx, cloneTimeout)
	err = clone(cloneCtx, in.RepoURL, in.Branch, dest)
	cancelClone()
	if err != nil {
		return failedResult(err.Error(), "")
	}
	tooBig, err := cloneTreeTooLarge(dest)
	if err != nil {
		return failedResult(err.Error(), "")
	}
	if tooBig {
		return failedResult("取得したファイルが大きすぎるためビルドしませんでした", "")
	}
	dockerfilePath, err := dockerfileFile(dest, in.DockerfilePath)
	if err != nil {
		return failedResult(err.Error(), "")
	}
	buildCtx, cancelBuild := context.WithTimeout(ctx, buildTimeout)
	buildLog, err := r.Engine.BuildImage(buildCtx, filepath.Dir(dockerfilePath), filepath.Base(dockerfilePath), image)
	cancelBuild()
	if err != nil {
		return failedResult("イメージのビルドに失敗しました: "+firstLine(err.Error()), buildLog+"\n"+err.Error())
	}
	if err := r.Engine.RemoveContainer(ctx, name, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), buildLog)
	}
	containerID, err := r.Engine.RunContainer(ctx, ContainerSpec{
		Name:          name,
		Image:         image,
		HostPort:      in.HostPort,
		ContainerPort: in.ContainerPort,
		Network:       p.Network,
		Labels:        containerLabels(p.ApplicationID, p.DeploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	})
	if err != nil {
		result := failedResult("コンテナの起動に失敗しました: "+err.Error(), buildLog)
		result.ObservedStatus = "missing"
		return result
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

// Rollback replaces the container with an image already stored on this engine.
func (r *Runner) Rollback(ctx context.Context, p jobspec.Rollback) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name || !localImageRef(p.ApplicationID, p.ImageRef) {
		return failedResult("戻すイメージが不正なため実行しませんでした", "")
	}
	found, err := r.Engine.ImageExists(ctx, p.ImageRef)
	if err != nil {
		return failedResult("戻すイメージを確認できませんでした: "+err.Error(), "")
	}
	if !found {
		return failedResult("戻すイメージがこの Engine に無いため実行しませんでした", "")
	}
	if err := r.Engine.RemoveContainer(ctx, name, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	containerID, err := r.Engine.RunContainer(ctx, ContainerSpec{
		Name:          name,
		Image:         p.ImageRef,
		HostPort:      p.HostPort,
		ContainerPort: p.ContainerPort,
		Network:       p.Network,
		Labels:        containerLabels(p.ApplicationID, p.DeploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	})
	if err != nil {
		result := failedResult("コンテナの起動に失敗しました: "+err.Error(), "")
		result.ObservedStatus = "missing"
		return result
	}
	logs, logErr := r.Engine.ContainerLogs(ctx, containerID)
	if logErr != nil {
		logs = ""
	}
	return Result{
		Status:      "succeeded",
		ContainerID: containerID,
		ImageRef:    p.ImageRef,
		Logs:        tailText(logs, 16000),
	}
}

// Publish recreates a running local container with the next hostname labels.
func (r *Runner) Publish(ctx context.Context, p jobspec.Publish) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name || !localImageRef(p.ApplicationID, p.ImageRef) {
		return failedResult("付け替えるイメージが不正なため実行しませんでした", "")
	}
	found, err := r.Engine.ImageExists(ctx, p.ImageRef)
	if err != nil {
		return failedResult("付け替えるイメージを確認できませんでした: "+err.Error(), "")
	}
	if !found {
		return failedResult("付け替えるイメージがこの Engine に無いため実行しませんでした", "")
	}
	if err := r.Engine.RemoveContainer(ctx, name, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	deploymentID := strings.TrimPrefix(p.ImageRef, "docker-paas/app-"+p.ApplicationID+":")
	containerID, err := r.Engine.RunContainer(ctx, ContainerSpec{
		Name:          name,
		Image:         p.ImageRef,
		HostPort:      p.HostPort,
		ContainerPort: p.ContainerPort,
		Network:       p.Network,
		Labels:        containerLabels(p.ApplicationID, deploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	})
	if err != nil {
		result := failedResult("コンテナの起動に失敗しました: "+err.Error(), "")
		result.ObservedStatus = "missing"
		return result
	}
	logs, logErr := r.Engine.ContainerLogs(ctx, containerID)
	if logErr != nil {
		logs = ""
	}
	return Result{
		Status:      "succeeded",
		ContainerID: containerID,
		ImageRef:    p.ImageRef,
		Logs:        tailText(logs, 16000),
	}
}

func containerLabels(appID, deploymentID string, containerPort int, network, certResolver string, hostnames []string) map[string]string {
	labels := map[string]string{
		"docker-paas.managed":        "true",
		"docker-paas.application-id": appID,
		"docker-paas.deployment-id":  deploymentID,
	}
	if network == "" || len(hostnames) == 0 {
		return labels
	}
	labels["traefik.enable"] = "true"
	labels["traefik.docker.network"] = network
	for _, hostname := range hostnames {
		router := "app-" + strings.ReplaceAll(hostname, ".", "-")
		labels["traefik.http.routers."+router+".rule"] = "Host(`" + hostname + "`)"
		labels["traefik.http.routers."+router+".entrypoints"] = "websecure"
		labels["traefik.http.routers."+router+".service"] = router
		labels["traefik.http.services."+router+".loadbalancer.server.port"] = strconv.Itoa(containerPort)
		if certResolver != "" {
			labels["traefik.http.routers."+router+".tls.certresolver"] = certResolver
		} else {
			labels["traefik.http.routers."+router+".tls"] = "true"
		}
	}
	return labels
}

func localImageRef(appID, image string) bool {
	prefix := "docker-paas/app-" + appID + ":"
	if !strings.HasPrefix(image, prefix) {
		return false
	}
	return id.Valid(strings.TrimPrefix(image, prefix))
}

// Delete removes the application's local image tags. A missing tag is success.
func (r *Runner) Delete(ctx context.Context, p jobspec.Delete) Result {
	if _, err := id.ContainerName(p.ApplicationID); err != nil {
		return failedResult("アプリケーション ID が不正なため削除しませんでした", "")
	}
	for _, ref := range p.ImageRefs {
		if !localImageRef(p.ApplicationID, ref) {
			return failedResult("消すイメージが不正なため削除しませんでした", "")
		}
	}
	for _, ref := range p.ImageRefs {
		if err := r.Engine.RemoveImage(ctx, ref); err != nil {
			return failedResult("ローカルイメージを削除できませんでした: "+err.Error(), "")
		}
	}
	return Result{Status: "succeeded"}
}

// Stop removes only the container that belongs to the application.
func (r *Runner) Stop(ctx context.Context, p jobspec.Stop) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name {
		return failedResult("コンテナ名が不正なため停止しませんでした", "")
	}
	if err := r.Engine.RemoveContainer(ctx, name, p.ApplicationID); err != nil {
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

func cloneTreeTooLarge(root string) (bool, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		if total > maxCloneBytes {
			return errCloneTooLarge
		}
		return nil
	})
	if errors.Is(err, errCloneTooLarge) {
		return true, nil
	}
	return false, err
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
