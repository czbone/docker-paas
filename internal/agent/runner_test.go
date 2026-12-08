package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
)

type fakeEngine struct {
	calls    []string
	buildErr error
	id       string
}

func (f *fakeEngine) BuildImage(context.Context, string, string, string) (string, error) {
	f.calls = append(f.calls, "build")
	if f.buildErr != nil {
		return "step 1\nboom", f.buildErr
	}
	return "built", nil
}

func (f *fakeEngine) RemoveContainer(context.Context, string) error {
	f.calls = append(f.calls, "remove")
	return nil
}

func (f *fakeEngine) RunContainer(context.Context, ContainerSpec) (string, error) {
	f.calls = append(f.calls, "run")
	if f.id == "" {
		f.id = "container"
	}
	return f.id, nil
}

func (f *fakeEngine) ContainerLogs(context.Context, string) (string, error) {
	f.calls = append(f.calls, "logs")
	return "hello\n", nil
}

func TestDeployKeepsContainerWhenBuildFails(t *testing.T) {
	engine := &fakeEngine{buildErr: errors.New("build failed")}
	runner := &Runner{Engine: engine, WorkDir: t.TempDir(), Clone: writeDockerfile}
	result := runner.Deploy(context.Background(), sampleDeploy(t))
	if result.Status != "failed" {
		t.Fatalf("status %s", result.Status)
	}
	if len(engine.calls) != 1 || engine.calls[0] != "build" {
		t.Fatalf("calls %v", engine.calls)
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

func writeDockerfile(_ context.Context, _, _, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "Dockerfile"), []byte("FROM scratch\n"), 0o644)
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
