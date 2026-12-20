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
	"docker-paas/internal/runtime"
	"docker-paas/internal/store"
)

type storeBackupConfig = store.BackupConfig

type controlClient struct {
	base  string
	token string
	http  *http.Client
}

// pollInterval is the wait before Hello or a job claim is repeated.
// heartbeatInterval is the Heartbeat period.
// Tests may shorten them.
var (
	pollInterval      = 3 * time.Second
	heartbeatInterval = 10 * time.Second
)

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
	Health        string `json:"health"`
	Logs          string `json:"logs"`
	ApplicationID string `json:"application_id"`
	Service       string `json:"service,omitempty"`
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

func (c *controlClient) BackupConfig(ctx context.Context, jobID string) (storeBackupConfig, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/agent/jobs/"+url.PathEscape(jobID)+"/backup-config", nil)
	if err != nil {
		return storeBackupConfig{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return storeBackupConfig{}, responseError(resp)
	}
	var cfg storeBackupConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return storeBackupConfig{}, err
	}
	return cfg, nil
}

func (c *controlClient) RuntimeConfig(ctx context.Context, jobID string) (RuntimeConfig, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/agent/jobs/"+url.PathEscape(jobID)+"/runtime-config", nil)
	if err != nil {
		return RuntimeConfig{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RuntimeConfig{}, responseError(resp)
	}
	var cfg RuntimeConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return RuntimeConfig{}, err
	}
	return cfg, nil
}

func (c *controlClient) Result(ctx context.Context, jobID string, result Result) error {
	body := map[string]any{
		"status":          result.Status,
		"error":           result.Error,
		"container_id":    result.ContainerID,
		"image_ref":       result.ImageRef,
		"logs":            result.Logs,
		"observed_status": result.ObservedStatus,
	}
	if len(result.ImageRefs) > 0 {
		body["image_refs"] = result.ImageRefs
	}
	if len(result.ComposeRuntime) > 0 {
		body["compose_runtime"] = result.ComposeRuntime
	}
	if result.ResticSnapshotID != "" {
		body["restic_snapshot_id"] = result.ResticSnapshotID
	}
	if len(result.Warnings) > 0 {
		body["warnings"] = result.Warnings
	}
	if result.RestorePhase != "" {
		body["restore_phase"] = result.RestorePhase
	}
	if len(result.Units) > 0 {
		body["units"] = result.Units
	}
	if len(result.SnapshotPayload) > 0 {
		body["snapshot_payload"] = json.RawMessage(result.SnapshotPayload)
	}
	return c.post(ctx, "/api/v1/agent/jobs/"+url.PathEscape(jobID)+"/result", body, http.StatusNoContent)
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

type engineClient interface {
	Info(ctx context.Context) (EngineInfo, error)
	ListManaged(ctx context.Context) ([]Observation, error)
}

// Agent polls the control plane and executes Docker work.
type Agent struct {
	client *controlClient
	docker engineClient
	engine *Docker
	runner *Runner
}

// New assembles an agent.
func New(controlURL, token, socket, workDir string) *Agent {
	docker := NewDocker(socket)
	return &Agent{
		client: newControlClient(controlURL, token),
		docker: docker,
		engine: docker,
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
			if !sleep(ctx, pollInterval) {
				return nil
			}
			continue
		}
		if err := a.client.Hello(ctx, info); err != nil {
			log.Printf("control plane への接続に失敗しました: %v", err)
			if !sleep(ctx, pollInterval) {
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
			if !sleep(ctx, pollInterval) {
				return nil
			}
			continue
		}
		if job == nil {
			if !sleep(ctx, pollInterval) {
				return nil
			}
			continue
		}
		a.execute(ctx, job)
	}
}

func (a *Agent) heartbeatLoop(ctx context.Context, mu *sync.Mutex) {
	ticker := time.NewTicker(heartbeatInterval)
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
				Health:        item.Health,
				Logs:          tailText(item.Logs, 8000),
				ApplicationID: item.ApplicationID,
				Service:       item.Service,
			})
		}
		containers = &items
	}
	if err := a.client.Heartbeat(ctx, info, containers); err != nil {
		log.Printf("heartbeat に失敗しました: %v", err)
	}
}

func (a *Agent) refuseChange(ctx context.Context) (Result, bool) {
	info, err := a.docker.Info(ctx)
	if err != nil {
		return failedResult("Docker の実行方式を確認できないため実行しませんでした", ""), true
	}
	if runtime.Detect(info.SwarmState) != "standalone" {
		return failedResult("検出した実行方式が standalone ではないため実行しませんでした", ""), true
	}
	return Result{}, false
}

func (a *Agent) execute(ctx context.Context, job *remoteJob) {
	timeout := jobTimeout
	if job.Type == "backup" || job.Type == "restore" {
		timeout = backupTimeout
	}
	jobCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result := Result{Status: "failed", Error: "未対応のジョブです"}
	switch job.Type {
	case "deploy", "rollback", "stop", "delete", "publish", "configure", "volume_delete", "backup", "restore":
		if refused, blocked := a.refuseChange(jobCtx); blocked {
			result = refused
			break
		}
		switch job.Type {
		case "deploy":
			var payload jobspec.Deploy
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else if cfg, err := a.client.RuntimeConfig(jobCtx, job.ID); err != nil {
				result = failedResult("実行用の設定を取得できませんでした", "")
			} else {
				a.runner.Runtime = cfg
				result = a.runner.Deploy(jobCtx, payload)
			}
		case "rollback":
			var payload jobspec.Rollback
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else if cfg, err := a.client.RuntimeConfig(jobCtx, job.ID); err != nil {
				result = failedResult("実行用の設定を取得できませんでした", "")
			} else {
				a.runner.Runtime = cfg
				result = a.runner.Rollback(jobCtx, payload)
			}
		case "delete":
			var payload jobspec.Delete
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else {
				result = a.runner.Delete(jobCtx, payload)
			}
		case "publish":
			var payload jobspec.Publish
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else if cfg, err := a.client.RuntimeConfig(jobCtx, job.ID); err != nil {
				result = failedResult("実行用の設定を取得できませんでした", "")
			} else {
				a.runner.Runtime = cfg
				result = a.runner.Publish(jobCtx, payload)
			}
		case "configure":
			var payload jobspec.Configure
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else if cfg, err := a.client.RuntimeConfig(jobCtx, job.ID); err != nil {
				result = failedResult("実行用の設定を取得できませんでした", "")
			} else {
				a.runner.Runtime = cfg
				result = a.runner.Configure(jobCtx, payload)
			}
		case "volume_delete":
			var payload jobspec.VolumeDelete
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else {
				result = a.runner.DeleteVolume(jobCtx, payload)
			}
		case "backup":
			var payload jobspec.Backup
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else {
				result = a.Backup(jobCtx, job.ID, payload)
			}
		case "restore":
			var payload jobspec.Restore
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else {
				result = a.Restore(jobCtx, job.ID, payload)
			}
		default:
			var payload jobspec.Stop
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				result = failedResult("ジョブの内容を読めませんでした", "")
			} else {
				result = a.runner.Stop(jobCtx, payload)
			}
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
