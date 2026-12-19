package controlplane

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"docker-paas/internal/store"
)

type adminHostnameBackend struct {
	stubBackend
	hostnames     []string
	addErr        error
	deleteErr     error
	commitThenErr bool
	blockRestore  bool
	failRestoreDB bool
	dir           string
}

func (b *adminHostnameBackend) UserBySession(context.Context, string) (store.User, error) {
	return store.User{ID: "user", Email: "admin@localhost"}, nil
}

func (b *adminHostnameBackend) ListAdminHostnames(context.Context) ([]string, error) {
	out := append([]string{}, b.hostnames...)
	return out, nil
}

func (b *adminHostnameBackend) AddAdminHostname(_ context.Context, hostname string) ([]string, error) {
	if b.addErr != nil && !b.commitThenErr {
		return nil, b.addErr
	}
	b.hostnames = append(b.hostnames, hostname)
	if b.blockRestore {
		b.sabotageFile()
	}
	if b.commitThenErr {
		return nil, b.addErr
	}
	return append([]string{}, b.hostnames...), nil
}

func (b *adminHostnameBackend) DeleteAdminHostname(_ context.Context, hostname string) error {
	if b.failRestoreDB {
		return errors.New("db restore failed")
	}
	if b.deleteErr != nil && !b.commitThenErr {
		return b.deleteErr
	}
	next := make([]string, 0, len(b.hostnames))
	found := false
	for _, item := range b.hostnames {
		if item == hostname {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return store.ErrNotFound
	}
	b.hostnames = next
	if b.blockRestore {
		b.sabotageFile()
	}
	if b.commitThenErr {
		return b.deleteErr
	}
	return nil
}

func (b *adminHostnameBackend) sabotageFile() {
	path := filepath.Join(b.dir, adminRouteFile)
	_ = os.Remove(path)
	_ = os.Mkdir(path, 0o755)
}

func TestAdminHostnameFileFailureLeavesDatabase(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	backend := &adminHostnameBackend{hostnames: []string{"admin.example.com"}}
	api := New(backend, "agent-secret")
	api.SetProxy(blocker, "letsencrypt", "http://ui:8000")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin-hostnames", strings.NewReader(`{"hostname":"other.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusCreated {
		t.Fatalf("file failure treated as success: %s", rec.Body.String())
	}
	if len(backend.hostnames) != 1 || backend.hostnames[0] != "admin.example.com" {
		t.Fatalf("database changed %+v", backend.hostnames)
	}
}

func TestAdminHostnameDatabaseFailureRestoresFile(t *testing.T) {
	dir := t.TempDir()
	if err := writeAdminRoutes(dir, "http://ui:8000", "letsencrypt", []string{"admin.example.com"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	backend := &adminHostnameBackend{
		hostnames: []string{"admin.example.com"},
		addErr:    store.ErrHostnameInUse,
	}
	api := New(backend, "agent-secret")
	api.SetProxy(dir, "letsencrypt", "http://ui:8000")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin-hostnames", strings.NewReader(`{"hostname":"other.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	after, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("file not restored:\n%s", after)
	}
	if len(backend.hostnames) != 1 || backend.hostnames[0] != "admin.example.com" {
		t.Fatalf("database %+v", backend.hostnames)
	}
}

func TestAdminHostnameRecoveryFailureIsNotSuccess(t *testing.T) {
	dir := t.TempDir()
	if err := writeAdminRoutes(dir, "http://ui:8000", "letsencrypt", []string{"admin.example.com"}); err != nil {
		t.Fatal(err)
	}
	backend := &adminHostnameBackend{
		hostnames:     []string{"admin.example.com"},
		addErr:        errors.New("list after commit failed"),
		commitThenErr: true,
		blockRestore:  true,
		failRestoreDB: true,
		dir:           dir,
	}
	api := New(backend, "agent-secret")
	api.SetProxy(dir, "letsencrypt", "http://ui:8000")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin-hostnames", strings.NewReader(`{"hostname":"other.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusCreated || rec.Code == http.StatusNoContent {
		t.Fatalf("recovery failure treated as success: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestAdminHostnameDeleteDatabaseFailureRestoresFile(t *testing.T) {
	dir := t.TempDir()
	if err := writeAdminRoutes(dir, "http://ui:8000", "letsencrypt", []string{"admin.example.com"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	backend := &adminHostnameBackend{
		hostnames: []string{"admin.example.com"},
		deleteErr: store.ErrNotFound,
	}
	api := New(backend, "agent-secret")
	api.SetProxy(dir, "letsencrypt", "http://ui:8000")
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin-hostnames/admin.example.com", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	after, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("file not restored:\n%s", after)
	}
}
