package controlplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

type auditRecord struct {
	action, targetType, targetID, targetName, result string
}

type auditBackend struct {
	stubBackend
	app     store.Application
	env     store.Environment
	volume  store.Volume
	records []auditRecord
	fail    error
}

func (b *auditBackend) UserBySession(context.Context, string) (store.User, error) {
	return store.User{ID: "user", Email: "admin@localhost"}, nil
}

func (b *auditBackend) GetApplication(_ context.Context, id string) (store.ApplicationDetail, error) {
	if id != b.app.ID {
		return store.ApplicationDetail{}, store.ErrNotFound
	}
	return store.ApplicationDetail{Application: b.app}, nil
}

func (b *auditBackend) Redeploy(_ context.Context, id string) (store.Application, store.Deployment, store.Job, error) {
	if b.fail != nil {
		return store.Application{}, store.Deployment{}, store.Job{}, b.fail
	}
	return b.app, store.Deployment{ID: "dep"}, store.Job{ID: "job"}, nil
}

func (b *auditBackend) Rollback(_ context.Context, id string) (store.Application, store.Deployment, store.Job, error) {
	if b.fail != nil {
		return store.Application{}, store.Deployment{}, store.Job{}, b.fail
	}
	return b.app, store.Deployment{ID: "dep"}, store.Job{ID: "job"}, nil
}

func (b *auditBackend) StopApplication(context.Context, string) (store.Job, error) {
	if b.fail != nil {
		return store.Job{}, b.fail
	}
	return store.Job{ID: "job"}, nil
}

func (b *auditBackend) DeleteApplication(context.Context, string) (store.Job, error) {
	if b.fail != nil {
		return store.Job{}, b.fail
	}
	return store.Job{ID: "job"}, nil
}

func (b *auditBackend) UpdateConfig(_ context.Context, _ string, in validate.ConfigInput) (store.ConfigChange, error) {
	if b.fail != nil {
		return store.ConfigChange{}, b.fail
	}
	return store.ConfigChange{Config: store.ConfigView{CPULimit: in.CPULimit}}, nil
}

func (b *auditBackend) AddApplicationHostname(context.Context, string, string) (store.HostnameChange, error) {
	if b.fail != nil {
		return store.HostnameChange{}, b.fail
	}
	return store.HostnameChange{Hostnames: []string{"app.example.com"}}, nil
}

func (b *auditBackend) DeleteApplicationHostname(context.Context, string, string) (store.HostnameChange, error) {
	if b.fail != nil {
		return store.HostnameChange{}, b.fail
	}
	return store.HostnameChange{Hostnames: []string{}}, nil
}

func (b *auditBackend) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	if id != b.env.ID {
		return store.Environment{}, store.ErrNotFound
	}
	return b.env, nil
}

func (b *auditBackend) DeleteEnvironment(context.Context, string) error {
	return b.fail
}

func (b *auditBackend) ListVolumes(context.Context) ([]store.Volume, error) {
	return []store.Volume{b.volume}, nil
}

func (b *auditBackend) DeleteVolume(context.Context, string) (store.Job, store.Volume, error) {
	if b.fail != nil {
		return store.Job{}, store.Volume{}, b.fail
	}
	return store.Job{ID: "job"}, b.volume, nil
}

func (b *auditBackend) RecordAudit(_ context.Context, action, targetType, targetID, targetName, result string) error {
	b.records = append(b.records, auditRecord{action, targetType, targetID, targetName, result})
	return nil
}

func TestAuditLogsRecordTargetIdentity(t *testing.T) {
	backend := &auditBackend{
		app:    store.Application{ID: "app-1", Name: "hello-app"},
		env:    store.Environment{ID: "env-2", Name: "edge"},
		volume: store.Volume{ID: "vol-1", Name: "data"},
	}
	srv := New(backend, "agent-secret").Routes()

	assertAudit := func(t *testing.T, action, targetID, targetName, result string) {
		t.Helper()
		if len(backend.records) == 0 {
			t.Fatal("no audit records")
		}
		got := backend.records[len(backend.records)-1]
		if got.action != action || got.targetID != targetID || got.targetName != targetName || got.result != result {
			t.Fatalf("%+v", got)
		}
		joined := got.action + got.targetType + got.targetID + got.targetName + got.result
		for _, secret := range []string{"super-secret-value", "admin-password", "session-cookie-value"} {
			if strings.Contains(joined, secret) {
				t.Fatalf("audit leaked %q in %+v", secret, got)
			}
		}
	}

	do := func(method, path, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-cookie-value"})
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPost, "/api/v1/applications/app-1/stop", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("stop %d %s", rec.Code, rec.Body.String())
	}
	assertAudit(t, "application.stop", "app-1", "hello-app", "succeeded")

	backend.fail = store.ErrNotFound
	if rec := do(http.MethodPost, "/api/v1/applications/app-1/stop", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("stop fail %d", rec.Code)
	}
	assertAudit(t, "application.stop", "app-1", "hello-app", "failed")
	backend.fail = nil

	if rec := do(http.MethodDelete, "/api/v1/applications/app-1", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("delete %d", rec.Code)
	}
	assertAudit(t, "application.delete", "app-1", "hello-app", "succeeded")

	backend.fail = store.ErrNotStopped
	if rec := do(http.MethodDelete, "/api/v1/applications/app-1", ""); rec.Code != http.StatusConflict {
		t.Fatalf("delete fail %d", rec.Code)
	}
	assertAudit(t, "application.delete", "app-1", "hello-app", "failed")
	backend.fail = nil

	if rec := do(http.MethodPost, "/api/v1/applications/app-1/deployments", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("deploy %d", rec.Code)
	}
	assertAudit(t, "application.deploy", "app-1", "hello-app", "succeeded")

	backend.fail = store.ErrJobActive
	if rec := do(http.MethodPost, "/api/v1/applications/app-1/deployments", ""); rec.Code != http.StatusConflict {
		t.Fatalf("deploy fail %d", rec.Code)
	}
	assertAudit(t, "application.deploy", "app-1", "hello-app", "failed")
	backend.fail = nil

	if rec := do(http.MethodPost, "/api/v1/applications/app-1/rollback", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("rollback %d", rec.Code)
	}
	assertAudit(t, "application.rollback", "app-1", "hello-app", "succeeded")

	backend.fail = store.ErrNothingToRollback
	if rec := do(http.MethodPost, "/api/v1/applications/app-1/rollback", ""); rec.Code != http.StatusConflict {
		t.Fatalf("rollback fail %d", rec.Code)
	}
	assertAudit(t, "application.rollback", "app-1", "hello-app", "failed")
	backend.fail = nil

	body := `{"cpu_limit":"1","secrets":[{"name":"TOKEN","value":"super-secret-value"}]}`
	if rec := do(http.MethodPut, "/api/v1/applications/app-1/config", body); rec.Code != http.StatusOK {
		t.Fatalf("config %d %s", rec.Code, rec.Body.String())
	}
	assertAudit(t, "application.config", "app-1", "hello-app", "succeeded")

	backend.fail = store.ErrInvalid
	if rec := do(http.MethodPut, "/api/v1/applications/app-1/config", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("config fail %d", rec.Code)
	}
	assertAudit(t, "application.config", "app-1", "hello-app", "failed")
	backend.fail = nil

	if rec := do(http.MethodPost, "/api/v1/applications/app-1/hostnames", `{"hostname":"app.example.com"}`); rec.Code != http.StatusOK {
		t.Fatalf("hostname %d %s", rec.Code, rec.Body.String())
	}
	assertAudit(t, "application.hostname.add", "app-1", "hello-app", "succeeded")

	if rec := do(http.MethodDelete, "/api/v1/platform-environments/env-2", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("env delete %d", rec.Code)
	}
	assertAudit(t, "environment.delete", "env-2", "edge", "succeeded")

	backend.fail = store.ErrEnvironmentProtected
	if rec := do(http.MethodDelete, "/api/v1/platform-environments/env-2", ""); rec.Code != http.StatusConflict {
		t.Fatalf("env delete fail %d", rec.Code)
	}
	assertAudit(t, "environment.delete", "env-2", "edge", "failed")
	backend.fail = nil

	if rec := do(http.MethodDelete, "/api/v1/volumes/vol-1", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("volume delete %d", rec.Code)
	}
	assertAudit(t, "volume.delete", "vol-1", "data", "succeeded")

	backend.fail = store.ErrNotStopped
	if rec := do(http.MethodDelete, "/api/v1/volumes/vol-1", ""); rec.Code != http.StatusConflict {
		t.Fatalf("volume delete fail %d", rec.Code)
	}
	assertAudit(t, "volume.delete", "vol-1", "data", "failed")
}

type finishAuditBackend struct {
	auditBackend
	job store.Job
}

func (b *finishAuditBackend) FinishJob(_ context.Context, _, _ string, res store.JobResult) error {
	b.job.Status = res.Status
	return nil
}

func (b *finishAuditBackend) GetJob(context.Context, string) (store.Job, error) {
	return b.job, nil
}

func TestBackupAndRestoreFinishAreAudited(t *testing.T) {
	backend := &finishAuditBackend{
		auditBackend: auditBackend{app: store.Application{ID: "app-1", Name: "hello-app"}},
		job:          store.Job{ID: "job-1", ApplicationID: "app-1", Type: "backup"},
	}
	srv := New(backend, "agent-secret").Routes()
	post := func(status string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/agent/jobs/job-1/result", strings.NewReader(`{"status":"`+status+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer agent-secret")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("result %d %s", rec.Code, rec.Body.String())
		}
	}

	post("succeeded")
	if len(backend.records) != 1 || backend.records[0].action != "backup.finish" || backend.records[0].targetName != "hello-app" || backend.records[0].result != "succeeded" {
		t.Fatalf("%+v", backend.records)
	}

	backend.job = store.Job{ID: "job-1", Type: "backup"}
	post("failed")
	got := backend.records[len(backend.records)-1]
	if got.action != "backup.finish" || got.targetID != "system" || got.targetName != "system" || got.result != "failed" {
		t.Fatalf("%+v", got)
	}

	backend.job = store.Job{ID: "job-1", ApplicationID: "app-1", Type: "restore"}
	post("failed")
	got = backend.records[len(backend.records)-1]
	if got.action != "restore.finish" || got.targetName != "hello-app" || got.result != "failed" {
		t.Fatalf("%+v", got)
	}
}
