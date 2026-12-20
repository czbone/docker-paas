package controlplane

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

type backupHTTPBackend struct {
	stubBackend
	dest store.BackupDestination
}

func (b backupHTTPBackend) UserBySession(context.Context, string) (store.User, error) {
	return store.User{ID: "user", Email: "admin@localhost"}, nil
}

func (b backupHTTPBackend) GetBackupDestination(context.Context) (store.BackupDestination, error) {
	return b.dest, nil
}

func (b backupHTTPBackend) ListBackupSnapshots(context.Context, string) ([]store.BackupSnapshot, error) {
	return []store.BackupSnapshot{{
		ID: "snap", Kind: "system", ApplicationName: "system", Mode: "hot", Status: "succeeded",
		Warnings: []string{}, Units: []string{"system"},
	}}, nil
}

func TestBackupDestinationHidesSecrets(t *testing.T) {
	api := New(backupHTTPBackend{dest: store.BackupDestination{
		Endpoint: "https://s3.example.com", Bucket: "paas-backup", Region: "us-east-1", Configured: true,
	}}, "agent-secret")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/backup-destination", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"access_key", "secret_key", "restic_password", "AKIA"} {
		if strings.Contains(body, secret) {
			t.Fatalf("leaked %s in %s", secret, body)
		}
	}
	var dest store.BackupDestination
	if err := json.Unmarshal(rec.Body.Bytes(), &dest); err != nil {
		t.Fatal(err)
	}
	if !dest.Configured || dest.Bucket != "paas-backup" {
		t.Fatalf("%+v", dest)
	}
}

type failingTester struct{}

func (failingTester) Test(context.Context, validate.DestinationInput) error {
	return store.ErrInvalid
}

func TestBackupDestinationTestFailureDoesNotConfirm(t *testing.T) {
	backend := &confirmSpy{pending: validate.DestinationInput{Endpoint: "https://s3.example.com", Bucket: "paas-backup"}}
	api := New(backend, "agent-secret")
	api.SetBackupTester(failingTester{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/backup-destination/test", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "ok"})
	rec := httptest.NewRecorder()
	api.Routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("failed test confirmed: %s", rec.Body.String())
	}
	if backend.confirmed {
		t.Fatal("destination confirmed after failed test")
	}
}

type confirmSpy struct {
	stubBackend
	pending   validate.DestinationInput
	confirmed bool
}

func (b *confirmSpy) UserBySession(context.Context, string) (store.User, error) {
	return store.User{ID: "user", Email: "admin@localhost"}, nil
}

func (b *confirmSpy) PendingBackupSecrets(context.Context) (validate.DestinationInput, error) {
	return b.pending, nil
}

func (b *confirmSpy) ConfirmBackupDestination(context.Context) (store.BackupDestination, error) {
	b.confirmed = true
	return store.BackupDestination{Configured: true}, nil
}
