package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestAdminAndSession(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	clearUsers(t, s)
	t.Cleanup(func() { clearUsers(t, s) })

	if err := s.EnsureAdmin(ctx, "not-an-email", "secret"); err == nil || !strings.Contains(err.Error(), "ADMIN_EMAIL") {
		t.Fatalf("invalid email: %v", err)
	}
	longEmail := strings.Repeat("a", 191) + "@localhost"
	if err := s.EnsureAdmin(ctx, longEmail, "secret"); err == nil {
		t.Fatal("long email accepted")
	}
	if users := countRows(t, s, `SELECT count(*) FROM users`); users != 0 {
		t.Fatalf("users %d", users)
	}

	if err := s.EnsureAdmin(ctx, " Admin@LocalHost ", "first-secret"); err != nil {
		t.Fatal(err)
	}
	var email, hash string
	if err := s.pool.QueryRow(ctx, `SELECT email, password_hash FROM users`).Scan(&email, &hash); err != nil {
		t.Fatal(err)
	}
	if email != "admin@localhost" || hash == "" {
		t.Fatalf("email %q", email)
	}

	if _, _, err := s.CreateSession(ctx, "missing@localhost", "x"); !errors.Is(err, ErrCredentials) {
		t.Fatalf("missing user: %v", err)
	}
	if _, _, err := s.CreateSession(ctx, "admin@localhost", "wrong"); !errors.Is(err, ErrCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	raw, user, err := s.CreateSession(ctx, "ADMIN@localhost", "first-secret")
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "admin@localhost" {
		t.Fatalf("session user %q", user.Email)
	}
	got, err := s.UserBySession(ctx, raw)
	if err != nil || got.ID != user.ID {
		t.Fatalf("user %+v err %v", got, err)
	}

	if err := s.EnsureAdmin(ctx, "admin@localhost", "second-secret"); err != nil {
		t.Fatal(err)
	}
	var hashAfter string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE email=$1`, "admin@localhost").Scan(&hashAfter); err != nil {
		t.Fatal(err)
	}
	if hashAfter != hash {
		t.Fatal("password hash changed")
	}
	if _, _, err := s.CreateSession(ctx, "admin@localhost", "second-secret"); !errors.Is(err, ErrCredentials) {
		t.Fatalf("reset password accepted: %v", err)
	}

	if _, err := s.pool.Exec(ctx, `UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE id=$1`, hashToken(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, raw); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: %v", err)
	}

	raw2, _, err := s.CreateSession(ctx, "admin@localhost", "first-secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, raw2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, raw2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session: %v", err)
	}
}

func TestHostPortReserved(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)

	_, _, _, err := s.CreateApplication(ctx, onLocal(t, s, AppInput{
		Name:          "other",
		RepoURL:       "https://github.com/acme/other",
		HostPort:      app.HostPort,
		ContainerPort: 80,
	}))
	if !errors.Is(err, ErrPortInUse) {
		t.Fatalf("create: %v", err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM applications`); got != 1 {
		t.Fatalf("applications %d", got)
	}
	if got := countRows(t, s, `SELECT count(*) FROM jobs`); got != 1 {
		t.Fatalf("jobs %d", got)
	}

	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img"}); err != nil {
		t.Fatal(err)
	}
	stopped, err := s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimedStop := mustClaim(t, s)
	if claimedStop.ID != stopped.ID {
		t.Fatalf("claimed %s want %s", claimedStop.ID, stopped.ID)
	}
	if err := finishJob(t, s, claimedStop.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	_, _, _, err = s.CreateApplication(ctx, onLocal(t, s, AppInput{
		Name:          "again",
		RepoURL:       "https://github.com/acme/again",
		HostPort:      app.HostPort,
		ContainerPort: 80,
	}))
	if !errors.Is(err, ErrPortInUse) {
		t.Fatalf("after stop: %v", err)
	}
}

func TestApplicationNameReserved(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)

	_, _, _, err := s.CreateApplication(ctx, onLocal(t, s, AppInput{
		Name:          " " + app.Name + " ",
		RepoURL:       "https://github.com/acme/other",
		HostPort:      randomPort(),
		ContainerPort: 80,
	}))
	if !errors.Is(err, ErrApplicationNameInUse) {
		t.Fatalf("duplicate name: %v", err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM applications`); got != 1 {
		t.Fatalf("applications %d", got)
	}
}

func TestDeleteRequiresStop(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)

	if _, err := s.DeleteApplication(ctx, app.ID); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("running: %v", err)
	}
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img"}); err != nil {
		t.Fatal(err)
	}
	stop, err := s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteApplication(ctx, app.ID); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("stop queued: %v", err)
	}
	claimedStop := mustClaim(t, s)
	if claimedStop.ID != stop.ID {
		t.Fatalf("claimed %s want %s", claimedStop.ID, stop.ID)
	}
	if err := finishJob(t, s, claimedStop.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE applications SET observed_status='running' WHERE id=$1`, app.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteApplication(ctx, app.ID); !errors.Is(err, ErrNotStopped) {
		t.Fatalf("observed running: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE applications SET observed_status='missing' WHERE id=$1`, app.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE docker_environments SET last_seen_at = now() - interval '31 seconds'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteApplication(ctx, app.ID); !errors.Is(err, ErrAgentOffline) {
		t.Fatalf("offline: %v", err)
	}
	connectStandalone(t, s)
	job, err := s.DeleteApplication(ctx, app.ID)
	if err != nil || job.Type != "delete" || !strings.Contains(string(job.Payload), "docker-paas/app-"+app.ID) {
		t.Fatalf("job %+v %v", job, err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM applications`); got != 1 {
		t.Fatalf("queued applications %d", got)
	}
	claimedDelete := mustClaim(t, s)
	if claimedDelete.ID != job.ID {
		t.Fatalf("claimed %s want %s", claimedDelete.ID, job.ID)
	}
	if err := finishJob(t, s, claimedDelete.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetApplication(ctx, app.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted: %v", err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM applications`); got != 0 {
		t.Fatalf("applications %d", got)
	}
	if got := countRows(t, s, `SELECT count(*) FROM jobs`); got != 0 {
		t.Fatalf("jobs %d", got)
	}
	if got := countRows(t, s, `SELECT count(*) FROM deployment_targets`); got != 0 {
		t.Fatalf("targets %d", got)
	}
	again, _, _, err := s.CreateApplication(ctx, onLocal(t, s, AppInput{
		Name: app.Name, RepoURL: "https://github.com/acme/app", HostPort: app.HostPort, ContainerPort: 8080,
	}))
	if err != nil || again.Name != app.Name || again.HostPort != app.HostPort {
		t.Fatalf("reuse %+v %v", again, err)
	}
}

func TestJobActiveRejectsDeployAndStop(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)

	if _, _, _, err := s.Redeploy(ctx, app.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("redeploy queued: %v", err)
	}
	if _, err := s.StopApplication(ctx, app.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("stop queued: %v", err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM jobs`); got != 1 {
		t.Fatalf("jobs %d", got)
	}

	claimed := mustClaim(t, s)
	var depStatus string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM deployments WHERE id=$1`, claimed.DeploymentID).Scan(&depStatus); err != nil {
		t.Fatal(err)
	}
	if depStatus != "running" {
		t.Fatalf("deployment %s", depStatus)
	}
	if _, _, _, err := s.Redeploy(ctx, app.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("redeploy running: %v", err)
	}
	if _, err := s.StopApplication(ctx, app.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("stop running: %v", err)
	}

	if err := finishJob(t, s, claimed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img"}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Redeploy(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
}

func TestClaimJobOnce(t *testing.T) {
	s := openTestStore(t)
	isolateApplications(t, s)
	connectStandalone(t, s)
	mustCreate(t, s)
	mustCreate(t, s)

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan Job, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			job, err := s.ClaimJob(context.Background(), localEnvironmentID(t, s))
			if err != nil {
				errs <- err
				return
			}
			results <- job
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for job := range results {
		if job.Status != "running" {
			t.Fatalf("%+v", job)
		}
		if seen[job.ID] {
			t.Fatalf("duplicate claim %s", job.ID)
		}
		seen[job.ID] = true
	}
	if len(seen) != 2 {
		t.Fatalf("claimed %d", len(seen))
	}
	if _, err := s.ClaimJob(context.Background(), localEnvironmentID(t, s)); !errors.Is(err, ErrNoJob) {
		t.Fatalf("third claim: %v", err)
	}
}

func TestFinishJobRejectsQueued(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	var jobID string
	if err := s.pool.QueryRow(ctx, `SELECT id FROM jobs WHERE application_id=$1`, app.ID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if err := finishJob(t, s, jobID, JobResult{Status: "failed", Error: "too soon"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("finish queued: %v", err)
	}
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1`, jobID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "queued" {
		t.Fatalf("status %s", status)
	}
	got := mustApplication(t, s, app.ID)
	if got.DesiredState != "running" || got.ObservedStatus != "unknown" || got.ContainerID != "" {
		t.Fatalf("%+v", got)
	}
}

func TestFinishJobIsIdempotent(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	job := mustClaim(t, s)
	if err := finishJob(t, s, job.ID, JobResult{Status: "failed", Error: "first", Logs: "log-a"}); err != nil {
		t.Fatal(err)
	}
	if err := finishJob(t, s, job.ID, JobResult{Status: "succeeded", Error: "second", Logs: "log-b", ContainerID: "new", ImageRef: "new-image"}); err != nil {
		t.Fatal(err)
	}
	var status, errText string
	if err := s.pool.QueryRow(ctx, `SELECT status, error FROM jobs WHERE id=$1`, job.ID).Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || errText != "first" {
		t.Fatalf("status %s error %q", status, errText)
	}
	got := mustApplication(t, s, app.ID)
	if got.LogTail != "log-a" || got.ContainerID != "" || got.ImageRef != "" || got.ObservedStatus != "unknown" {
		t.Fatalf("%+v", got)
	}
}

func TestFinishJobTruncates(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	job := mustClaim(t, s)
	errText := strings.Repeat("e", 4001)
	logs := strings.Repeat("あ", 16001)
	if err := finishJob(t, s, job.ID, JobResult{Status: "failed", Error: errText, Logs: logs}); err != nil {
		t.Fatal(err)
	}
	var storedErr string
	if err := s.pool.QueryRow(ctx, `SELECT error FROM jobs WHERE id=$1`, job.ID).Scan(&storedErr); err != nil {
		t.Fatal(err)
	}
	if storedErr != strings.Repeat("e", 4000) {
		t.Fatalf("error length %d", len(storedErr))
	}
	got := mustApplication(t, s, app.ID)
	if got.LogTail != strings.Repeat("あ", 16000) {
		t.Fatalf("log runes %d", len([]rune(got.LogTail)))
	}
}

func TestReapTimedOutJob(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	old := insertRunningDeploy(t, s)
	recent := insertRunningDeploy(t, s)
	if _, err := s.pool.Exec(ctx, `UPDATE jobs SET started_at = now() - interval '31 minutes' WHERE id=$1`, old.jobID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE jobs SET started_at = now() - interval '29 minutes' WHERE id=$1`, recent.jobID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimJob(ctx, localEnvironmentID(t, s)); !errors.Is(err, ErrNoJob) {
		t.Fatalf("claim: %v", err)
	}

	status, errText := jobOutcome(t, s, old.jobID)
	if status != "failed" || errText != "処理が時間内に完了しませんでした" {
		t.Fatalf("old job %s %q", status, errText)
	}
	depStatus, depErr := deploymentOutcome(t, s, old.jobID)
	if depStatus != "failed" || depErr != "処理が時間内に完了しませんでした" {
		t.Fatalf("old deployment %s %q", depStatus, depErr)
	}
	got := mustApplication(t, s, old.appID)
	if got.ObservedStatus != "running" || got.ContainerID != "old-container" || got.ImageRef != "old-image" {
		t.Fatalf("observed changed: %+v", got)
	}

	status, errText = jobOutcome(t, s, recent.jobID)
	if status != "running" || errText != "" {
		t.Fatalf("recent job %s %q", status, errText)
	}
	depStatus, _ = deploymentOutcome(t, s, recent.jobID)
	if depStatus != "running" {
		t.Fatalf("recent deployment %s", depStatus)
	}
}

func TestStopChangesStateOnSuccess(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img", Logs: "up"}); err != nil {
		t.Fatal(err)
	}

	stopped, err := s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := mustApplication(t, s, app.ID)
	if got.DesiredState != "running" || got.ObservedStatus != "running" || got.ContainerID != "cid" || got.ImageRef != "img" {
		t.Fatalf("queued stop: %+v", got)
	}
	claimedStop := mustClaim(t, s)
	if claimedStop.ID != stopped.ID {
		t.Fatalf("claimed %s want %s", claimedStop.ID, stopped.ID)
	}
	if err := finishJob(t, s, claimedStop.ID, JobResult{Status: "failed", Error: "owner mismatch"}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if got.DesiredState != "running" || got.ObservedStatus != "running" || got.ContainerID != "cid" || got.ImageRef != "img" {
		t.Fatalf("failed stop: %+v", got)
	}

	stopped, err = s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimedStop = mustClaim(t, s)
	if claimedStop.ID != stopped.ID {
		t.Fatalf("claimed %s want %s", claimedStop.ID, stopped.ID)
	}
	if err := finishJob(t, s, claimedStop.ID, JobResult{Status: "succeeded", Logs: "gone"}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if got.DesiredState != "stopped" || got.ObservedStatus != "missing" || got.ContainerID != "" || got.ImageRef != "img" {
		t.Fatalf("stopped: %+v", got)
	}
}

func TestEnvironmentTransitions(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	deleteEnvironment(t, s)

	envs, err := s.ListEnvironments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 0 {
		t.Fatalf("environments %+v", envs)
	}
	if _, _, _, err := s.CreateApplication(ctx, sampleInput(18081)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing target: %v", err)
	}
	unknown := sampleInput(18081)
	unknown.EnvironmentID = "11111111-1111-4111-8111-111111111111"
	if _, _, _, err := s.CreateApplication(ctx, unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unregistered: %v", err)
	}

	env := connectStandalone(t, s)
	if env.Name != "local" {
		t.Fatalf("%+v", env)
	}

	if err := s.Heartbeat(ctx, env.ID, EngineReport{EngineVersion: "27.0.0", SwarmState: " Active "}); err != nil {
		t.Fatal(err)
	}
	env = mustEnvironment(t, s)
	if env.Status != "mode_mismatch" || env.DetectedMode != "swarm" || env.SwarmState != "active" {
		t.Fatalf("%+v", env)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(18082))); !errors.Is(err, ErrModeMismatch) {
		t.Fatalf("mismatch: %v", err)
	}

	if err := s.Heartbeat(ctx, env.ID, EngineReport{SwarmState: "weird"}); err != nil {
		t.Fatal(err)
	}
	env = mustEnvironment(t, s)
	if env.Status != "unknown" || env.DetectedMode != "unknown" {
		t.Fatalf("%+v", env)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(18083))); !errors.Is(err, ErrModeMismatch) {
		t.Fatalf("unknown: %v", err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM applications`); got != 0 {
		t.Fatalf("applications %d", got)
	}

	connectStandalone(t, s)
	if _, err := s.pool.Exec(ctx, `UPDATE docker_environments SET last_seen_at = now() - interval '31 seconds'`); err != nil {
		t.Fatal(err)
	}
	env = mustEnvironment(t, s)
	if env.Fresh || env.Status != "connected" {
		t.Fatalf("%+v", env)
	}
	if _, _, _, err := s.CreateApplication(ctx, onLocal(t, s, sampleInput(18084))); !errors.Is(err, ErrAgentOffline) {
		t.Fatalf("stale: %v", err)
	}
}

func TestHeartbeatObservations(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	env := connectStandalone(t, s)
	app := mustCreate(t, s)
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img", Logs: "started"}); err != nil {
		t.Fatal(err)
	}

	if err := s.Heartbeat(ctx, env.ID, EngineReport{SwarmState: "inactive"}); err != nil {
		t.Fatal(err)
	}
	got := mustApplication(t, s, app.ID)
	if got.ObservedStatus != "running" || got.ContainerID != "cid" || got.LogTail != "started" {
		t.Fatalf("omitted observation: %+v", got)
	}

	empty := []ContainerObservation{}
	if err := s.Heartbeat(ctx, env.ID, EngineReport{SwarmState: "inactive", Containers: &empty}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if got.ObservedStatus != "missing" || got.ContainerID != "" {
		t.Fatalf("empty observation: %+v", got)
	}

	busy := mustCreate(t, s)
	if _, err := s.pool.Exec(ctx, `UPDATE applications SET observed_status='running', container_id='keep' WHERE id=$1`, busy.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Heartbeat(ctx, env.ID, EngineReport{SwarmState: "inactive", Containers: &empty}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, busy.ID)
	if got.ObservedStatus != "running" || got.ContainerID != "keep" {
		t.Fatalf("active job observation: %+v", got)
	}
}

func TestMigrateKeepsRows(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)
	app := mustCreate(t, s)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	got := mustApplication(t, s, app.ID)
	if got.RepoURL != app.RepoURL || got.HostPort != app.HostPort {
		t.Fatalf("%+v", got)
	}
}

func connectStandalone(t *testing.T, s *Store) Environment {
	t.Helper()
	env := reportAgent(t, s, installToken, EngineReport{EngineVersion: "27.0.0", SwarmState: "inactive"})
	if env.Name != "local" || env.RuntimeMode != "standalone" || env.Status != "connected" || env.DetectedMode != "standalone" || !env.Fresh {
		t.Fatalf("%+v", env)
	}
	return env
}

func mustEnvironment(t *testing.T, s *Store) Environment {
	t.Helper()
	envs, err := s.ListEnvironments(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 1 {
		t.Fatalf("environments %d", len(envs))
	}
	return envs[0]
}

func mustCreate(t *testing.T, s *Store) Application {
	t.Helper()
	var last error
	for i := 0; i < 8; i++ {
		in := onLocal(t, s, sampleInput(randomPort()))
		in.Name = fmt.Sprintf("app-%d", in.HostPort)
		app, _, _, err := s.CreateApplication(context.Background(), in)
		if err == nil {
			if app.DesiredState != "running" || app.ObservedStatus != "unknown" || app.HealthStatus != "none" || app.EnvironmentID == "" {
				t.Fatalf("%+v", app)
			}
			t.Cleanup(func() {
				_, _ = s.pool.Exec(context.Background(), `DELETE FROM applications WHERE id=$1`, app.ID)
			})
			return app
		}
		if !errors.Is(err, ErrPortInUse) {
			t.Fatal(err)
		}
		last = err
	}
	t.Fatal(last)
	return Application{}
}

func mustClaim(t *testing.T, s *Store) Job {
	t.Helper()
	job, err := s.ClaimJob(context.Background(), localEnvironmentID(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "running" {
		t.Fatalf("%+v", job)
	}
	return job
}

func sampleInput(port int) AppInput {
	return AppInput{
		Name:          "hello",
		RepoURL:       "https://github.com/acme/app",
		HostPort:      port,
		ContainerPort: 8080,
	}
}

func onLocal(t *testing.T, s *Store, in AppInput) AppInput {
	t.Helper()
	in.EnvironmentID = localEnvironmentID(t, s)
	return in
}

func isolateApplications(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM applications`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM jobs`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM application_volumes`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM admin_hostnames`); err != nil {
		t.Fatal(err)
	}
}

func deleteEnvironment(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx, `DELETE FROM applications`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM jobs`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM application_volumes`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM docker_environments`); err != nil {
		t.Fatal(err)
	}
}

const installToken = "test-install-token"

func reportAgent(t *testing.T, s *Store, token string, rep EngineReport) Environment {
	t.Helper()
	ctx := context.Background()
	auth, err := s.AuthenticateAgent(ctx, token)
	if errors.Is(err, ErrNotFound) {
		env, bootstrapErr := s.BootstrapLocal(ctx, token, rep)
		if bootstrapErr != nil {
			t.Fatal(bootstrapErr)
		}
		return env
	}
	if err != nil {
		t.Fatal(err)
	}
	env, err := s.Hello(ctx, auth.EnvironmentID, rep)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func localEnvironmentID(t *testing.T, s *Store) string {
	t.Helper()
	var id string
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM docker_environments WHERE name='local'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func finishJob(t *testing.T, s *Store, jobID string, res JobResult) error {
	t.Helper()
	return s.FinishJob(context.Background(), localEnvironmentID(t, s), jobID, res)
}

func clearUsers(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
}

func countRows(t *testing.T, s *Store, query string) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func jobOutcome(t *testing.T, s *Store, jobID string) (status, errText string) {
	t.Helper()
	if err := s.pool.QueryRow(context.Background(), `SELECT status, error FROM jobs WHERE id=$1`, jobID).Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	return status, errText
}

func deploymentOutcome(t *testing.T, s *Store, jobID string) (status, errText string) {
	t.Helper()
	if err := s.pool.QueryRow(context.Background(), `
		SELECT d.status, d.error
		FROM deployments d
		JOIN jobs j ON j.deployment_id = d.id
		WHERE j.id=$1
	`, jobID).Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	return status, errText
}
