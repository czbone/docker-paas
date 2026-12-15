package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestControlClientMatchesProtocol(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotMethod, gotAuth string
	var gotBody map[string]any
	status := http.StatusOK
	response := `{"id":"env"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		code := status
		payload := response
		gotPath = r.URL.Path
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotBody = nil
		if len(body) > 0 {
			if err := json.Unmarshal(body, &gotBody); err != nil {
				mu.Unlock()
				t.Errorf("body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	client := newControlClient(srv.URL, "shared-token")
	if client.http.Timeout != 60*time.Second {
		t.Fatalf("timeout %s", client.http.Timeout)
	}
	info := EngineInfo{Version: "27.0.0", SwarmState: "inactive", SwarmID: "swarm-1"}
	if err := client.Hello(context.Background(), info); err != nil {
		t.Fatal(err)
	}
	method, path, auth, body := requestSnapshot(&mu, &gotMethod, &gotPath, &gotAuth, &gotBody)
	assertRequest(t, method, path, auth, http.MethodPost, "/api/v1/agent/hello")
	if !sameKeys(mapKeys(body), "engine_version", "swarm_state", "swarm_id") {
		t.Fatalf("hello keys %v", mapKeys(body))
	}
	if body["engine_version"] != info.Version || body["swarm_state"] != info.SwarmState || body["swarm_id"] != info.SwarmID {
		t.Fatalf("hello %+v", body)
	}

	mu.Lock()
	status = http.StatusNoContent
	response = ""
	mu.Unlock()
	if err := client.Heartbeat(context.Background(), info, nil); err != nil {
		t.Fatal(err)
	}
	method, path, auth, body = requestSnapshot(&mu, &gotMethod, &gotPath, &gotAuth, &gotBody)
	assertRequest(t, method, path, auth, http.MethodPost, "/api/v1/agent/heartbeat")
	if _, ok := body["containers"]; ok {
		t.Fatalf("omitted containers were sent: %+v", body)
	}

	items := []heartbeatContainer{{
		Name:          "docker-paas-app-app",
		ID:            "cid",
		Status:        "running",
		Logs:          "tail",
		ApplicationID: "app",
	}}
	if err := client.Heartbeat(context.Background(), info, &items); err != nil {
		t.Fatal(err)
	}
	_, _, _, body = requestSnapshot(&mu, &gotMethod, &gotPath, &gotAuth, &gotBody)
	raw, ok := body["containers"].([]any)
	if !ok || len(raw) != 1 {
		t.Fatalf("containers %#v", body["containers"])
	}
	item := raw[0].(map[string]any)
	if item["name"] != "docker-paas-app-app" || item["id"] != "cid" || item["status"] != "running" || item["logs"] != "tail" || item["application_id"] != "app" {
		t.Fatalf("%+v", item)
	}

	job, err := client.Claim(context.Background())
	if err != nil || job != nil {
		t.Fatalf("job %#v err %v", job, err)
	}
	method, path, auth, _ = requestSnapshot(&mu, &gotMethod, &gotPath, &gotAuth, &gotBody)
	assertRequest(t, method, path, auth, http.MethodGet, "/api/v1/agent/jobs")

	mu.Lock()
	status = http.StatusOK
	response = `{"id":"job-1","type":"deploy","payload":{"application_id":"app"}}`
	mu.Unlock()
	job, err = client.Claim(context.Background())
	if err != nil || job == nil || job.ID != "job-1" || job.Type != "deploy" || len(job.Payload) == 0 {
		t.Fatalf("job %#v err %v", job, err)
	}

	mu.Lock()
	status = http.StatusNoContent
	response = ""
	mu.Unlock()
	err = client.Result(context.Background(), "job-1", Result{
		Status:         "failed",
		Error:          "boom",
		ContainerID:    "cid",
		ImageRef:       "img",
		Logs:           "log",
		ObservedStatus: "missing",
	})
	if err != nil {
		t.Fatal(err)
	}
	method, path, auth, body = requestSnapshot(&mu, &gotMethod, &gotPath, &gotAuth, &gotBody)
	assertRequest(t, method, path, auth, http.MethodPost, "/api/v1/agent/jobs/job-1/result")
	for _, key := range []string{"status", "error", "container_id", "image_ref", "logs", "observed_status"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing %s in %+v", key, body)
		}
	}
	if body["status"] != "failed" || body["observed_status"] != "missing" {
		t.Fatalf("%+v", body)
	}
}

func TestExecuteReportsUnsupportedAndUnreadable(t *testing.T) {
	var mu sync.Mutex
	var results []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		mu.Lock()
		results = append(results, body)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	a := &Agent{
		client: newControlClient(srv.URL, "shared-token"),
		docker: &gateDocker{state: "inactive"},
		runner: &Runner{},
	}
	ctx := context.Background()
	a.execute(ctx, &remoteJob{ID: "job-1", Type: "restart", Payload: []byte(`{}`)})
	a.execute(ctx, &remoteJob{ID: "job-2", Type: "deploy", Payload: []byte(`{`)})
	a.execute(ctx, &remoteJob{ID: "job-3", Type: "stop", Payload: []byte(`{`)})

	mu.Lock()
	defer mu.Unlock()
	if len(results) != 3 {
		t.Fatalf("results %d", len(results))
	}
	if results[0]["status"] != "failed" || results[0]["error"] != "未対応のジョブです" {
		t.Fatalf("unsupported %+v", results[0])
	}
	if results[1]["status"] != "failed" || results[1]["error"] != "ジョブの内容を読めませんでした" {
		t.Fatalf("deploy %+v", results[1])
	}
	if results[2]["status"] != "failed" || results[2]["error"] != "ジョブの内容を読めませんでした" {
		t.Fatalf("stop %+v", results[2])
	}
}

func TestRunRetriesHelloThenClaims(t *testing.T) {
	prevPoll, prevBeat := pollInterval, heartbeatInterval
	pollInterval = 15 * time.Millisecond
	heartbeatInterval = time.Hour
	t.Cleanup(func() {
		pollInterval = prevPoll
		heartbeatInterval = prevBeat
	})

	eng := &scriptEngine{failInfo: 2}
	var mu sync.Mutex
	hellos, claims, results := 0, 0, 0
	helloTooEarly := false
	done := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/api/v1/agent/hello":
			mu.Lock()
			hellos++
			n := hellos
			if eng.infoCalls() < 3 {
				helloTooEarly = true
			}
			mu.Unlock()
			if n == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/agent/jobs":
			mu.Lock()
			claims++
			n := claims
			mu.Unlock()
			switch n {
			case 1:
				w.WriteHeader(http.StatusInternalServerError)
			case 2:
				w.WriteHeader(http.StatusNoContent)
			default:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"id":"job-1","type":"unknown","payload":{}}`))
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/result"):
			mu.Lock()
			results++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			once.Do(func() { close(done) })
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	go func() {
		_ = (&Agent{
			client: newControlClient(srv.URL, "secret"),
			docker: eng,
			runner: &Runner{},
		}).Run(ctx)
		close(finished)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a job result")
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("run did not stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if helloTooEarly || hellos < 2 || claims < 3 || results < 1 {
		t.Fatalf("early %v hellos %d claims %d results %d", helloTooEarly, hellos, claims, results)
	}
}

func TestHeartbeatOmitsContainersWhenListFails(t *testing.T) {
	prevPoll, prevBeat := pollInterval, heartbeatInterval
	pollInterval = time.Hour
	heartbeatInterval = 15 * time.Millisecond
	t.Cleanup(func() {
		pollInterval = prevPoll
		heartbeatInterval = prevBeat
	})

	eng := &scriptEngine{}
	var mu sync.Mutex
	var omitted, truncated bool
	var stopping bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/heartbeat" {
			if r.URL.Path == "/api/v1/agent/jobs" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			mu.Lock()
			done := stopping || r.Context().Err() != nil
			mu.Unlock()
			if !done {
				t.Errorf("decode: %v", err)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		raw, ok := body["containers"]
		if !ok {
			omitted = true
		} else {
			var items []heartbeatContainer
			if err := json.Unmarshal(raw, &items); err != nil {
				t.Errorf("containers: %v", err)
			} else if len(items) == 1 && !strings.Contains(items[0].Logs, "HEAD") && len([]rune(items[0].Logs)) == 8000 {
				truncated = true
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		_ = (&Agent{
			client: newControlClient(srv.URL, "secret"),
			docker: eng,
			runner: &Runner{},
		}).Run(ctx)
		close(finished)
	}()
	defer func() {
		mu.Lock()
		stopping = true
		mu.Unlock()
		cancel()
		<-finished
	}()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ready := omitted && truncated
		mu.Unlock()
		if ready {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("omitted %v truncated %v", omitted, truncated)
}

type scriptEngine struct {
	mu       sync.Mutex
	failInfo int
	infos    int
	lists    int
	swarm    string
}

func (e *scriptEngine) Info(context.Context) (EngineInfo, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.infos++
	if e.infos <= e.failInfo {
		return EngineInfo{}, errors.New("docker")
	}
	state := e.swarm
	if state == "" {
		state = "inactive"
	}
	return EngineInfo{Version: "27.0.0", SwarmState: state, SwarmID: "swarm-1"}, nil
}

func (e *scriptEngine) infoCalls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.infos
}

func (e *scriptEngine) ListManaged(context.Context) ([]Observation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lists++
	if e.lists == 1 {
		return nil, errors.New("list")
	}
	return []Observation{{
		Name:          "docker-paas-app-app",
		ID:            "cid",
		Status:        "running",
		Logs:          "HEAD" + strings.Repeat("あ", 8000),
		ApplicationID: "app",
	}}, nil
}

func requestSnapshot(mu *sync.Mutex, method, path, auth *string, body *map[string]any) (string, string, string, map[string]any) {
	mu.Lock()
	defer mu.Unlock()
	return *method, *path, *auth, *body
}

func assertRequest(t *testing.T, method, path, auth, wantMethod, wantPath string) {
	t.Helper()
	if method != wantMethod || path != wantPath || auth != "Bearer shared-token" {
		t.Fatalf("%s %s auth %q", method, path, auth)
	}
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func sameKeys(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, key := range got {
		seen[key] = true
	}
	for _, key := range want {
		if !seen[key] {
			return false
		}
	}
	return true
}
