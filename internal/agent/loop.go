package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"docker-paas/internal/jobspec"
)

type controlClient struct {
	base  string
	token string
	http  *http.Client
}

func newControlClient(base, token string) *controlClient {
	return &controlClient{
		base:  strings.TrimRight(base, "/"),
		token: token,
		http:  &http.Client{Timeout: 60 * time.Second},
	}
}

type remoteJob struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type heartbeatContainer struct {
	Name          string `json:"name"`
	ID            string `json:"id"`
	Status        string `json:"status"`
	Logs          string `json:"logs"`
	ApplicationID string `json:"application_id"`
}

func (c *controlClient) Hello(ctx context.Context, info EngineInfo) error {
	return c.post(ctx, "/api/v1/agent/hello", map[string]string{
		"engine_version": info.Version,
		"swarm_state":    info.SwarmState,
		"swarm_id":       info.SwarmID,
	}, http.StatusOK)
}

func (c *controlClient) Heartbeat(ctx context.Context, info EngineInfo, containers *[]heartbeatContainer) error {
	body := map[string]any{
		"engine_version": info.Version,
		"swarm_state":    info.SwarmState,
		"swarm_id":       info.SwarmID,
	}
	if containers != nil {
		body["containers"] = *containers
	}
	return c.post(ctx, "/api/v1/agent/heartbeat", body, http.StatusNoContent)
}

func (c *controlClient) Claim(ctx context.Context) (*remoteJob, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/agent/jobs", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, responseError(resp)
	}
	var job remoteJob
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		return nil, err
	}
	return &job, nil
}

func (c *controlClient) Result(ctx context.Context, jobID string, result Result) error {
	return c.post(ctx, "/api/v1/agent/jobs/"+url.PathEscape(jobID)+"/result", map[string]string{
		"status":          result.Status,
		"error":           result.Error,
		"container_id":    result.ContainerID,
		"image_ref":       result.ImageRef,
		"logs":            result.Logs,
		"observed_status": result.ObservedStatus,
	}, http.StatusNoContent)
}

func (c *controlClient) post(ctx context.Context, path string, payload any, want int) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodPost, path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		return responseError(resp)
	}
	return nil
}

func (c *controlClient) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

func responseError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return fmt.Errorf("control plane %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
}

// Agent polls the control plane and executes Docker work.
type Agent struct {
	client *controlClient
	docker *Docker
	runner *Runner
}

// New assembles an agent.
func New(controlURL, token, socket, workDir string) *Agent {
	docker := NewDocker(socket)
	return &Agent{
		client: newControlClient(controlURL, token),
		docker: docker,
		runner: &Runner{Engine: docker, WorkDir: workDir},
	}
}

// Run reports Docker state and executes jobs until the context is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	var hb sync.Mutex
	go a.heartbeatLoop(ctx, &hb)
	for {
		if ctx.Err() != nil {
			return nil
		}
		info, err := a.docker.Info(ctx)
		if err != nil {
			log.Printf("Docker の情報を取得できません: %v", err)
			if !sleep(ctx, 3*time.Second) {
				return nil
			}
			continue
		}
		if err := a.client.Hello(ctx, info); err != nil {
			log.Printf("control plane への接続に失敗しました: %v", err)
			if !sleep(ctx, 3*time.Second) {
				return nil
			}
			continue
		}
		break
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		job, err := a.client.Claim(ctx)
		if err != nil {
			log.Printf("ジョブの取得に失敗しました: %v", err)
			if !sleep(ctx, 3*time.Second) {
				return nil
			}
			continue
		}
		if job == nil {
			if !sleep(ctx, 3*time.Second) {
				return nil
			}
			continue
		}
		a.execute(ctx, job)
	}
}

func (a *Agent) heartbeatLoop(ctx context.Context, mu *sync.Mutex) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !mu.TryLock() {
				continue
			}
			a.heartbeat(ctx)
			mu.Unlock()
		}
	}
}

func (a *Agent) heartbeat(ctx context.Context) {
	info, err := a.docker.Info(ctx)
	if err != nil {
		log.Printf("heartbeat: Docker の情報を取得できません: %v", err)
		return
	}
	var containers *[]heartbeatContainer
	listed, err := a.docker.ListManaged(ctx)
	if err != nil {
		log.Printf("heartbeat: コンテナ一覧を取得できません: %v", err)
	} else {
		items := make([]heartbeatContainer, 0, len(listed))
		for _, item := range listed {
			items = append(items, heartbeatContainer{
				Name:          item.Name,
				ID:            item.ID,
				Status:        item.Status,
				Logs:          tailText(item.Logs, 8000),
				ApplicationID: item.ApplicationID,
			})
		}
		containers = &items
	}
	if err := a.client.Heartbeat(ctx, info, containers); err != nil {
		log.Printf("heartbeat に失敗しました: %v", err)
	}
}

func (a *Agent) execute(ctx context.Context, job *remoteJob) {
	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	result := Result{Status: "failed", Error: "未対応のジョブです"}
	switch job.Type {
	case "deploy":
		var payload jobspec.Deploy
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			result = failedResult("ジョブの内容を読めませんでした", "")
		} else {
			result = a.runner.Deploy(jobCtx, payload)
		}
	case "stop":
		var payload jobspec.Stop
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			result = failedResult("ジョブの内容を読めませんでした", "")
		} else {
			result = a.runner.Stop(jobCtx, payload)
		}
	}
	if err := a.client.Result(jobCtx, job.ID, result); err != nil {
		log.Printf("結果の報告に失敗しました: %v", err)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
