package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOwnsContainer(t *testing.T) {
	labels := map[string]string{
		"docker-paas.managed":        "true",
		"docker-paas.application-id": "app",
	}
	if !ownsContainer("app", labels) {
		t.Fatal("owned container was rejected")
	}
	if ownsContainer("other", labels) {
		t.Fatal("different application was accepted")
	}
	labels["docker-paas.managed"] = "false"
	if ownsContainer("app", labels) {
		t.Fatal("unmanaged container was accepted")
	}
}

func TestRemoveContainerRequiresLabels(t *testing.T) {
	deleted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
		case strings.HasSuffix(r.URL.Path, "/json"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Name": "/docker-paas-app-app",
				"Config": map[string]any{
					"Labels": map[string]string{
						"docker-paas.managed":        "true",
						"docker-paas.application-id": "someone-else",
					},
				},
			})
		case r.Method == http.MethodDelete:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	docker := testDocker(srv)
	err := docker.RemoveContainer(context.Background(), "docker-paas-app-app", "app")
	if err == nil {
		t.Fatal("expected ownership failure")
	}
	if deleted {
		t.Fatal("container was deleted")
	}
}

func TestRemoveContainerDeletesOwnedContainer(t *testing.T) {
	deleted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
		case strings.HasSuffix(r.URL.Path, "/json"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Name": "/docker-paas-app-app",
				"Config": map[string]any{
					"Labels": map[string]string{
						"docker-paas.managed":        "true",
						"docker-paas.application-id": "app",
					},
				},
			})
		case r.Method == http.MethodDelete:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	if err := testDocker(srv).RemoveContainer(context.Background(), "docker-paas-app-app", "app"); err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("owned container was not deleted")
	}
}

func TestRemoveContainerMissingIsSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	if err := testDocker(srv).RemoveContainer(context.Background(), "docker-paas-app-app", "app"); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveImageTreatsMissingAsSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/images/"):
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	if err := testDocker(srv).RemoveImage(context.Background(), "docker-paas/app-missing:tag"); err != nil {
		t.Fatal(err)
	}
}

func TestListManagedReadsHealthStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.52"})
		case strings.Contains(r.URL.Path, "/containers/json"):
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"Id":     "healthy-id",
					"Names":  []string{"/docker-paas-app-one"},
					"State":  "running",
					"Health": map[string]any{"Status": "healthy", "FailingStreak": 0},
					"Labels": map[string]string{"docker-paas.application-id": "one"},
				},
				{
					"Id":     "plain-id",
					"Names":  []string{"/docker-paas-app-two"},
					"State":  "running",
					"Labels": map[string]string{"docker-paas.application-id": "two"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	listed, err := testDocker(srv).ListManaged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Health != "healthy" || listed[0].Status != "running" || listed[1].Health != "" {
		t.Fatalf("%+v", listed)
	}
}

func TestInfoReturnsWhenContextEnds(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := testDocker(srv).Info(ctx)
	if err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("call took %s", time.Since(start))
	}
	select {
	case <-started:
	default:
		t.Fatal("request did not reach the server")
	}
}

func TestBuildImageRejectsOversizedContext(t *testing.T) {
	previous := maxBuildContext
	maxBuildContext = 32
	t.Cleanup(func() { maxBuildContext = previous })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "payload"), []byte(strings.Repeat("a", 64)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := (&Docker{}).BuildImage(context.Background(), dir, "Dockerfile", "app:test")
	if err == nil || !strings.Contains(err.Error(), "ビルドコンテキストが大きすぎます") {
		t.Fatalf("error %v", err)
	}
}

func testDocker(srv *httptest.Server) *Docker {
	docker := NewDocker("unused")
	docker.baseURL = srv.URL
	docker.client = srv.Client()
	return docker
}
