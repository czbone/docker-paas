package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

func TestConfigVolumesAndRuntimeConfig(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)

	in := onLocal(t, s, sampleInput(randomPort()))
	in.Name = "runtime-app"
	in.CPULimit = "0.25"
	mem := 64
	in.MemoryLimitMiB = &mem
	in.Volumes = []validate.VolumeMount{{Name: "data", Path: "/data"}}
	in.Env = []validate.EnvVar{{Name: "APP_ENV", Value: "prod"}}
	in.Secrets = []validate.SecretInput{{Name: "TOKEN", Value: "hidden"}}
	app, _, _, err := s.CreateApplication(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if app.Runtime != "dockerfile" || app.CPULimit != "0.25" || len(app.SecretNames) != 1 || app.SecretNames[0] != "TOKEN" {
		t.Fatalf("%+v", app)
	}
	if len(app.Env) != 1 || app.Env[0].Value != "prod" {
		t.Fatalf("env %+v", app.Env)
	}

	deployed := mustClaim(t, s)
	cfg, err := s.RuntimeConfig(ctx, localEnvironmentID(t, s), deployed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CPULimit != "0.25" || len(cfg.Secrets) != 1 || cfg.Secrets[0].Value != "hidden" {
		t.Fatalf("%+v", cfg)
	}
	raw, _ := json.Marshal(deployed.Payload)
	if string(raw) == "" || containsSecret(string(deployed.Payload), "hidden") {
		t.Fatalf("payload leaked secret: %s", deployed.Payload)
	}
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "docker-paas/app-" + app.ID + ":x", Logs: "ok"}); err != nil {
		t.Fatal(err)
	}

	change, err := s.UpdateConfig(ctx, app.ID, validate.ConfigInput{
		CPULimit: "1",
		Env:      []validate.EnvVar{{Name: "APP_ENV", Value: "stage"}},
		Secrets:  []validate.SecretInput{{Name: "TOKEN", Value: ""}},
		Volumes:  []validate.VolumeMount{{Name: "data", Path: "/data"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if change.Job == nil || change.Job.Type != "configure" {
		t.Fatalf("%+v", change)
	}
	still := mustApplication(t, s, app.ID)
	if still.CPULimit != "0.25" {
		t.Fatalf("config applied early %+v", still)
	}
	job := mustClaim(t, s)
	pending, err := s.RuntimeConfig(ctx, localEnvironmentID(t, s), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pending.CPULimit != "1" || pending.Secrets[0].Value != "hidden" {
		t.Fatalf("%+v", pending)
	}
	if err := finishJob(t, s, job.ID, JobResult{Status: "succeeded", ContainerID: "cid2", ImageRef: still.ImageRef}); err != nil {
		t.Fatal(err)
	}
	updated := mustApplication(t, s, app.ID)
	if updated.CPULimit != "1" || updated.Env[0].Value != "stage" {
		t.Fatalf("%+v", updated)
	}

	if _, err := s.StopApplication(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	stop := mustClaim(t, s)
	if err := finishJob(t, s, stop.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteApplication(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	del := mustClaim(t, s)
	if err := finishJob(t, s, del.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	vols, err := s.ListVolumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(vols) != 1 || vols[0].ApplicationID != nil {
		t.Fatalf("leftover %+v", vols)
	}
	if _, _, err := s.DeleteVolume(ctx, vols[0].ID); err != nil {
		t.Fatal(err)
	}
	vjob := mustClaim(t, s)
	var payload jobspec.VolumeDelete
	if err := json.Unmarshal(vjob.Payload, &payload); err != nil || payload.VolumeID != vols[0].ID {
		t.Fatalf("%+v %v", payload, err)
	}
	if err := finishJob(t, s, vjob.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	left, err := s.ListVolumes(ctx)
	if err != nil || len(left) != 0 {
		t.Fatalf("volumes left %+v %v", left, err)
	}
}

func TestRuntimeConfigRejectsQueuedJob(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	jobs, err := s.listJobs(ctx, app.ID)
	if err != nil || len(jobs) == 0 {
		t.Fatal(err)
	}
	if _, err := s.RuntimeConfig(ctx, localEnvironmentID(t, s), jobs[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("queued config: %v", err)
	}
}

func containsSecret(payload, secret string) bool {
	return secret != "" && (payload == secret || (len(payload) >= len(secret) && (func() bool {
		for i := 0; i+len(secret) <= len(payload); i++ {
			if payload[i:i+len(secret)] == secret {
				return true
			}
		}
		return false
	})()))
}
