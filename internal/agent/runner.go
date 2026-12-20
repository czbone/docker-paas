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
	ImageRefs      map[string]string
	ComposeRuntime   map[string]jobspec.ComposeService
	ResticSnapshotID string
	Warnings         []string
	RestorePhase     string
	Units            []string
	SnapshotPayload  []byte
}

type builder interface {
	BuildImage(ctx context.Context, contextDir, dockerfile, tag string) (string, error)
	ImageExists(ctx context.Context, ref string) (bool, error)
	RemoveImage(ctx context.Context, ref string) error
	RemoveContainer(ctx context.Context, name, applicationID string) error
	RunContainer(ctx context.Context, spec ContainerSpec) (string, error)
	ContainerLogs(ctx context.Context, id string) (string, error)
	PullImage(ctx context.Context, ref string) error
	TagImage(ctx context.Context, source, target string) error
	EnsureNetwork(ctx context.Context, name, applicationID string) error
	RemoveNetwork(ctx context.Context, name string) error
	EnsureVolume(ctx context.Context, name, applicationID string) error
	RemoveVolume(ctx context.Context, name, applicationID string) error
	RemoveAppContainers(ctx context.Context, applicationID string) error
}

// RuntimeConfig is the env, secrets, limits, and volumes for one job.
type RuntimeConfig struct {
	CPULimit       string                 `json:"cpu_limit"`
	MemoryLimitMiB *int                   `json:"memory_limit_mib"`
	Volumes        []validate.VolumeMount `json:"volumes"`
	Env            []validate.EnvVar      `json:"env"`
	Secrets        []validate.EnvVar      `json:"secrets"`
}

// Runner clones a repository and builds or stops its container.
type Runner struct {
	Engine  builder
	WorkDir string
	Clone   func(ctx context.Context, repo, branch, dest string) error
	Runtime RuntimeConfig
}

// Deploy builds an image before replacing the previous container.
func (r *Runner) Deploy(ctx context.Context, p jobspec.Deploy) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name {
		return failedResult("コンテナ名が不正なため実行しませんでした", "")
	}
	in, err := validate.NormalizeApp(validate.AppInput{
		Name:             "deploy",
		RepoURL:          p.RepoURL,
		Branch:           p.Branch,
		DockerfilePath:   p.DockerfilePath,
		HostPort:         p.HostPort,
		ContainerPort:    p.ContainerPort,
		Runtime:          p.Runtime,
		ComposePath:      p.ComposePath,
		PublishedService: p.PublishedService,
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
	if in.Runtime == "compose" {
		return r.deployCompose(ctx, p, dest, in)
	}
	image, err := id.ImageRef(p.ApplicationID, p.DeploymentID)
	if err != nil {
		return failedResult("デプロイ ID が不正なため実行しませんでした", "")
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
	if err := r.prepareVolumes(ctx, p.ApplicationID, ""); err != nil {
		return failedResult(err.Error(), buildLog)
	}
	if err := r.Engine.RemoveAppContainers(ctx, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), buildLog)
	}
	containerID, err := r.Engine.RunContainer(ctx, r.withRuntime(ContainerSpec{
		Name:          name,
		Image:         image,
		HostPort:      in.HostPort,
		ContainerPort: in.ContainerPort,
		Network:       p.Network,
		Publish:       true,
		Labels:        containerLabels(p.ApplicationID, p.DeploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	}, true, ""))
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
	if err != nil || p.ContainerName != name || !usableJobImage(p.ApplicationID, p.Runtime, p.ImageRef, p.PublishedService, p.ImageRefs) {
		return failedResult("戻すイメージが不正なため実行しませんでした", "")
	}
	if p.Runtime == "compose" {
		return r.restartCompose(ctx, composeStart{
			ApplicationID: p.ApplicationID, DeploymentID: p.DeploymentID, ImageRef: p.ImageRef, ImageRefs: p.ImageRefs,
			HostPort: p.HostPort, ContainerPort: p.ContainerPort, Network: p.Network, Hostnames: p.Hostnames,
			CertResolver: p.CertResolver, PublishedService: p.PublishedService, CheckImages: true,
			ComposeRuntime: p.ComposeRuntime,
		})
	}
	found, err := r.Engine.ImageExists(ctx, p.ImageRef)
	if err != nil {
		return failedResult("戻すイメージを確認できませんでした: "+err.Error(), "")
	}
	if !found {
		return failedResult("戻すイメージがこの Engine に無いため実行しませんでした", "")
	}
	if err := r.prepareVolumes(ctx, p.ApplicationID, ""); err != nil {
		return failedResult(err.Error(), "")
	}
	if err := r.Engine.RemoveAppContainers(ctx, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	containerID, err := r.Engine.RunContainer(ctx, r.withRuntime(ContainerSpec{
		Name:          name,
		Image:         p.ImageRef,
		HostPort:      p.HostPort,
		ContainerPort: p.ContainerPort,
		Network:       p.Network,
		Publish:       true,
		Labels:        containerLabels(p.ApplicationID, p.DeploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	}, true, ""))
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
	if err != nil || p.ContainerName != name || !usableJobImage(p.ApplicationID, p.Runtime, p.ImageRef, p.PublishedService, p.ImageRefs) {
		return failedResult("付け替えるイメージが不正なため実行しませんでした", "")
	}
	found, err := r.Engine.ImageExists(ctx, p.ImageRef)
	if err != nil {
		return failedResult("付け替えるイメージを確認できませんでした: "+err.Error(), "")
	}
	if !found {
		return failedResult("付け替えるイメージがこの Engine に無いため実行しませんでした", "")
	}
	if err := r.prepareVolumes(ctx, p.ApplicationID, p.PublishedService); err != nil {
		return failedResult(err.Error(), "")
	}
	if err := r.Engine.RemoveContainer(ctx, name, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	deploymentID := deploymentIDFromImage(p.ApplicationID, p.ImageRef, p.PublishedService)
	spec := ContainerSpec{
		Name:          name,
		Image:         p.ImageRef,
		HostPort:      p.HostPort,
		ContainerPort: p.ContainerPort,
		Network:       p.Network,
		Publish:       true,
		Labels:        containerLabels(p.ApplicationID, deploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	}
	if p.Runtime == "compose" {
		netName, err := id.ComposeNetworkName(p.ApplicationID)
		if err != nil {
			return failedResult("内部ネットワーク名が不正です", "")
		}
		if err := r.Engine.EnsureNetwork(ctx, netName, p.ApplicationID); err != nil {
			return failedResult("内部ネットワークを用意できませんでした: "+err.Error(), "")
		}
		spec.Networks = composeNetworks(netName, p.Network, true)
		spec.Network = ""
		spec.Aliases = []string{p.PublishedService}
		spec.Labels["docker-paas.service"] = p.PublishedService
		spec.Env = append([]string{}, p.ComposeRuntime[p.PublishedService].Env...)
	}
	spec = r.withRuntime(spec, true, p.PublishedService)
	containerID, err := r.Engine.RunContainer(ctx, spec)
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

func ownedImageRef(appID, image string) bool {
	if localImageRef(appID, image) {
		return true
	}
	prefix := "docker-paas/app-" + appID + "-"
	if !strings.HasPrefix(image, prefix) {
		return false
	}
	rest := strings.TrimPrefix(image, prefix)
	service, dep, ok := strings.Cut(rest, ":")
	return ok && service != "" && id.Valid(dep)
}

func pulledComposeImage(image string) bool {
	image = strings.TrimSpace(image)
	if image == "" || strings.ContainsAny(image, " \t\n") {
		return false
	}
	return !strings.HasPrefix(image, "docker-paas/")
}

func usableComposeImage(appID, image string) bool {
	return ownedImageRef(appID, image) || pulledComposeImage(image)
}

func usableJobImage(appID, runtime, imageRef, published string, refs map[string]string) bool {
	if runtime != "compose" {
		return ownedImageRef(appID, imageRef)
	}
	if !usableComposeImage(appID, imageRef) {
		return false
	}
	if published != "" && refs[published] != "" && refs[published] != imageRef {
		return false
	}
	for _, ref := range refs {
		if !usableComposeImage(appID, ref) {
			return false
		}
	}
	return true
}

func deploymentIDFromImage(appID, image, service string) string {
	if service != "" {
		prefix := "docker-paas/app-" + appID + "-" + service + ":"
		if strings.HasPrefix(image, prefix) {
			return strings.TrimPrefix(image, prefix)
		}
	}
	return strings.TrimPrefix(image, "docker-paas/app-"+appID+":")
}

// Delete removes the application's local image tags. A missing tag is success.
func (r *Runner) Delete(ctx context.Context, p jobspec.Delete) Result {
	if _, err := id.ContainerName(p.ApplicationID); err != nil {
		return failedResult("アプリケーション ID が不正なため削除しませんでした", "")
	}
	owned := make([]string, 0, len(p.ImageRefs))
	for _, ref := range p.ImageRefs {
		if ownedImageRef(p.ApplicationID, ref) {
			owned = append(owned, ref)
			continue
		}
		if strings.HasPrefix(ref, "docker-paas/") {
			return failedResult("消すイメージが不正なため削除しませんでした", "")
		}
	}
	for _, ref := range owned {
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
	if err := r.Engine.RemoveAppContainers(ctx, p.ApplicationID); err != nil {
		return failedResult("コンテナの停止に失敗しました: "+err.Error(), "")
	}
	if netName, err := id.ComposeNetworkName(p.ApplicationID); err == nil {
		_ = r.Engine.RemoveNetwork(ctx, netName)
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
