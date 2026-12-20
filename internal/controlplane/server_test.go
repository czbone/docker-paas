package controlplane

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

type stubBackend struct{}

func (stubBackend) Ping(context.Context) error { return nil }
func (stubBackend) CreateSession(context.Context, string, string) (string, store.User, error) {
	return "", store.User{}, store.ErrCredentials
}
func (stubBackend) DeleteSession(context.Context, string) error { return nil }
func (stubBackend) UserBySession(context.Context, string) (store.User, error) {
	return store.User{}, store.ErrNotFound
}
func (stubBackend) ListEnvironments(context.Context) ([]store.Environment, error) {
	return []store.Environment{}, nil
}
func (stubBackend) CreateApplication(context.Context, store.AppInput) (store.Application, store.Deployment, store.Job, error) {
	return store.Application{}, store.Deployment{}, store.Job{}, store.ErrAgentOffline
}
func (stubBackend) ListApplications(context.Context) ([]store.Application, error) {
	return []store.Application{}, nil
}
func (stubBackend) GetApplication(context.Context, string) (store.ApplicationDetail, error) {
	return store.ApplicationDetail{}, store.ErrNotFound
}
func (stubBackend) Redeploy(context.Context, string) (store.Application, store.Deployment, store.Job, error) {
	return store.Application{}, store.Deployment{}, store.Job{}, store.ErrNotFound
}
func (stubBackend) Rollback(context.Context, string) (store.Application, store.Deployment, store.Job, error) {
	return store.Application{}, store.Deployment{}, store.Job{}, store.ErrNotFound
}
func (stubBackend) StopApplication(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) DeleteApplication(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) GetDeployment(context.Context, string) (store.Deployment, error) {
	return store.Deployment{}, store.ErrNotFound
}
func (stubBackend) Logs(context.Context, string) (store.LogView, error) {
	return store.LogView{}, store.ErrNotFound
}
func (stubBackend) AddApplicationHostname(context.Context, string, string) (store.HostnameChange, error) {
	return store.HostnameChange{}, store.ErrNotFound
}
func (stubBackend) DeleteApplicationHostname(context.Context, string, string) (store.HostnameChange, error) {
	return store.HostnameChange{}, store.ErrNotFound
}
func (stubBackend) ListAdminHostnames(context.Context) ([]string, error) {
	return []string{}, nil
}
func (stubBackend) AddAdminHostname(context.Context, string) ([]string, error) {
	return nil, store.ErrInvalid
}
func (stubBackend) DeleteAdminHostname(context.Context, string) error { return store.ErrNotFound }
func (stubBackend) GetEnvironment(context.Context, string) (store.Environment, error) {
	return store.Environment{}, store.ErrNotFound
}
func (stubBackend) CreateEnvironment(context.Context, string) (store.Environment, string, error) {
	return store.Environment{}, "", store.ErrInvalid
}
func (stubBackend) DeleteEnvironment(context.Context, string) error { return store.ErrNotFound }
func (stubBackend) AuthenticateAgent(context.Context, string) (store.AgentAuth, error) {
	return store.AgentAuth{}, store.ErrNotFound
}
func (stubBackend) EnsureLocalAgent(context.Context, string) (store.AgentAuth, error) {
	return store.AgentAuth{ID: "agent", EnvironmentID: "env", Name: "local"}, nil
}
func (stubBackend) BootstrapLocal(context.Context, string, store.EngineReport) (store.Environment, error) {
	return store.Environment{ID: "env", Name: "local", RuntimeMode: "standalone", Status: "connected", Fresh: true}, nil
}
func (stubBackend) Hello(context.Context, string, store.EngineReport) (store.Environment, error) {
	return store.Environment{ID: "env", Name: "local", RuntimeMode: "standalone", Status: "connected", Fresh: true}, nil
}
func (stubBackend) Heartbeat(context.Context, string, store.EngineReport) error { return nil }
func (stubBackend) ClaimJob(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNoJob
}
func (stubBackend) GetJob(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) FinishJob(context.Context, string, string, store.JobResult) error { return nil }
func (stubBackend) UpdateConfig(context.Context, string, validate.ConfigInput) (store.ConfigChange, error) {
	return store.ConfigChange{}, store.ErrNotFound
}
func (stubBackend) ListVolumes(context.Context) ([]store.Volume, error) { return []store.Volume{}, nil }
func (stubBackend) DeleteVolume(context.Context, string) (store.Job, store.Volume, error) {
	return store.Job{}, store.Volume{}, store.ErrNotFound
}
func (stubBackend) ListAuditLogs(context.Context) ([]store.AuditLog, error) {
	return []store.AuditLog{}, nil
}
func (stubBackend) RecordAudit(context.Context, string, string, string, string, string) error {
	return nil
}
func (stubBackend) RuntimeConfig(context.Context, string, string) (store.RuntimeConfig, error) {
	return store.RuntimeConfig{}, store.ErrNotFound
}
func (stubBackend) GetBackupDestination(context.Context) (store.BackupDestination, error) {
	return store.BackupDestination{}, nil
}
func (stubBackend) SaveBackupDestinationDraft(context.Context, validate.DestinationInput) error {
	return nil
}
func (stubBackend) PendingBackupSecrets(context.Context) (validate.DestinationInput, error) {
	return validate.DestinationInput{}, store.ErrNotFound
}
func (stubBackend) ConfirmBackupDestination(context.Context) (store.BackupDestination, error) {
	return store.BackupDestination{}, store.ErrNotFound
}
func (stubBackend) GetBackupSettings(context.Context, string) (store.BackupSettings, error) {
	return store.BackupSettings{}, store.ErrNotFound
}
func (stubBackend) SaveBackupSettings(context.Context, string, validate.BackupSettingsInput) (store.BackupSettings, error) {
	return store.BackupSettings{}, store.ErrNotFound
}
func (stubBackend) StartSystemBackup(context.Context) (store.Job, error) {
	return store.Job{}, store.ErrBackupNotReady
}
func (stubBackend) StartApplicationBackup(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) ListBackupSnapshots(context.Context, string) ([]store.BackupSnapshot, error) {
	return []store.BackupSnapshot{}, nil
}
func (stubBackend) PreviewRestore(context.Context, string, validate.RestoreInput) (store.RestorePreview, error) {
	return store.RestorePreview{}, store.ErrNotFound
}
func (stubBackend) StartRestore(context.Context, string, validate.RestoreInput) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) BackupConfig(context.Context, string, string) (store.BackupConfig, error) {
	return store.BackupConfig{}, store.ErrNotFound
}
func (stubBackend) GetProtectionStatus(context.Context) (store.ProtectionStatus, error) {
	return store.ProtectionStatus{HTTPHTTPS: "unknown", SSH: "unknown", Firewall: "unknown"}, nil
}
func (stubBackend) SaveProtectionStatus(context.Context, store.ProtectionStatus) error {
	return nil
}

func TestLoginForm(t *testing.T) {
	srv := New(loginBackend{}, "agent-secret").Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader("email=admin@localhost&password=secret"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/apps" {
		t.Fatalf("status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
	if !strings.Contains(rec.Header().Get("Set-Cookie"), sessionCookie+"=") {
		t.Fatalf("cookie %q", rec.Header().Get("Set-Cookie"))
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader("email=admin@localhost&password=nope"))
	bad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRec := httptest.NewRecorder()
	New(stubBackend{}, "agent-secret").Routes().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusSeeOther || !strings.Contains(badRec.Header().Get("Location"), "error=credentials") {
		t.Fatalf("bad login status %d location %q", badRec.Code, badRec.Header().Get("Location"))
	}
}

type loginBackend struct{ stubBackend }

func (loginBackend) CreateSession(context.Context, string, string) (string, store.User, error) {
	return "session-token", store.User{ID: "user", Email: "admin@localhost"}, nil
}

func TestCreateApplicationValidationAndMode(t *testing.T) {
	backend := &countingBackend{}
	srv := New(backend, "agent-secret").Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(`{"name":"hello","repo_url":"https://example.com/a/b","host_port":18080,"container_port":8080}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || backend.creates != 0 {
		t.Fatalf("status %d creates %d body %s", rec.Code, backend.creates, rec.Body.String())
	}

	mode := &countingBackend{err: store.ErrModeMismatch}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(`{"name":"hello","repo_url":"https://github.com/acme/app","host_port":18080,"container_port":8080}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec = httptest.NewRecorder()
	New(mode, "agent-secret").Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || mode.creates != 1 {
		t.Fatalf("status %d creates %d body %s", rec.Code, mode.creates, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "mode_mismatch" {
		t.Fatalf("code %q", body["code"])
	}
}

type countingBackend struct {
	stubBackend
	creates int
	err     error
}

func (b *countingBackend) UserBySession(context.Context, string) (store.User, error) {
	return store.User{ID: "user", Email: "admin@localhost"}, nil
}

func (b *countingBackend) CreateApplication(context.Context, store.AppInput) (store.Application, store.Deployment, store.Job, error) {
	b.creates++
	if b.err != nil {
		return store.Application{}, store.Deployment{}, store.Job{}, b.err
	}
	return store.Application{}, store.Deployment{}, store.Job{}, store.ErrAgentOffline
}

func TestCreateApplicationFormKeepsInput(t *testing.T) {
	srv := New(&countingBackend{}, "agent-secret").Routes()
	body := "name=hello&repo_url=https%3A%2F%2Fgithub.com%2Fczbone%2Fdocker-paas&branch=main&dockerfile_path=example%2Fhello%2FDockerfile&host_port=18080&container_port=8080"
	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	for _, part := range []string{
		"error=agent_offline",
		"name=hello",
		"repo_url=https%3A%2F%2Fgithub.com%2Fczbone%2Fdocker-paas",
		"branch=main",
		"dockerfile_path=example%2Fhello%2FDockerfile",
		"host_port=18080",
		"container_port=8080",
	} {
		if !strings.Contains(loc, part) {
			t.Fatalf("location %q missing %s", loc, part)
		}
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader("name=hello&repo_url=https%3A%2F%2Fgitlab.com%2Facme%2Fapp&dockerfile_path=examples%2Fhello%2FDockerfile&host_port=18080&container_port=8080"))
	bad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	bad.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	badRec := httptest.NewRecorder()
	srv.ServeHTTP(badRec, bad)
	badLoc := badRec.Header().Get("Location")
	if badRec.Code != http.StatusSeeOther || !strings.Contains(badLoc, "error=invalid_repo") || !strings.Contains(badLoc, "dockerfile_path=examples%2Fhello%2FDockerfile") {
		t.Fatalf("status %d location %q", badRec.Code, badLoc)
	}
}

func TestLoginCookieAttributes(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader("email=admin@localhost&password=secret"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	New(loginBackend{}, "agent-secret").Routes().ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	cookies := res.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies %d", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != sessionCookie || cookie.Value == "" || cookie.Path != "/" || !cookie.HttpOnly || cookie.Secure {
		t.Fatalf("%+v", cookie)
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("samesite %v", cookie.SameSite)
	}
	if cookie.MaxAge != int((7 * 24 * time.Hour).Seconds()) {
		t.Fatalf("max-age %d", cookie.MaxAge)
	}
}

func TestLogout(t *testing.T) {
	backend := &logoutBackend{}
	srv := New(backend, "agent-secret").Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/logout", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "raw-token"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
	if backend.deleted != "raw-token" {
		t.Fatalf("deleted %q", backend.deleted)
	}
	res := rec.Result()
	defer res.Body.Close()
	cleared := res.Cookies()
	if len(cleared) != 1 || cleared[0].Name != sessionCookie || cleared[0].MaxAge >= 0 || cleared[0].Value != "" {
		t.Fatalf("%+v", cleared)
	}

	jsonReq := httptest.NewRequest(http.MethodPost, "/api/v1/logout", nil)
	jsonReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: "other-token"})
	jsonRec := httptest.NewRecorder()
	srv.ServeHTTP(jsonRec, jsonReq)
	if jsonRec.Code != http.StatusNoContent || backend.deleted != "other-token" {
		t.Fatalf("status %d deleted %q", jsonRec.Code, backend.deleted)
	}
}

type logoutBackend struct {
	stubBackend
	deleted string
}

func (b *logoutBackend) DeleteSession(_ context.Context, raw string) error {
	b.deleted = raw
	return nil
}

func TestMeRequiresLogin(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	New(stubBackend{}, "agent-secret").Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestAgentAuth(t *testing.T) {
	srv := New(stubBackend{}, "agent-secret").Routes()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/hello", strings.NewReader(`{"engine_version":"27.0.0","swarm_state":"inactive"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status %d", rec.Code)
	}

	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token status %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/hello", strings.NewReader(`{"engine_version":"27.0.0","swarm_state":"active"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer agent-secret")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		body, _ := io.ReadAll(rec.Body)
		t.Fatalf("status %d body %s", rec.Code, body)
	}
}

func TestAgentProtocol(t *testing.T) {
	backend := &recordingAgent{}
	srv := New(backend, "shared-token").Routes()
	for _, path := range []string{
		"/api/v1/agent/hello",
		"/api/v1/agent/heartbeat",
		"/api/v1/agent/jobs",
		"/api/v1/agent/jobs/job-1/result",
	} {
		method := http.MethodPost
		if path == "/api/v1/agent/jobs" {
			method = http.MethodGet
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		srv.ServeHTTP(rec, req)
		assertCode(t, rec, http.StatusUnauthorized, "unauthorized")
	}

	empty := New(backend, "").Routes()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/hello", strings.NewReader(`{"swarm_state":"inactive"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	empty.ServeHTTP(rec, req)
	assertCode(t, rec, http.StatusUnauthorized, "unauthorized")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/hello", strings.NewReader(`{"engine_version":"27","swarm_state":"inactive","agent_id":"nope"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	assertCode(t, rec, http.StatusBadRequest, "invalid")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/hello", strings.NewReader(`{"engine_version":" 27.0.0 ","swarm_state":"inactive","swarm_id":"swarm-1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("hello %d %s", rec.Code, rec.Body.String())
	}
	var env store.Environment
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Name != "local" || env.RuntimeMode != "standalone" || env.Status != "connected" {
		t.Fatalf("%+v", env)
	}
	if backend.hello.EngineVersion != " 27.0.0 " || backend.hello.SwarmState != "inactive" || backend.hello.SwarmID != "swarm-1" || backend.hello.Containers != nil {
		t.Fatalf("%+v", backend.hello)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/heartbeat", strings.NewReader(`{"engine_version":"27.0.0","swarm_state":"inactive","swarm_id":"swarm-1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || backend.beat.Containers != nil {
		t.Fatalf("status %d containers %#v", rec.Code, backend.beat.Containers)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/heartbeat", strings.NewReader(`{"swarm_state":"inactive","containers":[]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || backend.beat.Containers == nil || len(*backend.beat.Containers) != 0 {
		t.Fatalf("status %d containers %#v", rec.Code, backend.beat.Containers)
	}

	backend.claimErr = store.ErrNoJob
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/agent/jobs", nil)
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("claim empty %d %q", rec.Code, rec.Body.String())
	}

	backend.claimErr = nil
	backend.job = store.Job{ID: "job-1", Type: "deploy", Status: "running", Payload: []byte(`{"application_id":"app"}`)}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/agent/jobs", nil)
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim %d %s", rec.Code, rec.Body.String())
	}
	var job store.Job
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}
	if job.ID != "job-1" || job.Type != "deploy" || job.Status != "running" {
		t.Fatalf("%+v", job)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/jobs/job-1/result", strings.NewReader(`{"status":"failed","error":"boom","container_id":"cid","image_ref":"img","logs":"log","observed_status":"missing"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("result %d %s", rec.Code, rec.Body.String())
	}
	if backend.finishedID != "job-1" || backend.finished.Status != "failed" || backend.finished.ObservedStatus != "missing" || backend.finished.ContainerID != "cid" {
		t.Fatalf("%s %+v", backend.finishedID, backend.finished)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/jobs/job-1/result", strings.NewReader(`{"status":"succeeded"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || backend.finished.Status != "succeeded" || backend.finished.ObservedStatus != "" {
		t.Fatalf("repeat %d %+v", rec.Code, backend.finished)
	}

	backend.finishErr = store.ErrInvalid
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/jobs/job-1/result", strings.NewReader(`{"status":"running"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	assertCode(t, rec, http.StatusBadRequest, "invalid")

	backend.finishErr = store.ErrNotFound
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/agent/jobs/missing/result", strings.NewReader(`{"status":"failed"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer shared-token")
	srv.ServeHTTP(rec, req)
	assertCode(t, rec, http.StatusNotFound, "not_found")
}

func TestEnvironmentCapabilitiesJSON(t *testing.T) {
	backend := &capabilityBackend{envs: []store.Environment{
		{ID: "connected", RuntimeMode: "standalone", Status: "connected", DetectedMode: "standalone", Fresh: true},
		{ID: "offline", RuntimeMode: "standalone", Status: "connected", DetectedMode: "standalone", Fresh: false},
		{ID: "mismatch", RuntimeMode: "standalone", Status: "mode_mismatch", DetectedMode: "swarm", Fresh: true},
		{ID: "unknown", RuntimeMode: "standalone", Status: "unknown", DetectedMode: "unknown", Fresh: true},
		{ID: "registered-swarm", RuntimeMode: "swarm", Status: "connected", DetectedMode: "swarm", Fresh: true},
	}}
	srv := New(backend, "shared-token").Routes()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/docker-environments", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body []struct {
		ID           string `json:"id"`
		Capabilities struct {
			Deploy bool `json:"deploy"`
			Stop   bool `json:"stop"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"connected":        true,
		"offline":          false,
		"mismatch":         false,
		"unknown":          false,
		"registered-swarm": false,
	}
	if len(body) != len(want) {
		t.Fatalf("count %d", len(body))
	}
	for _, item := range body {
		allow, ok := want[item.ID]
		if !ok || item.Capabilities.Deploy != allow || item.Capabilities.Stop != allow {
			t.Fatalf("%s deploy %v stop %v", item.ID, item.Capabilities.Deploy, item.Capabilities.Stop)
		}
	}
}

type capabilityBackend struct {
	countingBackend
	envs []store.Environment
}

func (b capabilityBackend) ListEnvironments(context.Context) ([]store.Environment, error) {
	return b.envs, nil
}

func TestDockerEnvironmentsRouteKept(t *testing.T) {
	srv := New(&countingBackend{}, "shared-token").Routes()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/docker-environments", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform-environments", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("platform-environments %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlatformEnvironmentTokenOnce(t *testing.T) {
	backend := &environmentBackend{}
	srv := New(backend, "shared-token").Routes()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/platform-environments", strings.NewReader(`{"name":"edge"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || backend.createdName != "edge" || !strings.Contains(rec.Body.String(), `"agent_token":"once-token"`) {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/platform-environments/env-2", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "agent_token") || strings.Contains(rec.Body.String(), "once-token") {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/platform-environments/env-2/delete", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/environments" || backend.deleted != "env-2" {
		t.Fatalf("delete form %d %s %s", rec.Code, rec.Header().Get("Location"), backend.deleted)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/platform-environments/local-id", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	srv.ServeHTTP(rec, req)
	assertCode(t, rec, http.StatusConflict, "environment_protected")
}

type environmentBackend struct {
	countingBackend
	createdName string
	deleted     string
}

func (b *environmentBackend) CreateEnvironment(_ context.Context, name string) (store.Environment, string, error) {
	b.createdName = name
	return store.Environment{ID: "env-2", Name: name, RuntimeMode: "standalone", Status: "unknown"}, "once-token", nil
}

func (b *environmentBackend) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	if id != "env-2" {
		return store.Environment{}, store.ErrNotFound
	}
	return store.Environment{ID: id, Name: "edge", RuntimeMode: "standalone", Status: "unknown"}, nil
}

func (b *environmentBackend) DeleteEnvironment(_ context.Context, id string) error {
	b.deleted = id
	if id == "local-id" {
		return store.ErrEnvironmentProtected
	}
	return nil
}

type recordingAgent struct {
	stubBackend
	hello      store.EngineReport
	beat       store.EngineReport
	job        store.Job
	claimErr   error
	finishedID string
	finished   store.JobResult
	finishErr  error
}

func (a *recordingAgent) BootstrapLocal(_ context.Context, _ string, rep store.EngineReport) (store.Environment, error) {
	a.hello = rep
	return store.Environment{ID: "env", Name: "local", RuntimeMode: "standalone", Status: "connected", Fresh: true}, nil
}

func (a *recordingAgent) Hello(_ context.Context, environmentID string, rep store.EngineReport) (store.Environment, error) {
	a.hello = rep
	return store.Environment{ID: environmentID, Name: "local", RuntimeMode: "standalone", Status: "connected", Fresh: true}, nil
}

func (a *recordingAgent) Heartbeat(_ context.Context, _ string, rep store.EngineReport) error {
	a.beat = rep
	return nil
}

func (a *recordingAgent) ClaimJob(context.Context, string) (store.Job, error) {
	if a.claimErr != nil {
		return store.Job{}, a.claimErr
	}
	return a.job, nil
}

func (a *recordingAgent) FinishJob(_ context.Context, _, id string, res store.JobResult) error {
	a.finishedID = id
	a.finished = res
	return a.finishErr
}

func assertCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != code {
		t.Fatalf("code %q", body["code"])
	}
}
