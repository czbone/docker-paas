package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecuteRefusesChangeUnlessStandalone(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		state   string
		infoErr error
		want    string
		enter   bool
	}{
		{name: "swarm deploy", kind: "deploy", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "pending stop", kind: "stop", state: "pending", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "locked deploy", kind: "deploy", state: "locked", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "error stop", kind: "stop", state: "error", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "unknown deploy", kind: "deploy", state: "something-else", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "uppercase swarm", kind: "deploy", state: "ACTIVE", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "info failure", kind: "stop", infoErr: errors.New("down"), want: "Docker の実行方式を確認できないため実行しませんでした"},
		{name: "swarm rollback", kind: "rollback", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "standalone deploy enters runner", kind: "deploy", state: "inactive", want: "コンテナ名が不正なため実行しませんでした", enter: true},
		{name: "standalone rollback rejects a bad image", kind: "rollback", state: "inactive", want: "戻すイメージが不正なため実行しませんでした", enter: true},
		{name: "standalone stop enters runner", kind: "stop", state: "", want: "コンテナ名が不正なため停止しませんでした", enter: true},
		{name: "swarm delete", kind: "delete", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "standalone delete rejects an empty application", kind: "delete", state: "inactive", want: "アプリケーション ID が不正なため削除しませんでした", enter: true},
		{name: "swarm publish", kind: "publish", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "standalone publish rejects a bad image", kind: "publish", state: "inactive", want: "付け替えるイメージが不正なため実行しませんでした", enter: true},
		{name: "swarm configure", kind: "configure", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "standalone configure rejects a bad image", kind: "configure", state: "inactive", want: "付け替えるイメージが不正なため実行しませんでした", enter: true},
		{name: "swarm volume delete", kind: "volume_delete", state: "active", want: "検出した実行方式が standalone ではないため実行しませんでした"},
		{name: "standalone volume delete rejects a bad name", kind: "volume_delete", state: "inactive", want: "Volume 名が不正なため削除しませんでした", enter: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			docker := &gateDocker{state: tt.state, infoErr: tt.infoErr}
			var posted map[string]string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{}`))
					return
				}
				body, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(body, &posted); err != nil {
					t.Errorf("result: %v", err)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer srv.Close()
			agent := &Agent{
				client: newControlClient(srv.URL, "token"),
				docker: docker,
				runner: &Runner{
					Engine:  docker,
					WorkDir: t.TempDir(),
					Clone: func(context.Context, string, string, string) error {
						t.Error("clone was called")
						return errors.New("clone")
					},
				},
			}
			agent.execute(context.Background(), &remoteJob{
				ID:      "job-1",
				Type:    tt.kind,
				Payload: []byte(`{}`),
			})
			if posted["status"] != "failed" || posted["error"] != tt.want || posted["observed_status"] != "" {
				t.Fatalf("result %+v", posted)
			}
			if docker.callsContain("build", "image", "remove", "run", "logs") {
				t.Fatalf("mutation calls %v", docker.calls)
			}
			if tt.enter && !docker.sawInfo {
				t.Fatal("info was not read")
			}
		})
	}
}

func TestHeartbeatListsWhenSwarm(t *testing.T) {
	eng := &swarmReadDocker{}
	var swarm string
	var listed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SwarmState string            `json:"swarm_state"`
			Containers *[]map[string]any `json:"containers"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		swarm = body.SwarmState
		listed = body.Containers != nil
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	(&Agent{client: newControlClient(srv.URL, "token"), docker: eng}).heartbeat(context.Background())
	if swarm != "active" || !listed || eng.lists != 1 {
		t.Fatalf("swarm %q listed %v lists %d", swarm, listed, eng.lists)
	}
}

type swarmReadDocker struct {
	lists int
}

func (d *swarmReadDocker) Info(context.Context) (EngineInfo, error) {
	return EngineInfo{Version: "27.0.0", SwarmState: "active"}, nil
}

func (d *swarmReadDocker) ListManaged(context.Context) ([]Observation, error) {
	d.lists++
	return []Observation{{Name: "docker-paas-app-app", ID: "cid", Status: "running", ApplicationID: "app"}}, nil
}

type gateDocker struct {
	state   string
	infoErr error
	sawInfo bool
	calls   []string
}

func (d *gateDocker) Info(context.Context) (EngineInfo, error) {
	d.sawInfo = true
	if d.infoErr != nil {
		return EngineInfo{}, d.infoErr
	}
	return EngineInfo{SwarmState: d.state}, nil
}

func (d *gateDocker) ListManaged(context.Context) ([]Observation, error) {
	d.calls = append(d.calls, "list")
	return nil, nil
}

func (d *gateDocker) BuildImage(context.Context, string, string, string) (string, error) {
	d.calls = append(d.calls, "build")
	return "", errors.New("build")
}

func (d *gateDocker) RemoveContainer(context.Context, string, string) error {
	d.calls = append(d.calls, "remove")
	return nil
}

func (d *gateDocker) RunContainer(context.Context, ContainerSpec) (string, error) {
	d.calls = append(d.calls, "run")
	return "", errors.New("run")
}

func (d *gateDocker) RemoveImage(context.Context, string) error {
	d.calls = append(d.calls, "rmi")
	return nil
}

func (d *gateDocker) ImageExists(context.Context, string) (bool, error) {
	d.calls = append(d.calls, "image")
	return false, nil
}

func (d *gateDocker) ContainerLogs(context.Context, string) (string, error) {
	d.calls = append(d.calls, "logs")
	return "", nil
}

func (d *gateDocker) PullImage(context.Context, string) error {
	d.calls = append(d.calls, "pull")
	return nil
}

func (d *gateDocker) TagImage(context.Context, string, string) error {
	d.calls = append(d.calls, "tag")
	return nil
}

func (d *gateDocker) EnsureNetwork(context.Context, string, string) error {
	d.calls = append(d.calls, "network")
	return nil
}

func (d *gateDocker) RemoveNetwork(context.Context, string) error {
	d.calls = append(d.calls, "rmnet")
	return nil
}

func (d *gateDocker) EnsureVolume(context.Context, string, string) error {
	d.calls = append(d.calls, "volume")
	return nil
}

func (d *gateDocker) RemoveVolume(context.Context, string, string) error {
	d.calls = append(d.calls, "rmvol")
	return nil
}

func (d *gateDocker) RemoveAppContainers(context.Context, string) error {
	d.calls = append(d.calls, "remove")
	return nil
}

func (d *gateDocker) callsContain(names ...string) bool {
	seen := map[string]bool{}
	for _, call := range d.calls {
		seen[call] = true
	}
	for _, name := range names {
		if seen[name] {
			return true
		}
	}
	return false
}
