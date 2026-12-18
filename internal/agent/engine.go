package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"docker-paas/internal/runtime"
)

const apiTimeout = 30 * time.Second

// pullTimeout is the Compose image pull limit. Tests may lower it.
var pullTimeout = 5 * time.Minute

// maxBuildContext is the largest build context. Tests may lower it.
var maxBuildContext = 256 << 20

const maxBuildLog = 64 << 10

// EngineInfo, Observation, and ContainerSpec are the runtime adapter values.
type (
	EngineInfo    = runtime.EngineInfo
	Observation   = runtime.Observation
	ContainerSpec = runtime.ContainerSpec
)

var (
	_ runtime.Reader     = (*Docker)(nil)
	_ runtime.Standalone = (*Docker)(nil)
)

// Docker talks to the local Docker Engine over its Unix socket.
type Docker struct {
	socket     string
	client     *http.Client
	mu         sync.Mutex
	apiVersion string
	baseURL    string
}

// NewDocker returns a client for the given socket path.
func NewDocker(socket string) *Docker {
	d := &Docker{socket: socket}
	d.client = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", d.socket)
		},
	}}
	return d
}

func (d *Docker) ensureVersion(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.apiVersion != "" {
		return nil
	}
	resp, err := d.roundTrip(ctx, http.MethodGet, "/version", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	var body struct {
		APIVersion string `json:"ApiVersion"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	if body.APIVersion == "" {
		return fmt.Errorf("docker api version が空です")
	}
	d.apiVersion = "v" + strings.TrimPrefix(body.APIVersion, "v")
	return nil
}

func (d *Docker) do(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	if err := d.ensureVersion(ctx); err != nil {
		return nil, err
	}
	d.mu.Lock()
	version := d.apiVersion
	d.mu.Unlock()
	if !strings.HasPrefix(path, "/v") {
		path = "/" + version + path
	}
	return d.roundTrip(ctx, method, path, body, contentType)
}

func (d *Docker) roundTrip(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	base := d.baseURL
	if base == "" {
		base = "http://docker"
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return d.client.Do(req)
}

// Info reads the engine version and Swarm state.
func (d *Docker) Info(ctx context.Context) (EngineInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/info", nil, "")
	if err != nil {
		return EngineInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return EngineInfo{}, readAPIError(resp)
	}
	var body struct {
		ServerVersion string `json:"ServerVersion"`
		Swarm         struct {
			LocalNodeState string `json:"LocalNodeState"`
			Cluster        struct {
				ID string `json:"ID"`
			} `json:"Cluster"`
		} `json:"Swarm"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return EngineInfo{}, err
	}
	return EngineInfo{Version: body.ServerVersion, SwarmState: body.Swarm.LocalNodeState, SwarmID: body.Swarm.Cluster.ID}, nil
}

// BuildImage builds a local image from a directory context.
func (d *Docker) BuildImage(ctx context.Context, contextDir, dockerfile, tag string) (string, error) {
	var buf bytes.Buffer
	limited := &limitWriter{w: &buf, max: maxBuildContext}
	if err := tarDirectory(limited, contextDir); err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("t", tag)
	query.Set("dockerfile", dockerfile)
	query.Set("rm", "1")
	resp, err := d.do(ctx, http.MethodPost, "/build?"+query.Encode(), &buf, "application/x-tar")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", readAPIError(resp)
	}
	return readBuildLog(resp.Body)
}

// RemoveContainer deletes a container after checking its management labels.
// A missing container is success. A name match with different labels is a failure.
func (d *Docker) RemoveContainer(ctx context.Context, name, applicationID string) error {
	owned, found, err := d.inspectOwned(ctx, name, applicationID)
	if err != nil || !found {
		return err
	}
	if !owned {
		return errors.New("コンテナの所有者が一致しないため削除しませんでした")
	}
	deleteCtx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(deleteCtx, http.MethodDelete, "/containers/"+url.PathEscape(name)+"?force=true", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return readAPIError(resp)
}

// InspectContainer reads one container and reports whether this application owns it.
func (d *Docker) InspectContainer(ctx context.Context, name, applicationID string) (owned, found bool, err error) {
	return d.inspectOwned(ctx, name, applicationID)
}

func (d *Docker) inspectOwned(ctx context.Context, name, applicationID string) (owned, found bool, err error) {
	inspectCtx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(inspectCtx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/json", nil, "")
	if err != nil {
		return false, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, false, nil
	}
	if resp.StatusCode >= 300 {
		return false, false, readAPIError(resp)
	}
	var body struct {
		Name   string `json:"Name"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false, false, err
	}
	if strings.TrimPrefix(body.Name, "/") != name {
		return false, true, nil
	}
	return ownsContainer(applicationID, body.Config.Labels), true, nil
}

func ownsContainer(applicationID string, labels map[string]string) bool {
	return applicationID != "" && labels["docker-paas.managed"] == "true" && labels["docker-paas.application-id"] == applicationID
}

// RunContainer creates and starts a container.
func (d *Docker) RunContainer(ctx context.Context, spec ContainerSpec) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	port := fmt.Sprintf("%d/tcp", spec.ContainerPort)
	hostConfig := map[string]any{
		"RestartPolicy": map[string]string{"Name": "unless-stopped"},
	}
	payload := map[string]any{
		"Image":  spec.Image,
		"Labels": spec.Labels,
		"Env":    spec.Env,
	}
	if spec.Publish || (spec.HostPort > 0 && spec.ContainerPort > 0 && len(spec.Networks) == 0) {
		payload["ExposedPorts"] = map[string]struct{}{port: {}}
		hostConfig["PortBindings"] = map[string]any{
			port: []map[string]string{{"HostPort": strconv.Itoa(spec.HostPort)}},
		}
	}
	if spec.NanoCPUs > 0 {
		hostConfig["NanoCpus"] = spec.NanoCPUs
	}
	if spec.Memory > 0 {
		hostConfig["Memory"] = spec.Memory
	}
	if len(spec.Binds) > 0 {
		hostConfig["Binds"] = spec.Binds
	}
	networks := spec.Networks
	if len(networks) == 0 && spec.Network != "" {
		networks = []string{spec.Network}
	}
	if len(networks) > 0 {
		hostConfig["NetworkMode"] = networks[0]
		endpoints := map[string]any{}
		for _, network := range networks {
			endpoint := map[string]any{}
			if len(spec.Aliases) > 0 && network != "bridge" {
				endpoint["Aliases"] = spec.Aliases
			}
			endpoints[network] = endpoint
		}
		payload["NetworkingConfig"] = map[string]any{"EndpointsConfig": endpoints}
	}
	payload["HostConfig"] = hostConfig
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	resp, err := d.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(spec.Name), bytes.NewReader(raw), "application/json")
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return "", readAPIError(resp)
	}
	var created struct {
		ID string `json:"Id"`
	}
	err = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	start, err := d.do(ctx, http.MethodPost, "/containers/"+created.ID+"/start", nil, "")
	if err != nil {
		return "", err
	}
	defer start.Body.Close()
	if start.StatusCode >= 300 && start.StatusCode != http.StatusNotModified {
		return "", readAPIError(start)
	}
	return created.ID, nil
}

// PullImage pulls a public image. Registry credentials are not used.
func (d *Docker) PullImage(ctx context.Context, ref string) error {
	ctx, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodPost, "/images/create?"+pullImageQuery(ref).Encode(), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return readPullStream(resp.Body)
}

// TagImage adds a local tag to an image already on this engine.
func (d *Docker) TagImage(ctx context.Context, source, target string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	repo, tag := splitPullRef(target)
	if repo == "" || tag == "" {
		return errors.New("invalid image tag")
	}
	query := url.Values{}
	query.Set("repo", repo)
	query.Set("tag", tag)
	resp, err := d.do(ctx, http.MethodPost, "/images/"+url.PathEscape(source)+"/tag?"+query.Encode(), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

func pullImageQuery(ref string) url.Values {
	query := url.Values{}
	name, tag := splitPullRef(ref)
	query.Set("fromImage", name)
	if tag != "" {
		query.Set("tag", tag)
	}
	return query
}

func splitPullRef(ref string) (string, string) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "@") {
		return ref, ""
	}
	slash := strings.LastIndex(ref, "/")
	colon := strings.LastIndex(ref, ":")
	if colon > slash {
		return ref[:colon], ref[colon+1:]
	}
	return ref, "latest"
}

func readPullStream(r io.Reader) error {
	dec := json.NewDecoder(r)
	for {
		var msg struct {
			Error       string `json:"error"`
			ErrorDetail struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := dec.Decode(&msg); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if msg.Error != "" {
			return errors.New(msg.Error)
		}
		if msg.ErrorDetail.Message != "" {
			return errors.New(msg.ErrorDetail.Message)
		}
	}
}

// EnsureNetwork creates a bridge network when it is missing.
func (d *Docker) EnsureNetwork(ctx context.Context, name, applicationID string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/networks/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("docker api %d", resp.StatusCode)
	}
	body, err := json.Marshal(map[string]any{
		"Name":   name,
		"Driver": "bridge",
		"Labels": map[string]string{
			"docker-paas.managed":        "true",
			"docker-paas.application-id": applicationID,
		},
	})
	if err != nil {
		return err
	}
	created, err := d.do(ctx, http.MethodPost, "/networks/create", bytes.NewReader(body), "application/json")
	if err != nil {
		return err
	}
	defer created.Body.Close()
	if created.StatusCode >= 300 {
		return readAPIError(created)
	}
	return nil
}

// RemoveNetwork deletes an application network. A missing network is success.
func (d *Docker) RemoveNetwork(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodDelete, "/networks/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return readAPIError(resp)
}

// EnsureVolume creates or reuses a named volume after checking labels.
func (d *Docker) EnsureVolume(ctx context.Context, name, applicationID string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/volumes/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		var body struct {
			Labels map[string]string `json:"Labels"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return err
		}
		if !ownsContainer(applicationID, body.Labels) {
			return errors.New("Volume の所有者が一致しないため使いませんでした")
		}
		return nil
	}
	if resp.StatusCode != http.StatusNotFound {
		return readAPIError(resp)
	}
	payload, err := json.Marshal(map[string]any{
		"Name": name,
		"Labels": map[string]string{
			"docker-paas.managed":        "true",
			"docker-paas.application-id": applicationID,
		},
	})
	if err != nil {
		return err
	}
	created, err := d.do(ctx, http.MethodPost, "/volumes/create", bytes.NewReader(payload), "application/json")
	if err != nil {
		return err
	}
	defer created.Body.Close()
	if created.StatusCode >= 300 {
		return readAPIError(created)
	}
	return nil
}

// RemoveVolume deletes a named volume after checking labels. A missing volume is success.
func (d *Docker) RemoveVolume(ctx context.Context, name, applicationID string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/volumes/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return readAPIError(resp)
	}
	var body struct {
		Labels map[string]string `json:"Labels"`
	}
	err = json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	if applicationID != "" && !ownsContainer(applicationID, body.Labels) {
		return errors.New("Volume の所有者が一致しないため削除しませんでした")
	}
	if applicationID == "" && body.Labels["docker-paas.managed"] != "true" {
		return errors.New("Volume の所有者が一致しないため削除しませんでした")
	}
	deleted, err := d.do(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	defer deleted.Body.Close()
	if deleted.StatusCode == http.StatusNotFound || deleted.StatusCode == http.StatusNoContent || deleted.StatusCode == http.StatusOK {
		return nil
	}
	return readAPIError(deleted)
}

// RemoveAppContainers deletes every owned container for the application.
func (d *Docker) RemoveAppContainers(ctx context.Context, applicationID string) error {
	listed, err := d.ListManaged(ctx)
	if err != nil {
		return err
	}
	prefix, err := containerPrefixName(applicationID)
	if err != nil {
		return err
	}
	for _, item := range listed {
		if item.ApplicationID != applicationID {
			continue
		}
		if item.Name != prefix && !strings.HasPrefix(item.Name, prefix+"-") {
			continue
		}
		if err := d.RemoveContainer(ctx, item.Name, applicationID); err != nil {
			return err
		}
	}
	owned, found, err := d.InspectContainer(ctx, prefix, applicationID)
	if err != nil {
		return err
	}
	if found && !owned {
		return errors.New("コンテナの所有者が一致しないため削除しませんでした")
	}
	if found {
		return d.RemoveContainer(ctx, prefix, applicationID)
	}
	return nil
}

func containerPrefixName(applicationID string) (string, error) {
	if applicationID == "" {
		return "", errors.New("invalid application id")
	}
	return "docker-paas-app-" + applicationID, nil
}

// ImageExists reports whether a local image tag is present. A missing tag is not an error.
func (d *Docker) ImageExists(ctx context.Context, ref string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/images/"+url.PathEscape(ref)+"/json", nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode >= 300 {
		return false, readAPIError(resp)
	}
	return true, nil
}

// RemoveImage deletes one local image tag. A missing tag is success.
func (d *Docker) RemoveImage(ctx context.Context, ref string) error {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodDelete, "/images/"+url.PathEscape(ref), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

// ContainerLogs returns the tail of a container's stdout and stderr.
func (d *Docker) ContainerLogs(ctx context.Context, id string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/logs?stdout=1&stderr=1&tail=200", nil, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", readAPIError(resp)
	}
	return demuxLogs(resp.Body)
}

// ListManaged returns containers this platform started.
func (d *Docker) ListManaged(ctx context.Context) ([]Observation, error) {
	listCtx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	filters := url.QueryEscape(`{"label":["docker-paas.managed=true"]}`)
	resp, err := d.do(listCtx, http.MethodGet, "/containers/json?all=1&filters="+filters, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, readAPIError(resp)
	}
	var listed []struct {
		ID     string   `json:"Id"`
		Names  []string `json:"Names"`
		State  string   `json:"State"`
		Health *struct {
			Status string `json:"Status"`
		} `json:"Health"`
		Labels map[string]string `json:"Labels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listed); err != nil {
		return nil, err
	}
	out := make([]Observation, 0, len(listed))
	for _, item := range listed {
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		logs := ""
		if text, err := d.ContainerLogs(ctx, item.ID); err == nil {
			logs = text
		}
		health := ""
		if item.Health != nil {
			health = item.Health.Status
		}
		out = append(out, Observation{
			Name:          name,
			ID:            item.ID,
			Status:        item.State,
			Health:        health,
			Logs:          logs,
			ApplicationID: item.Labels["docker-paas.application-id"],
			Service:       item.Labels["docker-paas.service"],
		})
	}
	return out, nil
}

func readAPIError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &body)
	if body.Message == "" {
		body.Message = strings.TrimSpace(string(b))
	}
	return fmt.Errorf("docker api %d: %s", resp.StatusCode, body.Message)
}

func rememberTail(b *strings.Builder, s string) {
	if s == "" {
		return
	}
	b.WriteString(s)
	if b.Len() <= maxBuildLog {
		return
	}
	text := b.String()
	b.Reset()
	b.WriteString(text[len(text)-maxBuildLog:])
}

func readBuildLog(r io.Reader) (string, error) {
	dec := json.NewDecoder(r)
	var b strings.Builder
	var buildErr string
	for {
		var msg struct {
			Stream string `json:"stream"`
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&msg); err != nil {
			if err == io.EOF {
				break
			}
			return b.String(), err
		}
		if msg.Stream != "" {
			rememberTail(&b, msg.Stream)
		} else if msg.Status != "" {
			rememberTail(&b, msg.Status+"\n")
		}
		if msg.Error != "" {
			buildErr = msg.Error
			rememberTail(&b, msg.Error+"\n")
		}
	}
	if buildErr != "" {
		return b.String(), fmt.Errorf("%s", buildErr)
	}
	return b.String(), nil
}

func demuxLogs(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, 256*1024))
	if err != nil {
		return "", err
	}
	if len(data) < 8 || (data[0] != 1 && data[0] != 2) || data[1] != 0 || data[2] != 0 || data[3] != 0 {
		return string(data), nil
	}
	var out strings.Builder
	for len(data) >= 8 {
		if data[0] != 1 && data[0] != 2 {
			out.Write(data)
			break
		}
		size := int(binary.BigEndian.Uint32(data[4:8]))
		if size < 0 || len(data) < 8+size {
			out.Write(data)
			break
		}
		out.Write(data[8 : 8+size])
		data = data[8+size:]
	}
	return out.String(), nil
}

type limitWriter struct {
	w   io.Writer
	n   int
	max int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n+len(p) > l.max {
		return 0, fmt.Errorf("ビルドコンテキストが大きすぎます")
	}
	n, err := l.w.Write(p)
	l.n += n
	return n, err
}
