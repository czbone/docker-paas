package agent

import (
	"archive/tar"
	"bufio"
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
	"os"
	"path/filepath"
	"strings"
)

const maxExecOutput = 256 << 20

// ContainerIDByName returns a container ID for an exact name.
func (d *Docker) ContainerIDByName(ctx context.Context, name string) (string, error) {
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/json", nil, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errors.New("コンテナが見つかりません")
	}
	if resp.StatusCode >= 300 {
		return "", readAPIError(resp)
	}
	var body struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.ID, nil
}

// ContainerEnv returns environment variables of a container.
func (d *Docker) ContainerEnv(ctx context.Context, name string) (map[string]string, error) {
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/json", nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, readAPIError(resp)
	}
	var body struct {
		Config struct {
			Env []string `json:"Env"`
		} `json:"Config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, item := range body.Config.Env {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			out[key] = value
		}
	}
	return out, nil
}

// ListAppContainers returns managed container names for one application.
func (d *Docker) ListAppContainers(ctx context.Context, applicationID string) ([]string, error) {
	prefix, err := containerPrefixName(applicationID)
	if err != nil {
		return nil, err
	}
	items, err := d.ListManaged(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, item := range items {
		name := strings.TrimPrefix(item.Name, "/")
		if name == prefix || strings.HasPrefix(name, prefix+"-") {
			out = append(out, name)
		}
	}
	return out, nil
}

// StopNamed stops a container if it is running.
func (d *Docker) StopNamed(ctx context.Context, name string) error {
	resp, err := d.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/stop?t=20", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

// StartNamed starts a container.
func (d *Docker) StartNamed(ctx context.Context, name string) error {
	resp, err := d.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/start", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errors.New("コンテナが見つかりません")
	}
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

// Exec runs a command in a container and returns combined output.
func (d *Docker) Exec(ctx context.Context, name string, cmd []string, stdin []byte) (string, error) {
	raw, err := d.execBytes(ctx, name, cmd, stdin)
	return string(raw), err
}

func (d *Docker) execBytes(ctx context.Context, name string, cmd []string, stdin []byte) ([]byte, error) {
	payload, err := json.Marshal(map[string]any{
		"AttachStdout": true,
		"AttachStderr": true,
		"AttachStdin":  len(stdin) > 0,
		"Cmd":          cmd,
	})
	if err != nil {
		return nil, err
	}
	created, err := d.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/exec", bytes.NewReader(payload), "application/json")
	if err != nil {
		return nil, err
	}
	defer created.Body.Close()
	if created.StatusCode >= 300 {
		return nil, readAPIError(created)
	}
	var execBody struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(created.Body).Decode(&execBody); err != nil {
		return nil, err
	}
	var raw []byte
	if len(stdin) > 0 {
		raw, err = d.execHijack(ctx, execBody.ID, stdin)
	} else {
		raw, err = d.execStart(ctx, execBody.ID)
	}
	if err != nil {
		return raw, err
	}
	inspect, err := d.do(ctx, http.MethodGet, "/exec/"+url.PathEscape(execBody.ID)+"/json", nil, "")
	if err != nil {
		return raw, err
	}
	defer inspect.Body.Close()
	var info struct {
		ExitCode int `json:"ExitCode"`
	}
	_ = json.NewDecoder(inspect.Body).Decode(&info)
	if info.ExitCode != 0 {
		return raw, fmt.Errorf("コンテナ内コマンドが失敗しました")
	}
	return raw, nil
}

func (d *Docker) execStart(ctx context.Context, execID string) ([]byte, error) {
	startBody, _ := json.Marshal(map[string]any{"Detach": false, "Tty": false})
	started, err := d.do(ctx, http.MethodPost, "/exec/"+url.PathEscape(execID)+"/start", bytes.NewReader(startBody), "application/json")
	if err != nil {
		return nil, err
	}
	defer started.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(started.Body, maxExecOutput+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxExecOutput {
		return nil, errors.New("コンテナ内コマンドの出力が大きすぎます")
	}
	return demuxStream(raw), nil
}

func (d *Docker) execHijack(ctx context.Context, execID string, stdin []byte) ([]byte, error) {
	if err := d.ensureVersion(ctx); err != nil {
		return nil, err
	}
	d.mu.Lock()
	version := d.apiVersion
	d.mu.Unlock()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", d.socket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	body := `{"Detach":false,"Tty":false}`
	req := fmt.Sprintf("POST /%s/exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s", version, url.PathEscape(execID), len(body), body)
	if _, err := io.WriteString(conn, req); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusSwitchingProtocols {
		return nil, readAPIError(resp)
	}
	if _, err := conn.Write(stdin); err != nil {
		return nil, err
	}
	if closer, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = closer.CloseWrite()
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxExecOutput+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxExecOutput {
		return nil, errors.New("コンテナ内コマンドの出力が大きすぎます")
	}
	return demuxStream(raw), nil
}

func demuxStream(data []byte) []byte {
	if len(data) < 8 || (data[0] != 1 && data[0] != 2) || data[1] != 0 || data[2] != 0 || data[3] != 0 {
		return data
	}
	var out bytes.Buffer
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
	return out.Bytes()
}

// FindComposePostgres returns the Compose postgres service container.
func (d *Docker) FindComposePostgres(ctx context.Context) (string, error) {
	resp, err := d.do(ctx, http.MethodGet, "/containers/json?all=1", nil, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", readAPIError(resp)
	}
	var listed []struct {
		ID     string            `json:"Id"`
		Names  []string          `json:"Names"`
		Labels map[string]string `json:"Labels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listed); err != nil {
		return "", err
	}
	for _, item := range listed {
		if item.Labels["com.docker.compose.service"] == "postgres" && item.Labels["com.docker.compose.project"] == "docker-paas" {
			return item.ID, nil
		}
		for _, name := range item.Names {
			if strings.TrimPrefix(name, "/") == "docker-paas-postgres-1" {
				return item.ID, nil
			}
		}
	}
	return "", errors.New("postgres container not found")
}

// FindComposeService returns the container ID for an application service.
func (d *Docker) FindComposeService(ctx context.Context, applicationID, service, published string) (string, error) {
	name := "docker-paas-app-" + applicationID
	if service != "" && service != published {
		name = name + "-" + service
	}
	return d.ContainerIDByName(ctx, name)
}

// CopyFromContainer copies one file from a container to dest.
func (d *Docker) CopyFromContainer(ctx context.Context, name, src, dest string) error {
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/archive?path="+url.QueryEscape(src), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	tmp, err := os.MkdirTemp("", "docker-paas-archive-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := WriteTar(tmp, resp.Body); err != nil {
		return err
	}
	base := filepath.Base(src)
	found := filepath.Join(tmp, base)
	if _, err := os.Stat(found); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	raw, err := os.ReadFile(found)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, raw, 0o600)
}

// CopyToContainer copies a host file into a container directory.
func (d *Docker) CopyToContainer(ctx context.Context, name, destDir, src string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	hdr := &tar.Header{Name: filepath.Base(src), Mode: 0o600, Size: int64(len(raw))}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if _, err := tw.Write(raw); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	resp, err := d.do(ctx, http.MethodPut, "/containers/"+url.PathEscape(name)+"/archive?path="+url.QueryEscape(destDir), &buf, "application/x-tar")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

// CopyVolumeToDir copies a named volume into a host directory using a helper container.
func (d *Docker) CopyVolumeToDir(ctx context.Context, volume, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return d.copyVolume(ctx, volume, dest, true)
}

// CopyDirToVolume copies a host directory into a named volume.
func (d *Docker) CopyDirToVolume(ctx context.Context, src, volume string) error {
	return d.copyVolume(ctx, volume, src, false)
}

func (d *Docker) copyVolume(ctx context.Context, volume, dir string, toHost bool) error {
	if err := d.PullImage(ctx, "alpine:3.20"); err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{
		"Image": "alpine:3.20",
		"Cmd":   []string{"sleep", "3600"},
		"HostConfig": map[string]any{
			"Binds": []string{volume + ":/from"},
		},
	})
	if err != nil {
		return err
	}
	created, err := d.do(ctx, http.MethodPost, "/containers/create", bytes.NewReader(payload), "application/json")
	if err != nil {
		return err
	}
	defer created.Body.Close()
	if created.StatusCode >= 300 {
		return readAPIError(created)
	}
	var body struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(created.Body).Decode(&body); err != nil {
		return err
	}
	defer func() {
		resp, err := d.do(context.Background(), http.MethodDelete, "/containers/"+url.PathEscape(body.ID)+"?force=1", nil, "")
		if err == nil {
			resp.Body.Close()
		}
	}()
	if err := d.StartNamed(ctx, body.ID); err != nil {
		return err
	}
	if toHost {
		resp, err := d.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(body.ID)+"/archive?path="+url.QueryEscape("/from"), nil, "")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return readAPIError(resp)
		}
		return extractTarStrip(dir, resp.Body, "from")
	}
	var buf bytes.Buffer
	if err := tarDirectory(&buf, dir); err != nil {
		return err
	}
	resp, err := d.do(ctx, http.MethodPut, "/containers/"+url.PathEscape(body.ID)+"/archive?path="+url.QueryEscape("/from"), &buf, "application/x-tar")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return readAPIError(resp)
	}
	return nil
}

func extractTarStrip(dest string, r io.Reader, prefix string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(hdr.Name, prefix+"/")
		name = strings.TrimPrefix(name, prefix)
		if name == "" || name == "." {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) && filepath.Clean(target) != filepath.Clean(dest) {
			return errors.New("invalid tar path")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(f, tr)
			_ = f.Close()
			if copyErr != nil {
				return copyErr
			}
		}
	}
}

// WriteTar extracts a tar stream into dest. Used by tests.
func WriteTar(dest string, r io.Reader) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, hdr.Name)
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) && filepath.Clean(target) != filepath.Clean(dest) {
			return errors.New("invalid tar path")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(f, tr)
			_ = f.Close()
			if copyErr != nil {
				return copyErr
			}
		}
	}
}
