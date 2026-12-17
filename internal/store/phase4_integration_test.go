package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
)

func TestPlacementRollbackAndHealth(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	deleteEnvironment(t, s)
	t.Cleanup(func() { deleteEnvironment(t, s) })

	local := reportAgent(t, s, installToken, EngineReport{SwarmState: "inactive"})
	edge, token, err := s.CreateEnvironment(ctx, "edge-app")
	if err != nil {
		t.Fatal(err)
	}
	offline := sampleInput(randomPort())
	offline.EnvironmentID = edge.ID
	if _, _, _, err := s.CreateApplication(ctx, offline); !errors.Is(err, ErrAgentOffline) {
		t.Fatalf("offline edge: %v", err)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(randomPort()))); err != nil {
		t.Fatalf("local while edge offline: %v", err)
	}
	isolateApplications(t, s)

	reportAgent(t, s, token, EngineReport{SwarmState: "active"})
	mismatched := sampleInput(randomPort())
	mismatched.EnvironmentID = edge.ID
	if _, _, _, err := s.CreateApplication(ctx, mismatched); !errors.Is(err, ErrModeMismatch) {
		t.Fatalf("edge swarm: %v", err)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(randomPort()))); err != nil {
		t.Fatalf("local while edge mismatches: %v", err)
	}
	isolateApplications(t, s)

	reportAgent(t, s, token, EngineReport{SwarmState: "inactive"})
	port := randomPort()
	localIn := onLocal(t, s, sampleInput(port))
	localIn.Name = "on-local"
	localApp, localDep, _, err := s.CreateApplication(ctx, localIn)
	if err != nil {
		t.Fatal(err)
	}
	edgeIn := sampleInput(port)
	edgeIn.Name = "on-edge"
	edgeIn.EnvironmentID = edge.ID
	edgeApp, edgeDep, _, err := s.CreateApplication(ctx, edgeIn)
	if err != nil {
		t.Fatal(err)
	}
	if localApp.EnvironmentID != local.ID || edgeApp.EnvironmentID != edge.ID {
		t.Fatalf("local %s edge %s", localApp.EnvironmentID, edgeApp.EnvironmentID)
	}
	var targetEnv string
	if err := s.pool.QueryRow(ctx, `SELECT environment_id FROM deployment_targets WHERE application_id=$1`, edgeApp.ID).Scan(&targetEnv); err != nil {
		t.Fatal(err)
	}
	if targetEnv != edge.ID {
		t.Fatalf("target %s", targetEnv)
	}
	again := sampleInput(port)
	again.Name = "again-edge"
	again.EnvironmentID = edge.ID
	if _, _, _, err := s.CreateApplication(ctx, again); !errors.Is(err, ErrPortInUse) {
		t.Fatalf("same environment port: %v", err)
	}

	localJob, err := s.ClaimJob(ctx, local.ID)
	if err != nil || localJob.ApplicationID != localApp.ID || localJob.Type != "deploy" {
		t.Fatalf("local claim %+v %v", localJob, err)
	}
	edgeJob, err := s.ClaimJob(ctx, edge.ID)
	if err != nil || edgeJob.ApplicationID != edgeApp.ID {
		t.Fatalf("edge claim %+v %v", edgeJob, err)
	}
	if _, err := s.ClaimJob(ctx, local.ID); !errors.Is(err, ErrNoJob) {
		t.Fatalf("local claimed edge work: %v", err)
	}

	imageA, err := id.ImageRef(edgeApp.ID, id.New())
	if err != nil {
		t.Fatal(err)
	}
	imageB, err := id.ImageRef(edgeApp.ID, edgeDep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO deployments (
			id, application_id, repo_url, branch, dockerfile_path, host_port, container_port,
			action, status, image_ref, created_at, finished_at
		) VALUES ($1, $2, $3, '', 'Dockerfile', $4, 8080, 'deploy', 'succeeded', $5, now() - interval '1 hour', now() - interval '1 hour')
	`, id.New(), edgeApp.ID, edgeApp.RepoURL, edgeApp.HostPort, imageA); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishJob(ctx, edge.ID, edgeJob.ID, JobResult{Status: "succeeded", ContainerID: "edge-cid", ImageRef: imageB, Logs: "up"}); err != nil {
		t.Fatal(err)
	}
	if err := finishJob(t, s, localJob.ID, JobResult{Status: "succeeded", ContainerID: "local-cid", ImageRef: "docker-paas/app-" + localApp.ID + ":" + localDep.ID, Logs: "up"}); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := s.Rollback(ctx, localApp.ID); !errors.Is(err, ErrNothingToRollback) {
		t.Fatalf("single image: %v", err)
	}
	rolled, rolledDep, rolledJob, err := s.Rollback(ctx, edgeApp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rolled.DesiredState != "running" || rolledDep.Action != "rollback" || rolledJob.Type != "rollback" || rolledJob.ApplicationID != edgeApp.ID {
		t.Fatalf("rollback %+v %+v %+v", rolled, rolledDep, rolledJob)
	}
	var payload jobspec.Rollback
	if err := json.Unmarshal(rolledJob.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.ImageRef != imageA || payload.DeploymentID != rolledDep.ID {
		t.Fatalf("payload %+v", payload)
	}
	detail, err := s.GetApplication(ctx, edgeApp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.RollbackImageRef != imageA {
		t.Fatalf("rollback image while job active %q", detail.RollbackImageRef)
	}
	if _, _, _, err := s.Rollback(ctx, edgeApp.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("active rollback: %v", err)
	}
	claimedRollback, err := s.ClaimJob(ctx, edge.ID)
	if err != nil || claimedRollback.ID != rolledJob.ID {
		t.Fatalf("claim rollback %+v %v", claimedRollback, err)
	}
	if _, err := s.ClaimJob(ctx, local.ID); !errors.Is(err, ErrNoJob) {
		t.Fatalf("local claimed rollback: %v", err)
	}
	if err := s.FinishJob(ctx, edge.ID, claimedRollback.ID, JobResult{Status: "succeeded", ContainerID: "rolled", ImageRef: imageA, Logs: "back"}); err != nil {
		t.Fatal(err)
	}
	edgeAfter := mustApplication(t, s, edgeApp.ID)
	if edgeAfter.ImageRef != imageA || edgeAfter.ObservedStatus != "running" || edgeAfter.HealthStatus != "none" {
		t.Fatalf("after rollback %+v", edgeAfter)
	}
	detail, err = s.GetApplication(ctx, edgeApp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.RollbackImageRef != imageB {
		t.Fatalf("next rollback image %q", detail.RollbackImageRef)
	}

	healthy := []ContainerObservation{{
		ID: "local-cid", Status: "running", Health: "healthy", ApplicationID: localApp.ID,
	}}
	if err := s.Heartbeat(ctx, local.ID, EngineReport{SwarmState: "inactive", Containers: &healthy}); err != nil {
		t.Fatal(err)
	}
	if got := mustApplication(t, s, localApp.ID); got.HealthStatus != "healthy" || got.ObservedStatus != "running" {
		t.Fatalf("healthy %+v", got)
	}
	other := []ContainerObservation{{
		ID: "local-cid", Status: "running", Health: "unhealthy", ApplicationID: localApp.ID,
	}}
	if err := s.Heartbeat(ctx, edge.ID, EngineReport{SwarmState: "inactive", Containers: &other}); err != nil {
		t.Fatal(err)
	}
	if got := mustApplication(t, s, localApp.ID); got.HealthStatus != "healthy" || got.ObservedStatus != "running" {
		t.Fatalf("edge heartbeat changed local %+v", got)
	}
	unset := []ContainerObservation{{
		ID: "local-cid", Status: "running", Health: "", ApplicationID: localApp.ID,
	}}
	if err := s.Heartbeat(ctx, local.ID, EngineReport{SwarmState: "inactive", Containers: &unset}); err != nil {
		t.Fatal(err)
	}
	if got := mustApplication(t, s, localApp.ID); got.HealthStatus != "none" || got.ObservedStatus != "running" {
		t.Fatalf("unset health %+v", got)
	}
	exited := []ContainerObservation{{
		ID: "local-cid", Status: "exited", Health: "healthy", ApplicationID: localApp.ID,
	}}
	if err := s.Heartbeat(ctx, local.ID, EngineReport{SwarmState: "inactive", Containers: &exited}); err != nil {
		t.Fatal(err)
	}
	if got := mustApplication(t, s, localApp.ID); got.ObservedStatus != "exited" || got.HealthStatus != "none" {
		t.Fatalf("exited health %+v", got)
	}
}
