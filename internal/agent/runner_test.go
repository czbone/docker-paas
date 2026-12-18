package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

type fakeEngine struct {
	calls      []string
	contextDir string
	dockerfile string
	buildErr   error
	removeErr  error
	runErr     error
	imageFound bool
	imageErr   error
	removedApp string
	id         string
	logs       string
	ran        ContainerSpec
	runs       []ContainerSpec
}

func (f *fakeEngine) BuildImage(_ context.Context, contextDir, dockerfile, _ string) (string, error) {
	f.calls = append(f.calls, "build")
	f.contextDir = contextDir
	f.dockerfile = dockerfile
	if f.buildErr != nil {
		return "step 1\nboom", f.buildErr
	}
	return "built", nil
}

func (f *fakeEngine) RemoveContainer(_ context.Context, _ string, applicationID string) error {
	f.calls = append(f.calls, "remove")
	f.removedApp = applicationID
	return f.removeErr
}

func (f *fakeEngine) RemoveImage(_ context.Context, ref string) error {
	f.calls = append(f.calls, "rmi:"+ref)
	return f.removeErr
}

func (f *fakeEngine) ImageExists(context.Context, string) (bool, error) {
	f.calls = append(f.calls, "image")
	if f.imageErr != nil {
		return false, f.imageErr
	}
	return f.imageFound, nil
}

func (f *fakeEngine) RunContainer(_ context.Context, spec ContainerSpec) (string, error) {
	f.calls = append(f.calls, "run")
	f.ran = spec
	f.runs = append(f.runs, spec)
	if f.runErr != nil {
		return "", f.runErr
	}
	if f.id == "" {
		f.id = "container"
	}
	return f.id, nil
}

func (f *fakeEngine) PullImage(context.Context, string) error {
	f.calls = append(f.calls, "pull")
	return nil
}

func (f *fakeEngine) TagImage(_ context.Context, _, target string) error {
	f.calls = append(f.calls, "tag:"+target)
	return nil
}

func (f *fakeEngine) EnsureNetwork(context.Context, string, string) error {
	f.calls = append(f.calls, "network")
	return nil
}

func (f *fakeEngine) RemoveNetwork(context.Context, string) error {
	f.calls = append(f.calls, "rmnet")
	return nil
}

func (f *fakeEngine) EnsureVolume(context.Context, string, string) error {
	f.calls = append(f.calls, "volume")
	return nil
}

func (f *fakeEngine) RemoveVolume(context.Context, string, string) error {
	f.calls = append(f.calls, "rmvol")
	return nil
}

func (f *fakeEngine) RemoveAppContainers(ctx context.Context, applicationID string) error {
	return f.RemoveContainer(ctx, "", applicationID)
}

func (f *fakeEngine) ContainerLogs(context.Context, string) (string, error) {
	f.calls = append(f.calls, "logs")
	if f.logs != "" {
		return f.logs, nil
	}
	return "hello\n", nil
}

func TestDeployKeepsContainerWhenBuildFails(t *testing.T) {
	engine := &fakeEngine{buildErr: errors.New("build failed")}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "failed" || result.ObservedStatus != "" {
		t.Fatalf("status %s observed %s", result.Status, result.ObservedStatus)
	}
	if len(engine.calls) != 1 || engine.calls[0] != "build" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestDeployReportsMissingWhenStartFails(t *testing.T) {
	engine := &fakeEngine{runErr: errors.New("port in use")}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	job := sampleDeploy(t)
	result := runner.Deploy(context.Background(), job)
	if result.Status != "failed" || result.ObservedStatus != "missing" {
		t.Fatalf("%+v", result)
	}
	if engine.removedApp != job.ApplicationID {
		t.Fatalf("removed %s", engine.removedApp)
	}
	if stringsJoin(engine.calls) != "build,remove,run" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestDeployKeepsStateWhenRemoveFails(t *testing.T) {
	engine := &fakeEngine{removeErr: errors.New("owner mismatch")}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "failed" || result.ObservedStatus != "" {
		t.Fatalf("%+v", result)
	}
	if stringsJoin(engine.calls) != "build,remove" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestDeployRemovesWorkDirWhenCloneFails(t *testing.T) {
	work := t.TempDir()
	job := sampleDeploy(t)
	runner := &Runner{Engine: &fakeEngine{}, WorkDir: work, Clone: func(_ context.Context, _, _, dest string) error {
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, "partial"), []byte("x"), 0o644); err != nil {
			return err
		}
		return errors.New("clone failed")
	}}
	result := runner.Deploy(context.Background(), job)
	if result.Status != "failed" {
		t.Fatalf("%+v", result)
	}
	if _, err := os.Stat(filepath.Join(work, job.ApplicationID, job.DeploymentID)); !os.IsNotExist(err) {
		t.Fatalf("workdir remains: %v", err)
	}
}

func TestDeployRejectsOversizedTree(t *testing.T) {
	previous := maxCloneBytes
	maxCloneBytes = 4
	t.Cleanup(func() { maxCloneBytes = previous })
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "failed" || len(engine.calls) != 0 {
		t.Fatalf("%+v calls %v", result, engine.calls)
	}
}

func TestDeployRejectsForeignContainerName(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	job := sampleDeploy(t)
	job.ContainerName = "nginx"
	result := runner.Deploy(context.Background(), job)
	if result.Status != "failed" || len(engine.calls) != 0 {
		t.Fatalf("status %s calls %v", result.Status, engine.calls)
	}
}

func TestStopRejectsForeignContainerName(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine}
	result := runner.Stop(context.Background(), jobspec.Stop{ApplicationID: id.New(), ContainerName: "nginx"})
	if result.Status != "failed" || len(engine.calls) != 0 {
		t.Fatalf("status %s calls %v", result.Status, engine.calls)
	}
}

func TestDeployContextIsDockerfileDirectory(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeNestedDockerfile}
	job := sampleDeploy(t)
	job.DockerfilePath = "examples/hello/Dockerfile"
	result := runner.Deploy(context.Background(), job)
	if result.Status != "succeeded" {
		t.Fatalf("%+v", result)
	}
	if engine.dockerfile != "Dockerfile" {
		t.Fatalf("dockerfile %s", engine.dockerfile)
	}
	if filepath.Base(engine.contextDir) != "hello" || filepath.Base(filepath.Dir(engine.contextDir)) != "examples" {
		t.Fatalf("context %s", engine.contextDir)
	}
}

func TestDeployRemovesWorkDir(t *testing.T) {
	for _, buildErr := range []error{nil, errors.New("build failed")} {
		work := t.TempDir()
		job := sampleDeploy(t)
		runner := &Runner{Engine: &fakeEngine{buildErr: buildErr}, WorkDir: work, Clone: writeDockerfile}
		result := runner.Deploy(context.Background(), job)
		if buildErr == nil && result.Status != "succeeded" {
			t.Fatalf("%+v", result)
		}
		if buildErr != nil && result.Status != "failed" {
			t.Fatalf("%+v", result)
		}
		if _, err := os.Stat(filepath.Join(work, job.ApplicationID, job.DeploymentID)); !os.IsNotExist(err) {
			t.Fatalf("workdir remains: %v", err)
		}
	}
}

func TestDeployRejectsSymlinkDockerfile(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("target", probe); err != nil {
		t.Skip("symlink is not available")
	}
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeSymlinkDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "failed" || len(engine.calls) != 0 {
		t.Fatalf("%+v calls %v", result, engine.calls)
	}
	if !strings.Contains(result.Error, "通常ファイル") {
		t.Fatalf("error %q", result.Error)
	}
}

func TestDeployCloneDeadline(t *testing.T) {
	runner := &Runner{Engine: &fakeEngine{}, WorkDir: t.TempDir(), Clone: func(ctx context.Context, _, _, dest string) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("clone context has no deadline")
		}
		remaining := time.Until(deadline)
		if remaining < 4*time.Minute+50*time.Second || remaining > 5*time.Minute+time.Second {
			t.Fatalf("remaining %s", remaining)
		}
		return writeDockerfile(ctx, "", "", dest)
	}}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "succeeded" {
		t.Fatalf("%+v", result)
	}
}

func TestDeployKeepsLogTail(t *testing.T) {
	body := strings.Repeat("あ", 16001)
	engine := &fakeEngine{logs: body}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "succeeded" {
		t.Fatalf("%+v", result)
	}
	want := string([]rune(body)[1:])
	if result.Logs != want {
		t.Fatalf("log runes %d", len([]rune(result.Logs)))
	}
}

func TestDeployRunsAfterBuild(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "succeeded" || result.ContainerID == "" || result.ImageRef == "" {
		t.Fatalf("%+v", result)
	}
	want := []string{"build", "remove", "run", "logs"}
	if stringsJoin(engine.calls) != stringsJoin(want) {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestRollbackLeavesContainerWhenImageIsMissing(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, Clone: func(context.Context, string, string, string) error {
		t.Fatal("cloned")
		return nil
	}}
	result := runner.Rollback(context.Background(), sampleRollback(t))
	if result.Status != "failed" || result.ObservedStatus != "" || !strings.Contains(result.Error, "無い") {
		t.Fatalf("%+v", result)
	}
	if stringsJoin(engine.calls) != "image" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestRollbackReportsMissingWhenStartFails(t *testing.T) {
	engine := &fakeEngine{imageFound: true, runErr: errors.New("port in use")}
	runner := &Runner{Engine: engine, Clone: func(context.Context, string, string, string) error {
		t.Fatal("cloned")
		return nil
	}}
	result := runner.Rollback(context.Background(), sampleRollback(t))
	if result.Status != "failed" || result.ObservedStatus != "missing" {
		t.Fatalf("%+v", result)
	}
	if stringsJoin(engine.calls) != "image,remove,run" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestRollbackStartsTheExistingImage(t *testing.T) {
	engine := &fakeEngine{imageFound: true, id: "rolled"}
	runner := &Runner{Engine: engine}
	job := sampleRollback(t)
	result := runner.Rollback(context.Background(), job)
	if result.Status != "succeeded" || result.ContainerID != "rolled" || result.ImageRef != job.ImageRef {
		t.Fatalf("%+v", result)
	}
	if engine.ran.Image != job.ImageRef || engine.ran.Name != job.ContainerName {
		t.Fatalf("ran %+v", engine.ran)
	}
	if stringsJoin(engine.calls) != "image,remove,run,logs" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestDeleteRemovesLocalImages(t *testing.T) {
	appID := id.New()
	image, err := id.ImageRef(appID, id.New())
	if err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{}
	result := (&Runner{Engine: engine}).Delete(context.Background(), jobspec.Delete{
		ApplicationID: appID,
		ImageRefs:     []string{image},
	})
	if result.Status != "succeeded" || stringsJoin(engine.calls) != "rmi:"+image {
		t.Fatalf("%+v calls %v", result, engine.calls)
	}
}

func TestDeleteRejectsAnotherApplicationImage(t *testing.T) {
	appID := id.New()
	image, err := id.ImageRef(id.New(), id.New())
	if err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{}
	result := (&Runner{Engine: engine}).Delete(context.Background(), jobspec.Delete{
		ApplicationID: appID,
		ImageRefs:     []string{image},
	})
	if result.Status != "failed" || len(engine.calls) != 0 {
		t.Fatalf("%+v calls %v", result, engine.calls)
	}
}

func TestDeleteReportsImageRemovalFailure(t *testing.T) {
	appID := id.New()
	image, err := id.ImageRef(appID, id.New())
	if err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{removeErr: errors.New("in use")}
	result := (&Runner{Engine: engine}).Delete(context.Background(), jobspec.Delete{
		ApplicationID: appID,
		ImageRefs:     []string{image},
	})
	if result.Status != "failed" || !strings.Contains(result.Error, "in use") {
		t.Fatalf("%+v", result)
	}
}

func TestPublishLeavesContainerWhenImageIsMissing(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, Clone: func(context.Context, string, string, string) error {
		t.Fatal("cloned")
		return nil
	}}
	result := runner.Publish(context.Background(), samplePublish(t))
	if result.Status != "failed" || result.ObservedStatus != "" || !strings.Contains(result.Error, "無い") {
		t.Fatalf("%+v", result)
	}
	if stringsJoin(engine.calls) != "image" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestPublishReportsMissingWhenStartFails(t *testing.T) {
	engine := &fakeEngine{imageFound: true, runErr: errors.New("port in use")}
	result := (&Runner{Engine: engine}).Publish(context.Background(), samplePublish(t))
	if result.Status != "failed" || result.ObservedStatus != "missing" {
		t.Fatalf("%+v", result)
	}
	if stringsJoin(engine.calls) != "image,remove,run" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestPublishRecreatesWithHostnameLabels(t *testing.T) {
	engine := &fakeEngine{imageFound: true, id: "published"}
	job := samplePublish(t)
	result := (&Runner{Engine: engine}).Publish(context.Background(), job)
	if result.Status != "succeeded" || result.ContainerID != "published" || result.ImageRef != job.ImageRef {
		t.Fatalf("%+v", result)
	}
	if engine.ran.Network != "docker-paas" || engine.ran.Labels["traefik.enable"] != "true" {
		t.Fatalf("ran %+v", engine.ran)
	}
	if engine.ran.Labels["traefik.http.routers.app-www-example-com.rule"] != "Host(`www.example.com`)" {
		t.Fatalf("labels %+v", engine.ran.Labels)
	}
	if stringsJoin(engine.calls) != "image,remove,run,logs" {
		t.Fatalf("calls %v", engine.calls)
	}
}

func TestDeployUsesLocalNetworkAndHostnames(t *testing.T) {
	engine := &fakeEngine{}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	job := sampleDeploy(t)
	job.Network = "docker-paas"
	job.Hostnames = []string{"app.example.com"}
	job.CertResolver = "letsencrypt"
	result := runner.Deploy(context.Background(), job)
	if result.Status != "succeeded" {
		t.Fatalf("%+v", result)
	}
	if engine.ran.Network != "docker-paas" || engine.ran.Labels["traefik.http.routers.app-app-example-com.tls.certresolver"] != "letsencrypt" {
		t.Fatalf("ran %+v", engine.ran)
	}
}

func samplePublish(t *testing.T) jobspec.Publish {
	t.Helper()
	appID := id.New()
	name, err := id.ContainerName(appID)
	if err != nil {
		t.Fatal(err)
	}
	image, err := id.ImageRef(appID, id.New())
	if err != nil {
		t.Fatal(err)
	}
	return jobspec.Publish{
		ApplicationID: appID,
		ImageRef:      image,
		Hostnames:     []string{"www.example.com"},
		HostPort:      18080,
		ContainerPort: 8080,
		ContainerName: name,
		Network:       "docker-paas",
		CertResolver:  "letsencrypt",
	}
}

func sampleRollback(t *testing.T) jobspec.Rollback {
	t.Helper()
	appID := id.New()
	name, err := id.ContainerName(appID)
	if err != nil {
		t.Fatal(err)
	}
	image, err := id.ImageRef(appID, id.New())
	if err != nil {
		t.Fatal(err)
	}
	return jobspec.Rollback{
		ApplicationID: appID,
		DeploymentID:  id.New(),
		ImageRef:      image,
		HostPort:      18080,
		ContainerPort: 8080,
		ContainerName: name,
	}
}

func sampleDeploy(t *testing.T) jobspec.Deploy {
	t.Helper()
	appID := id.New()
	depID := id.New()
	name, err := id.ContainerName(appID)
	if err != nil {
		t.Fatal(err)
	}
	return jobspec.Deploy{
		ApplicationID:  appID,
		DeploymentID:   depID,
		RepoURL:        "https://github.com/acme/app",
		Branch:         "main",
		DockerfilePath: "Dockerfile",
		HostPort:       18080,
		ContainerPort:  8080,
		ContainerName:  name,
	}
}

func TestDeployComposeAppliesFileEnvThenOverrides(t *testing.T) {
	engine := &fakeEngine{}
	mem := 64
	runner := &Runner{
		Engine:  engine,
		WorkDir: t.TempDir(),
		Clone:   writeComposeApp,
		Runtime: RuntimeConfig{
			CPULimit:       "0.5",
			MemoryLimitMiB: &mem,
			Env:            []validate.EnvVar{{Name: "APP_ENV", Value: "prod"}, {Name: "FROM_FILE", Value: "override"}},
			Volumes:        []validate.VolumeMount{{Name: "data", Path: "/data", Service: "web"}},
		},
	}
	job := sampleDeploy(t)
	job.Runtime = "compose"
	job.ComposePath = "compose.yaml"
	job.PublishedService = "web"
	job.Network = "docker-paas"
	result := runner.Deploy(context.Background(), job)
	if result.Status != "succeeded" {
		t.Fatalf("%+v", result)
	}
	if len(engine.runs) != 2 {
		t.Fatalf("runs %d", len(engine.runs))
	}
	if engine.runs[0].Name == job.ContainerName {
		t.Fatalf("published service started first: %+v", engine.runs)
	}
	published := engine.runs[1]
	if published.Name != job.ContainerName || published.NanoCPUs != 500000000 || published.Memory != 64*1024*1024 {
		t.Fatalf("published %+v", published)
	}
	if !containsEnv(published.Env, "FROM_FILE=override") || !containsEnv(published.Env, "APP_ENV=prod") {
		t.Fatalf("env %v", published.Env)
	}
	if engine.runs[0].NanoCPUs != 0 || engine.runs[0].Memory != 0 {
		t.Fatalf("sidecar limits %+v", engine.runs[0])
	}
	internal, err := id.ComposeNetworkName(job.ApplicationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(engine.runs[0].Networks) != 1 || engine.runs[0].Networks[0] != internal {
		t.Fatalf("sidecar networks %v", engine.runs[0].Networks)
	}
	if len(published.Networks) != 2 || published.Networks[0] != internal || published.Networks[1] != "docker-paas" {
		t.Fatalf("published networks %v", published.Networks)
	}
	if result.ComposeRuntime["web"].Env[0] != "FROM_FILE=file" {
		t.Fatalf("runtime %+v", result.ComposeRuntime)
	}
	dbTag, err := id.ComposeImageRef(job.ApplicationID, "db", job.DeploymentID)
	if err != nil {
		t.Fatal(err)
	}
	webTag, err := id.ComposeImageRef(job.ApplicationID, "web", job.DeploymentID)
	if err != nil {
		t.Fatal(err)
	}
	if result.ImageRefs["db"] != dbTag || result.ImageRefs["web"] != webTag || result.ImageRef != webTag {
		t.Fatalf("refs %+v image %s", result.ImageRefs, result.ImageRef)
	}
}

func TestConfigureComposeAcceptsPulledImage(t *testing.T) {
	engine := &fakeEngine{imageFound: true, id: "configured"}
	appID := id.New()
	name, err := id.ContainerName(appID)
	if err != nil {
		t.Fatal(err)
	}
	result := (&Runner{Engine: engine}).Configure(context.Background(), jobspec.Configure{
		ApplicationID:    appID,
		ImageRef:         "nginx",
		HostPort:         18083,
		ContainerPort:    80,
		ContainerName:    name,
		Network:          "docker-paas",
		Runtime:          "compose",
		PublishedService: "service1",
		ImageRefs:        map[string]string{"service1": "nginx", "service2": "mysql"},
	})
	if result.Status != "succeeded" || result.ContainerID != "configured" || result.ImageRef != "nginx" {
		t.Fatalf("%+v", result)
	}
}

func TestDeleteSkipsPulledComposeImages(t *testing.T) {
	appID := id.New()
	image, err := id.ComposeImageRef(appID, "web", id.New())
	if err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{}
	result := (&Runner{Engine: engine}).Delete(context.Background(), jobspec.Delete{
		ApplicationID: appID,
		ImageRefs:     []string{"nginx", image, "mysql"},
	})
	if result.Status != "succeeded" || stringsJoin(engine.calls) != "rmi:"+image {
		t.Fatalf("%+v calls %v", result, engine.calls)
	}
}

func containsEnv(values []string, want string) bool {
	for _, item := range values {
		if item == want {
			return true
		}
	}
	return false
}

func writeComposeApp(_ context.Context, _, _, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	body := "services:\n  web:\n    build: .\n    depends_on:\n      - db\n    environment:\n      FROM_FILE: file\n  db:\n    image: postgres:16\n"
	if err := os.WriteFile(filepath.Join(dest, "compose.yaml"), []byte(body), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "Dockerfile"), []byte("FROM scratch\n"), 0o644)
}

func writeDockerfile(_ context.Context, _, _, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "Dockerfile"), []byte("FROM scratch\n"), 0o644)
}

func writeSymlinkDockerfile(_ context.Context, _, _, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dest, "real"), []byte("FROM scratch\n"), 0o644); err != nil {
		return err
	}
	return os.Symlink("real", filepath.Join(dest, "Dockerfile"))
}

func writeNestedDockerfile(_ context.Context, _, _, dest string) error {
	dir := filepath.Join(dest, "examples", "hello")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "server.py"), []byte("print('hi')\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\nCOPY server.py .\n"), 0o644)
}

func stringsJoin(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}
	return out
}
