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

func TestSplitPullRefDefaultsLatest(t *testing.T) {
	name, tag := splitPullRef("nginx")
	if name != "nginx" || tag != "latest" {
		t.Fatalf("%s %s", name, tag)
	}
	name, tag = splitPullRef("nginx:1")
	if name != "nginx" || tag != "1" {
		t.Fatalf("%s %s", name, tag)
	}
	name, tag = splitPullRef("localhost:5000/app")
	if name != "localhost:5000/app" || tag != "latest" {
		t.Fatalf("%s %s", name, tag)
	}
	name, tag = splitPullRef("nginx@sha256:abc")
	if name != "nginx@sha256:abc" || tag != "" {
		t.Fatalf("%s %s", name, tag)
	}
}

func TestPullImageRequestsLatestWhenTagMissing(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		query = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"status":"Status: Image is up to date for nginx:latest"}` + "\n"))
	}))
	defer srv.Close()
	if err := testDocker(srv).PullImage(context.Background(), "nginx"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(query, "fromImage=nginx") || !strings.Contains(query, "tag=latest") {
		t.Fatalf("query %s", query)
	}
}

func TestPullImageReadsFullStream(t *testing.T) {
	var body strings.Builder
	for i := 0; i < 400; i++ {
		body.WriteString(`{"status":"Downloading","progressDetail":{"current":1},"id":"layer"}` + "\n")
		body.WriteString(strings.Repeat(" ", 32<<10))
	}
	body.WriteString(`{"status":"Status: Downloaded newer image for nginx:latest"}` + "\n")
	if body.Len() <= 8<<20 {
		t.Fatalf("stream is only %d bytes", body.Len())
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		if r.Method != http.MethodPost || !strings.Contains(r.URL.Path, "/images/create") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body.String()))
	}))
	defer srv.Close()
	if err := testDocker(srv).PullImage(context.Background(), "nginx:latest"); err != nil {
		t.Fatal(err)
	}
}

func TestPullImageFailsOnStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		_, _ = w.Write([]byte(`{"status":"Pulling from library/missing"}` + "\n" + `{"errorDetail":{"message":"manifest unknown"},"error":"manifest unknown"}` + "\n"))
	}))
	defer srv.Close()
	err := testDocker(srv).PullImage(context.Background(), "missing:latest")
	if err == nil || !strings.Contains(err.Error(), "manifest unknown") {
		t.Fatalf("error %v", err)
	}
}

func TestPullImageTimesOut(t *testing.T) {
	previous := pullTimeout
	pullTimeout = 200 * time.Millisecond
	t.Cleanup(func() { pullTimeout = previous })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	start := time.Now()
	err := testDocker(srv).PullImage(context.Background(), "mysql:latest")
	if err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("call took %s", time.Since(start))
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

func TestTagImagePostsRepoAndTag(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		path = r.URL.Path
		query = r.URL.RawQuery
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	target := "docker-paas/app-11111111-1111-4111-8111-111111111111-web:22222222-2222-4222-8222-222222222222"
	if err := testDocker(srv).TagImage(context.Background(), "nginx", target); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, "/images/nginx/tag") {
		t.Fatalf("path %s", path)
	}
	if !strings.Contains(query, "repo=docker-paas%2Fapp-11111111-1111-4111-8111-111111111111-web") || !strings.Contains(query, "tag=22222222-2222-4222-8222-222222222222") {
		t.Fatalf("query %s", query)
	}
}

func TestRunContainerOmitsAliasesOnDefaultBridge(t *testing.T) {
	var created map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"ApiVersion": "1.44"})
			return
		}
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/containers/create") {
			if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
				t.Errorf("decode: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": "cid"})
			return
		}
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	_, err := testDocker(srv).RunContainer(context.Background(), ContainerSpec{
		Name:     "docker-paas-app-app",
		Image:    "nginx",
		Networks: []string{"docker-paas-net-app", "bridge"},
		Aliases:  []string{"service1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	networking, _ := created["NetworkingConfig"].(map[string]any)
	endpoints, _ := networking["EndpointsConfig"].(map[string]any)
	internal, _ := endpoints["docker-paas-net-app"].(map[string]any)
	bridge, _ := endpoints["bridge"].(map[string]any)
	if _, ok := internal["Aliases"]; !ok {
		t.Fatalf("internal endpoint %+v", internal)
	}
	if _, ok := bridge["Aliases"]; ok {
		t.Fatalf("bridge endpoint %+v", bridge)
	}
}

func testDocker(srv *httptest.Server) *Docker {
	docker := NewDocker("unused")
	docker.baseURL = srv.URL
	docker.client = srv.Client()
	return docker
}
