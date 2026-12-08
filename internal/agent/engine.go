package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

const maxBuildContext = 256 << 20

// EngineInfo is the Docker state the control plane compares with the registered runtime mode.
type EngineInfo struct {
	Version    string
	SwarmState string
	SwarmID    string
}

// Observation is one managed container.
type Observation struct {
	Name          string
	ID            string
	Status        string
	Logs          string
	ApplicationID string
}

// ContainerSpec is a container the agent creates.
type ContainerSpec struct {
	Name          string
	Image         string
	HostPort      int
	ContainerPort int
	Labels        map[string]string
}

// Docker talks to the local Docker Engine over its Unix socket.
type Docker struct {
	socket     string
	client     *http.Client
	mu         sync.Mutex
	apiVersion string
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
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, body)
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

// RemoveContainer deletes a container by name. A missing container is success.
func (d *Docker) RemoveContainer(ctx context.Context, name string) error {
	resp, err := d.do(ctx, http.MethodDelete, "/containers/"+url.PathEscape(name)+"?force=true", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return readAPIError(resp)
}

// RunContainer creates and starts a container.
func (d *Docker) RunContainer(ctx context.Context, spec ContainerSpec) (string, error) {
	port := fmt.Sprintf("%d/tcp", spec.ContainerPort)
	payload := map[string]any{
		"Image":  spec.Image,
		"Labels": spec.Labels,
		"ExposedPorts": map[string]struct{}{
			port: {},
		},
		"HostConfig": map[string]any{
			"PortBindings": map[string]any{
				port: []map[string]string{{"HostPort": strconv.Itoa(spec.HostPort)}},
			},
			"RestartPolicy": map[string]string{"Name": "unless-stopped"},
		},
	}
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

// ContainerLogs returns the tail of a container's stdout and stderr.
func (d *Docker) ContainerLogs(ctx context.Context, id string) (string, error) {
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
	filters := url.QueryEscape(`{"label":["docker-paas.managed=true"]}`)
	resp, err := d.do(ctx, http.MethodGet, "/containers/json?all=1&filters="+filters, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, readAPIError(resp)
	}
	var listed []struct {
		ID     string            `json:"Id"`
		Names  []string          `json:"Names"`
		State  string            `json:"State"`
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
		out = append(out, Observation{
			Name:          name,
			ID:            item.ID,
			Status:        item.State,
			Logs:          logs,
			ApplicationID: item.Labels["docker-paas.application-id"],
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
			b.WriteString(msg.Stream)
		} else if msg.Status != "" {
			b.WriteString(msg.Status)
			b.WriteByte('\n')
		}
		if msg.Error != "" {
			buildErr = msg.Error
			b.WriteString(msg.Error)
			b.WriteByte('\n')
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
