package controlplane

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docker-paas/internal/store"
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
func (stubBackend) StopApplication(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}
func (stubBackend) GetDeployment(context.Context, string) (store.Deployment, error) {
	return store.Deployment{}, store.ErrNotFound
}
func (stubBackend) Logs(context.Context, string) (store.LogView, error) {
	return store.LogView{}, store.ErrNotFound
}
func (stubBackend) Hello(context.Context, store.EngineReport) (store.Environment, error) {
	return store.Environment{Name: "local", RuntimeMode: "standalone", Status: "connected"}, nil
}
func (stubBackend) Heartbeat(context.Context, store.EngineReport) error { return nil }
func (stubBackend) ClaimJob(context.Context) (store.Job, error) {
	return store.Job{}, store.ErrNoJob
}
func (stubBackend) FinishJob(context.Context, string, store.JobResult) error { return nil }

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
