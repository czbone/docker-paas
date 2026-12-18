package store

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"docker-paas/internal/id"
)

func TestFinishJobObservedState(t *testing.T) {
	s := openTestStore(t)

	kept := insertRunningDeploy(t, s)
	if err := finishJob(t, s, kept.jobID, JobResult{
		Status: "failed",
		Error:  "build failed",
		Logs:   "build log",
	}); err != nil {
		t.Fatal(err)
	}
	got := mustApplication(t, s, kept.appID)
	if got.ObservedStatus != "running" || got.ContainerID != "old-container" || got.ImageRef != "old-image" {
		t.Fatalf("build failure changed state: %+v", got)
	}
	if got.LogTail != "build log" {
		t.Fatalf("log %q", got.LogTail)
	}

	missing := insertRunningDeploy(t, s)
	if err := finishJob(t, s, missing.jobID, JobResult{
		Status:         "failed",
		Error:          "start failed",
		Logs:           "start log",
		ObservedStatus: "missing",
	}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, missing.appID)
	if got.ObservedStatus != "missing" || got.ContainerID != "" || got.ImageRef != "old-image" {
		t.Fatalf("start failure state: %+v", got)
	}
	if got.DesiredState != "running" {
		t.Fatalf("desired %s", got.DesiredState)
	}
}

type runningDeploy struct {
	appID string
	jobID string
}

func insertRunningDeploy(t *testing.T, s *Store) runningDeploy {
	t.Helper()
	ctx := context.Background()
	appID := id.New()
	depID := id.New()
	jobID := id.New()
	var envID string
	if err := s.pool.QueryRow(ctx, `SELECT id FROM docker_environments WHERE name='local'`).Scan(&envID); err != nil {
		envID = reportAgent(t, s, installToken, EngineReport{SwarmState: "inactive"}).ID
	}
	var last error
	for i := 0; i < 8; i++ {
		port := randomPort()
		_, last = s.pool.Exec(ctx, `
			INSERT INTO applications (
				id, name, repo_url, branch, dockerfile_path, host_port, container_port,
				desired_state, observed_status, container_id, image_ref, environment_id
			) VALUES ($1, $4, 'https://github.com/acme/app', 'main', 'Dockerfile', $2, 8080,
				'running', 'running', 'old-container', 'old-image', $3)
		`, appID, port, envID, fmt.Sprintf("fixture-%d", port))
		if last == nil {
			break
		}
	}
	if last != nil {
		t.Fatal(last)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `DELETE FROM applications WHERE id=$1`, appID)
	})
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO deployments (
			id, application_id, repo_url, branch, dockerfile_path, host_port, container_port, status
		) VALUES ($1, $2, 'https://github.com/acme/app', 'main', 'Dockerfile', 1, 8080, 'running')
	`, depID, appID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO jobs (id, application_id, deployment_id, type, status, payload, started_at, environment_id)
		VALUES ($1, $2, $3, 'deploy', 'running', '{}', now(), $4)
	`, jobID, appID, depID, envID); err != nil {
		t.Fatal(err)
	}
	return runningDeploy{appID: appID, jobID: jobID}
}

func mustApplication(t *testing.T, s *Store, appID string) Application {
	t.Helper()
	app, err := s.getApp(context.Background(), appID)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	raw := os.Getenv("DOCKER_PAAS_TEST_DATABASE")
	if raw == "" {
		t.Skip("DOCKER_PAAS_TEST_DATABASE が未設定です")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	s, err := Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s.SetConfigKey("test-config-key")
	return s
}

func randomPort() int {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return 20000 + (int(b[0])<<8+int(b[1]))%20000
}
