package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
)

func TestLocalEnvironmentReconnect(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	deleteEnvironment(t, s)
	t.Cleanup(func() { deleteEnvironment(t, s) })

	env := reportAgent(t, s, installToken, EngineReport{
		EngineVersion: "  " + strings.Repeat("あ", 81),
		SwarmState:    " Inactive ",
		SwarmID:       "  " + strings.Repeat("s", 140),
		Containers:    &[]ContainerObservation{{ApplicationID: "ignored"}},
	})
	if env.Name != "local" || env.RuntimeMode != "standalone" || env.Status != "connected" || env.DetectedMode != "standalone" || !env.Fresh {
		t.Fatalf("%+v", env)
	}
	if env.EngineVersion != strings.Repeat("あ", 80) || env.SwarmState != "inactive" || env.SwarmID != strings.Repeat("s", 128) {
		t.Fatalf("%+v", env)
	}
	agentID, agentEnv, agentName := mustOneAgent(t, s)
	if agentEnv != env.ID || agentName != "local" {
		t.Fatalf("agent %s env %s name %s", agentID, agentEnv, agentName)
	}
	if environments := countRows(t, s, `SELECT count(*) FROM docker_environments`); environments != 1 {
		t.Fatalf("environments %d", environments)
	}

	again := reportAgent(t, s, installToken, EngineReport{EngineVersion: "28.0.0", SwarmState: "active", SwarmID: "other-swarm"})
	if again.ID != env.ID || again.Name != "local" || again.RuntimeMode != "standalone" {
		t.Fatalf("identity %+v", again)
	}
	if again.Status != "mode_mismatch" || again.DetectedMode != "swarm" || again.SwarmID != "other-swarm" || again.SwarmState != "active" {
		t.Fatalf("reconnect %+v", again)
	}
	keptID, _, _ := mustOneAgent(t, s)
	if keptID != agentID {
		t.Fatalf("agent id %s want %s", keptID, agentID)
	}

	if _, err := s.pool.Exec(ctx, `DELETE FROM agents`); err != nil {
		t.Fatal(err)
	}
	third := reportAgent(t, s, installToken, EngineReport{SwarmState: "inactive", SwarmID: "back"})
	if third.ID != env.ID || third.RuntimeMode != "standalone" || third.Status != "connected" || third.SwarmID != "back" {
		t.Fatalf("%+v", third)
	}
	rebuiltID, rebuiltEnv, rebuiltName := mustOneAgent(t, s)
	if rebuiltID == agentID || rebuiltEnv != env.ID || rebuiltName != "local" {
		t.Fatalf("rebuilt %s env %s name %s", rebuiltID, rebuiltEnv, rebuiltName)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE docker_environments SET runtime_mode='swarm' WHERE id=$1`, env.ID); err != nil {
		t.Fatal(err)
	}
	fourth := reportAgent(t, s, installToken, EngineReport{SwarmState: "inactive", SwarmID: "still"})
	if fourth.ID != env.ID || fourth.Name != "local" || fourth.RuntimeMode != "swarm" || fourth.Status != "mode_mismatch" {
		t.Fatalf("registered mode %+v", fourth)
	}
	if environments := countRows(t, s, `SELECT count(*) FROM docker_environments`); environments != 1 {
		t.Fatalf("environments %d", environments)
	}
}

func TestSchemaHasNoExtensionColumns(t *testing.T) {
	s := openTestStore(t)
	assertColumns(t, s, "docker_environments",
		"id", "name", "runtime_mode", "status", "engine_version", "swarm_id", "swarm_state", "detected_mode", "last_seen_at", "created_at")
	assertColumns(t, s, "agents", "id", "environment_id", "name", "last_seen_at", "created_at", "token_hash")
	assertColumns(t, s, "applications",
		"id", "name", "repo_url", "branch", "dockerfile_path", "host_port", "container_port",
		"desired_state", "observed_status", "health_status", "container_id", "image_ref", "log_tail", "observed_at", "created_at", "updated_at", "environment_id",
		"runtime", "compose_path", "published_service", "cpu_limit", "memory_limit_mib")
	assertColumns(t, s, "deployments",
		"id", "application_id", "repo_url", "branch", "dockerfile_path", "host_port", "container_port",
		"action", "status", "image_ref", "container_id", "error", "created_at", "finished_at", "image_refs", "compose_runtime")
	assertColumns(t, s, "deployment_targets", "id", "application_id", "environment_id", "created_at")
	assertColumns(t, s, "jobs",
		"id", "application_id", "deployment_id", "type", "status", "payload", "result", "error", "created_at", "started_at", "finished_at", "environment_id")
	assertColumns(t, s, "application_hostnames", "hostname", "application_id", "created_at")
	assertColumns(t, s, "admin_hostnames", "hostname", "created_at")
	assertColumns(t, s, "application_volumes", "id", "application_id", "environment_id", "name", "mount_path", "service", "docker_name", "created_at")
	assertColumns(t, s, "application_env", "application_id", "name", "value")
	assertColumns(t, s, "application_secrets", "application_id", "name", "ciphertext")
	assertColumns(t, s, "application_config_pending", "application_id", "job_id", "payload")
	assertColumns(t, s, "audit_logs", "id", "created_at", "action", "target_type", "target_id", "target_name", "result")
	var absent bool
	if err := s.pool.QueryRow(context.Background(), `SELECT to_regclass('public.platform_environments') IS NULL`).Scan(&absent); err != nil {
		t.Fatal(err)
	}
	if !absent {
		t.Fatal("platform_environments exists")
	}
	var versions string
	if err := s.pool.QueryRow(context.Background(), `SELECT coalesce(string_agg(version, ',' ORDER BY version), '') FROM schema_migrations`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if versions != "001_init.sql,002_environment_scope.sql,003_deployment_target.sql,004_application_name.sql,005_delete_job.sql,006_hostnames.sql,007_runtime_ops.sql,008_compose_runtime.sql,009_backup_restore.sql" {
		t.Fatalf("applied %q", versions)
	}
}

func TestClaimedJobPayload(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)

	deployed := mustClaim(t, s)
	if deployed.Type != "deploy" || deployed.Status != "running" || deployed.ApplicationID != app.ID || deployed.DeploymentID == "" {
		t.Fatalf("%+v", deployed)
	}
	var payload jobspec.Deploy
	if err := json.Unmarshal(deployed.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	name, err := id.ContainerName(app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.ApplicationID != app.ID || payload.DeploymentID != deployed.DeploymentID || payload.RepoURL != app.RepoURL || payload.Branch != app.Branch || payload.DockerfilePath != app.DockerfilePath || payload.HostPort != app.HostPort || payload.ContainerPort != app.ContainerPort || payload.ContainerName != name {
		t.Fatalf("%+v", payload)
	}

	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img"}); err != nil {
		t.Fatal(err)
	}
	stopped, err := s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed := mustClaim(t, s)
	if claimed.ID != stopped.ID || claimed.Type != "stop" || claimed.DeploymentID != "" {
		t.Fatalf("%+v", claimed)
	}
	var fields map[string]any
	if err := json.Unmarshal(claimed.Payload, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields["application_id"] != app.ID || fields["container_name"] != name {
		t.Fatalf("%+v", fields)
	}
}

func mustOneAgent(t *testing.T, s *Store) (agentID, envID, name string) {
	t.Helper()
	if n := countRows(t, s, `SELECT count(*) FROM agents`); n != 1 {
		t.Fatalf("agents %d", n)
	}
	if err := s.pool.QueryRow(context.Background(), `SELECT id, environment_id, name FROM agents`).Scan(&agentID, &envID, &name); err != nil {
		t.Fatal(err)
	}
	return agentID, envID, name
}

func assertColumns(t *testing.T, s *Store, table string, want ...string) {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `
		SELECT column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1
	`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%s columns %v", table, got)
	}
	for _, name := range want {
		if !got[name] {
			t.Fatalf("%s missing %s in %v", table, name, got)
		}
	}
}
