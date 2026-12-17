package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestEnvironmentsStayIndependent(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	deleteEnvironment(t, s)
	t.Cleanup(func() { deleteEnvironment(t, s) })

	local := reportAgent(t, s, installToken, EngineReport{EngineVersion: "27.0.0", SwarmState: "inactive", SwarmID: "local-swarm"})
	edge, token, err := s.CreateEnvironment(ctx, " edge ")
	if err != nil {
		t.Fatal(err)
	}
	if edge.Name != "edge" || edge.RuntimeMode != "standalone" || edge.Status != "unknown" || edge.Fresh || edge.Capabilities.Deploy || token == "" {
		t.Fatalf("created %+v token empty %v", edge, token == "")
	}
	var stored string
	if err := s.pool.QueryRow(ctx, `SELECT token_hash FROM agents WHERE environment_id=$1`, edge.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || stored == token {
		t.Fatal("token was stored in plaintext")
	}
	if _, err := s.AuthenticateAgent(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateEnvironment(ctx, "edge"); !errors.Is(err, ErrNameInUse) {
		t.Fatalf("duplicate %v", err)
	}
	if _, _, err := s.CreateEnvironment(ctx, "local"); err == nil {
		t.Fatal("created local")
	}

	app := mustCreate(t, s)
	var appEnv string
	if err := s.pool.QueryRow(ctx, `SELECT environment_id FROM applications WHERE id=$1`, app.ID).Scan(&appEnv); err != nil {
		t.Fatal(err)
	}
	if appEnv != local.ID {
		t.Fatalf("app env %s want %s", appEnv, local.ID)
	}
	waiting := mustCreate(t, s)
	claimed := mustClaim(t, s)
	if claimed.ApplicationID != app.ID && claimed.ApplicationID != waiting.ID {
		t.Fatalf("claimed %+v", claimed)
	}
	if _, err := s.ClaimJob(ctx, edge.ID); !errors.Is(err, ErrNoJob) {
		t.Fatalf("edge claim %v", err)
	}
	if _, err := s.ClaimJob(ctx, local.ID); err != nil {
		t.Fatalf("local still claims %v", err)
	}

	edgeReport := reportAgent(t, s, token, EngineReport{EngineVersion: "28.1.0", SwarmState: "active", SwarmID: "edge-swarm"})
	if edgeReport.ID != edge.ID || edgeReport.Status != "mode_mismatch" || edgeReport.DetectedMode != "swarm" || edgeReport.SwarmID != "edge-swarm" {
		t.Fatalf("edge report %+v", edgeReport)
	}
	localAfter, err := s.GetEnvironment(ctx, local.ID)
	if err != nil {
		t.Fatal(err)
	}
	if localAfter.Status != "connected" || localAfter.DetectedMode != "standalone" || localAfter.SwarmID != "local-swarm" || localAfter.EngineVersion != "27.0.0" {
		t.Fatalf("local changed %+v", localAfter)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(randomPort()))); err != nil {
		t.Fatalf("local deploy blocked by edge: %v", err)
	}

	if err := finishJob(t, s, claimed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img"}); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishJob(ctx, edge.ID, claimed.ID, JobResult{Status: "failed", Error: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross finish %v", err)
	}
	if err := s.Heartbeat(ctx, edge.ID, EngineReport{SwarmState: "active", Containers: &[]ContainerObservation{}}); err != nil {
		t.Fatal(err)
	}
	if got := mustApplication(t, s, app.ID); got.ObservedStatus == "missing" && got.ContainerID == "" && app.ID == claimed.ApplicationID {
		t.Fatalf("edge heartbeat cleared local app: %+v", got)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE jobs SET status='running', started_at=$2, finished_at=NULL WHERE id=$1`, claimed.ID, time.Now().Add(-31*time.Minute)); err != nil {
		t.Fatal(err)
	}
	other, _, err := s.CreateEnvironment(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	otherJob := newID()
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO jobs (id, application_id, type, status, payload, environment_id, started_at)
		VALUES ($1, $2, 'stop', 'running', '{}', $3, now())
	`, otherJob, app.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Heartbeat(ctx, local.ID, EngineReport{SwarmState: "inactive"}); err != nil {
		t.Fatal(err)
	}
	status, errText := jobOutcome(t, s, claimed.ID)
	if status != "failed" || errText != "処理が時間内に完了しませんでした" {
		t.Fatalf("timed out job %s %s", status, errText)
	}
	otherStatus, _ := jobOutcome(t, s, otherJob)
	if otherStatus != "running" {
		t.Fatalf("other job %s", otherStatus)
	}

	if err := s.DeleteEnvironment(ctx, local.ID); !errors.Is(err, ErrEnvironmentProtected) {
		t.Fatalf("delete local %v", err)
	}
	if err := s.DeleteEnvironment(ctx, other.ID); !errors.Is(err, ErrEnvironmentInUse) {
		t.Fatalf("delete other %v", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM jobs WHERE id=$1`, otherJob); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEnvironment(ctx, edge.ID); err != nil {
		t.Fatalf("delete edge %v", err)
	}
	if _, err := s.AuthenticateAgent(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token still valid %v", err)
	}
}
