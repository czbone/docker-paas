package agent

import (
	"context"
	"strconv"
	"strings"

	"docker-paas/internal/compose"
	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

type composeStart struct {
	ApplicationID    string
	DeploymentID     string
	ImageRef         string
	ImageRefs        map[string]string
	HostPort         int
	ContainerPort    int
	Network          string
	Hostnames        []string
	CertResolver     string
	PublishedService string
	CheckImages      bool
	Order            []string
	ComposeRuntime   map[string]jobspec.ComposeService
}

func (r *Runner) prepareVolumes(ctx context.Context, appID, service string) error {
	for _, item := range r.Runtime.Volumes {
		if service != "" && item.Service != "" && item.Service != service {
			continue
		}
		name, err := id.VolumeDockerName(appID, item.Name)
		if err != nil {
			return err
		}
		if err := r.Engine.EnsureVolume(ctx, name, appID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) withRuntime(spec ContainerSpec, published bool, service string) ContainerSpec {
	spec.Env = mergeEnv(spec.Env, r.Runtime.Env, r.Runtime.Secrets)
	for _, item := range r.Runtime.Volumes {
		if service != "" && item.Service != service {
			continue
		}
		if service == "" && item.Service != "" {
			continue
		}
		name, err := id.VolumeDockerName(specAppID(spec), item.Name)
		if err != nil {
			continue
		}
		spec.Binds = append(spec.Binds, name+":"+item.Path)
	}
	if published {
		if n, err := strconv.ParseFloat(strings.TrimSpace(r.Runtime.CPULimit), 64); err == nil && n >= 0.01 {
			spec.NanoCPUs = int64(n * 1e9)
		}
		if r.Runtime.MemoryLimitMiB != nil && *r.Runtime.MemoryLimitMiB >= 6 {
			spec.Memory = int64(*r.Runtime.MemoryLimitMiB) * 1024 * 1024
		}
	}
	return spec
}

func specAppID(spec ContainerSpec) string {
	if spec.Labels != nil {
		return spec.Labels["docker-paas.application-id"]
	}
	return ""
}

func mergeEnv(base []string, env, secrets []validate.EnvVar) []string {
	values := map[string]string{}
	order := []string{}
	add := func(name, value string) {
		if _, ok := values[name]; !ok {
			order = append(order, name)
		}
		values[name] = value
	}
	for _, item := range base {
		name, value, ok := strings.Cut(item, "=")
		if !ok {
			add(item, "")
			continue
		}
		add(name, value)
	}
	for _, item := range env {
		add(item.Name, item.Value)
	}
	for _, item := range secrets {
		add(item.Name, item.Value)
	}
	out := make([]string, 0, len(order))
	for _, name := range order {
		out = append(out, name+"="+values[name])
	}
	return out
}

func composeNetworks(internal, placement string, published bool) []string {
	out := []string{internal}
	if !published {
		return out
	}
	if placement != "" {
		return append(out, placement)
	}
	return append(out, "bridge")
}

func (r *Runner) deployCompose(ctx context.Context, p jobspec.Deploy, dest string, in validate.AppInput) Result {
	services := volumeServices(r.Runtime.Volumes)
	file, err := compose.Load(dest, in.ComposePath, in.PublishedService, services)
	if err != nil {
		return failedResult(err.Error(), "")
	}
	refs := map[string]string{}
	var logs strings.Builder
	for name, svc := range file.Services {
		if svc.Build != nil {
			tag, err := id.ComposeImageRef(p.ApplicationID, name, p.DeploymentID)
			if err != nil {
				return failedResult("イメージ名が不正です", "")
			}
			buildCtx, cancel := context.WithTimeout(ctx, buildTimeout)
			buildLog, err := r.Engine.BuildImage(buildCtx, svc.Build.Context, svc.Build.Dockerfile, tag)
			cancel()
			logs.WriteString(buildLog)
			if err != nil {
				return failedResult("イメージのビルドに失敗しました: "+firstLine(err.Error()), logs.String()+"\n"+err.Error())
			}
			refs[name] = tag
			continue
		}
		if err := r.Engine.PullImage(ctx, svc.Image); err != nil {
			return failedResult("イメージの取得に失敗しました: "+err.Error(), logs.String())
		}
		tag, err := id.ComposeImageRef(p.ApplicationID, name, p.DeploymentID)
		if err != nil {
			return failedResult("イメージ名が不正です", logs.String())
		}
		if err := r.Engine.TagImage(ctx, svc.Image, tag); err != nil {
			return failedResult("イメージのタグ付けに失敗しました: "+err.Error(), logs.String())
		}
		refs[name] = tag
	}
	order, err := compose.StartOrder(file)
	if err != nil {
		return failedResult(err.Error(), logs.String())
	}
	runtime := composeRuntimeFromFile(file)
	result := r.restartCompose(ctx, composeStart{
		ApplicationID: p.ApplicationID, DeploymentID: p.DeploymentID, ImageRef: refs[in.PublishedService], ImageRefs: refs,
		HostPort: in.HostPort, ContainerPort: in.ContainerPort, Network: p.Network, Hostnames: p.Hostnames,
		CertResolver: p.CertResolver, PublishedService: in.PublishedService, Order: order, ComposeRuntime: runtime,
	})
	if result.Logs == "" {
		result.Logs = tailText(logs.String(), 16000)
	}
	result.ImageRefs = refs
	result.ComposeRuntime = runtime
	if result.ImageRef == "" {
		result.ImageRef = refs[in.PublishedService]
	}
	return result
}

func composeRuntimeFromFile(file compose.File) map[string]jobspec.ComposeService {
	out := make(map[string]jobspec.ComposeService, len(file.Services))
	for name, svc := range file.Services {
		out[name] = jobspec.ComposeService{Env: svc.Env, DependsOn: svc.DependsOn}
	}
	return out
}

func startOrderFromRuntime(runtime map[string]jobspec.ComposeService, refs map[string]string, published string) []string {
	if len(runtime) == 0 {
		return sortedServices(refs, published)
	}
	file := compose.File{Services: map[string]compose.Service{}}
	for name, svc := range runtime {
		file.Services[name] = compose.Service{Name: name, DependsOn: svc.DependsOn}
	}
	order, err := compose.StartOrder(file)
	if err != nil {
		return sortedServices(refs, published)
	}
	return order
}

func (r *Runner) restartCompose(ctx context.Context, p composeStart) Result {
	if p.CheckImages {
		for _, ref := range p.ImageRefs {
			found, err := r.Engine.ImageExists(ctx, ref)
			if err != nil {
				return failedResult("戻すイメージを確認できませんでした: "+err.Error(), "")
			}
			if !found {
				return failedResult("戻すイメージがこの Engine に無いため実行しませんでした", "")
			}
		}
		if len(p.ImageRefs) == 0 {
			found, err := r.Engine.ImageExists(ctx, p.ImageRef)
			if err != nil || !found {
				return failedResult("戻すイメージがこの Engine に無いため実行しませんでした", "")
			}
		}
	}
	if err := r.prepareVolumes(ctx, p.ApplicationID, ""); err != nil {
		return failedResult(err.Error(), "")
	}
	netName, err := id.ComposeNetworkName(p.ApplicationID)
	if err != nil {
		return failedResult("内部ネットワーク名が不正です", "")
	}
	if err := r.Engine.EnsureNetwork(ctx, netName, p.ApplicationID); err != nil {
		return failedResult("内部ネットワークを用意できませんでした: "+err.Error(), "")
	}
	if err := r.Engine.RemoveAppContainers(ctx, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	order := p.Order
	if len(order) == 0 {
		order = startOrderFromRuntime(p.ComposeRuntime, p.ImageRefs, p.PublishedService)
	}
	var publishedID string
	for _, service := range order {
		image := p.ImageRefs[service]
		if image == "" && service == p.PublishedService {
			image = p.ImageRef
		}
		name, err := id.ContainerName(p.ApplicationID)
		if err != nil {
			return failedResult("コンテナ名が不正です", "")
		}
		published := service == p.PublishedService
		if !published {
			name, err = id.ComposeContainerName(p.ApplicationID, service)
			if err != nil {
				return failedResult("コンテナ名が不正です", "")
			}
		}
		labels := map[string]string{
			"docker-paas.managed":        "true",
			"docker-paas.application-id": p.ApplicationID,
			"docker-paas.deployment-id":  p.DeploymentID,
			"docker-paas.service":        service,
		}
		spec := ContainerSpec{
			Name:     name,
			Image:    image,
			Labels:   labels,
			Networks: composeNetworks(netName, "", false),
			Aliases:  []string{service},
			Env:      append([]string{}, p.ComposeRuntime[service].Env...),
		}
		if published {
			spec.HostPort = p.HostPort
			spec.ContainerPort = p.ContainerPort
			spec.Publish = true
			spec.Networks = composeNetworks(netName, p.Network, true)
			spec.Labels = containerLabels(p.ApplicationID, p.DeploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames)
			spec.Labels["docker-paas.service"] = service
		}
		spec = r.withRuntime(spec, published, service)
		containerID, err := r.Engine.RunContainer(ctx, spec)
		if err != nil {
			_ = r.Engine.RemoveAppContainers(ctx, p.ApplicationID)
			result := failedResult("コンテナの起動に失敗しました: "+err.Error(), "")
			result.ObservedStatus = "missing"
			return result
		}
		if published {
			publishedID = containerID
		}
	}
	logs := ""
	if publishedID != "" {
		if text, err := r.Engine.ContainerLogs(ctx, publishedID); err == nil {
			logs = text
		}
	}
	return Result{Status: "succeeded", ContainerID: publishedID, ImageRef: p.ImageRef, ImageRefs: p.ImageRefs, ComposeRuntime: p.ComposeRuntime, Logs: tailText(logs, 16000)}
}

func sortedServices(refs map[string]string, published string) []string {
	out := make([]string, 0, len(refs))
	for name := range refs {
		if name != published {
			out = append(out, name)
		}
	}
	if published != "" {
		out = append(out, published)
	}
	return out
}

func volumeServices(volumes []validate.VolumeMount) []string {
	out := []string{}
	for _, item := range volumes {
		if item.Service != "" {
			out = append(out, item.Service)
		}
	}
	return out
}

// Configure recreates running containers with the new runtime settings.
func (r *Runner) Configure(ctx context.Context, p jobspec.Configure) Result {
	name, err := id.ContainerName(p.ApplicationID)
	if err != nil || p.ContainerName != name || !usableJobImage(p.ApplicationID, p.Runtime, p.ImageRef, p.PublishedService, p.ImageRefs) {
		return failedResult("付け替えるイメージが不正なため実行しませんでした", "")
	}
	if p.Runtime == "compose" {
		return r.restartCompose(ctx, composeStart{
			ApplicationID: p.ApplicationID, DeploymentID: deploymentIDFromImage(p.ApplicationID, p.ImageRef, p.PublishedService),
			ImageRef: p.ImageRef, ImageRefs: p.ImageRefs, HostPort: p.HostPort, ContainerPort: p.ContainerPort,
			Network: p.Network, Hostnames: p.Hostnames, CertResolver: p.CertResolver, PublishedService: p.PublishedService, CheckImages: true,
			ComposeRuntime: p.ComposeRuntime,
		})
	}
	found, err := r.Engine.ImageExists(ctx, p.ImageRef)
	if err != nil {
		return failedResult("付け替えるイメージを確認できませんでした: "+err.Error(), "")
	}
	if !found {
		return failedResult("付け替えるイメージがこの Engine に無いため実行しませんでした", "")
	}
	if err := r.prepareVolumes(ctx, p.ApplicationID, ""); err != nil {
		return failedResult(err.Error(), "")
	}
	if err := r.Engine.RemoveAppContainers(ctx, p.ApplicationID); err != nil {
		return failedResult("以前のコンテナを削除できませんでした: "+err.Error(), "")
	}
	deploymentID := deploymentIDFromImage(p.ApplicationID, p.ImageRef, "")
	containerID, err := r.Engine.RunContainer(ctx, r.withRuntime(ContainerSpec{
		Name:          name,
		Image:         p.ImageRef,
		HostPort:      p.HostPort,
		ContainerPort: p.ContainerPort,
		Network:       p.Network,
		Publish:       true,
		Labels:        containerLabels(p.ApplicationID, deploymentID, p.ContainerPort, p.Network, p.CertResolver, p.Hostnames),
	}, true, ""))
	if err != nil {
		result := failedResult("コンテナの起動に失敗しました: "+err.Error(), "")
		result.ObservedStatus = "missing"
		return result
	}
	logs, _ := r.Engine.ContainerLogs(ctx, containerID)
	return Result{Status: "succeeded", ContainerID: containerID, ImageRef: p.ImageRef, Logs: tailText(logs, 16000)}
}

// DeleteVolume removes one named Docker volume after ownership checks.
func (r *Runner) DeleteVolume(ctx context.Context, p jobspec.VolumeDelete) Result {
	if p.DockerName == "" || !strings.HasPrefix(p.DockerName, "docker-paas-vol-") {
		return failedResult("Volume 名が不正なため削除しませんでした", "")
	}
	if err := r.Engine.RemoveVolume(ctx, p.DockerName, p.ApplicationID); err != nil {
		return failedResult("Volume を削除できませんでした: "+err.Error(), "")
	}
	return Result{Status: "succeeded"}
}
